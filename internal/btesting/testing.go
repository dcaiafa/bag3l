package btesting

import (
	"errors"
	"strings"
	"testing"

	"github.com/dcaiafa/bag3l/internal/compiler"
	"github.com/dcaiafa/bag3l/internal/export"
	"github.com/dcaiafa/bag3l/internal/fs"
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/dcaiafa/bag3l/lib"
	libio "github.com/dcaiafa/bag3l/lib/io"
)

func harnessCall(m *vm.VM, args []vm.Value, nRet int) ([]vm.Value, error) {
	callable := args[0].(vm.Callable)
	return m.Call(callable, args, nRet)
}

// isIterClosed is harness.is_iter_closed(iter): it returns whether the iterator
// iter is closed.
func isIterClosed(m *vm.VM, args []vm.Value, nRet int) ([]vm.Value, error) {
	iter := args[0].(vm.Iterator)
	return []vm.Value{vm.NewBool(iter.IsClosed())}, nil
}

// MainFile is the name CompileSource gives the program it compiles, and the
// name the positions of its code carry.
const MainFile = "main.b3"

func compile(prog string) (*vm.Program, error) {
	return compileFiles(map[string]string{MainFile: prog}, MainFile, false)
}

// compileFiles compiles the program in file mainFile of a memory file system
// that holds files, with the library and the harness package registered.
func compileFiles(
	files map[string]string,
	mainFile string,
	retainSources bool,
) (*vm.Program, error) {
	c := compiler.New()

	lib.RegisterAll(c)

	var harnessPackage = export.Exports{
		{N: "call", T: export.Func, F: harnessCall},
		{N: "is_iter_closed", T: export.Func, F: isIterClosed},
	}
	c.RegisterBuiltins("harness", harnessPackage)

	memFS := fs.NewMem()
	for path, text := range files {
		memFS.Put(path, []byte(text))
	}
	c.SetFS(memFS)
	c.SetRetainSources(retainSources)

	program, err := c.Compile(mainFile)
	if err != nil {
		return nil, err
	}

	return program, nil
}

// CompileOption is an option of CompileSource and CompileFiles.
type CompileOption int

const (
	// RetainSources keeps the text of every source file in the debug table of
	// its package (vm.SourceInfo.Text), as Compiler.SetRetainSources does.
	// Without it only the path and the SHA-256 of each file are recorded.
	RetainSources CompileOption = iota + 1
)

// CompileSource compiles the single-file program src, without running it. The
// file is called MainFile, which is the file name in the positions of its code,
// and the program is compiled the way Run compiles it: with the library
// registered, and the harness package. A program that does not compile fails
// the test.
func CompileSource(t testing.TB, src string, opts ...CompileOption) *vm.Program {
	t.Helper()
	return CompileFiles(t, map[string]string{MainFile: src}, MainFile, opts...)
}

// CompileFiles compiles a program of several files and packages, without
// running it. files holds the text of each file by its path in a memory file
// system, and mainFile is the path of the file the program starts from, which
// must be one of them. It is compiled the way cmd/bag3l compiles a program, and
// the way Run does: the library and the harness package are registered, the
// path of the program is given to the compiler as it is, and the other files are
// read from the packages the program imports.
//
// The module root is the directory of mainFile, so the package `//greet` is the
// directory greet next to it, and its files are the .b3 files in it. The file
// names in the positions of the code, and in the package debug tables, are the
// paths of files joined the way the compiler joins them: write the paths of
// files in directories with filepath.Join. A file called bagl.mod in the module
// root gives the module its name, which is main otherwise.
//
// A program that does not compile fails the test.
func CompileFiles(
	t testing.TB,
	files map[string]string,
	mainFile string,
	opts ...CompileOption,
) *vm.Program {
	t.Helper()

	retainSources := false
	for _, opt := range opts {
		switch opt {
		case RetainSources:
			retainSources = true
		default:
			t.Fatalf("btesting: unknown compile option %d", int(opt))
		}
	}

	program, err := compileFiles(files, mainFile, retainSources)
	if err != nil {
		t.Fatalf("btesting: compile %s: %v", mainFile, err)
	}
	return program
}

func run(prog string, params map[string]vm.Value) (output string, err error) {
	compiled, err := compile(prog)
	if err != nil {
		return "", err
	}

	outBuilder := &strings.Builder{}

	vm := vm.NewVM(compiled)
	libio.SetStdout(vm, outBuilder)

	for n, v := range params {
		err = vm.SetParam(n, v)
		if err != nil {
			return "", err
		}
	}

	err = vm.Run(nil)
	output = strings.Trim(outBuilder.String(), "\r\n\t ")
	return output, err
}

// Run compiles and executes a bag3l program, returning its stdout output.
func Run(t testing.TB, prog string) string {
	t.Helper()
	output, err := run(prog, nil)
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}
	return output
}

func RunO(t testing.TB, prog string, expectedOutput string) {
	t.Helper()

	expectedOutput = strings.Trim(expectedOutput, "\r\n\t ")

	output, err := run(prog, nil)
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}

	if output != expectedOutput {
		t.Fatalf("Expected output:\n%v\nActual:\n%v", expectedOutput, output)
	}
}

func RunSubO(t *testing.T, name string, prog string, expectedOutput string) {
	t.Run(name, func(t *testing.T) {
		t.Helper()
		RunO(t, prog, expectedOutput)
	})
}

func RunErr(t *testing.T, prog string, expectedErr error) {
	t.Helper()

	_, err := run(prog, nil)
	if err == nil {
		t.Fatalf("Error expected but operation succeeded")
	}

	if expectedErr != nil && !errors.Is(err, expectedErr) {
		t.Fatalf("Expected error %v, but received %v", expectedErr, err)
	}
}

func RunSubErr(t *testing.T, name string, prog string, expectedErr error) {
	t.Run(name, func(t *testing.T) {
		t.Helper()
		RunErr(t, prog, expectedErr)
	})
}

// RunFault compiles and executes a bag3l program that must end with a fault: an
// error that has no type (vm.RuntimeError.Recoverable() is false), which no
// try/catch of the program catches. Its message must be wantMsg. A test of an
// error that a builtin does not make catchable keeps the try/catch around the
// call, so that RunFault shows that it does not catch the error. It returns what
// the program printed, the defers that ran as the fault unwound its frames
// included.
func RunFault(t testing.TB, prog string, wantMsg string) (output string) {
	t.Helper()

	output, err := run(prog, nil)
	if err == nil {
		t.Fatalf("Fault expected but operation succeeded")
	}

	var rerr *vm.RuntimeError
	if !errors.As(err, &rerr) {
		t.Fatalf("Fault expected, but received %v", err)
	}
	if rerr.Recoverable() {
		t.Fatalf("Fault expected, but received an error with a type: %v", err)
	}
	if rerr.Message() != wantMsg {
		t.Fatalf("Expected message:\n%v\nActual:\n%v", wantMsg, rerr.Message())
	}
	return output
}

func RunSubFault(t *testing.T, name string, prog string, wantMsg string) {
	t.Run(name, func(t *testing.T) {
		t.Helper()
		RunFault(t, prog, wantMsg)
	})
}
