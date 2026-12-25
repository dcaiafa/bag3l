package ast

import (
	"github.com/dcaiafa/bag3l/internal/symbol"
	"github.com/dcaiafa/bag3l/internal/vm"
)

// SimpleRefLValue is the assignable form of SimpleRef: a bare identifier on the
// left-hand side of an assignment. Unlike SimpleRef it is not an expression and
// always emits a reference to the symbol.
type SimpleRefLValue struct {
	PosImpl
	ID Ident

	// Renew makes the assignment start a new variable of the same name, instead of
	// changing the value of the current one: the closures that captured the
	// variable keep the value it had. The symbol must be a local variable.
	Renew bool

	sym symbol.Symbol

	// discard is set when the target is the blank identifier `_`, whose assigned
	// value is dropped rather than stored.
	discard bool
}

func (r *SimpleRefLValue) IsLValue() {}

func (r *SimpleRefLValue) RunPass(ctx *Context, pass Pass) {
	switch pass {
	case Check:
		symName := r.ID.Name

		// The blank identifier discards its value; it resolves to no symbol.
		if symName == "_" {
			r.discard = true
			return
		}

		r.sym = ctx.FindSymbol(symName)
		if r.sym == nil {
			ctx.Failf(r.Pos(), "Symbol %q not found.", symName)
			return
		}

		if _, ok := r.sym.(*symbol.Import); ok {
			ctx.Failf(
				r.Pos(),
				"%v is an import, and cannot be used as a value",
				r.ID.Name)
			return
		}

		if r.sym.ReadOnly() {
			ctx.Failf(
				r.Pos(),
				"%v is read-only and cannot be assigned to",
				r.ID.Name)
			return
		}

	case Emit:
		if r.discard {
			ctx.Emitter().Emit(r.Pos(), vm.OpPop, 1, 0)
			return
		}
		if r.Renew && r.sym.Lifted() {
			// Only a captured variable has a box that something else can hold. One
			// that is not captured is overwritten in place.
			emitVariableInit(ctx, r.Pos(), r.sym)
		}
		emitSymbolStore(r.Pos(), ctx.Emitter(), r.sym)
	}
}
