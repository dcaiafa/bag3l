package ast

import (
	"slices"

	"github.com/dcaiafa/bag3l/internal/scope"
	"github.com/dcaiafa/bag3l/internal/symbol"
	"github.com/dcaiafa/bag3l/internal/vm"
)

// MatchStmt runs the block of the first of its clauses that matches the value of
// its subject (specs/match.md).
//
// It is not a BreakContinueEmitter: a `break` or a `continue` in a clause acts on
// the loop around the statement.
type MatchStmt struct {
	PosImpl
	Subject Expr
	Clauses []*MatchClause

	// The hidden locals of the statement: the one of the subject, and those that
	// the patterns use.
	subject *symbol.LocalVarSymbol
	slots   []int

	end *vm.Label
}

// RunPass runs the subject, then the clauses in source order. The statement emits
// the code of its clauses itself, which is, with the subject in the hidden local
// $m:
//
//	<subject> StoreLocal $m
//	LoadLocal $m <pattern 1, or go to p2>      clause 1
//	Jump block                                 only if there are more patterns
//	p2: LoadLocal $m <pattern 2, or go to next>
//	block:
//	<guard> JumpIfFalse next                   only if there is a guard
//	<block>
//	Jump end                                   not in the last clause
//	next:
//	...                                        the clauses that follow
//	end:
//
// A wildcard pattern tests nothing, so its subject is not loaded.
func (s *MatchStmt) RunPass(ctx *Context, pass Pass) {
	var emitter *vm.Emitter

	switch pass {
	case Check:
		s.check(ctx)
		s.newLocals(ctx)

	case Emit:
		emitter = ctx.Emitter()
		s.end = emitter.NewLabel()
		emitter.MarkStmt(s.Pos())
	}

	ctx.RunPassChild(s, s.Subject, pass)

	if pass != Emit {
		RunPassChildren(ctx, s, s.Clauses, pass)
		if pass == Check {
			s.checkTypeStrings(ctx)
		}
		return
	}

	emitter.Emit(s.Pos(), vm.OpStoreLocal, uint32(s.subject.LocalNdx), 0)

	ctx.Push(s)
	for i, c := range s.Clauses {
		s.emitClause(ctx, c, i == len(s.Clauses)-1)
	}
	ctx.Pop()

	emitter.ResolveLabel(s.end)
}

// check reports the clauses that make others unreachable.
func (s *MatchStmt) check(ctx *Context) {
	for i := 0; i < len(s.Clauses)-1; i++ {
		if s.Clauses[i].MatchesAll() {
			ctx.Failf(
				s.Clauses[i].Pos(),
				"a clause that matches everything must be the last clause of its match")
		}
	}
}

// checkTypeStrings reports the strings that are patterns for the type of a
// value. The subject must have been checked, for its names to be resolved.
func (s *MatchStmt) checkTypeStrings(ctx *Context) {
	for _, c := range s.Clauses {
		for _, p := range c.Patterns {
			value, ok := p.(*ValuePattern)
			if ok {
				checkTypeString(ctx, s.Subject, value.Expr)
			}
		}
	}
}

// newLocals allocates the hidden locals. They are in no scope, and their name
// starts with `$`, so that no program can name them and the debug table leaves
// them out. One set serves all the clauses, which are tried one at a time.
func (s *MatchStmt) newLocals(ctx *Context) {
	newLocal := func() *symbol.LocalVarSymbol {
		l := ctx.CurrentFunc().NewLocal()
		l.SetName("$match")
		return l
	}

	s.subject = newLocal()

	numSlots := 0
	for _, c := range s.Clauses {
		for _, p := range c.Patterns {
			numSlots = max(numSlots, p.NumSlots())
		}
	}

	s.slots = make([]int, numSlots)
	for i := range s.slots {
		s.slots[i] = newLocal().LocalNdx
	}
}

// emitClause emits the code of one clause, which goes on with what follows it
// when none of its patterns matches or its guard is false.
func (s *MatchStmt) emitClause(ctx *Context, c *MatchClause, last bool) {
	emitter := ctx.Emitter()
	next := emitter.NewLabel()
	block := emitter.NewLabel()

	ctx.Push(c)

	// The variables of the patterns go out of scope with the clause.
	emitter.BeginBlock()
	emitter.MarkStmt(c.Pos())

	for i, p := range c.Patterns {
		lastPattern := i == len(c.Patterns)-1

		fail := next
		if !lastPattern {
			fail = emitter.NewLabel()
		}

		_, wildcard := p.(*WildcardPattern)
		if !wildcard {
			emitter.Emit(p.Pos(), vm.OpLoadLocal, uint32(s.subject.LocalNdx), 0)
			p.EmitMatch(ctx, s.slots, fail)
		}

		if !lastPattern {
			emitter.EmitJump(c.Pos(), vm.OpJump, block, 0)
			emitter.ResolveLabel(fail)
		}
	}

	emitter.ResolveLabel(block)

	if c.Guard != nil {
		c.Guard.RunPass(ctx, Emit)
		emitter.EmitJump(c.Pos(), vm.OpJumpIfFalse, next, 0)
	}

	c.Block.RunPass(ctx, Emit)

	emitter.EndBlock()
	if !last {
		emitter.EmitJump(c.Pos(), vm.OpJump, s.end, 0)
	}
	emitter.ResolveLabel(next)

	ctx.Pop()
}

// MatchClause is one clause of a match statement: `patterns { ... }` or
// `patterns when guard { ... }`. It is the scope of the variables that its
// patterns declare, and its statement emits its code.
type MatchClause struct {
	PosImpl
	Patterns []Pattern
	Guard    Expr // nil if there is none
	Block    *StmtBlock

	scope scope.Scope
}

var _ Scope = (*MatchClause)(nil)

func (c *MatchClause) Scope() scope.Scope {
	return c.scope
}

// MatchesAll reports whether the clause runs for every value that reaches it,
// which is the case of one with no guard and a pattern that matches everything.
func (c *MatchClause) MatchesAll() bool {
	return c.Guard == nil && slices.ContainsFunc(c.Patterns, Pattern.MatchesAll)
}

// RunPass runs the patterns, the guard and the block, in this order, which is
// what gives the variables of the patterns their left-to-right scoping.
func (c *MatchClause) RunPass(ctx *Context, pass Pass) {
	switch pass {
	case Check:
		c.scope = scope.NewScope(scope.Block)
		if !c.check(ctx) {
			// The usual mistake is the same name in every pattern, and going on would
			// report it again, as a name that is declared twice.
			return
		}

	case Emit:
		panic("not reached")
	}

	RunPassChildren(ctx, c, c.Patterns, pass)
	ctx.RunPassChild(c, c.Guard, pass)
	ctx.RunPassChild(c, c.Block, pass)
}

// check reports variables that the block could not rely on: with several
// patterns, it cannot know which of them have a value. It returns whether there
// are none.
func (c *MatchClause) check(ctx *Context) bool {
	if len(c.Patterns) < 2 {
		return true
	}
	for _, p := range c.Patterns {
		binding := p.FirstBinding()
		if binding != nil {
			ctx.Failf(binding.Pos(), "a clause with several patterns cannot declare variables")
			return false
		}
	}
	return true
}
