package ast

import (
	"github.com/dcaiafa/bag3l/internal/scope"
	"github.com/dcaiafa/bag3l/internal/symbol"
	"github.com/dcaiafa/bag3l/internal/token"
	"github.com/dcaiafa/bag3l/internal/vm"
)

type Func struct {
	PosImpl

	Params    []*FuncParam
	Block     *StmtBlock
	IsClosure bool
	DebugName string

	// Kind is what kind of function this is, for the debugger. The node that
	// creates the function sets it. If that node does not, it is derived from
	// IsClosure (see fnKind).
	Kind vm.FnKind

	idxFunc    int
	scope      scope.Scope
	paramCount int
	localCount int
	captures   []*symbol.CaptureSymbol
	iterNRet   int

	// endPos is the position of the function's closing token, if it has one (see
	// SetEndPos).
	endPos token.Pos

	// declPos is where the function is declared, when that is not Pos (see
	// SetDeclPos).
	declPos token.Pos
}

var _ Scope = (*Func)(nil)

func (f *Func) Scope() scope.Scope {
	return f.scope
}

// SetEndPos sets the position of the function's closing token: the `}` of a
// `func` or a lambda, the last token of the body of a short lambda. The parser
// sets it for every function it parses; the functions the compiler synthesizes
// have none. Like Pos, it covers the parentheses around a parenthesized lambda.
func (f *Func) SetEndPos(pos token.Pos) {
	f.endPos = pos
}

func (f *Func) EndPos() token.Pos {
	return f.endPos
}

// SetDeclPos sets the position the debug table records as where the function is
// declared, for a function that is synthesized and so has no position of its own
// (the thunk of a `defer`). Pos stays as it is.
//
// Pos cannot just be set instead. It is also the position of the instructions
// the function emits, and the emitter adds the file names it meets to the
// package's literals as it goes. Positioning a function whose instructions had
// none changes the order of the literals, and with it the literal index that
// some instructions carry, so the same program would compile to different
// bytecode.
func (f *Func) SetDeclPos(pos token.Pos) {
	f.declPos = pos
}

// declarationPos is where the function is declared: its Pos, unless SetDeclPos
// said otherwise.
func (f *Func) declarationPos() token.Pos {
	if f.declPos != (token.Pos{}) {
		return f.declPos
	}
	return f.Pos()
}

// fnKind returns Kind, or, when the node that created the function left it
// unset, a kind derived from IsClosure.
func (f *Func) fnKind() vm.FnKind {
	if f.Kind != vm.FnKindUnknown {
		return f.Kind
	}
	if f.IsClosure {
		return vm.FnKindClosure
	}
	return vm.FnKindFunc
}

// describe records what is known about the function before its body is emitted,
// in the emitter's debug table: the function's kind and extent, and its
// captures. The Check pass has finished by the time anything is emitted, so the
// captures, and the lifted flags of the variables they are taken from, are final.
func (f *Func) describe(emitter *vm.Emitter) {
	emitter.DescribeFn(vm.FnDesc{
		Kind:      f.fnKind(),
		DeclPos:   f.declarationPos(),
		EndPos:    f.endPos,
		NumLocals: f.localCount,
	})
	for _, c := range f.captures {
		emitter.DeclareCapture(c.Name(), c.CaptureNdx, captureOrigin(c.Capture))
	}
}

func (f *Func) RunPass(ctx *Context, pass Pass) {
	switch pass {
	case Check:
		f.scope = scope.NewScope(scope.Block)
		f.idxFunc = ctx.Emitter().NewFn(f.DebugName)

	case Emit:
		emitter := ctx.Emitter()
		emitter.PushFn(f.idxFunc)
		emitter.SetFuncMinArgs(f.paramCount)
		emitter.Emit(f.Pos(), vm.OpInitCallFrame, uint32(f.localCount), 0)
		f.describe(emitter)
	}

	ctx.Push(f)
	RunPassSlice(ctx, f.Params, pass)
	if pass == Emit {
		// Emitting the parameters added the OpLiftArg of the lifted ones.
		ctx.Emitter().EndPrologue()
	}
	f.Block.RunPass(ctx, pass)
	ctx.Pop()

	switch pass {
	case Rewrite:
		if f.iterNRet > 0 {
			// func f(x, y) {         func f(x, y) {
			//    yield x+y      =>     return g() {
			// }                          yield x+y
			//                          }
			//                        }
			g := new(AnonFuncExpr)
			g.SetPos(f.Pos())
			g.SetEndPos(f.EndPos())
			g.Kind = vm.FnKindIterBody
			g.Block = f.Block
			g.iterNRet = f.iterNRet

			f.iterNRet = 0
			f.Block = &StmtBlock{
				Stmts: ASTs{
					&ReturnStmt{
						Values: Exprs{g},
					},
				},
			}
		}

	case Emit:
		emitter := ctx.Emitter()
		synthRet := len(f.Block.Stmts) == 0
		if !synthRet {
			_, hasReturnStmt := f.Block.Stmts[len(f.Block.Stmts)-1].(*ReturnStmt)
			synthRet = !hasReturnStmt
		}
		if synthRet {
			if f.iterNRet > 0 {
				emitter.Emit(f.Pos(), vm.OpIterRet, 0, 0)
			} else {
				emitter.Emit(f.Pos(), vm.OpRet, 0, 0)
			}
		}
		emitter.PopFn()

		if f.IsClosure {
			for _, capture := range f.captures {
				emitCaptureBoxPush(f.Pos(), emitter, capture.Capture)
			}
			op := vm.OpNewClosure
			operand1 := uint32(f.idxFunc)
			operand2 := uint16(len(f.captures))
			if f.iterNRet > 0 {
				// TODO: enforce limit on nret, func count.
				op = vm.OpNewIter
				operand1 |= uint32(f.iterNRet) << 24
			}
			emitter.Emit(f.Pos(), op, operand1, operand2)
		}
	}
}

func (f *Func) SetIterNRet(nret int) {
	f.iterNRet = nret
}

func (f *Func) IterNRet() int {
	return f.iterNRet
}

func (f *Func) IsIter() bool {
	return f.iterNRet > 0
}

func (f *Func) IdxFunc() int {
	return f.idxFunc
}

func (f *Func) NewLocal() *symbol.LocalVarSymbol {
	s := &symbol.LocalVarSymbol{}
	s.LocalNdx = f.localCount
	f.localCount++
	return s
}

func (f *Func) NewParam() *symbol.ParamSymbol {
	s := &symbol.ParamSymbol{}
	s.ParamNdx = f.paramCount
	f.paramCount++
	return s
}

func (f *Func) NewCapture(sym symbol.Symbol) *symbol.CaptureSymbol {
	c := &symbol.CaptureSymbol{
		Capture:    sym,
		CaptureNdx: len(f.captures),
	}
	c.SetName(sym.Name())
	c.SetPos(sym.Pos())
	// What cannot be assigned to cannot be assigned to through a capture either.
	// A program has no variable like that: its read-only symbols (functions and
	// imports) are not captured. The debugger's pseudo-variables are.
	c.SetReadOnly(sym.ReadOnly())
	f.captures = append(f.captures, c)
	if !f.scope.PutSymbol(nil, c) {
		// This cannot happen because the caller should have already ensured that
		// the symbol to be captured is external to this fn.
		panic("assert failed")
	}
	return c
}
