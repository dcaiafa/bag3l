package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// The tests of stubtest call its committed stubtest.stubgen.go, so they pass
// whatever the generator does today. This test runs the generator, as the
// command does (parse, Check and Emit passes, gofmt), on stubtest.stubgen and
// requires the result to be the committed file: a change to the generator that
// alters its output, or a stubtest.stubgen edited without regenerating, fails
// here.
func TestStubtestGeneratedFileIsUpToDate(t *testing.T) {
	src, err := os.ReadFile("../stubtest/stubtest.stubgen")
	require.NoError(t, err)

	// run writes the generated file next to its input. Give it a copy, so that
	// the committed file is not touched.
	defFile := filepath.Join(t.TempDir(), "stubtest.stubgen")
	err = os.WriteFile(defFile, src, 0o644)
	require.NoError(t, err)

	err = run(defFile)
	require.NoError(t, err)

	got, err := os.ReadFile(defFile + ".go")
	require.NoError(t, err)
	want, err := os.ReadFile("../stubtest/stubtest.stubgen.go")
	require.NoError(t, err)

	require.Equal(t, string(want), string(got),
		"internal/stub/stubtest/stubtest.stubgen.go is not what the generator "+
			"produces from stubtest.stubgen. If the change to the generator is "+
			"intended, run `go generate ./internal/stub/stubtest/` and commit the "+
			"result.")
}

// generate runs the generator, as the command does, on the spec src, and returns
// the file that it writes. The file of a spec that is rejected is not useful.
func generate(t *testing.T, src string) (string, error) {
	t.Helper()

	defFile := filepath.Join(t.TempDir(), "p.stubgen")
	err := os.WriteFile(defFile, []byte(src), 0o644)
	require.NoError(t, err)

	err = run(defFile)
	if err != nil {
		return "", err
	}

	out, err := os.ReadFile(defFile + ".go")
	require.NoError(t, err)
	return string(out), nil
}

// The errors of the declarations of types and constructors are reported at the
// declaration that is wrong.
func TestTypeErrors(t *testing.T) {
	const mustReturn = `Function "T": a constructor must return T, and nothing else`

	tests := []struct {
		name  string
		decls string
		// The line and column of the declaration, in a file whose first line is
		// the package declaration.
		pos     string
		wantErr string
	}{
		{"other_type", "type T *T\nfunc T() Int", "3:6", mustReturn},
		{"no_return", "type T *T\nfunc T()", "3:6", mustReturn},
		{"two_returns", "type T *T\nfunc T() (T, T)", "3:6", mustReturn},
		{"nilable_return", "type T *T\nfunc T() T?", "3:6", mustReturn},
		{"variadic_return", "type T *T\nfunc T() ...Any", "3:6", mustReturn},
		{"second_overload", "type T *T\nfunc T() T\nfunc T(s Str) Str", "4:6", mustReturn},
		{
			"constant_of_type_type",
			"const Int Type = `nil`\nfunc Int(v Any) Str",
			"3:6",
			`Function "Int": a constructor must return Int, and nothing else`,
		},
		{
			"type_and_constant",
			"type T *T\nconst T Int = `1`",
			"3:7",
			`"T" is declared as a type and as a constant`,
		},
		{
			"constant_before_type",
			"const T Int = `1`\ntype T *T",
			"2:7",
			`"T" is declared as a type and as a constant`,
		},
		{
			"constant_and_type_of_another_package",
			"type T \"example.com/other\".T\nconst T Int = `1`",
			"3:7",
			`"T" is declared as a type and as a constant`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := generate(t, "package \"p\"\n"+tt.decls+"\n")
			require.ErrorContains(t, err, "p.stubgen:"+tt.pos+": "+tt.wantErr)
		})
	}
}

// A struct field cannot be of a type that the wrapper asks the type of a value
// about, and the error is reported at the field.
func TestStructFieldOfWideType(t *testing.T) {
	for _, typ := range []string{"Callable", "Iter", "Reader", "Writer", "Iter?"} {
		t.Run(typ, func(t *testing.T) {
			_, err := generate(t,
				"package \"p\"\nstruct S {\n  a Int\n  f "+typ+"\n}\n")
			require.ErrorContains(t, err, `p.stubgen:4:3: Field "f": `+
				"a struct field of type "+strings.TrimSuffix(typ, "?")+
				" is not supported")
		})
	}
}

// A constructor can be declared before its type.
func TestConstructorBeforeItsType(t *testing.T) {
	out, err := generate(t, `package "lib/p"
func T() T
type T *T
`)
	require.NoError(t, err)
	require.Contains(t, out, `var TType = _p2.NewType("p.T")`)
	require.Contains(t, out, "TType.SetConstructor(_T)")
	require.Contains(t, out, `{N: "T", T: _p0.Value, V: TType},`)
	require.NotContains(t, out, `{N: "T", T: _p0.Func`)
}

// The constructor of a constant of type Type is set on the value of the
// constant.
func TestConstructorOfAConstant(t *testing.T) {
	out, err := generate(t, `package "p"
import vm "github.com/dcaiafa/bag3l/internal/vm"
const Int Type = `+"`#vm.IntType`"+`
func Int(v Any) Int
`)
	require.NoError(t, err)
	require.Contains(t, out, "_p2.IntType.SetConstructor(_Int)")
	require.Contains(t, out, `{N: "Int", T: _p0.Value, V: _p2.IntType},`)
	require.NotContains(t, out, `{N: "Int", T: _p0.Func`)
}

// A function with the name of a type that the spec only refers to, or of a
// struct, is a function like any other. Neither declaration exports a type.
func TestFuncThatIsNoConstructor(t *testing.T) {
	tests := []struct {
		name string
		decl string
	}{
		{"type_of_another_package", `type T "example.com/other".T`},
		{"struct", "struct T { a Int }"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out, err := generate(t, "package \"p\"\n"+tt.decl+"\nfunc T() Int\n")
			require.NoError(t, err)
			require.Regexp(t, `\{N: "T", T: _p\d+\.Func, F: _T\},`, out)
			require.NotContains(t, out, "NewType")
			require.NotContains(t, out, "func init()")
		})
	}
}

// A type without a constructor is exported, and there is nothing to set.
func TestTypeWithoutConstructor(t *testing.T) {
	out, err := generate(t, `package "p"
type B *B
type A A
`)
	require.NoError(t, err)
	// The types come in the order of their names, whatever the order of their
	// declarations.
	require.Contains(t, out,
		"var AType = _p2.NewType(\"p.A\")\nvar BType = _p2.NewType(\"p.B\")\n")
	require.NotContains(t, out, "func init()")
}
