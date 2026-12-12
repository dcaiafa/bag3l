package ast

import "github.com/dcaiafa/bag3l/internal/scope"

// UnitInit is a package-level initializer that is emitted into the $init of the
// package but resolves its names in the scope of the unit that declares it.
//
// The $init of a package is a child of the Package, so without this wrapper its
// statements would not see the imports of their file, which live in the scope of
// the unit, and would see those of no other file either.
type UnitInit struct {
	PosImpl

	unit *Unit
	stmt AST
}

var _ Scope = (*UnitInit)(nil)

func NewUnitInit(unit *Unit, stmt AST) *UnitInit {
	init := &UnitInit{unit: unit, stmt: stmt}
	init.SetPos(stmt.Pos())
	return init
}

func (i *UnitInit) Scope() scope.Scope {
	return i.unit.Scope()
}

func (i *UnitInit) RunPass(ctx *Context, pass Pass) {
	ctx.RunPassChild(i, i.stmt, pass)
}
