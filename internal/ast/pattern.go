package ast

import (
	"math/big"
	"slices"

	"github.com/dcaiafa/bag3l/internal/scope"
	"github.com/dcaiafa/bag3l/internal/symbol"
	"github.com/dcaiafa/bag3l/internal/token"
	"github.com/dcaiafa/bag3l/internal/vm"
)

// Pattern is a WildcardPattern, BindPattern, TypedPattern, ValuePattern,
// ListPattern or MapPattern.
//
// A pattern takes part in every pass but Emit, in which its statement calls
// EmitMatch instead of RunPass.
type Pattern interface {
	AST

	// MatchesAll reports whether the pattern matches every value.
	MatchesAll() bool

	// FirstBinding returns the first BindPattern in the pattern, itself
	// included, or nil if it declares no variable.
	FirstBinding() *BindPattern

	// NumSlots returns how many hidden locals EmitMatch needs.
	NumSlots() int

	// EmitMatch emits the test of the value on top of the operand stack. The
	// code goes on with the next instruction when the value matches, and jumps
	// to fail when it does not. The value is popped in both cases. slots are
	// the hidden locals that the code can use, at least NumSlots of them.
	EmitMatch(ctx *Context, slots []int, fail *vm.Label)
}

var (
	_ Pattern = (*WildcardPattern)(nil)
	_ Pattern = (*BindPattern)(nil)
	_ Pattern = (*TypedPattern)(nil)
	_ Pattern = (*ValuePattern)(nil)
	_ Pattern = (*ListPattern)(nil)
	_ Pattern = (*MapPattern)(nil)
)

// WildcardPattern is `_`: it matches every value and declares nothing.
type WildcardPattern struct{ PosImpl }

func (p *WildcardPattern) MatchesAll() bool { return true }

func (p *WildcardPattern) FirstBinding() *BindPattern { return nil }

func (p *WildcardPattern) NumSlots() int { return 0 }

func (p *WildcardPattern) RunPass(ctx *Context, pass Pass) {
	if pass == Emit {
		panic("not reached")
	}
}

// EmitMatch only pops the value. Whatever loads a value for a pattern leaves the
// load of a wildcard out, and does not call it.
func (p *WildcardPattern) EmitMatch(ctx *Context, _ []int, _ *vm.Label) {
	ctx.Emitter().Emit(p.Pos(), vm.OpPop, 1, 0)
}

// BindPattern is `var name`: it matches every value and declares the variable
// with it.
type BindPattern struct {
	PosImpl
	Var Ident // never `_`: that is a WildcardPattern

	sym symbol.Symbol
}

func (p *BindPattern) MatchesAll() bool { return true }

func (p *BindPattern) FirstBinding() *BindPattern { return p }

func (p *BindPattern) NumSlots() int { return 0 }

func (p *BindPattern) RunPass(ctx *Context, pass Pass) {
	switch pass {
	case Check:
		l := ctx.CurrentFunc().NewLocal()
		l.SetName(p.Var.Name)
		l.SetPos(p.Var.Pos)
		// The nearest scope is the one of the clause, as no pattern has one.
		if !ctx.GetScope(scope.Block).PutSymbol(ctx, l) {
			return
		}
		p.sym = l

	case Emit:
		panic("not reached")
	}
}

func (p *BindPattern) EmitMatch(ctx *Context, _ []int, _ *vm.Label) {
	emitVariableInit(ctx, p.Pos(), p.sym)
	emitSymbolStore(p.Pos(), ctx.Emitter(), p.sym)
	declareLocal(ctx.Emitter(), p.sym)
}

// TypedPattern is `var name is T`: it matches the values that are a T, and
// declares the variable with them. T is any expression, and one whose value is
// not a type is a fault, as it is for the operator `is`.
type TypedPattern struct {
	PosImpl
	Name Pattern // a BindPattern, or a WildcardPattern for `var _`
	Type Expr
}

func (p *TypedPattern) MatchesAll() bool { return false }

func (p *TypedPattern) FirstBinding() *BindPattern { return p.Name.FirstBinding() }

// NumSlots asks for the local that keeps the value, which the test consumes, for
// the variable.
func (p *TypedPattern) NumSlots() int { return 1 }

func (p *TypedPattern) RunPass(ctx *Context, pass Pass) {
	if pass == Emit {
		panic("not reached")
	}
	// The expression goes first, so that it does not see the variable.
	ctx.RunPassChild(p, p.Type, pass)
	ctx.RunPassChild(p, p.Name, pass)
}

func (p *TypedPattern) EmitMatch(ctx *Context, slots []int, fail *vm.Label) {
	// A wildcard declares nothing, so there is no value to keep.
	_, wildcard := p.Name.(*WildcardPattern)
	if wildcard {
		p.emitTest(ctx, fail)
		return
	}

	emitter := ctx.Emitter()
	value := uint32(slots[0])

	emitter.Emit(p.Pos(), vm.OpStoreLocal, value, 0)
	emitter.Emit(p.Pos(), vm.OpLoadLocal, value, 0)
	p.emitTest(ctx, fail)
	emitter.Emit(p.Pos(), vm.OpLoadLocal, value, 0)
	p.Name.EmitMatch(ctx, slots[1:], fail)
}

// emitTest emits the test of the type of the value on top of the operand stack,
// which it pops.
func (p *TypedPattern) emitTest(ctx *Context, fail *vm.Label) {
	ctx.RunPassChild(p, p.Type, Emit)

	emitter := ctx.Emitter()
	emitter.Emit(p.Pos(), vm.OpEvalBinOp, uint32(vm.OpIs), 0)
	emitter.EmitJump(p.Pos(), vm.OpJumpIfFalse, fail, 0)
}

// ValuePattern matches the values that are equal to the value of its expression.
// If that is a type, it also matches the values that are of the type, and if it
// is a regex, the strings that the regex finds a match in.
type ValuePattern struct {
	PosImpl
	Expr Expr
}

func (p *ValuePattern) MatchesAll() bool { return false }

func (p *ValuePattern) FirstBinding() *BindPattern { return nil }

func (p *ValuePattern) NumSlots() int { return 0 }

func (p *ValuePattern) RunPass(ctx *Context, pass Pass) {
	if pass == Emit {
		panic("not reached")
	}
	ctx.RunPassChild(p, p.Expr, pass)
}

func (p *ValuePattern) EmitMatch(ctx *Context, _ []int, fail *vm.Label) {
	ctx.RunPassChild(p, p.Expr, Emit)

	// The value of a literal is never a type, and a regex is a node of its own, so
	// equality is all that there is to test, and it is the cheaper operator.
	op := vm.OpMatch
	if literalOf(p.Expr) != nil {
		op = vm.OpEq
	}

	emitter := ctx.Emitter()
	emitter.Emit(p.Pos(), vm.OpEvalBinOp, uint32(op), 0)
	emitter.EmitJump(p.Pos(), vm.OpJumpIfFalse, fail, 0)
}

// ListPattern is `[p1, p2, ...]`: it matches a list whose elements match the
// patterns, one for one, but for a rest, which stands for any number of them.
type ListPattern struct {
	PosImpl
	Elems []*ListPatternElem
}

func (p *ListPattern) MatchesAll() bool { return false }

func (p *ListPattern) FirstBinding() *BindPattern {
	for _, e := range p.Elems {
		binding := e.Pattern.FirstBinding()
		if binding != nil {
			return binding
		}
	}
	return nil
}

func (p *ListPattern) NumSlots() int {
	// One local for the list, and those of the element that needs the most: the
	// elements are matched one after another.
	n := 0
	for _, e := range p.Elems {
		n = max(n, e.Pattern.NumSlots())
	}
	return 1 + n
}

func (p *ListPattern) RunPass(ctx *Context, pass Pass) {
	switch pass {
	case Check:
		p.check(ctx)
	case Emit:
		panic("not reached")
	}
	RunPassChildren(ctx, p, p.Elems, pass)
}

func (p *ListPattern) check(ctx *Context) {
	rests := 0
	for _, e := range p.Elems {
		if !e.Rest {
			continue
		}
		rests++
		if rests == 2 {
			ctx.Failf(e.Pos(), "a list pattern can have only one `...`")
		}
	}
}

func (p *ListPattern) EmitMatch(ctx *Context, slots []int, fail *vm.Label) {
	emitter := ctx.Emitter()
	list := uint32(slots[0])

	rest := slices.IndexFunc(p.Elems, func(e *ListPatternElem) bool { return e.Rest })
	length, open := len(p.Elems), uint16(0)
	if rest >= 0 {
		length, open = length-1, 1
	}

	emitter.Emit(p.Pos(), vm.OpStoreLocal, list, 0)
	emitter.Emit(p.Pos(), vm.OpLoadLocal, list, 0)
	emitter.Emit(p.Pos(), vm.OpMatchList, uint32(length), open)
	emitter.EmitJump(p.Pos(), vm.OpJumpIfFalse, fail, 0)

	ctx.Push(p)
	for i, e := range p.Elems {
		_, wildcard := e.Pattern.(*WildcardPattern)
		if wildcard {
			continue
		}

		ctx.Push(e)
		if e.Rest {
			p.emitCollect(ctx, e.Pos(), list, i)
		} else {
			// The elements after a rest are counted from the end of the list.
			index := i
			if rest >= 0 && i > rest {
				index = i - len(p.Elems)
			}
			emitter.Emit(e.Pos(), vm.OpLoadLocal, list, 0)
			emitInt(ctx, e.Pos(), index)
			emitter.Emit(e.Pos(), vm.OpLoadIndex, 0, 0)
		}
		e.Pattern.EmitMatch(ctx, slots[1:], fail)
		ctx.Pop()
	}
	ctx.Pop()
}

// emitCollect pushes a new list with the elements that the rest, which is the
// element i of the pattern, stands for in the list in the local list.
func (p *ListPattern) emitCollect(ctx *Context, pos token.Pos, list uint32, i int) {
	emitter := ctx.Emitter()

	// The slice shares its storage with the list, so it is spread into a list of
	// its own.
	emitter.Emit(pos, vm.OpNewArray, 0, 0)
	emitter.Emit(pos, vm.OpLoadLocal, list, 0)
	emitInt(ctx, pos, i)

	after := len(p.Elems) - i - 1
	if after > 0 {
		emitInt(ctx, pos, -after)
	} else {
		// No upper bound, as in SliceExpr.
		emitter.Emit(pos, vm.OpNewInt, 0xFFFFFFFF, 0)
	}

	emitter.Emit(pos, vm.OpSlice, 0, 0)
	emitter.Emit(pos, vm.OpArrayExpandElemNoPop, 0, 0)
}

// emitInt emits the code that pushes n, which can be negative.
func emitInt(ctx *Context, pos token.Pos, n int) {
	lit := &LiteralExpr{Val: big.NewInt(int64(n))}
	lit.SetPos(pos)
	lit.RunPass(ctx, Emit)
}

// ListPatternElem is one element of a list pattern. A rest has the pattern for
// the list of the elements that it stands for: a BindPattern, or a
// WildcardPattern when they are ignored.
type ListPatternElem struct {
	PosImpl
	Pattern Pattern
	Rest    bool
}

func (e *ListPatternElem) RunPass(ctx *Context, pass Pass) {
	if pass == Emit {
		panic("not reached")
	}
	ctx.RunPassChild(e, e.Pattern, pass)
}

// MapPattern is `{key: p, ...}`: it matches a map that has the keys, with values
// that match their patterns, and no other keys unless the pattern has a `...`.
type MapPattern struct {
	PosImpl
	Elems []*MapPatternElem
}

func (p *MapPattern) MatchesAll() bool { return false }

func (p *MapPattern) FirstBinding() *BindPattern {
	for _, e := range p.Elems {
		if e.Rest {
			continue
		}
		binding := e.Value.FirstBinding()
		if binding != nil {
			return binding
		}
	}
	return nil
}

func (p *MapPattern) NumSlots() int {
	// One local for the map, and those of the key that needs the most: at least
	// one, for its value, unless the value is not looked at.
	n := 0
	for _, e := range p.Elems {
		if e.Rest {
			continue
		}
		_, wildcard := e.Value.(*WildcardPattern)
		if !wildcard {
			n = max(n, 1, e.Value.NumSlots())
		}
	}
	return 1 + n
}

func (p *MapPattern) RunPass(ctx *Context, pass Pass) {
	switch pass {
	case Check:
		p.check(ctx)
	case Emit:
		panic("not reached")
	}
	RunPassChildren(ctx, p, p.Elems, pass)
}

// check reports a second `...` and a name that is twice a key. The keys in
// brackets are only known at run time, so each counts as one key.
func (p *MapPattern) check(ctx *Context) {
	rests := 0
	names := make(map[string]bool)
	for _, e := range p.Elems {
		switch {
		case e.Rest:
			rests++
			if rests == 2 {
				ctx.Failf(e.Pos(), "a map pattern can have only one `...`")
			}

		case e.Key == nil:
			if names[e.Name] {
				ctx.Failf(e.Pos(), "duplicate key %q in a map pattern", e.Name)
			}
			names[e.Name] = true
		}
	}
}

func (p *MapPattern) EmitMatch(ctx *Context, slots []int, fail *vm.Label) {
	emitter := ctx.Emitter()
	mapLocal := uint32(slots[0])

	length, open := 0, uint16(0)
	for _, e := range p.Elems {
		if e.Rest {
			open = 1
		} else {
			length++
		}
	}

	emitter.Emit(p.Pos(), vm.OpStoreLocal, mapLocal, 0)
	emitter.Emit(p.Pos(), vm.OpLoadLocal, mapLocal, 0)
	emitter.Emit(p.Pos(), vm.OpMatchMap, uint32(length), open)
	emitter.EmitJump(p.Pos(), vm.OpJumpIfFalse, fail, 0)

	ctx.Push(p)
	for _, e := range p.Elems {
		if e.Rest {
			continue
		}

		ctx.Push(e)
		emitter.Emit(e.Pos(), vm.OpLoadLocal, mapLocal, 0)
		if e.Key != nil {
			ctx.RunPassChild(e, e.Key, Emit)
		} else {
			name := emitter.AddLiteral(vm.NewString(e.Name))
			emitter.Emit(e.Pos(), vm.OpLoadLiteral, uint32(name), 0)
		}
		emitter.Emit(e.Pos(), vm.OpMatchKey, 0, 0)

		// The value is on top of whether the key is there, and has to be taken off
		// before the jump reads that.
		_, wildcard := e.Value.(*WildcardPattern)
		if wildcard {
			emitter.Emit(e.Pos(), vm.OpPop, 1, 0)
			emitter.EmitJump(e.Pos(), vm.OpJumpIfFalse, fail, 0)
		} else {
			// The pattern of the value can use the local of the value, which is on
			// the stack by the time it does.
			value := uint32(slots[1])
			emitter.Emit(e.Pos(), vm.OpStoreLocal, value, 0)
			emitter.EmitJump(e.Pos(), vm.OpJumpIfFalse, fail, 0)
			emitter.Emit(e.Pos(), vm.OpLoadLocal, value, 0)
			e.Value.EmitMatch(ctx, slots[1:], fail)
		}
		ctx.Pop()
	}
	ctx.Pop()
}

// MapPatternElem is one element of a map pattern: a key, which is Name if Key is
// nil, and the pattern of its value; or, if Rest is true, a `...`, which has
// neither.
type MapPatternElem struct {
	PosImpl
	Name  string
	Key   Expr
	Value Pattern
	Rest  bool
}

func (e *MapPatternElem) RunPass(ctx *Context, pass Pass) {
	if pass == Emit {
		panic("not reached")
	}
	ctx.RunPassChild(e, e.Key, pass)
	ctx.RunPassChild(e, e.Value, pass)
}
