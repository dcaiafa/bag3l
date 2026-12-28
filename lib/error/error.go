// Package error is the bag3l package "error": the error types that a program
// creates, and those that the library raises. Its Go name is the name of the
// bag3l package, as in lib/bool and lib/int, so lib.RegisterAll imports it under
// an alias.
package error

//go:generate go run ../../internal/stub/stubgen error.stubgen

import (
	"fmt"

	"github.com/dcaiafa/bag3l/internal/vm"
)

// new0 is error.new(description, parent?): a new type, a child of parent, or of
// the root type error.Error when parent is nil or omitted. A parent that is not
// an error type is a fault.
func new0(m *vm.VM, description string, parent *vm.Type) (*vm.Type, error) {
	if parent != nil && !parent.IsErrorType() {
		return nil, fmt.Errorf("error.new: %v is not an error type", parent)
	}
	return vm.NewErrorType("", description, parent), nil
}
