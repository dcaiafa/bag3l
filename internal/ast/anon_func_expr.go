package ast

import "github.com/dcaiafa/bag3l/internal/vm"

type AnonFuncExpr struct {
	Func
}

func (e *AnonFuncExpr) isExpr() {}

func (e *AnonFuncExpr) RunPass(ctx *Context, pass Pass) {
	switch pass {
	case Check:
		e.DebugName = "$anon"
		e.IsClosure = true

		// The body of a generator is an AnonFuncExpr too. Func.RunPass created it
		// and has already set its kind.
		if e.Kind == vm.FnKindUnknown {
			e.Kind = vm.FnKindClosure
		}
	}
	ctx.RunPassChild(e, &e.Func, pass)
}
