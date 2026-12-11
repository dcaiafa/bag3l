package debugger

import (
	"errors"
	"fmt"

	"github.com/dcaiafa/bag3l/internal/vm"
)

// This file is the breakpoint API of the engine (specs/debugger.md, section 9):
// the types a caller sees, and the operations that set, list, enable, disable and
// delete breakpoints. The rest of the breakpoints is in files of the same prefix:
//
//   - breakpoints_table.go: the table of breakpoints and of the patched
//     instructions, with the rules of the patching;
//   - breakpoints_resolve.go: how a request, a file and line, a function name or an
//     address, is bound to the instructions of the program, through the index;
//   - breakpoints_hit.go: what the engine does when the program reaches one (the hook
//     itself, OnBreak, is in engine_hooks.go);
//   - data_bp.go and the files of its prefix: the data breakpoints, the watchpoints, which
//     are breakpoints of a kind of their own that watch a location, not an instruction.
//     They are in this table, with the ids of the others, and the operations below that
//     delete, enable and list breakpoints work on them.
//
// # Kinds
//
// A source breakpoint is bound to the statement starts at a position of a file
// (spec 9.1): the statement start on the line with the smallest column, or, with a
// column, the first at or after it, or, if there is none on the line, the first of
// the next line that has one. One position can be a statement start at several
// instructions (the header of a `for`), and the breakpoint is patched at every one.
// A function breakpoint is bound to the entry of a function of Bag3l (spec 9.2): the
// first statement start after the prologue, so that parameters are padded and
// readable, which for a generator is the call of the outer function and not each
// resume. A name that resolves to a native function is bound to the function itself,
// which has no instruction to patch: the breakpoint is verified, has no position, and
// stops the program when it calls the function (native_bp.go). An instruction breakpoint
// is bound to an exact address (spec 9.3), and stops before the instruction executes.
//
// A breakpoint that cannot be bound is not an error: it is in the table, not
// verified, with a Message that says why, and it can be enabled, disabled and deleted
// like the others. The program is immutable and all of it is compiled before it
// runs, so a request that cannot be bound now never will be: there is no late
// binding.
//
// # Replacing and adding
//
// The Set operations have the semantics of DAP: SetSourceBreakpoints,
// SetFunctionBreakpoints and SetInstructionBreakpoints REPLACE the breakpoints of a
// file (all the source breakpoints of one file), of the function kind and of the
// instruction kind, and the client sends the whole list again on every change. The
// Add operations add one breakpoint, as the commands of the line mode do, and Delete,
// Clear and SetBreakpointEnabled change them one by one. They all act on the same
// table, and the replacement acts on every breakpoint of its scope, however it was
// made: a Set operation deletes a source breakpoint of the file that AddSourceBreakpoint
// made, if the list does not have its position. A client should use one style. The DAP
// server uses the Set operations only, and the line mode the others.
//
// Ids are stable. A replacement matches the breakpoints it is given with those that
// exist by what was asked for: for a source breakpoint, the line and the column of the
// request (not the position it was bound to); for a function breakpoint, the name,
// exactly as it was written; for an instruction breakpoint, the address. A request
// that an existing breakpoint of the scope has keeps it: the id, the enabled flag and
// the hit count. A request that none has makes a new breakpoint, with a new id, and a
// breakpoint that no request has is deleted. If the same position is asked for twice
// there are two breakpoints, with two ids, matched in order against the ones that exist.
// Two requests that bind to the same position (a line with no statement, and the next
// line) are two breakpoints, and share the patch. The file of a source breakpoint is
// identified by the path it resolves to (Index().ResolveFile), so two spellings of one
// path name one file, and, when the name does not resolve to a file, by the name as
// it was given.
//
// An id is a positive integer, is never reused for the life of the engine, and
// zero means none.
//
// # When they take effect
//
// Every operation is safe to call from any goroutine in every state of the engine: before
// the program runs, at the start gate, while it runs, while it is stopped and after
// it has exited. The ones that change breakpoints (every Set, Add, Delete, Clear and
// SetBreakpointEnabled) change the table and the program's bytecode in a safepoint
// (Engine.AtSafepoint), so a breakpoint set while the program runs takes effect when
// the program has reached its next instruction, and the call returns after that. For
// the same reason they cannot be called from inside a function that AtSafepoint or
// WhileStopped is running: they fail with ErrReentrant, as AtSafepoint does. The ones
// that read (Breakpoints, Breakpoint, OriginalInstr) take no safepoint and do not wait
// for the program, and can be called from anywhere.
//
// After the program has exited, the operations go on working on the table, so that
// Breakpoints stays meaningful: breakpoints can still be set, listed, enabled and
// deleted. Nothing is patched, though: the engine puts back every instruction it had
// patched when the program exits, before it sends Exited, and a breakpoint set after
// that is recorded, bound and verified, with no effect on the bytecode, since nothing
// can run it and a patched program, run again by another VM that has no debugger,
// would crash it.
//
// # Hits
//
// When the interpreter reaches a patched instruction it calls OnBreak, which counts a
// hit for every enabled breakpoint bound to the site, and stops the program with a
// Stopped event whose HitBreakpointIDs are those breakpoints, sorted. The reason of
// the stop is that of the kind of the breakpoints: if breakpoints of several kinds are
// bound to the site the most specific to the user's view of the program wins, source,
// then function, then instruction. A disabled breakpoint is not hit and does not count.
// The comment of OnBreak has the details: the rules for the entry stop, for a pause
// that is on its way, for the evaluation of an expression, and why resuming from a
// breakpoint does not hit it again. A breakpoint on a native function is hit when the
// program calls the function, in OnNativeCall, with the same rules (native_bp.go).

// BreakpointID identifies a breakpoint. It is positive, is never reused during the
// life of the engine, and zero means no breakpoint.
type BreakpointID int

// BreakpointKind is the kind of a breakpoint. The error filters are not breakpoints of the
// table: they are a set of their own (err_bp.go).
type BreakpointKind int

const (
	// BreakpointSource is a breakpoint on a position of a source file.
	BreakpointSource BreakpointKind = iota + 1

	// BreakpointFunction is a breakpoint on the entry of a function.
	BreakpointFunction

	// BreakpointInstruction is a breakpoint on an exact instruction.
	BreakpointInstruction

	// BreakpointData is a watchpoint: it stops the program when the value of a location
	// changes (data_bp.go). It has no instruction, and its Breakpoint says what it
	// watches in Watch.
	BreakpointData
)

// String returns the lower case name of the kind: "source", "function",
// "instruction" or "data".
func (k BreakpointKind) String() string {
	switch k {
	case BreakpointSource:
		return "source"
	case BreakpointFunction:
		return "function"
	case BreakpointInstruction:
		return "instruction"
	case BreakpointData:
		return "data"
	default:
		return fmt.Sprintf("BreakpointKind(%d)", int(k))
	}
}

// stopReason returns the reason of a stop at a breakpoint of this kind.
func (k BreakpointKind) stopReason() StopReason {
	switch k {
	case BreakpointFunction:
		return StopFunctionBreakpoint
	case BreakpointInstruction:
		return StopInstructionBreakpoint
	case BreakpointData:
		return StopDataBreakpoint
	default:
		return StopBreakpoint
	}
}

// precedence orders the kinds for the reason of a stop that several breakpoints
// of different kinds cause at once: the lower wins.
func (k BreakpointKind) precedence() int {
	switch k {
	case BreakpointSource:
		return 0
	case BreakpointFunction:
		return 1
	default:
		return 2
	}
}

// BreakpointSite is an instruction that a breakpoint is bound to, and patched at
// while the breakpoint is enabled.
type BreakpointSite struct {
	// Fn is the function and IP the index of the instruction in it.
	Fn *vm.Fn
	IP int

	// Addr is the address of the instruction (vm.Program.AddrOf), the
	// instructionReference of the protocol.
	Addr uint64
}

// Breakpoint is a breakpoint as the engine knows it at an instant: a value that
// the caller owns, which shares nothing with the engine's table and does not change
// when the breakpoint does. Everything a DAP breakpoint and the line mode listing
// show is here.
type Breakpoint struct {
	// ID identifies the breakpoint, and Kind says what it is for.
	ID   BreakpointID
	Kind BreakpointKind

	// Enabled is false for a breakpoint that was disabled: it stays in the table
	// with its binding and its hit count, and the program does not stop at it.
	Enabled bool

	// Verified says that the breakpoint is bound to at least one instruction, or, for a
	// function breakpoint, to a native function. Message says why it is not, when it is
	// not: the file is not part of the program, the name of the file is ambiguous (with
	// the candidates), no statement starts at or after the position, the function is
	// unknown or ambiguous, the address is not that of an instruction. It is empty for a
	// verified breakpoint.
	Verified bool
	Message  string

	// HitCount is the number of times the program stopped at the breakpoint while
	// it was enabled. A stop that two breakpoints cause counts for both. A
	// breakpoint at the instruction that the program is already stopped at, by an
	// entry or a pause stop, is skipped when the program resumes, and not counted
	// (see OnBreak).
	HitCount int

	// What was asked for. ReqFile, ReqLine and ReqCol are those of a source
	// breakpoint (a column of 0 means none), ReqFunc is the name of a function
	// breakpoint, as it was written, and ReqAddr is the address of an instruction
	// breakpoint.
	ReqFile string
	ReqLine int
	ReqCol  int
	ReqFunc string
	ReqAddr uint64

	// What it is bound to, all of it zero while the breakpoint is not verified.
	// File, Line and Col are the position of the statement a source breakpoint
	// bound to, which is the adjusted position, not the one asked for, when they
	// differ; the position of the entry of the function for a function breakpoint;
	// and for an instruction breakpoint the position the instruction is covered by,
	// if it has one (Col is only known for a statement start). Func is the
	// qualified name of the function that holds the first site, as it appears in
	// a listing of functions ("main.add", "main.$anon"), and Addr is the address of
	// that site. Sites lists every instruction the breakpoint is patched at, in the
	// order the index gives them. A breakpoint on a native function has no position:
	// File, Line, Col, Addr and Sites stay empty, and Func is the function's qualified
	// name ("str.split", "$global.print").
	File string
	Line int
	Col  int
	Func string
	Addr uint64

	Sites []BreakpointSite

	// Watch says what a data breakpoint watches, and is nil for every other kind. It is
	// set also while the breakpoint is not verified, if it was asked for a location. It is
	// shared by every copy of the breakpoint, and must not be changed.
	Watch *WatchInfo
}

// SourceBreakpointRequest is one breakpoint of a SetSourceBreakpoints call: a line,
// and, optionally, a column (0 means none: the statement on the line with the
// smallest column).
type SourceBreakpointRequest struct {
	Line, Col int
}

// ErrNoSuchBreakpoint is returned by the operations that take the id of a
// breakpoint that is not in the table. It is wrapped with the ids, so test for it
// with errors.Is.
var ErrNoSuchBreakpoint = errors.New("debugger: no such breakpoint")

// SetSourceBreakpoints makes reqs the source breakpoints of a file, and returns one
// Breakpoint for each request, in order. It replaces what the file had, whichever way
// it was made, and keeps the id, the enabled flag and the hit count of a breakpoint
// for which the same line and column are asked: see "Replacing and adding" above. The
// file is resolved as Index().ResolveFile does.
//
// A request that cannot be bound is returned not verified, with a message (the file is
// not part of the program, the name is ambiguous, no statement at or after the
// position, an invalid line or column), and is not an error. The error is for the
// state of the engine only: ErrReentrant, or a *PanicError.
func (e *Engine) SetSourceBreakpoints(file string, reqs []SourceBreakpointRequest) ([]Breakpoint, error) {
	scope, resolved, fileErr := e.resolveSourceFile(file)
	specs := make([]bpSpec, len(reqs))
	for i, req := range reqs {
		specs[i] = e.sourceSpec(file, scope, resolved, fileErr, req.Line, req.Col)
	}
	return e.replaceBreakpoints(BreakpointSource, scope, specs)
}

// SetFunctionBreakpoints makes names the function breakpoints, and returns one
// Breakpoint for each name, in order. It replaces all of them, whichever way they were
// made, with the identity rules of SetSourceBreakpoints keyed by the name as written.
// A name is resolved as Index().LookupFunc does and binds to the entry of the function
// (Index().EntryIP): for a generator, the outer function. A name that is not found or
// is ambiguous is returned not verified, with a message. A native function is bound to
// the function itself, with no position (native_bp.go).
func (e *Engine) SetFunctionBreakpoints(names []string) ([]Breakpoint, error) {
	specs := make([]bpSpec, len(names))
	for i, name := range names {
		specs[i] = e.functionSpec(name)
	}
	return e.replaceBreakpoints(BreakpointFunction, "", specs)
}

// SetInstructionBreakpoints makes addrs the instruction breakpoints, and returns one
// Breakpoint for each address, in order. It replaces all of them, whichever way they
// were made, with the identity rules of SetSourceBreakpoints keyed by the address. An
// address that is not that of an instruction of a function of the program
// (Index().FnAt) is returned not verified, with a message.
func (e *Engine) SetInstructionBreakpoints(addrs []uint64) ([]Breakpoint, error) {
	specs := make([]bpSpec, len(addrs))
	for i, addr := range addrs {
		specs[i] = e.instructionSpec(addr)
	}
	return e.replaceBreakpoints(BreakpointInstruction, "", specs)
}

// AddSourceBreakpoint adds one source breakpoint, always a new one, even where one
// exists already, and returns it. A line, and an optional column, as in
// SourceBreakpointRequest. It does not touch the other breakpoints of the file.
func (e *Engine) AddSourceBreakpoint(file string, line, col int) (Breakpoint, error) {
	scope, resolved, fileErr := e.resolveSourceFile(file)
	return e.addBreakpoint(e.sourceSpec(file, scope, resolved, fileErr, line, col))
}

// AddFunctionBreakpoint adds one function breakpoint, always a new one, and returns
// it. See SetFunctionBreakpoints.
func (e *Engine) AddFunctionBreakpoint(name string) (Breakpoint, error) {
	return e.addBreakpoint(e.functionSpec(name))
}

// AddInstructionBreakpoint adds one instruction breakpoint, always a new one, and
// returns it. See SetInstructionBreakpoints.
func (e *Engine) AddInstructionBreakpoint(addr uint64) (Breakpoint, error) {
	return e.addBreakpoint(e.instructionSpec(addr))
}

// DeleteBreakpoints deletes the breakpoints with the given ids, and puts back the
// instructions that no other enabled breakpoint needs patched. An id that is not a
// breakpoint is an error that matches ErrNoSuchBreakpoint and names it, and nothing is
// deleted: the call deletes all of them or none. An id that is listed twice is deleted
// once.
func (e *Engine) DeleteBreakpoints(ids ...BreakpointID) error {
	var deleteErr error
	err := e.AtSafepoint(func() { deleteErr = e.bps.Delete(ids) })
	if err != nil {
		return err
	}
	return deleteErr
}

// ClearBreakpoints deletes every breakpoint of every kind and puts back every
// instruction: afterwards the bytecode of each function is what the compiler emitted.
// The error filters (err_bp.go) are breakpoints of a kind, and are turned off with the
// rest, and so are the watchpoints (data_bp.go), which the program then stops paying the
// debug trap for. It is what a debugger that disconnects and leaves the program running
// calls.
func (e *Engine) ClearBreakpoints() error {
	return e.AtSafepoint(func() {
		e.bps.Clear()
		e.errbp.Clear()
	})
}

// SetBreakpointEnabled enables or disables a breakpoint. A disabled breakpoint stays
// in the table, with its binding and its hit count, and costs the program nothing: an
// instruction that no enabled breakpoint is bound to is not patched, and a watchpoint that
// is disabled does not hold the debug trap. It fails with an error matching
// ErrNoSuchBreakpoint for an id that is not a breakpoint, and for a watchpoint on a variable
// in a frame that is enabled after the program has run since it was disabled, which removes
// it: its frame cannot be told from another then (data_bp_ops.go).
func (e *Engine) SetBreakpointEnabled(id BreakpointID, enabled bool) error {
	var setErr error
	err := e.AtSafepoint(func() { setErr = e.setEnabledInSafepoint(id, enabled) })
	if err != nil {
		return err
	}
	return setErr
}

// Breakpoints returns every breakpoint, sorted by id. It reads the table: it does not
// wait for the program, and it can be called at any time.
func (e *Engine) Breakpoints() []Breakpoint {
	return e.bps.List()
}

// Breakpoint returns the breakpoint with the given id, and false if there is none.
func (e *Engine) Breakpoint(id BreakpointID) (Breakpoint, bool) {
	return e.bps.Get(id)
}

// OriginalInstr returns the instruction that a breakpoint replaced at ip of fn, and
// false if the instruction is not patched. It has the signature of
// vm.DisasmOptions.Original, so a disassembly shows the original at a patched site:
//
//	vm.Disassemble(fn, from, count, vm.DisasmOptions{Original: e.OriginalInstr})
//
// It can be called at any time, but the disassembly reads the bytecode, which a
// safepoint changes in place: do it in WhileStopped or AtSafepoint.
func (e *Engine) OriginalInstr(fn *vm.Fn, ip int) (vm.Instr, bool) {
	return e.bps.Original(patchSite{fn: fn, ip: ip})
}

// replaceBreakpoints applies a replacement in a safepoint.
func (e *Engine) replaceBreakpoints(kind BreakpointKind, scope string, specs []bpSpec) ([]Breakpoint, error) {
	var result []Breakpoint
	err := e.AtSafepoint(func() { result = e.bps.Replace(kind, scope, specs) })
	if err != nil {
		return nil, err
	}
	return result, nil
}

// addBreakpoint adds a breakpoint in a safepoint.
func (e *Engine) addBreakpoint(spec bpSpec) (Breakpoint, error) {
	var added Breakpoint
	err := e.AtSafepoint(func() { added = e.bps.Add(spec) })
	if err != nil {
		return Breakpoint{}, err
	}
	return added, nil
}
