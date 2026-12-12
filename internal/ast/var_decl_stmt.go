package ast

import (
	"github.com/dcaiafa/bag3l/internal/scope"
	"github.com/dcaiafa/bag3l/internal/symbol"
	"github.com/dcaiafa/bag3l/internal/token"
	"github.com/dcaiafa/bag3l/internal/vm"
)

type VarDeclStmt struct {
	PosImpl
	Vars       []token.Token
	InitValues Exprs

	init *VarDeclInit
}

func (s *VarDeclStmt) RunPass(ctx *Context, pass Pass) {
	parentFn := ctx.CurrentFunc()

	switch pass {
	case Rewrite:
		s.init = &VarDeclInit{
			PosImpl:    s.PosImpl,
			InitValues: s.InitValues,
		}
		if parentFn == nil {
			ctx.Package().AddInitStmt(NewUnitInit(ctx.Unit(), s.init))
		}

	case CreateGlobals:
		if parentFn == nil {
			scope := ctx.GetScope(scope.Package)
			s.init.Syms = make([]symbol.Symbol, len(s.Vars))
			for i, v := range s.Vars {
				// The blank identifier declares nothing; its slot stays nil and
				// its init value is discarded at emit time.
				if v.Str == "_" {
					continue
				}
				g := ctx.Package().NewGlobal()
				g.SetName(v.Str)
				g.SetPos(v.Pos)
				if !scope.PutSymbol(ctx, g) {
					return
				}
				s.init.Syms[i] = g
			}
		}

	case Check:
		if len(s.InitValues) != 0 {
			if len(s.Vars) != len(s.InitValues) {
				if multiValueExpr, ok := s.InitValues[0].(MultiValueExpr); ok && len(s.InitValues) == 1 {
					multiValueExpr.SetRetN(ctx, len(s.Vars))
				} else {
					ctx.Failf(s.Pos(), "assigment mismatch: %v variables but %v values",
						len(s.Vars), len(s.InitValues))
					return
				}
			}
		}
	}

	if parentFn != nil {
		// If it is a global variable, then s.init is rooted at the package's $init.
		ctx.RunPassChild(s, s.init, pass)
	}

	switch pass {
	case Check:
		if parentFn != nil {
			scope := ctx.GetScope(scope.Block)
			s.init.Syms = make([]symbol.Symbol, len(s.Vars))
			for i, v := range s.Vars {
				// The blank identifier declares nothing; its slot stays nil and
				// its init value is discarded at emit time.
				if v.Str == "_" {
					continue
				}
				l := parentFn.NewLocal()
				l.SetName(v.Str)
				l.SetPos(v.Pos)
				if !scope.PutSymbol(ctx, l) {
					return
				}
				s.init.Syms[i] = l
			}
		}
	}
}

type VarDeclInit struct {
	PosImpl

	Syms       []symbol.Symbol
	InitValues Exprs
}

func (v *VarDeclInit) RunPass(ctx *Context, pass Pass) {
	emitter := ctx.Emitter()

	if pass == Emit {
		// The statement start is the first instruction emitted below. If none is
		// (a plain `var x`), the mark is cancelled at the end of the block.
		emitter.MarkStmt(v.Pos())

		for _, sym := range v.Syms {
			// A nil slot is the blank identifier `_`; there is nothing to init.
			if sym == nil {
				continue
			}
			emitVariableInit(ctx, v.Pos(), sym)
		}
	}

	ctx.RunPassChild(v, v.InitValues, pass)

	if pass == Emit && v.InitValues != nil {
		// InitValues left v1..vN on the stack; store them into the symbols
		// right-to-left so each value is popped off the top into its symbol.
		// A nil slot is the blank identifier `_`: drop its value instead.
		for i := len(v.Syms) - 1; i >= 0; i-- {
			if v.Syms[i] == nil {
				emitter.Emit(v.Pos(), vm.OpPop, 1, 0)
				continue
			}
			emitSymbolStore(v.Pos(), emitter, v.Syms[i])
		}
	}

	if pass == Emit {
		// The variables come into scope after the last store, or, when there is
		// no initializer, after their initialization.
		for _, sym := range v.Syms {
			declareLocal(emitter, sym)
		}
	}
}
