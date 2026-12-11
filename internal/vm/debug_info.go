package vm

import (
	"fmt"
	"slices"

	"github.com/dcaiafa/bag3l/internal/token"
)

// This file holds the function debug table: what a debugger needs to know about
// a compiled function beyond its bytecode and position table. The compiler
// records it through Emitter methods (DescribeFn, DeclareParam, DeclareLocal,
// DeclareCapture, BeginBlock, EndBlock, EndPrologue, DeclareImplicitCatch) while
// it emits the function. The interpreter reads only the implicit catch handlers,
// which is how the unwinder tells the try block of a for loop from one that the
// program wrote (findImplicitCatch); (*Fn).DebugInfo is the way out of the rest,
// and VM.DebugWillCatch reads the implicit catch handlers too.

// FnKind is the role a function plays in a program. The debugger uses it to tell
// the functions the user wrote from the ones the compiler synthesized around
// them.
type FnKind int

const (
	// FnKindUnknown is the zero value. A function has this kind when no debug
	// table was recorded for it, which is the case of a function the emitter
	// never emitted code for.
	FnKindUnknown FnKind = iota

	// FnKindFunc is a function declared at package level, or the main function of
	// a script that has no `func main`: the compiler wraps all the statements of
	// such a script in one synthesized function with that name.
	FnKindFunc

	// FnKindClosure is a function declared inside another function: a nested
	// `func`, a lambda, a short lambda or a `.field` shorthand. It reaches the
	// variables of the enclosing function through captures. In a script without
	// `func main`, every top-level function is a closure of the synthesized main.
	FnKindClosure

	// FnKindIterBody is the body of a generator. A function that contains `yield`
	// is compiled as two functions: an outer one, which keeps the parameters and
	// returns the iterator, and this one, which holds the statements the user
	// wrote and reaches the parameters of the outer function as captures. Its
	// Parent is the outer function.
	FnKindIterBody

	// FnKindDeferThunk is the function a `defer` statement wraps its call in. The
	// whole call, the callee and the arguments, is evaluated when the thunk runs,
	// which is when the enclosing function returns or unwinds. Its Parent is the
	// function that contains the `defer`.
	FnKindDeferThunk

	// FnKindPkgMain is a function the compiler synthesizes for a package: `$init`,
	// which initializes the package's globals, and, in the main package only,
	// `$main`, which calls `$init` and then `main`.
	FnKindPkgMain
)

func (k FnKind) String() string {
	switch k {
	case FnKindUnknown:
		return "unknown"
	case FnKindFunc:
		return "func"
	case FnKindClosure:
		return "closure"
	case FnKindIterBody:
		return "iterBody"
	case FnKindDeferThunk:
		return "deferThunk"
	case FnKindPkgMain:
		return "pkgMain"
	default:
		return fmt.Sprintf("FnKind(%d)", int(k))
	}
}

// SourcePos is a position in a source file. File is the name exactly as the
// compiler saw it. Line is 1-based and Col is a 1-based byte offset within the
// line. The zero value means there is no position, as for code the compiler
// synthesized.
type SourcePos struct {
	File      string
	Line, Col int
}

func newSourcePos(pos token.Pos) SourcePos {
	return SourcePos{File: pos.Filename, Line: pos.Line, Col: pos.Col}
}

// VarOriginKind says what kind of variable a VarOrigin refers to.
type VarOriginKind int

const (
	// OriginNone means that no origin is recorded.
	OriginNone VarOriginKind = iota

	// OriginParam is a parameter. VarOrigin.Index is its ParamInfo.Index.
	OriginParam

	// OriginLocal is a local variable. VarOrigin.Index is its LocalInfo.Slot.
	OriginLocal

	// OriginCapture is a captured variable. VarOrigin.Index is its
	// CaptureInfo.Index.
	OriginCapture
)

// VarOrigin identifies a variable of a function. It is always relative to some
// function: Index is a parameter index, a local slot or a capture index of that
// function, depending on Kind.
type VarOrigin struct {
	Kind  VarOriginKind
	Index int
}

// ParamInfo describes a parameter of a function.
type ParamInfo struct {
	Name string

	// Index is the position of the parameter in the declared parameter list, and
	// the operand of the instructions that access it (OpLoadArg and friends).
	// The parameter lives in stack slot bp - argSlots + Index.
	Index int

	// Lifted is true when the parameter is captured by a nested function. The
	// slot then holds a box (ValueRef) that OpLiftArg creates in the prologue,
	// and the value is read through it.
	Lifted bool

	// DeclPos is the position of the parameter's name. It is zero for the `$`
	// parameter of a `.field` shorthand lambda, which the compiler synthesizes.
	DeclPos SourcePos
}

// LocalInfo describes a local variable of a function that the user declared:
// `var`, a `for` variable, a `catch` variable or a nested `func`. Compiler
// temporaries are not described: their names start with `$`, which no user
// identifier can, and they only count in FnDebugInfo.NumLocals.
//
// The compiler never reuses a local slot within a function, so Slot identifies
// one variable; two variables with the same name in sibling blocks have
// different slots.
type LocalInfo struct {
	Name string

	// Slot is the index of the local in the function's frame, and the operand of
	// the instructions that access it (OpLoadLocal and friends). The local lives
	// in stack slot bp + Slot.
	Slot int

	// Lifted is true when the variable is captured by a nested function. The slot
	// then holds a box (ValueRef) and the value is read through it.
	Lifted bool

	// DeclPos is the position of the variable's name. For a nested function it is
	// the position of its `func` keyword.
	DeclPos SourcePos

	// The variable is in scope for the instructions in [ScopeStart, ScopeEnd).
	//
	// ScopeStart is the ip after the last instruction of the declaration (the
	// last store of its initial value), so an instruction that is part of the
	// initializer does not see the variable, and neither does the code of a loop
	// body that runs before the declaration on the next iteration.
	//
	// ScopeEnd is the ip after the last instruction of the enclosing block. For
	// the outermost block of the function, the body, it is the number of
	// instructions, so the return the compiler adds at the end of the body is in
	// scope. A variable declared by the last statement of an inner block has an
	// empty range.
	ScopeStart, ScopeEnd int
}

// CaptureInfo describes a variable that a function captured from the functions
// around it. A capture slot always holds a box (ValueRef), and it is read through
// frame.caps[Index].
//
// Origin says which variable the capture refers to. It is relative to the
// function's Parent: a parameter or a local of the parent, or, when the parent
// captured the variable itself, one of the parent's captures. The last case is
// how a `defer` inside a generator refers to a parameter of the generator, and
// how a lambda inside a thunk refers to a variable of the function around the
// thunk.
//
// To find the variable the user sees, follow the chain through the wrappers the
// compiler synthesized (FnKindIterBody and FnKindDeferThunk, which are not
// functions the user wrote). Start with fn = Parent and o = Origin. While
// o.Kind is OriginCapture and fn.Kind is FnKindIterBody or FnKindDeferThunk, set
// o to fn.Captures[o.Index].Origin and fn to fn.Parent. The result is the
// variable o of fn: a parameter or local of a function the user wrote or, if
// that function is a closure that captured the variable itself, one of its
// captures. For example, the capture `a` of the thunk of `defer print(a)`
// inside the generator `gen(a)` has Origin {OriginCapture, 0} relative to the
// generator's body. That body's capture 0 has Origin {OriginParam, 0} relative
// to `gen`, so `a` is parameter 0 of `gen`.
//
// A parameter that the body never mentions is not captured. It has no capture
// and cannot be read from inside a generator body, where the outer frame is
// gone.
type CaptureInfo struct {
	Name string

	// Index is the position of the capture in the function's capture list, and
	// the operand of the instructions that access it (OpLoadCapture).
	Index int

	Origin VarOrigin
}

// FnDebugInfo is the debug table of a function. It is a copy: changing it does
// not change the function.
//
// To find the variable a name denotes at an ip, look innermost first: among the
// Locals whose range contains ip, the one with the greatest ScopeStart; then the
// Params, if ip is at least PrologueEnd; then the Captures.
type FnDebugInfo struct {
	// Name is the function's display name, as in stack traces. Function
	// literals and generator bodies are called "$anon", and the thunk of a
	// `defer` "$defer"; use Kind and Parent to present them to the user.
	Name string

	Kind FnKind

	// DeclPos is where the function is declared: its `func` keyword, the `&` of a
	// short lambda, the `.` of a `.field` shorthand, the `defer` of a deferred
	// call. A generator body has the position of the generator. The compiler
	// positions the main function of a script that has no `func main` at the
	// script's first statement. DeclPos is zero for `$init` and `$main`.
	DeclPos SourcePos

	// EndPos is the position of the function's closing token: the `}` of a `func`
	// or lambda, and the last token of the body of a short lambda. A generator
	// body has the end of the generator. It is zero for the functions that have
	// no closing token of their own: the synthesized ones (`$init`, `$main`, the
	// main of a script without `func main`, defer thunks, `.field` shorthands).
	EndPos SourcePos

	// Parent is the function this one is declared in, or nil for a function at
	// package level.
	Parent *Fn

	// PrologueEnd is the ip after OpInitCallFrame and the OpLiftArg instructions
	// that box the lifted parameters. Parameters can be read only from there on:
	// before it bp is not set and a lifted parameter is not boxed yet.
	PrologueEnd int

	// NumLocals is the number of local slots the frame reserves, including those
	// of the compiler's temporaries. Every LocalInfo.Slot is below it.
	NumLocals int

	Params   []ParamInfo
	Locals   []LocalInfo
	Captures []CaptureInfo
}

// scopeOpen is the ScopeEnd of a local whose block has not ended yet. It does
// not survive Emitter.PopFn.
const scopeOpen = -1

// fnDebug is the storage of a function's debug table. It is written by the
// Emitter while the function is emitted and read by (*Fn).DebugInfo and, for
// implicitCatches, by isImplicitCatch.
type fnDebug struct {
	kind        FnKind
	declPos     token.Pos
	endPos      token.Pos
	parent      *Fn
	prologueEnd int
	numLocals   int
	params      []ParamInfo
	locals      []LocalInfo
	captures    []CaptureInfo

	// implicitCatches holds the address of the catch handler of every try block
	// that the compiler synthesized (see Emitter.DeclareImplicitCatch), in
	// ascending order. It is not part of FnDebugInfo: its two readers are
	// VM.DebugWillCatch and the unwinder (VM.resume, for a fault, through
	// findImplicitCatch), both through isImplicitCatch.
	implicitCatches []int

	// blockStarts is emitter state, meaningful only while the function is being
	// emitted: for each open block, the length of locals when the block began.
	// Blocks nest, so the locals declared in a block, and in the blocks that
	// ended inside it, are the ones from that index on. They are per function,
	// not per emitter, for the reason stmtPending is: a closure's blocks are
	// emitted in the middle of its parent's.
	blockStarts []int
}

// closeScopes ends, at ip end, the scope of the locals declared from index
// start on that are still open.
func (d *fnDebug) closeScopes(start, end int) {
	for i := start; i < len(d.locals); i++ {
		if d.locals[i].ScopeEnd == scopeOpen {
			d.locals[i].ScopeEnd = end
		}
	}
}

// DebugInfo returns a copy of the function's debug table. A function that has
// none, because no code was ever emitted for it, has the zero value apart from
// its name: FnKindUnknown, no parameters, no locals.
func (f *Fn) DebugInfo() FnDebugInfo {
	d := &f.debug
	info := FnDebugInfo{
		Kind:        d.kind,
		DeclPos:     newSourcePos(d.declPos),
		EndPos:      newSourcePos(d.endPos),
		Parent:      d.parent,
		PrologueEnd: d.prologueEnd,
		NumLocals:   d.numLocals,
		Params:      slices.Clone(d.params),
		Locals:      slices.Clone(d.locals),
		Captures:    slices.Clone(d.captures),
	}
	if f.pkg != nil {
		info.Name = f.pkg.Literals[f.name].(String).String()
	}
	return info
}

// isImplicitCatch reports whether the try block whose catch handler starts at
// addr, the CatchAddr of a tryCatch, is one the compiler synthesized and not one
// the user wrote.
func (f *Fn) isImplicitCatch(addr int) bool {
	return slices.Contains(f.debug.implicitCatches, addr)
}

// Pkg returns the package the function belongs to.
func (f *Fn) Pkg() *CompiledPackage {
	return f.pkg
}
