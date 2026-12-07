package ast

// Call is an expression that calls a function: a FuncCallExpr, or an
// expression that the Rewrite pass turns into one, such as ExecExpr. The
// statements and expressions that need a call, rather than any expression, take
// a Call: `defer`, the right side of a pipe and the right side of an assignment
// of several values.
type Call interface {
	Expr
	MultiValueExpr

	// PrependArg makes arg the first argument of the call. The pipe operator
	// uses it to pass its left side. It must be called before the Rewrite pass
	// of the call.
	PrependArg(arg Expr)
}
