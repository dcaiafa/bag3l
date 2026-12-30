package debugger

import (
	"github.com/dcaiafa/bag3l/internal/vm"
)

// This file is how a frame, a function and a native function are named for the
// user. The names in the debug table are the compiler's, and some are not what a
// user wrote: a function literal is "$anon", the thunk of a defer is "$defer", and
// the body of a generator is another "$anon" (specs/debugger.md, section 6.2). The
// rules:
//
//	a function              its name, whether declared at package level or nested
//	a function literal      <lambda>
//	the body of a generator <function> (iterator), the function being the one the
//	                        user wrote: the Parent of the body
//	the thunk of a defer    <function> (defer), the function being the one that
//	                        contains the defer, found by following Parent through
//	                        the bodies of generators and other thunks, which are
//	                        not functions of the user's
//	$init                   <init> for the initializer of the main package, and
//	                        <init pkg> for that of another package, pkg being its
//	                        name, so that the initializers that run one inside the
//	                        other can be told apart
//	$main                   <program>, the function that runs the initializers and
//	                        then main
//	a script's main         main, the name the compiler gives the function it wraps
//	                        a script without a main in, which is what it is called
//	a native function       the name its package exports it under: print, len,
//	                        dbg.block, hex.encode; the name of its Go function if
//	                        no package exports it (the same name a stack trace
//	                        shows), the text of a type that is called, and the type
//	                        of a callable that is none of those

// maxParentChain bounds the walk up the Parent links of the functions, which cannot
// loop in a program the compiler made.
const maxParentChain = 1000

// isWrapper reports whether a function kind is a function the compiler
// synthesized around code the user wrote: the body of a generator and the thunk of
// a defer.
func isWrapper(kind vm.FnKind) bool {
	return kind == vm.FnKindIterBody || kind == vm.FnKindDeferThunk
}

// userFn returns the function the user wrote that fn is part of: fn itself unless
// it is a wrapper, and otherwise the first function that is not one, going up
// through Parent. If the chain ends in a wrapper (a function with no parent) that
// wrapper is returned.
func userFn(fn *vm.Fn) *vm.Fn {
	for range maxParentChain {
		info := fn.DebugInfo()
		if !isWrapper(info.Kind) || info.Parent == nil {
			return fn
		}
		fn = info.Parent
	}
	return fn
}

// FnName returns the name of a function as the user knows it, without the suffix
// that tells a wrapper from the function it is part of.
func (r *valueRenderer) FnName(fn *vm.Fn) string {
	info := fn.DebugInfo()
	switch {
	case info.Kind == vm.FnKindPkgMain && info.Name == "$main":
		return "<program>"
	case info.Kind == vm.FnKindPkgMain:
		pkg := fn.Pkg()
		if pkg == nil || pkg == r.main || r.main == nil {
			return "<init>"
		}
		return "<init " + pkg.Name + ">"
	case info.Name == "$anon":
		return "<lambda>"
	case info.Name == "$defer":
		return "<defer>"
	case info.Name == "":
		return "?"
	}
	return info.Name
}

// FrameName returns the name of the frame of a Bag3l function: FnName, and for
// the body of a generator and the thunk of a defer the name of the function they
// are part of followed by (iterator) or (defer).
func (r *valueRenderer) FrameName(fn *vm.Fn) string {
	switch fn.DebugInfo().Kind {
	case vm.FnKindIterBody:
		return r.FnName(userFn(fn)) + " (iterator)"
	case vm.FnKindDeferThunk:
		return r.FnName(userFn(fn)) + " (defer)"
	}
	return r.FnName(fn)
}

// NativeName returns the name of a native function, as the rules above say.
func (r *valueRenderer) NativeName(c vm.Callable) string {
	native, ok := c.(*vm.NativeFn)
	if ok && native != nil {
		name, found := r.natives[native]
		if found {
			return name.Text
		}
		return native.Name()
	}
	t, ok := c.(*vm.Type)
	if ok && t != nil {
		return t.String()
	}
	return TypeName(c)
}
