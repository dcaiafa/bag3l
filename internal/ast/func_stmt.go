package ast

import (
	"github.com/dcaiafa/bag3l/internal/scope"
	"github.com/dcaiafa/bag3l/internal/symbol"
	"github.com/dcaiafa/bag3l/internal/vm"
)

type FuncStmt struct {
	Func

	Name string

	sym symbol.Symbol
}

func (s *FuncStmt) RunPass(ctx *Context, pass Pass) {
	parentFn := ctx.CurrentFunc()

	switch pass {
	case CreateGlobals:
		if parentFn == nil {
			s.sym = &symbol.LiteralSymbol{}
			s.sym.SetReadOnly(true)
			s.sym.SetName(s.Name)
			s.sym.SetPos(s.Pos())

			if !ctx.GetScope(scope.Package).PutSymbol(ctx, s.sym) {
				return
			}
		}

	case Check:
		s.DebugName = s.Name

		// The functions the compiler creates itself (`$init`, `$main` and the main
		// of a script) have a kind already. A function the user declared is a
		// function at package level and a closure inside another function.
		if s.Kind == vm.FnKindUnknown {
			if parentFn != nil {
				s.Kind = vm.FnKindClosure
			} else {
				s.Kind = vm.FnKindFunc
			}
		}

		if parentFn != nil {
			s.sym = parentFn.NewLocal()
			s.sym.SetName(s.Name)
			s.sym.SetPos(s.Pos())
			s.IsClosure = true

			if !ctx.GetScope(scope.Block).PutSymbol(ctx, s.sym) {
				return
			}
		}

	case Emit:
		if localSym, ok := s.sym.(*symbol.LocalVarSymbol); ok {
			// Only a nested function is a statement. A package-level function is a
			// declaration that emits nothing into any function.
			ctx.Emitter().MarkStmt(s.Pos())
			emitVariableInit(ctx, s.Pos(), localSym)
		}
	}

	ctx.RunPassChild(s, &s.Func, pass)

	switch pass {
	case Check:
		if fnSym, ok := s.sym.(*symbol.LiteralSymbol); ok {
			fnSym.PackageIdx = 0 // Local package
			fnSym.LiteralIdx = s.IdxFunc()
		}

	case Emit:
		if localSym, ok := s.sym.(*symbol.LocalVarSymbol); ok {
			// `Func` emitted the closure, leaving it on top of the stack. Store
			// it into the local var.
			emitSymbolStore(s.Pos(), ctx.Emitter(), localSym)
			declareLocal(ctx.Emitter(), localSym)
		}
	}
}
