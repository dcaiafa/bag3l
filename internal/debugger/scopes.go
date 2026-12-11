package debugger

import (
	"fmt"

	"github.com/dcaiafa/bag3l/internal/vm"
)

// This file is the scopes of a frame (specs/debugger.md, section 10.1). What each
// lists, and in which order, is in scopes_vars.go, where it is built; the variables
// in them are read through Children and written through SetChild (variables.go).

// ScopeKind says which scope of a frame a Scope is.
type ScopeKind int

const (
	// ScopeLocals lists the parameters of the frame, the extra arguments, and the
	// named locals in scope at its instruction; for the body of a generator and the
	// thunk of a defer, also the captures that stand for variables of the function
	// they are part of.
	ScopeLocals ScopeKind = iota + 1

	// ScopeCaptures lists the variables captured from enclosing functions.
	ScopeCaptures

	// ScopeGlobals lists the named globals of the frame's package.
	ScopeGlobals

	// ScopeILStack lists every slot of the frame's region of the operand stack.
	ScopeILStack

	// ScopeRegisters lists the registers of the frame.
	ScopeRegisters

	// ScopeArguments is the one scope of a native frame: its arguments.
	ScopeArguments
)

// String returns the name the debugger shows for the scope: Locals, Captures,
// Globals, IL Stack, Registers or Arguments.
func (k ScopeKind) String() string {
	switch k {
	case ScopeLocals:
		return "Locals"
	case ScopeCaptures:
		return "Captures"
	case ScopeGlobals:
		return "Globals"
	case ScopeILStack:
		return "IL Stack"
	case ScopeRegisters:
		return "Registers"
	case ScopeArguments:
		return "Arguments"
	default:
		return fmt.Sprintf("ScopeKind(%d)", int(k))
	}
}

// Scope is a scope of a frame: a named group of its variables.
type Scope struct {
	// Name is what the debugger shows: Locals, Captures, Globals, IL Stack,
	// Registers, Arguments.
	Name string

	// Kind says which scope it is.
	Kind ScopeKind

	// Handle is the scope's variables reference, for Children and SetChild. It is
	// always positive, even for a scope that is empty, and is good until the
	// program runs again.
	Handle Handle

	// NamedCount is the number of variables in the scope, and IndexedCount is 0:
	// they are all named.
	NamedCount, IndexedCount int

	// Expensive is set for the scopes that a client should not fetch unless asked
	// to: the IL stack and the registers (spec 13.3).
	Expensive bool
}

// Scopes returns the scopes of a frame, in order. A Bag3l frame has Locals,
// Captures, Globals, IL Stack and Registers, always all five, with counts, and a
// native frame has one, Arguments (spec 10.1). A FrameID that Frames did not give
// out in this stop is ErrStaleHandle if it is from an earlier one, and
// ErrInvalidHandle otherwise. Asking again in the same stop gives the same handles.
func (e *Engine) Scopes(frame FrameID) (scopes []Scope, err error) {
	var ferr error
	err = e.inStop(func() {
		scopes, ferr = e.scopesInStop(frame)
	})
	if err != nil {
		return nil, err
	}
	if ferr != nil {
		return nil, ferr
	}
	return scopes, nil
}

// scopesInStop is Scopes for code that is in a stop already.
func (e *Engine) scopesInStop(frame FrameID) ([]Scope, error) {
	ref, err := e.handles.FrameRef(frame)
	if err != nil {
		return nil, err
	}
	df, info, err := e.frameInStop(ref)
	if err != nil {
		return nil, err
	}

	scope := func(kind ScopeKind, count int, expensive bool) Scope {
		return Scope{
			Name:       kind.String(),
			Kind:       kind,
			Handle:     e.handles.Scope(frame, ref, kind),
			NamedCount: count,
			Expensive:  expensive,
		}
	}

	if info.Fn == nil {
		return []Scope{scope(ScopeArguments, info.ArgSlots, false)}, nil
	}

	vars := e.frameVarSets(ref, df, info)
	return []Scope{
		scope(ScopeLocals, vars.Locals.Len(), false),
		scope(ScopeCaptures, vars.Captures.Len(), false),
		scope(ScopeGlobals, globalCount(info.Fn.Pkg()), false),
		scope(ScopeILStack, ilSize(info), true),
		scope(ScopeRegisters, len(registerNames), true),
	}, nil
}

// scopeSource returns the variables of the scope that entry stands for.
func (e *Engine) scopeSource(entry handleEntry) (varSource, error) {
	df, info, err := e.frameInStop(entry.Frame)
	if err != nil {
		return nil, err
	}

	if info.Fn == nil {
		if entry.Scope != ScopeArguments {
			return nil, fmt.Errorf("%w: a native frame has no %s scope", ErrInvalidHandle, entry.Scope)
		}
		return argumentsSource(df, info), nil
	}

	switch entry.Scope {
	case ScopeLocals:
		return e.frameVarSets(entry.Frame, df, info).Locals, nil
	case ScopeCaptures:
		return e.frameVarSets(entry.Frame, df, info).Captures, nil
	case ScopeGlobals:
		return e.globalsSource(info, e.frameVarSets(entry.Frame, df, info).Shadow), nil
	case ScopeILStack:
		return newILSource(df, info), nil
	case ScopeRegisters:
		return e.registersSource(entry.Frame, info), nil
	}
	return nil, fmt.Errorf("%w: a Bag3l frame has no %s scope", ErrInvalidHandle, entry.Scope)
}

// globalCount returns the number of named globals of a package.
func globalCount(pkg *vm.CompiledPackage) int {
	if pkg == nil {
		return 0
	}
	return len(pkg.DebugInfo().Globals)
}
