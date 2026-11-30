package vm

import (
	"errors"
	"slices"
)

// This file holds what the debugger needs from the VM to run an expression it
// compiled in the scope of a frame (compiler.CompileEval): a closure built out of
// the compiled code and the variables of the frame, and an eval package that
// shares the globals of the frame's package.

// NewClosure returns a closure of fn that captures caps: capture i of fn, the
// operand of OpLoadCapture i, is caps[i]. It is what OpNewClosure builds, for code
// that has no frame to build it in, such as the debugger. caps is copied.
//
// fn must have been compiled with as many captures as caps has. NewClosure panics
// if it was not: the interpreter would otherwise fail at the first access to a
// capture that is not there. A function with no debug table (FnKindUnknown) cannot
// be checked.
func NewClosure(fn *Fn, caps []ValueRef) *Closure {
	if fn == nil {
		panic("vm.NewClosure: nil function")
	}
	if fn.debug.kind != FnKindUnknown && len(caps) != len(fn.debug.captures) {
		panic("vm.NewClosure: the function has a different number of captures")
	}
	return &Closure{fn: fn, caps: slices.Clone(caps)}
}

// errNoGlobals is the error of AliasGlobals when the package to alias declares
// globals that have not been allocated.
var errNoGlobals = errors.New(
	"the package has no globals: NewVM has not been called for its program")

// AliasGlobals makes the globals of p the globals of src: the same variables, so
// that a store through one is seen through the other. It is how code compiled in
// the package p, an eval package, gets to the variables of the package src it
// is the scope of: its OpLoadGlobal and OpStoreGlobal index the globals of src.
//
// Globals are owned by the package and not by a VM. NewVM allocates the slice of
// every package of the program, once, and nothing ever replaces it, so sharing the
// slice shares the variables for as long as the VM lives. It follows that a src
// that declares globals must belong to a program a VM was created for, and that the
// VM must have been created before AliasGlobals is called: if NewVM has not run,
// src has no storage for its globals and AliasGlobals returns an error, leaving p
// as it was. Creating a second VM for the program replaces the slices, and p then
// no longer shares the globals of the program: a package aliased before that must
// not be used after.
//
// AliasGlobals writes to p only and reads the slice header of src. It does not
// touch the variables, so it can run while the program runs.
func (p *CompiledPackage) AliasGlobals(src *CompiledPackage) error {
	if src.globals == nil && src.numGlobals > 0 {
		return errNoGlobals
	}
	p.numGlobals = src.numGlobals
	p.globals = src.globals
	return nil
}
