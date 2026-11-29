package debugger

import (
	"github.com/dcaiafa/bag3l/internal/vm"
)

// This file is the state machine of a step: what the engine keeps while one is in
// progress, and what the hooks do with it. The methods that start a step, and the
// rules it follows, are in step.go; the values a step out reports are in step_ret.go.
//
// A step costs the VM one call of OnTrap per instruction, which is the price of
// looking at every instruction, and nothing else: the debug trap is set while a step
// is in progress (syncTrapLocked) and clear when it ends, so a program that is not
// stepping adds nothing per instruction. OnTrap asks stepDueLocked at every
// instruction of every coroutine while the trap is set. With no step in progress the
// answer is one comparison, and with one the instructions of the other coroutines
// are answered by the coroutine's id, before anything is read of the program.

// stepKind is the direction of a step.
type stepKind int

const (
	stepInto stepKind = iota + 1
	stepOver
	stepOut
)

// stepState is a step in progress. The zero value is no step. It is guarded by
// Engine.mu like the rest of the state of the stop protocol.
type stepState struct {
	// Kind says which step it is, and is 0 when there is none.
	Kind stepKind

	// Gran is the granularity of an into or over step.
	Gran StepGranularity

	// CoID is the coroutine that steps, and Depth the number of frames of its call
	// stack when the step began: the starting depth of spec 8.
	CoID  uint32
	Depth int

	// File and Line are the source position of the statement the coroutine was in
	// when the step began, which line granularity compares the statement starts it
	// reaches with. They are empty and 0 if the coroutine had none.
	File string
	Line int

	// Ret has the values that the frame being stepped out of is about to return,
	// read when the coroutine is before the OpRet that returns them, and nil
	// otherwise: see step_ret.go.
	Ret []vm.Value
}

// stepper is what the engine keeps for stepping. Build it as a zero value.
type stepper struct {
	// Cur is the step in progress.
	Cur stepState

	// Reported is what the stop of the last step out reports as $ret, if it
	// reports anything: see step_ret.go.
	Reported *stepReport
}

// Active reports whether a step is in progress.
func (s *stepper) Active() bool {
	return s.Cur.Kind != 0
}

// stepDueLocked reports whether the step in progress ends before the instruction at
// ip of fn, which the running coroutine is about to execute. OnTrap asks it at every
// instruction while the trap is set, and stops the world with reason StopStep when
// the answer is yes. e.mu must be held, and so is it by OnTrap.
//
// The step is the stepping coroutine's, and the other coroutines run freely: for
// their instructions the answer is no, whatever they are executing, however deep.
// For the stepping coroutine it is the rule of its kind (spec 8), with depth the
// number of frames of its call stack:
//
//   - into, statement or line: a statement start, at any depth;
//   - over, statement or line: a statement start at depth <= the starting depth;
//   - into, instruction: any instruction, at any depth;
//   - over, instruction: any instruction at depth <= the starting depth;
//   - out: any instruction at depth < the starting depth (see stepOutDueLocked).
//
// Line granularity adds, for the statement starts at the starting depth, that they are
// on another line than the one the step began on. One in a deeper frame stops a step
// into whatever its line (a one-line lambda that the line calls is entered), and one in
// a shallower frame stops a step whatever its line, which is the case when the frame
// that was stepping has returned. A step over never gets to a deeper frame. The lines
// are compared only at statement starts, which always have a position.
//
// OnTrap is not called in a native function, so a step never stops inside one. Code
// that the program index does not know is opaque too, and a step does not stop in
// it: a closure that a debugger evaluation made and that outlived it has no debug
// tables (spec 21). A coroutine that is terminating does not step: the step is
// dropped when it first sees the termination.
func (e *Engine) stepDueLocked(m *vm.VM, fn *vm.Fn, ip int) bool {
	s := &e.step.Cur
	if s.Kind == 0 {
		return false
	}
	if e.terminating.Load() {
		// Nothing is reported after Terminate: nobody would resume the stop. The step
		// would stop invisibly at every statement of the program as it ends.
		e.step.Cur = stepState{}
		e.syncTrapLocked()
		return false
	}

	co, ok := m.DebugCurrentCoroutine()
	if !ok || co.ID() != s.CoID {
		return false
	}
	depth := co.NumFrames()

	switch s.Kind {
	case stepOut:
		return e.stepOutDueLocked(co, fn, ip, depth)
	case stepOver:
		if depth > s.Depth {
			return false
		}
	}

	loc, ok := e.index.LocationOf(fn, ip)
	if !ok {
		return false
	}
	if s.Gran == GranularityInstruction {
		return true
	}
	if !loc.Stmt {
		return false
	}
	if s.Gran == GranularityLine && depth == s.Depth && loc.File == s.File && loc.Line == s.Line {
		return false
	}
	return true
}

// stepOutDueLocked is stepDueLocked for a step out of the coroutine co, which is at
// the given depth before the instruction at ip of fn. The step is due at the first
// instruction at a depth below the starting depth, which is the instruction after
// the call when the caller is Bag3l code. It also reads the values the frame returns,
// for $ret.
//
// The coroutine is in the frame it steps out of at the starting depth, and in the
// functions that frame calls, and the closures it defers, at greater depths. So at the
// starting depth the instruction that returns (OpRet) is where the values are read,
// and any other instruction there starts the reading over: when a native function
// calls its callback again, a new frame is at that depth, and the values that were
// read are no longer its. A step that begins before the instruction that returns has
// them read when it is armed (pendingReturn), since that instruction is not asked about
// again. The step has $ret if the frame returned to its caller: the
// stop is at depth - 1 and right after a call. Otherwise the frame left by an error,
// and the stop is where it is caught, or the caller is a native function, and the stop
// is in a frame further down once that returns.
func (e *Engine) stepOutDueLocked(co vm.DebugCoroutine, fn *vm.Fn, ip, depth int) bool {
	s := &e.step.Cur
	switch {
	case depth > s.Depth:
		return false

	case depth == s.Depth:
		s.Ret = nil
		if e.opAt(fn, ip) == vm.OpRet {
			s.Ret = returnedValues(co)
		}
		return false
	}

	_, known := e.index.LocationOf(fn, ip)
	if !known {
		return false
	}
	if s.Ret != nil && depth == s.Depth-1 && ip > 0 && e.opAt(fn, ip-1) == vm.OpCall {
		e.step.Reported = newStepReport(s.CoID, s.Ret)
	}
	return true
}

// stepExitedLocked ends the step of the coroutine that has exited, if there is one:
// there is nothing left to step, and the program goes on (spec 8). e.mu must be
// held.
func (e *Engine) stepExitedLocked(id uint32) {
	if e.step.Cur.Kind == 0 || e.step.Cur.CoID != id {
		return
	}
	e.step.Cur = stepState{}
	e.syncTrapLocked()
}

// stepStoppedLocked ends the step in progress when a stop the user sees is made, and
// whatever the stop is for: a step ends where it stops, and one that something else
// stops, a breakpoint in another coroutine, a pause, is over (spec 8). What a step
// out reports is not touched: the stop is its own if it is a step's (see
// stepReportFor). e.mu must be held.
func (e *Engine) stepStoppedLocked() {
	e.step.Cur = stepState{}
}

// opAt returns the opcode of the instruction at ip of fn as the compiler emitted it:
// a patched site is OpBreak in the bytecode, and the instruction it replaced is in the
// breakpoint table. It returns OpNop for an ip that is not an instruction.
func (e *Engine) opAt(fn *vm.Fn, ip int) vm.OpCode {
	if fn == nil {
		return vm.OpNop
	}
	in, ok := fn.InstrAt(ip)
	if !ok {
		return vm.OpNop
	}
	if in.Op() != vm.OpBreak {
		return in.Op()
	}
	orig, ok := e.bps.Original(patchSite{fn: fn, ip: ip})
	if !ok {
		return vm.OpBreak
	}
	return orig.Op()
}
