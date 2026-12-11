package debugger

import (
	"fmt"
	"reflect"
	"sync/atomic"

	"github.com/dcaiafa/bag3l/internal/vm"
)

// This file is the function breakpoints on native functions (specs/debugger.md, section
// 9.2). A request is bound in breakpoints_resolve.go (functionSpec calls bindToNative),
// the breakpoints live in the table of breakpoints_table.go, and this file is what is
// particular to the native ones: what they are bound to, how the VM is told to look for
// them, and what the engine does when the program calls the function.
//
// # What they are bound to
//
// A native function has no instructions, so there is nothing to patch. A function
// breakpoint whose name resolves to a native function is bound to the function itself:
// the vm.Callable that FuncRef.Native holds, and that the VM reports as the callee of
// OnNativeCall. For a builtin package it is the *vm.NativeFn of the package's literal,
// the one value that every call of the function in the program loads. The breakpoint is
// verified and has no position: File, Line, Col, Addr and Sites are empty, and Func is
// the qualified name of the function ("str.split", "$global.print"). Two names that reach
// one function (a package's full name and a suffix of it) are two breakpoints on it.
//
// # The native call hook
//
// The VM tells the engine about native calls only when the engine asks for it
// (VM.SetNativeCallHook). With the hook on every call of every native function runs
// OnNativeCall first; with it off, the only cost is one field test per call. The engine
// asks while at least one enabled breakpoint is bound to a native function, and not
// otherwise. The table keeps a registry of the functions that such breakpoints are bound
// to (nativeSites), as it keeps its patched sites, and the hook is on exactly when the
// registry is not empty, whichever operation changed it: a set, an add, an enable, a
// disable, a delete, a clear, or the end of the program. The flag is plain state of the
// VM that may change only while the world is stopped, which is when the table changes.
//
// # A hit
//
// OnNativeCall looks the callee up in the registry. When enabled breakpoints are bound to
// it, it counts a hit for each of them and stops the world, as OnBreak does: the reason
// is that of the kind of the breakpoints (a function breakpoint), and the Stopped event
// has the ids of all of them. The stop is before the function runs. Its frame is on top
// of the call stack, and its arguments are the variables arg0, arg1 and so on of the
// frame's Arguments scope: what the program is stopped with is what the function gets,
// so a variable that is written there changes the call.
//
// The rules of a hit are those of every breakpoint (spec 9). A call during a debugger
// evaluation, which the VM does not report, and one while the program is being
// terminated, are neither reported nor counted, and the world is never stopped twice.
// A Pause or a safepoint that is waiting for the world when the call is made is answered
// by the hit, as it is for OnBreak. There is no skip-once mark (spec 7.1): OnTrap stops
// before the instruction that makes the call, and the hook runs after the program has
// resumed from that stop, in the middle of the instruction, so a step that ends at the
// call and a breakpoint on the function are two stops. A step that is in progress ends at
// the hit, and a step that begins in the native frame ends after the function has
// returned, in the frame that called it (step.go).
//
// The hook does not see what the VM does not announce (spec 7.3): the next function of a
// native iterator that `next` or a `for` loop advances, the close function of an
// iterator, and the Close of a Closer at shutdown. The call that makes the iterator is
// announced like any other.

// nativeSites is the registry of the native functions that enabled breakpoints are bound
// to. It is a part of the breakpoint table, which guards it with its own lock and changes
// it only while the world is stopped, so what the methods say about the locking is the
// table's: Bind, Unbind and Clear need the write lock, and Lookup the read lock.
//
// Create it with newNativeSites.
type nativeSites struct {
	// byFn holds, for every native function that an enabled breakpoint is bound to,
	// those breakpoints, in the order of their ids. A slice is replaced and never changed
	// in place, as for a patched site: OnNativeCall holds the one it got after the table's
	// lock is gone.
	byFn map[vm.Callable][]*breakpoint

	// setHook turns the VM's native call hook on and off, and on is what it was last
	// asked for: it is called when the registry becomes empty or stops being empty, and
	// not for every change.
	setHook func(on bool)
	on      bool

	// lookups counts the calls of Lookup, which is the calls of OnNativeCall: the
	// tests use it to see whether the VM calls the hook.
	lookups atomic.Int64
}

// newNativeSites returns an empty registry whose changes are reported to setHook, which
// is VM.SetNativeCallHook. A nil setHook is allowed, and reports to no one.
func newNativeSites(setHook func(on bool)) *nativeSites {
	return &nativeSites{
		byFn:    make(map[vm.Callable][]*breakpoint),
		setHook: setHook,
	}
}

// Bind registers b, an enabled breakpoint, with the function fn that it is bound to, and
// turns the hook on if it is the first. A breakpoint that is registered already is not
// registered twice.
func (n *nativeSites) Bind(fn vm.Callable, b *breakpoint) {
	for _, other := range n.byFn[fn] {
		if other == b {
			return
		}
	}
	n.byFn[fn] = withBreakpoint(n.byFn[fn], b)
	n.sync()
}

// Unbind removes b from the breakpoints bound to fn, and turns the hook off if none is
// left anywhere. A breakpoint that is not registered is ignored.
func (n *nativeSites) Unbind(fn vm.Callable, b *breakpoint) {
	bps := withoutBreakpoint(n.byFn[fn], b)
	if len(bps) == 0 {
		delete(n.byFn, fn)
	} else {
		n.byFn[fn] = bps
	}
	n.sync()
}

// Clear forgets every function, and turns the hook off.
func (n *nativeSites) Clear() {
	clear(n.byFn)
	n.sync()
}

// Lookup returns the enabled breakpoints bound to the function fn that the program is
// calling, in the order of their ids: nil if there are none. The slice is immutable. It
// is the hook's only cost when the program does not stop, and it counts itself.
func (n *nativeSites) Lookup(fn vm.Callable) []*breakpoint {
	n.lookups.Add(1)
	if len(n.byFn) == 0 || !hashable(fn) {
		return nil
	}
	return n.byFn[fn]
}

// Lookups returns the number of calls of Lookup.
func (n *nativeSites) Lookups() int64 {
	return n.lookups.Load()
}

// sync tells the VM whether the hook is wanted, when that has changed.
func (n *nativeSites) sync() {
	want := len(n.byFn) > 0
	if want == n.on {
		return
	}
	n.on = want
	if n.setHook != nil {
		n.setHook(want)
	}
}

// hashable reports whether fn can be the key of a map. A callable that is a value of a
// type that cannot be compared (a struct with a slice) cannot, and hashing one panics: the
// hook runs for every callable that the program calls, and must not.
func hashable(fn vm.Callable) bool {
	_, isNative := fn.(*vm.NativeFn)
	if isNative {
		return true
	}
	return fn != nil && reflect.ValueOf(fn).Comparable()
}

// NativeCallee returns the native function that the breakpoint is bound to, or nil if it
// is bound to none: a breakpoint of another kind, one that is not verified, and one
// bound to a function of Bag3l.
func (b *breakpoint) NativeCallee() vm.Callable {
	if !b.spec.Verified {
		return nil
	}
	return b.spec.ref.Native
}

// bindNativeLocked registers b with the native function it is bound to, if it is bound
// to one. After the program has exited nothing is registered: the breakpoint is only
// recorded, as it is for the patched sites. t.mu must be held for writing.
func (t *breakpointTable) bindNativeLocked(b *breakpoint) {
	fn := b.NativeCallee()
	if fn == nil || t.sealed {
		return
	}
	t.native.Bind(fn, b)
}

// unbindNativeLocked is the reverse of bindNativeLocked. t.mu must be held for writing.
func (t *breakpointTable) unbindNativeLocked(b *breakpoint) {
	fn := b.NativeCallee()
	if fn == nil {
		return
	}
	t.native.Unbind(fn, b)
}

// NativeLookup returns what OnNativeCall needs for a call of the native function fn: the
// enabled breakpoints bound to it, in the order of their ids, or nil. The slice is
// immutable.
func (t *breakpointTable) NativeLookup(fn vm.Callable) []*breakpoint {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return t.native.Lookup(fn)
}

// NativeCalls returns the number of times the VM has called OnNativeCall.
func (t *breakpointTable) NativeCalls() int64 {
	return t.native.Lookups()
}

// bindToNative binds the spec of a function breakpoint to the native function ref
// names. There is no instruction to bind to, so the spec has no sites: it is verified
// when the function can be told apart from the others, which is what the registry needs
// of it, and its Func is the qualified name of the function.
func bindToNative(spec *bpSpec, ref FuncRef) {
	if !hashable(ref.Native) {
		spec.Message = fmt.Sprintf("%s is a native function that cannot be stopped at", ref.QualifiedName())
		return
	}
	spec.Verified = true
	spec.Func = ref.QualifiedName()
}

// onNativeCall is what OnNativeCall does (engine_hooks.go): the VM calls it before a
// native function runs, with the function's frame on top of the call stack, while a
// breakpoint bound to a native function is enabled. It stops the program if one is bound
// to this function. See "A hit" above.
func (e *Engine) onNativeCall(m *vm.VM, fn vm.Callable) {
	bps := e.bps.NativeLookup(fn)
	if len(bps) == 0 {
		return
	}

	e.mu.Lock()
	if e.terminating.Load() {
		// As in OnBreak: nothing is reported or counted once Terminate has been called,
		// and the lock makes the check exact against a Terminate that races with the call.
		e.mu.Unlock()
		return
	}
	if e.cur != nil && e.cur.established {
		// The world is stopped already: this is code that the engine runs on a fiber of
		// its own, which must not stop. The VM does not call the hook for an evaluation,
		// so this is the net under that (as in OnTrap and OnBreak).
		e.mu.Unlock()
		return
	}
	reason, ids := recordHits(bps)
	e.stopHere(m, stopRequest{reason: reason, visible: true, hits: ids})
}
