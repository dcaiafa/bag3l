// Package stubtest is a real stubgen package that exists to test the
// generator. Its declarations in stubtest.stubgen exercise generator features,
// its implementations are trivial, and stubtest_test.go calls the generated
// wrappers through Exports with hand-built arguments.
package stubtest

import (
	"strings"

	"github.com/dcaiafa/bag3l/internal/vm"
)

//go:generate go run ../stubgen stubtest.stubgen

// Token is a value of a type of its own, with no traits: it is neither iterable
// nor callable. Text is what its constructor was given.
type Token struct {
	Text string
}

func (t *Token) String() string    { return "Token" }
func (t *Token) Type() *vm.Type    { return TokenType }
func (t *Token) Traits() vm.Traits { return vm.TraitNone }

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
