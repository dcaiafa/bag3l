package ast

import "github.com/dcaiafa/bag3l/internal/vm"

// This file holds accessors that exist only so that tests outside package ast
// can observe what the compiler decides without reaching into unexported
// fields. They are not part of the API for other users of the package.

// FnKindForTest returns the kind the compiler records for the function: Kind or,
// if the node that created the function left it unset, the kind derived from
// IsClosure.
func (f *Func) FnKindForTest() vm.FnKind {
	return f.fnKind()
}
