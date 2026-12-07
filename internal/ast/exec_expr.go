package ast

import (
	"github.com/dcaiafa/bag3l/internal/errlogger"
	"github.com/dcaiafa/bag3l/internal/token"
)

// ExecExpr is an exec expression: e`cmd arg {expr} {list...}`. The Rewrite
// pass turns it into a call of $exec with the command as a list, whose
// elements are made from Args: the parts between two ExecWS are concatenated
// into one element, and an ExecExpand part is expanded into several.
type ExecExpr struct {
	PosImpl

	// Args are the parts of the command: literals, expressions, ExecWS between
	// two arguments, ExecHome and ExecExpand.
	Args Exprs

	prefix Exprs
	retN   int
	call   *FuncCallExpr
}

// NewExecExpr returns the exec expression of the parts args.
func NewExecExpr(args Exprs) *ExecExpr {
	return &ExecExpr{
		Args: args,
		retN: 1,
	}
}

func (e *ExecExpr) isExpr() {}

func (e *ExecExpr) PrependArg(arg Expr) {
	e.prefix = append(Exprs{arg}, e.prefix...)
}

func (e *ExecExpr) SetRetN(logger errlogger.ErrLogger, n int) {
	e.retN = n
	if e.call != nil {
		e.call.SetRetN(logger, n)
	}
}

func (e *ExecExpr) RunPass(ctx *Context, pass Pass) {
	if pass == Rewrite {
		e.call = WithPos(e, &FuncCallExpr{
			Target: &SimpleRef{
				ID: token.Token{
					Str:  "$exec",
					Type: token.String,
				},
			},
			Args: append(e.prefix, e.command(ctx)),
			RetN: e.retN,
		})
		e.Args = nil
		e.prefix = nil
	}

	ctx.RunPassChild(e, e.call, pass)
}

// command returns the list literal of the arguments of the command. An error
// in Args is logged, and the list then has the arguments before it.
func (e *ExecExpr) command(ctx *Context) *ArrayLiteral {
	var argm execArgMaker
	argm.Reserve(len(e.Args))

	for _, arg := range e.Args {
		err := argm.AddArg(arg)
		if err != nil {
			ctx.Failf(arg.Pos(), "%s", err.Error())
			return argm.ArrayLiteral()
		}
	}
	argm.AddArg(nil)

	return argm.ArrayLiteral()
}
