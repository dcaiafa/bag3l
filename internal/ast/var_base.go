package ast

import (
	"strings"

	"github.com/dcaiafa/bag3l/internal/symbol"
	"github.com/dcaiafa/bag3l/internal/token"
	"github.com/dcaiafa/bag3l/internal/vm"
)

func emitVariableInit(ctx *Context, pos token.Pos, sym symbol.Symbol) {
	if sym.Lifted() {
		switch sym := sym.(type) {
		case *symbol.LocalVarSymbol:
			ctx.Emitter().Emit(pos, vm.OpInitLiftedLocal, uint32(sym.LocalNdx), 0)
		default:
			panic("unreachable")
		}
	} else if ctx.IsInRepeatableScope() {
		switch sym := sym.(type) {
		case *symbol.LocalVarSymbol:
			ctx.Emitter().Emit(pos, vm.OpInitLocal, uint32(sym.LocalNdx), 0)
		case *symbol.GlobalVarSymbol:
			ctx.Emitter().Emit(pos, vm.OpInitGlobal, uint32(sym.GlobalNdx), 0)
		default:
			panic("unreachable")
		}
	}
}

func emitSymbolPush(pos token.Pos, emitter *vm.Emitter, sym symbol.Symbol) {
	switch sym := sym.(type) {
	case *symbol.LiteralSymbol:
		emitter.Emit(pos, vm.OpLoadLiteral, uint32(sym.LiteralIdx), uint16(sym.PackageIdx))

	case *symbol.GlobalVarSymbol:
		emitter.Emit(pos, vm.OpLoadGlobal, uint32(sym.GlobalNdx), 0)

	case *symbol.ImportedVarSymbol:
		emitter.Emit(pos, vm.OpLoadPkgGlobal, uint32(sym.GlobalNdx), uint16(sym.PackageIdx))

	case *symbol.LocalVarSymbol:
		if sym.Lifted() {
			emitter.Emit(pos, vm.OpLoadLocalDeref, uint32(sym.LocalNdx), 0)
		} else {
			emitter.Emit(pos, vm.OpLoadLocal, uint32(sym.LocalNdx), 0)
		}

	case *symbol.CaptureSymbol:
		emitter.Emit(pos, vm.OpLoadCapture, uint32(sym.CaptureNdx), 0)

	case *symbol.ParamSymbol:
		if sym.Lifted() {
			emitter.Emit(pos, vm.OpLoadArgDeref, uint32(sym.ParamNdx), 0)
		} else {
			emitter.Emit(pos, vm.OpLoadArg, uint32(sym.ParamNdx), 0)
		}

	default:
		panic("not implemented")
	}
}

// emitSymbolStore stores the value currently on top of the stack into the
// variable denoted by sym, popping the value. Lifted locals/params are written
// through their boxes (ValueRef); everything else is written directly.
func emitSymbolStore(pos token.Pos, emitter *vm.Emitter, sym symbol.Symbol) {
	switch sym := sym.(type) {
	case *symbol.GlobalVarSymbol:
		emitter.Emit(pos, vm.OpStoreGlobal, uint32(sym.GlobalNdx), 0)

	case *symbol.LocalVarSymbol:
		if sym.Lifted() {
			emitter.Emit(pos, vm.OpStoreLocalDeref, uint32(sym.LocalNdx), 0)
		} else {
			emitter.Emit(pos, vm.OpStoreLocal, uint32(sym.LocalNdx), 0)
		}

	case *symbol.CaptureSymbol:
		emitter.Emit(pos, vm.OpStoreCapture, uint32(sym.CaptureNdx), 0)

	case *symbol.ParamSymbol:
		if sym.Lifted() {
			emitter.Emit(pos, vm.OpStoreArgDeref, uint32(sym.ParamNdx), 0)
		} else {
			emitter.Emit(pos, vm.OpStoreArg, uint32(sym.ParamNdx), 0)
		}

	default:
		panic("unreachable")
	}
}

// declareLocal records in the emitter's debug table that the local variable sym
// is in scope from the next instruction on, until the end of the enclosing
// block. Call it after the instruction that stores the variable's initial value.
//
// Only the variables the user declared are recorded. The compiler's temporaries
// (`$arr`, `$obj`, the `$iter`, `$ok` and `$e` of a `for` loop, the `$match` of
// a `match` statement, and the `$target` and `$index` of a compound assignment)
// have names that start with `$`, which no user identifier can. Symbols that are
// not locals (globals, and the blank identifier, which has no symbol) are
// ignored.
func declareLocal(emitter *vm.Emitter, sym symbol.Symbol) {
	local, ok := sym.(*symbol.LocalVarSymbol)
	if !ok || strings.HasPrefix(local.Name(), "$") {
		return
	}
	emitter.DeclareLocal(local.Name(), local.LocalNdx, local.Lifted(), local.Pos())
}

// captureOrigin describes the variable a closure captures, the sym passed to
// emitCaptureBoxPush, in terms of the function that contains the closure.
func captureOrigin(sym symbol.Symbol) vm.VarOrigin {
	switch sym := sym.(type) {
	case *symbol.ParamSymbol:
		return vm.VarOrigin{Kind: vm.OriginParam, Index: sym.ParamNdx}

	case *symbol.LocalVarSymbol:
		return vm.VarOrigin{Kind: vm.OriginLocal, Index: sym.LocalNdx}

	case *symbol.CaptureSymbol:
		return vm.VarOrigin{Kind: vm.OriginCapture, Index: sym.CaptureNdx}

	default:
		return vm.VarOrigin{}
	}
}

// emitCaptureBoxPush pushes the box (ValueRef) of a captured variable onto the
// stack so it can be collected into a closure's or iterator's capture list.
// Captured symbols are always lifted, so the box already lives in the source
// slot.
func emitCaptureBoxPush(pos token.Pos, emitter *vm.Emitter, sym symbol.Symbol) {
	switch sym := sym.(type) {
	case *symbol.LocalVarSymbol:
		if !sym.Lifted() {
			panic("captured local is not lifted")
		}
		emitter.Emit(pos, vm.OpLoadLocal, uint32(sym.LocalNdx), 0)

	case *symbol.ParamSymbol:
		if !sym.Lifted() {
			panic("captured param is not lifted")
		}
		emitter.Emit(pos, vm.OpLoadArg, uint32(sym.ParamNdx), 0)

	case *symbol.CaptureSymbol:
		emitter.Emit(pos, vm.OpLoadCaptureBox, uint32(sym.CaptureNdx), 0)

	default:
		panic("unreachable")
	}
}
