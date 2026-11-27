package ast

import (
	"github.com/dcaiafa/bag3l/internal/symbol"
	"github.com/dcaiafa/bag3l/internal/vm"
)

type FuncParam struct {
	PosImpl

	Name string

	sym *symbol.ParamSymbol
}

func (p *FuncParam) RunPass(ctx *Context, pass Pass) {
	switch pass {
	case Check:
		if p.Name == "_" {
			ctx.Failf(p.Pos(), "_ cannot be used as a parameter name")
			return
		}

		parentFn := ctx.CurrentFunc()

		p.sym = parentFn.NewParam()
		p.sym.SetName(p.Name)
		p.sym.SetPos(p.Pos())

		if !parentFn.Scope().PutSymbol(ctx, p.sym) {
			return
		}

	case Emit:
		emitter := ctx.Emitter()
		if p.sym.Lifted() {
			emitter.Emit(p.Pos(), vm.OpLiftArg, uint32(p.sym.ParamNdx), 0)
		}
		emitter.DeclareParam(p.Name, p.sym.ParamNdx, p.sym.Lifted(), p.Pos())
	}
}
