// Package stubtest is a real stubgen package that exists to test the
// generator. Its declarations in stubtest.stubgen exercise generator features,
// its implementations are trivial, and stubtest_test.go calls the generated
// wrappers through Exports with hand-built arguments.
package stubtest

import (
	"errors"
	"strings"

	"github.com/dcaiafa/bag3l/internal/vm"
)

//go:generate go run ../stubgen stubtest.stubgen

// Token is a value of a type of its own, which has no traits unless a test gives
// it some. Text is what its constructor was given.
type Token struct {
	Text string
}

func (t *Token) String() string { return "Token" }
func (t *Token) Type() *vm.Type { return TokenType }

// Token0 and Token1 are the constructor of the type Token.
func Token0(m *vm.VM) (*Token, error) {
	return &Token{}, nil
}

func Token1(m *vm.VM, text string) (*Token, error) {
	return &Token{Text: text}, nil
}

// rank is overloaded on a type of its own (Token), on Iter, and on Any? followed
// by the rest of the arguments. Each overload returns its own name, so that a
// test can tell which one the wrapper called: the one on Any? must not take a
// call that another overload matches.
func rank0(m *vm.VM, t *Token) (string, error) {
	return "Token", nil
}

func rank1(m *vm.VM, iter vm.Iterator) (string, error) {
	return "Iter", nil
}

func rank2(m *vm.VM, v vm.Value, rest []vm.Value) (string, error) {
	return "Any", nil
}

// kind is overloaded on a type of its own and on every type that the wrapper
// asks the type of a value about. Each overload returns the name of its type.
func kind0(m *vm.VM, v vm.Value) (string, error) {
	return "Any", nil
}

func kind1(m *vm.VM, r vm.Reader) (string, error) {
	return "Reader", nil
}

func kind2(m *vm.VM, i vm.Iterator) (string, error) {
	return "Iter", nil
}

func kind3(m *vm.VM, w vm.Writer) (string, error) {
	return "Writer", nil
}

func kind4(m *vm.VM, f vm.Value) (string, error) {
	return "Callable", nil
}

func kind5(m *vm.VM, t *Token) (string, error) {
	return "Token", nil
}

// The echo functions, maybe_reader and default_reader return what the wrapper
// gave them.
func echo_callable0(m *vm.VM, f vm.Value) (vm.Value, error) {
	return f, nil
}

func echo_writer0(m *vm.VM, w vm.Writer) (vm.Writer, error) {
	return w, nil
}

func echo_iter0(m *vm.VM, i vm.Iterator) (vm.Iterator, error) {
	return i, nil
}

func echo_reader0(m *vm.VM, r vm.Reader) (vm.Reader, error) {
	return r, nil
}

func maybe_reader0(m *vm.VM, r vm.Reader) (vm.Reader, error) {
	return r, nil
}

func default_reader0(m *vm.VM, r vm.Reader) (vm.Reader, error) {
	return r, nil
}

// either is overloaded on a wide type and on Any, which does not take nil.
func either0(m *vm.VM, v vm.Value) (string, error) {
	return "Any", nil
}

func either1(m *vm.VM, f vm.Value) (string, error) {
	return "Callable", nil
}

// The overload of source that takes nil is tried after the other.
func source0(m *vm.VM, r vm.Reader) (string, error) {
	return "Reader", nil
}

func source1(m *vm.VM, i vm.Iterator) (string, error) {
	return "Iter", nil
}

func callables0(m *vm.VM, f []vm.Value) (*vm.List, error) {
	return vm.NewListWithSlice(f), nil
}

func readers0(m *vm.VM, r []vm.Reader) (*vm.List, error) {
	values := make([]vm.Value, len(r))
	for i, reader := range r {
		values[i] = reader
	}
	return vm.NewListWithSlice(values), nil
}

func pair0(m *vm.VM, i vm.Iterator, r vm.Reader) (*vm.List, error) {
	return vm.NewListWithSlice([]vm.Value{i, r}), nil
}

// ErrRefused is the error of refuse.
var ErrRefused = errors.New("refused")

// refuse returns nothing but an error.
func refuse0(m *vm.VM, i vm.Iterator) error {
	return ErrRefused
}

// Nothing ends a declaration in stubtest.stubgen, so the order of the
// declarations is part of what the package tests: a variadic return ("...Any")
// is followed by another func (repeat by shape, shape by three, three by type)
// and must still parse.

// repeat0 returns v as many times as the caller needs values (nret).
func repeat0(m *vm.VM, nret int, v string) ([]vm.Value, error) {
	res := make([]vm.Value, nret)
	for i := range res {
		res[i] = vm.NewString(v)
	}
	return res, nil
}

// shape is overloaded with a fixed return (Int) and a variadic one (Str).
func shape0(m *vm.VM, n int64) (int64, error) {
	return n + 1, nil
}

func shape1(m *vm.VM, nret int, s string) ([]vm.Value, error) {
	return repeat0(m, nret, s)
}

// three0 returns three values whatever nret is, so the test can tell that the
// wrapper returns them unchanged. A call from a program that needs more than
// three would be rejected by the VM.
func three0(m *vm.VM, nret int) ([]vm.Value, error) {
	return []vm.Value{vm.NewInt(1), vm.NewInt(2), vm.NewInt(3)}, nil
}

func type0(m *vm.VM, v vm.Value) (*vm.Type, error) {
	return vm.TypeOf(v), nil
}

func upper0(m *vm.VM, s string) (string, error) {
	return strings.ToUpper(s), nil
}
