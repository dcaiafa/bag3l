package ast

type AssignOperator int

type AssignOpStmt struct {
	PosImpl
	Op     Operator
	LValue LValue
	RValue Expr

	rewritten AST
}

func (s *AssignOpStmt) RunPass(ctx *Context, pass Pass) {
	switch pass {
	case Rewrite:
		// a += b    =>    a = a + b
		//
		// The rewrite takes the expressions of the lvalue (see compoundAssign), so
		// from here on only s.rewritten is run: s.LValue stays only to be checked.
		s.rewritten = compoundAssign(s, s.LValue, s.Op, s.RValue)

	case Check:
		// The target of an index or of a member access is not checked as part of
		// the lvalue: it is the initializer of a variable, which accepts the
		// optional modifier (`a.b?`) that an assignment does not.
		switch lv := s.LValue.(type) {
		case *MemberAccessLValue:
			CheckNoOptional(ctx, lv.Target)
		case *IndexLValue:
			CheckNoOptional(ctx, lv.Target)
		}
	}

	ctx.RunPassChild(s, s.rewritten, pass)
}
