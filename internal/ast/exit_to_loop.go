package ast

import (
	"github.com/dcaiafa/bag3l/internal/token"
	"github.com/dcaiafa/bag3l/internal/vm"
)

// exitToLoop emits the code that leaves the try blocks between the current
// statement and the innermost loop around it, and returns that loop, which emits
// the jump. It returns nil, having emitted nothing, if there is no loop in the
// current function.
func exitToLoop(ctx *Context, pos token.Pos) BreakContinueEmitter {
	tryBlocks := 0
	inClause := false

	for i := 0; i < ctx.Len(); i++ {
		switch ast := ctx.Peek(i).(type) {
		case *catchBlock:
			inClause = true

		case *TryCatchStmt:
			// The entries of a try statement are active in its try block only: the
			// unwinder removes them before it enters a clause.
			if !inClause {
				tryBlocks++
			}
			inClause = false

		case BreakContinueEmitter:
			// Each OpEndTry removes the entries of one statement, innermost first,
			// and goes on with the next instruction.
			emitter := ctx.Emitter()
			for range tryBlocks {
				next := emitter.NewLabel()
				emitter.EmitJump(pos, vm.OpEndTry, next, 0)
				emitter.ResolveLabel(next)
			}
			return ast

		case *Func:
			return nil
		}
	}

	return nil
}
