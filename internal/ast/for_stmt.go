package ast

import (
	"github.com/dcaiafa/bag3l/internal/symbol"
	"github.com/dcaiafa/bag3l/internal/token"
)

type ForStmt struct {
	PosImpl
	ForVars  []*ForVar
	IterExpr Expr
	Block    *StmtBlock
}

func (s *ForStmt) RunPass(ctx *Context, pass Pass) {
	if pass == Rewrite {
		s.rewrite(ctx)
	}

	// ForVars and IterExpr have been rewritten at this point.
	// Only Block remains.

	ctx.RunPassChild(s, s.Block, pass)
}

func (s *ForStmt) rewrite(ctx *Context) {
	/*

		   for a, b in e {
		   	...
		   }

		   =>

		   {
		   	var $iter = iterate(e)
		   	try {
					var a, b, $ok = next($iter)
		   		loop $ok {
		   			{
		   				...
		   			}

					cont:
						a, b, $ok = next($iter)
		   		}

		   		$close_iter($iter, nil)
		   	} catch $e {
		     	$close_iter($iter, $e)
		   		throw $e
		   	}
		   }

	*/

	forVars := []token.Token{}
	for _, v := range s.ForVars {
		forVars = append(forVars, v.VarName)
	}
	forVars = append(forVars, token.Token{
		Type: token.String,
		Str:  "$ok",
	})
	forRefs := make([]LValue, len(forVars))
	for i, v := range forVars {
		forRefs[i] = &SimpleRefLValue{
			ID: v,
		}
	}

	// The name starts with `$`, like the other variables the rewrite declares, so
	// that it is recognized as a compiler temporary and cannot collide with a
	// user variable.
	e := token.StringToken("$e")

	block := &StmtBlock{
		PosImpl: s.PosImpl,
		Stmts: []AST{
			// var $iter = iterate(e)
			&VarDeclStmt{
				PosImpl: s.PosImpl,
				Vars: []token.Token{
					token.StringToken("$iter"),
				},
				InitValues: []Expr{
					&FuncCallExpr{
						PosImpl: s.PosImpl,
						Target: &SimpleRef{
							ID: token.Token{
								Type: token.String,
								Str:  "iterate",
							},
						},
						Args: []Expr{
							s.IterExpr,
						},
						RetN: 1,
					},
				},
			},

			// try {
			//
			// This block is the compiler's, not the program's: it catches an error
			// only to close the iterator and rethrow it, so the function's debug
			// table records it as implicit.
			NewImplicitTryCatchStmt(
				&StmtBlock{
					Stmts: []AST{
						// var ..., $ok = next($iter)
						&VarDeclStmt{
							Vars: forVars,
							InitValues: []Expr{
								&FuncCallExpr{
									PosImpl: s.PosImpl,
									Target:  &SimpleRef{ID: token.StringToken("next")},
									Args: []Expr{
										&SimpleRef{ID: token.StringToken("$iter")},
									},
									RetN: len(forVars) + 1,
								},
							},
						},

						// loop $ok {
						&Loop{
							PosImpl:   s.PosImpl,
							Predicate: &SimpleRef{ID: token.StringToken("$ok")},
							Block: &StmtBlock{
								PosImpl: s.PosImpl,
								Stmts: []AST{
									// if not $ok {
									&IfStmt{
										Sections: []*IfSection{
											&IfSection{
												Pred: &UnaryExpr{
													Op:   UnaryOpNot,
													Term: &SimpleRef{ID: token.StringToken("$ok")},
												},
												// break
												Block: &StmtBlock{
													Stmts: []AST{
														&BreakStmt{},
													},
												},
											},
										},
									},

									// ...
									s.Block,
								},
							},
							ContinueBlock: &StmtBlock{
								PosImpl: s.PosImpl,
								Stmts: []AST{
									// ..., $ok = next($iter)
									//
									// This statement has the position of the `for`, so that
									// the loop header is a statement start once more at the
									// top of every iteration. It is also where `continue`
									// jumps to.
									&AssignStmt{
										PosImpl: s.PosImpl,
										Lvalues: forRefs,
										Rvalues: []Expr{
											&FuncCallExpr{
												PosImpl: s.PosImpl,
												Target:  &SimpleRef{ID: token.StringToken("next")},
												Args: []Expr{
													&SimpleRef{ID: token.StringToken("$iter")},
												},
												RetN: len(forVars) + 1,
											},
										},
									},
								},
							},
						},

						// $close_iter($iter, nil)
						//
						// Nothing is leaving the loop: it ended or broke, and the error
						// from closing the iterator leaves the loop.
						&ExprStmt{
							Expr: &FuncCallExpr{
								PosImpl: s.PosImpl,
								Target:  &SimpleRef{ID: token.StringToken("$close_iter")},
								Args: []Expr{
									&SimpleRef{ID: token.StringToken("$iter")},
									&LiteralExpr{Val: token.Token{Type: token.Nil}},
								},
							},
						},
					},
				},
				// catch $e {
				&e,
				&StmtBlock{
					Stmts: []AST{
						// $close_iter($iter, $e)
						//
						// $e is leaving the loop, a fault as well as an error with a
						// type: the iterator is closed for both. The error from closing
						// it is dropped, unless it is a fault and $e is not.
						&ExprStmt{
							Expr: &FuncCallExpr{
								PosImpl: s.PosImpl,
								Target:  &SimpleRef{ID: token.StringToken("$close_iter")},
								Args: []Expr{
									&SimpleRef{ID: token.StringToken("$iter")},
									&SimpleRef{ID: e},
								},
							},
						},

						// throw $e
						//
						// The rethrow has no position: it is not user code, and an
						// exception unwinding the loop must not stop at the `for`.
						&ThrowStmt{
							Expr: &SimpleRef{ID: e},
						},
					},
				}),
		},
	}

	s.ForVars = nil
	s.IterExpr = nil
	s.Block = block
}

type ForVar struct {
	PosImpl
	VarName token.Token

	sym symbol.Symbol
}

func (s *ForVar) RunPass(ctx *Context, pass Pass) {}
