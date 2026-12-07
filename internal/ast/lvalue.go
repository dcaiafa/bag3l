package ast

import "github.com/dcaiafa/bag3l/internal/token"

// LValue is implemented by AST nodes that may appear on the left-hand side of
// an assignment. IsLValue is a sentinel marker used to distinguish lvalues from
// expressions; it is never called.
type LValue interface {
	AST
	IsLValue()
}

// compoundAssign returns the statement that stands for the compound assignment
// s, `lv op= rhs`: it reads the lvalue, combines the value with rhs, and stores
// the result in the lvalue. The statement is positioned at s, which is the
// statement being rewritten.
//
// The target of an index or of a member access, and the index, name the element
// that is both read and written, so each must be evaluated once, before rhs, in
// the order they are written. They are evaluated into variables that the
// compiler declares, and the read and the store go through those:
//
//	a op= v      =>  a = a op v
//	t.m op= v    =>  { var $target = t; $target.m = $target.m op v }
//	t[i] op= v   =>  { var $target, $index = t, i; $target[$index] = $target[$index] op v }
//
// The expressions of the lvalue are moved, not copied: every node of the
// statement is in the tree once, and so every pass runs once on it. A function
// literal in `t[(func() { ... })()] += 1` is one function.
//
// The names start with `$`, like those of the other variables the compiler
// declares, so that no program can refer to them or declare one that collides
// with them. Each rewrite is a block of its own, so the names of one compound
// assignment never meet those of another, such as one in a function literal in
// the index.
func compoundAssign(s AST, lv LValue, op Operator, rhs Expr) AST {
	target := token.StringToken("$target")
	index := token.StringToken("$index")

	// ref reads a variable. It is positioned at the expression it stands for, as
	// the instruction that reads it would otherwise have no position.
	ref := func(id token.Token, expr Expr) Expr {
		return WithPos(expr, &SimpleRef{ID: id})
	}

	var (
		decl  *VarDeclStmt // Declares the variables. Nil if there are none.
		read  Expr         // Reads the current value of the lvalue.
		store LValue       // Stores the result in the lvalue.
	)

	switch lv := lv.(type) {
	case *SimpleRefLValue:
		read = WithPos(lv, &SimpleRef{ID: lv.ID})
		store = lv

	case *MemberAccessLValue:
		decl = WithPos(s, &VarDeclStmt{
			Vars:       []token.Token{target},
			InitValues: Exprs{lv.Target},
		})
		read = WithPos(lv, &MemberAccess{
			Target: ref(target, lv.Target),
			Member: lv.Member,
		})
		store = WithPos(lv, &MemberAccessLValue{
			Target: ref(target, lv.Target),
			Member: lv.Member,
		})

	case *IndexLValue:
		decl = WithPos(s, &VarDeclStmt{
			Vars:       []token.Token{target, index},
			InitValues: Exprs{lv.Target, lv.Index},
		})
		read = WithPos(lv, &IndexExpr{
			Target: ref(target, lv.Target),
			Index:  ref(index, lv.Index),
		})
		store = WithPos(lv, &IndexLValue{
			Target: ref(target, lv.Target),
			Index:  ref(index, lv.Index),
		})

	default:
		panic("unreachable")
	}

	assign := &AssignStmt{
		Lvalues: []LValue{store},
		Rvalues: Exprs{&BinaryExpr{Left: read, Op: op, Right: rhs}},
	}
	if decl == nil {
		return WithPos(s, assign)
	}

	// The statement starts at the declaration, which is where its code starts. The
	// assignment has no position, so that it is not a statement start of its own:
	// a debugger must not stop in the middle of the statement.
	return WithPos(s, &StmtBlock{Stmts: ASTs{decl, assign}})
}
