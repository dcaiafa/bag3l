// Package error is the bag3l package "error": the error types that a program
// creates, and the test that tells whether a value is an error of one. Its Go name
// is the name of the bag3l package, as in lib/bool and lib/int, so lib.RegisterAll
// imports it under an alias.
package error

//go:generate go run ../../internal/stub/stubgen error.stubgen

import "github.com/dcaiafa/bag3l/internal/vm"

// new0 is error.new(description, parent?): a new type, a child of parent, or of
// the root type error.Error when parent is nil or omitted.
func new0(m *vm.VM, description string, parent *vm.ErrorType) (*vm.ErrorType, error) {
	return vm.NewErrorType(description, parent), nil
}

// is0 is error.is(v, T): true when v is an error whose type is T or descends from
// it, and false for any other v. A non-recoverable error, which a program never
// holds but a debugger does, has no type.
func is0(m *vm.VM, v vm.Value, t *vm.ErrorType) (bool, error) {
	rerr, ok := v.(*vm.RuntimeError)
	if !ok {
		return false, nil
	}
	return rerr.ErrType().IsA(t), nil
}
