package tests

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/dcaiafa/bag3l/internal/compiler"
	"github.com/dcaiafa/bag3l/internal/export"
	"github.com/dcaiafa/bag3l/internal/fs"
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/dcaiafa/bag3l/lib"
	libio "github.com/dcaiafa/bag3l/lib/io"
	"github.com/stretchr/testify/require"
)

// This file is the test harness of compiler.CompileEval: it plays the part of the
// debugger engine, which does not exist yet, so that what CompileEval produces can
// be run against a real frame.
//
// A program under test imports nothing and calls natives of the builtin package
// `dbg` (it is a builtin package, so the main package has it automatically; any
// other package must `import "dbg"`):
//
//	dbg.eval(text)           evaluates text in the frame of the caller: the Bag3l
//	                         function that calls dbg.eval. It returns the value of an
//	                         expression, and nil for an assignment. A text that does
//	                         not compile, or fails when it runs, fails the program.
//	dbg.eval_up(n, text)     the same, in the frame n frames above the caller's: 1 is
//	                         the function that called it, and so on. Frames of native
//	                         functions do not count.
//	dbg.err(text)            compiles text in the frame of the caller and returns the
//	                         text of the error, or nil if it compiles. It does not run
//	                         it.
//	dbg.err_up(n, text)      the same, for the frame n frames above.
//	dbg.eval_pkg(text)       evaluates text with no frame, in the scope of the package
//	                         of the caller, as the debugger does before the program has
//	                         started. dbg.err_pkg(text) only compiles it.
//	dbg.call(f)              calls f with no arguments and returns what it returns:
//	                         a native frame between Bag3l frames.
//
// The engine of the debugger has the job of the natives: find the frame, call
// CompileEval with its function, ip and package, and bind the captures it returns.
// The harness binds them as the design says (docs/debugger.md section 11.2):
//
//   - a variable of the frame that is lifted, and a capture of the frame, are
//     bound to the box it already has: the variable is shared;
//   - one that is not lifted lives in a slot of the operand stack, which nothing
//     can point into safely: it is copied into a new box, and the box is copied back
//     to the slot, found again, after the evaluation, whether it failed or not;
//   - a pseudo-variable is bound to a new box that holds a value of the test's
//     choosing (evalHarness.Pseudo).
//
// The closure of the expression runs with VM.Call, on the coroutine that asked: the
// scratch coroutine of the design is another task's.

// evalRecord is what the harness did for one text.
type evalRecord struct {
	Text  string
	Scope compiler.EvalScope

	// Prog is the compiled program, or nil if the text did not compile.
	Prog *compiler.EvalProgram

	// Err is the error CompileEval returned, or nil.
	Err error
}

// evalHarness holds the state of the natives of one test.
type evalHarness struct {
	t *testing.T

	// Pseudo has the value of every pseudo-variable that exists. Its keys are what
	// EvalScope.Pseudo says. It may be changed between evaluations.
	Pseudo map[string]vm.Value

	// Evals records every text the harness compiled, in order.
	Evals []evalRecord

	// Extra holds natives of the package dbg a test wants besides the ones above.
	Extra export.Exports
}

func newEvalHarness(t *testing.T) *evalHarness {
	t.Helper()
	return &evalHarness{t: t, Pseudo: make(map[string]vm.Value)}
}

// pseudoNames returns the names of the pseudo-variables, in a fixed order.
func (h *evalHarness) pseudoNames() []string {
	names := make([]string, 0, len(h.Pseudo))
	for name := range h.Pseudo {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

// exports returns the package dbg.
func (h *evalHarness) exports() export.Exports {
	exports := export.Exports{
		{N: "eval", T: export.Func, F: h.evalNative(evalAtCaller, false)},
		{N: "eval_up", T: export.Func, F: h.evalNative(evalAtDepth, false)},
		{N: "eval_pkg", T: export.Func, F: h.evalNative(evalWithoutFrame, false)},
		{N: "err", T: export.Func, F: h.evalNative(evalAtCaller, true)},
		{N: "err_up", T: export.Func, F: h.evalNative(evalAtDepth, true)},
		{N: "err_pkg", T: export.Func, F: h.evalNative(evalWithoutFrame, true)},
		{N: "call", T: export.Func, F: evalCallNative},
	}
	return append(exports, h.Extra...)
}

// evalCallNative is dbg.call.
func evalCallNative(m *vm.VM, args []vm.Value, nRet int) ([]vm.Value, error) {
	return m.Call(args[0], nil, nRet)
}

// compile compiles the program in the memory file system files, whose entry point
// is main.b3, with the package dbg registered.
func (h *evalHarness) compile(files map[string]string) *vm.Program {
	h.t.Helper()

	c := compiler.New()
	lib.RegisterAll(c)
	c.RegisterBuiltins("dbg", h.exports())

	memFS := fs.NewMem()
	for file, text := range files {
		memFS.Put(file, []byte(text))
	}
	c.SetFS(memFS)

	prog, err := c.Compile("main.b3")
	require.NoError(h.t, err)
	return prog
}

// run runs prog and returns what it printed, and the error it ended with. The VM is
// created here, which a program must have for CompileEval to work in its packages.
func (h *evalHarness) run(prog *vm.Program) (string, error) {
	var out strings.Builder
	m := vm.NewVM(prog)
	libio.SetStdout(m, &out)
	err := m.Run(nil)
	return strings.Trim(out.String(), "\r\n\t "), err
}

// Run compiles and runs the program main.b3 of one file, and returns what it
// printed.
func (h *evalHarness) Run(src string) string {
	h.t.Helper()
	return h.RunFiles(map[string]string{"main.b3": src})
}

// RunFiles compiles and runs the program of files, which has a main.b3.
func (h *evalHarness) RunFiles(files map[string]string) string {
	h.t.Helper()

	out, err := h.run(h.compile(files))
	require.NoError(h.t, err)
	return out
}

// RunErr compiles and runs the program main.b3 of one file, which is expected to
// fail, and returns what it printed and the error.
func (h *evalHarness) RunErr(src string) (string, error) {
	h.t.Helper()

	out, err := h.run(h.compile(map[string]string{"main.b3": src}))
	require.Error(h.t, err)
	return out, err
}

// evalWhere says where a native evaluates.
type evalWhere int

const (
	// evalAtCaller is the frame of the Bag3l function that called the native.
	evalAtCaller evalWhere = iota

	// evalAtDepth is the frame at the depth that is the first argument of the native.
	evalAtDepth

	// evalWithoutFrame is no frame, only the package of the caller.
	evalWithoutFrame
)

// evalNative returns one of the natives that evaluate, in the frame where says, that
// only compile, and return the error, or that run too.
func (h *evalHarness) evalNative(
	where evalWhere,
	compileOnly bool,
) func(m *vm.VM, args []vm.Value, nRet int) ([]vm.Value, error) {
	return func(m *vm.VM, args []vm.Value, nRet int) ([]vm.Value, error) {
		depth := 0
		if where == evalAtDepth {
			n, ok := args[0].(vm.Int)
			if !ok {
				return nil, fmt.Errorf("dbg: the depth is not an int")
			}
			depth = int(n.Int64())
			args = args[1:]
		}
		text := args[0].String()

		frames := m.FramesForTest()
		if depth >= len(frames) {
			return nil, fmt.Errorf("dbg: there is no frame at depth %d", depth)
		}
		fr := frames[depth]

		scope := compiler.EvalScope{
			Pkg:    fr.Fn.Pkg(),
			Fn:     fr.Fn,
			IP:     fr.IP,
			Pseudo: h.pseudoNames(),
		}
		if where == evalWithoutFrame {
			scope.Fn = nil
			scope.IP = 0
		}
		prog, err := compiler.CompileEval(scope, text)
		h.Evals = append(h.Evals, evalRecord{Text: text, Scope: scope, Prog: prog, Err: err})

		if compileOnly {
			if err != nil {
				return evalPadValues([]vm.Value{vm.NewString(err.Error())}, nRet), nil
			}
			return evalPadValues(nil, nRet), nil
		}
		if err != nil {
			return nil, err
		}
		return h.run1(m, depth, prog, nRet)
	}
}

// evalPadValues returns values with nils added at the end until there are nRet of
// them, which a native function has to return at least.
func evalPadValues(values []vm.Value, nRet int) []vm.Value {
	for len(values) < nRet {
		values = append(values, nil)
	}
	return values
}

// run1 binds the captures of prog to the variables of the frame at depth and runs
// it.
func (h *evalHarness) run1(
	m *vm.VM,
	depth int,
	prog *compiler.EvalProgram,
	nRet int,
) ([]vm.Value, error) {
	fr := m.FramesForTest()[depth]

	boxes := make([]vm.ValueRef, len(prog.Captures))
	var writeBack []func()
	for i, c := range prog.Captures {
		switch c.Kind {
		case compiler.EvalVarPseudo:
			v := h.Pseudo[c.Name]
			boxes[i] = vm.NewValueRef(&v)

		case compiler.EvalVarCapture:
			boxes[i] = fr.Caps[c.Index]

		case compiler.EvalVarParam, compiler.EvalVarLocal:
			require.NotNil(h.t, fr.Stack, "%s: the frame is on a stack the harness cannot reach", c.Name)
			slot := fr.BP + c.Index
			if c.Kind == compiler.EvalVarParam {
				slot = fr.BP - fr.ArgSlots + c.Index
			}

			if c.Lifted {
				box, ok := fr.Stack[slot].(vm.ValueRef)
				require.True(h.t, ok, "%s: slot %d holds %T, which is no box", c.Name, slot, fr.Stack[slot])
				boxes[i] = box
				continue
			}

			v := fr.Stack[slot]
			box := vm.NewValueRef(&v)
			boxes[i] = box
			writeBack = append(writeBack, func() {
				// The stack may have been replaced by a bigger one: find the frame
				// again.
				m.FramesForTest()[depth].Stack[slot] = *box.Ref
			})

		default:
			h.t.Fatalf("%s: unknown kind of variable %v", c.Name, c.Kind)
		}
	}

	closure := vm.NewClosure(prog.Fn, boxes)
	rets, err := m.Call(closure, nil, prog.NRet)
	for _, write := range writeBack {
		write()
	}
	if err != nil {
		return nil, err
	}
	return evalPadValues(rets, nRet), nil
}
