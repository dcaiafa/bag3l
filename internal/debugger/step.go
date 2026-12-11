package debugger

import (
	"errors"
	"fmt"

	"github.com/dcaiafa/bag3l/internal/vm"
)

// This file is stepping (specs/debugger.md, section 8): the methods that run the
// program until the next statement, line or instruction of one coroutine, and the
// rules they follow. The state machine that the VM's hooks drive is in step_hooks.go,
// and $ret, the values a step out reports, in step_ret.go.
//
// # What a step is
//
// A step is Continue with an end. StepInto, StepOver and StepOut take the coroutine
// to step, and resume the program exactly as Continue does: every coroutine goes on,
// the one that was parked first. What differs is that the engine keeps the debug
// trap set, and asks of every instruction of the coroutine that steps whether the
// step ends before it (stepDueLocked). When it does, the world stops with a Stopped
// event whose reason is StopStep and whose coroutine is the one that stepped; the
// trap is clear again unless something else needs it, and a Continue or another
// step goes on from there. The methods' own documentation has their contract.
//
// The rules are those of spec 8. The depth of a coroutine is the number of frames of
// its call stack, those of native functions and of the body of a running generator
// included, and the starting depth is the depth when the step was asked for.
//
//	StepInto, statement or line   the next statement start, at any depth
//	StepOver, statement or line   the next statement start at depth <= the starting depth
//	StepOut                       the first instruction in a frame that was below the
//	                              stepping one when the step began
//	StepInto, instruction         after one instruction, at any depth
//	StepOver, instruction         the next instruction at depth <= the starting depth
//
// Line granularity adds to the statement starts that it stops at, at the starting
// depth, that they are on another line than the one the coroutine was in: one in a
// frame that is deeper or shallower stops a step whatever its line. A step
// never stops inside a native function, since the VM does not look at its
// instructions: a step into a call that calls back into Bag3l code (map with a
// lambda) stops at the first statement of the callback, a step over skips it, and
// a step out of a callback goes on while the native function calls it again, and
// while the native functions call other Bag3l code (the lambda of the next stage of a
// pipeline), until the frame that called the native function runs again.
//
// A step belongs to one coroutine, which need not be the one that stopped, and the
// others run freely meanwhile: nothing they execute ends it. Anything else that
// stops the program ends the step instead, and is what is reported: a breakpoint
// that a coroutine hits (the stepping one deeper in the call it is stepping over,
// or another), a pause, an entry stop. A step also ends, with no stop, when its
// coroutine exits, and the program goes on, and when Terminate is called. A step out
// reports $ret.
//
// The coroutine can be any that is alive, running, ready or blocked in a native
// function, and its depth and the position that line granularity compares with are
// those it has when the call is made: for one that is in a native function the
// depth includes the native frame, and the position is that of the innermost Bag3l
// frame, the call. The step then ends after the native function returns, at the next
// statement start of the frame that called it, whatever the line.

// StepGranularity is the unit of a step: how far the program goes before it stops
// (specs/debugger.md, section 8). The zero value is not one.
type StepGranularity int

const (
	// GranularityStatement stops at the next statement start, even on the same line.
	GranularityStatement StepGranularity = iota + 1

	// GranularityLine stops at the next statement start that is on another line
	// than the one the step began on, if it is at the starting depth, and at one in
	// a frame that is deeper or shallower whatever its line.
	GranularityLine

	// GranularityInstruction stops at the next instruction.
	GranularityInstruction
)

// String returns the name that DAP gives the granularity: "statement", "line" or
// "instruction".
func (g StepGranularity) String() string {
	switch g {
	case GranularityStatement:
		return "statement"
	case GranularityLine:
		return "line"
	case GranularityInstruction:
		return "instruction"
	default:
		return fmt.Sprintf("StepGranularity(%d)", int(g))
	}
}

// valid reports whether g is one of the three granularities.
func (g StepGranularity) valid() bool {
	return g >= GranularityStatement && g <= GranularityInstruction
}

// ErrInvalidGranularity is returned by StepInto and StepOver for a granularity that
// is not one of the three.
var ErrInvalidGranularity = errors.New("debugger: not a stepping granularity")

// StepInto runs the program until the coroutine reaches the next statement start, line
// or instruction, entering the calls it makes: it stops at the first statement of a
// Bag3l function that the coroutine calls, including a callback that a native function
// calls (map with a lambda), and of a generator that it resumes, at the first statement
// start after the point where the body goes on. Which stop it is depends on the
// granularity:
//
//   - GranularityStatement: the next statement start, at any depth;
//   - GranularityLine: the next statement start, at any depth, that is on another
//     line if it is at the starting depth: one in a deeper frame stops the step
//     whatever its line, so a one-line lambda that the line calls is entered. What is
//     passed over is a statement at the starting depth that is on the starting line,
//     such as the next call of the callback that the step began in;
//   - GranularityInstruction: the next instruction, in any function. The call is
//     entered, and the stop is at the first instruction of the callee.
//
// The stop is a Stopped event with reason StopStep, for the coroutine that stepped. The
// rules of the three methods are those at the top of this file; what follows is the
// contract of all of them, StepOver and StepOut included.
//
// They are valid only while the program is stopped, and return what Continue returns
// for the states it is not valid in. They return when the resume is committed and the
// engine is Running, not when the step ends: a Continued event is sent, and the end of
// the step is a Stopped event. Anything else that stops the program ends the step
// instead, and is what is reported; so does the exit of the coroutine, quietly, and
// Terminate.
//
//   - Stopped: starts the step and resumes the program, as Continue does.
//   - Created, Waiting: ErrNotStarted.
//   - Running, Stopping: ErrNotStopped, and so is a stop that another method is already
//     resuming.
//   - Exited: ErrExited.
//   - A coroutine that is not alive, one that has exited or never was: ErrNoSuchCoroutine.
//   - A granularity that is none of the three (StepInto and StepOver): ErrInvalidGranularity.
//   - Called from a function that AtSafepoint or WhileStopped is running: ErrReentrant.
//
// In every error case nothing has changed: the program is stopped as it was. The one
// exception is an evaluation that is running in the stop (Evaluate): a step is a
// resume, so it is cancelled as soon as the step is asked for, and the step is armed
// after it has ended; if the step is then refused, the evaluation is gone all the same,
// but for a step that is refused with ErrReentrant, which cancels nothing. From the call
// until the step has armed the resume or been refused, no evaluation can begin: it fails
// with an error that satisfies errors.Is(err, ErrNotStopped).
func (e *Engine) StepInto(coroutineID uint32, g StepGranularity) error {
	return e.startStep(coroutineID, stepInto, g)
}

// StepOver runs the program until the coroutine reaches the next statement start, line
// or instruction at the depth it is at or shallower, skipping the calls it makes, the
// callbacks of native functions and the body of a generator it resumes, which run at a
// greater depth. A recursive call is skipped like any other: the same statement in a
// deeper frame is not the next one.
//
//   - GranularityStatement: the next statement start at the starting depth or
//     shallower, even on the same line;
//   - GranularityLine: the next statement start at the starting depth on another
//     line, or in a shallower frame;
//   - GranularityInstruction: the next instruction at the starting depth or shallower.
//
// When the coroutine returns from its frame the next statement start is the first
// one in the frame that called it (no matter the line: it is shallower), or none if
// the frame was the coroutine's last, in which case the step ends when the coroutine
// exits. The stop is a Stopped event with reason StopStep. The states in which it is
// valid and the errors it returns are those of StepInto.
func (e *Engine) StepOver(coroutineID uint32, g StepGranularity) error {
	return e.startStep(coroutineID, stepOver, g)
}

// StepOut runs the program until the coroutine's frame returns: the first instruction
// the coroutine executes in a frame that was below it when the step began, which is the
// instruction after the call that the frame returned to, when the caller is Bag3l code.
// When native functions were between the frame and its caller (a callback of map), that
// is the first instruction of the caller after they have returned: a frame that a native
// function makes meanwhile, such as the callback being called again or the lambda of the
// next stage of a pipeline, does not end the step, at any depth. The granularity makes no
// difference to it and is not looked at, but the method takes it, as DAP's stepOut does,
// so that the three methods are called alike.
//
// The stop is a Stopped event with reason StopStep, and, if the function returned
// values to its caller, they are $ret: the first variable of the Locals scope of the
// frame the program stopped in, a list (see step_ret.go), until the program runs
// again. A function that ends by an error is not stepped out of: the stop is where the
// error is caught, with no $ret. If the frame is the last of the coroutine, the step
// ends when the coroutine exits and the program goes on. The states in which it is
// valid and the errors it returns are those of StepInto, but for the granularity.
func (e *Engine) StepOut(coroutineID uint32, g StepGranularity) error {
	return e.startStep(coroutineID, stepOut, g)
}

// startStep is the body of the three methods. It runs a function in the stop, which
// is the one place that can read the coroutine's frames, and which starts the step and
// commits the resume in the same critical section: nothing can resume the stop, or
// stop it for another reason, between the two. Then it waits for the owner of the
// stop to end it, as Continue does.
//
// The step is a request from the call until armStep has run, which is when it has armed
// the resume or been refused. An evaluation that is running in the stop holds it, and
// armStep, which is one of the functions that wait for the stop, runs after it: the
// request cancels it, so that it ends at once and does not make the step wait for as
// long as it takes. It does that in the critical section that counts the request, and
// no evaluation begins while the request is counted (beginEval): one that began after
// the cancellation would be cancelled by nobody, and would hold the step up, or run in
// the stop that the step has resumed.
func (e *Engine) startStep(coroutineID uint32, kind stepKind, g StepGranularity) error {
	if kind != stepOut && !g.valid() {
		return fmt.Errorf("%w: %d", ErrInvalidGranularity, int(g))
	}

	err := e.beginStepRequest()
	if err != nil {
		return err
	}

	var ended <-chan struct{}
	var stepErr error
	ran := false
	err = e.WhileStopped(func(StopInfo) {
		ran = true
		ended, stepErr = e.armStep(coroutineID, kind, g)
	})
	if !ran {
		// WhileStopped refused the function, and armStep, which ends the request when it
		// runs, did not.
		e.endStepRequest()
	}
	if err != nil {
		return err
	}
	if stepErr != nil {
		return stepErr
	}
	<-ended
	return nil
}

// beginStepRequest counts a step that has been asked for, and cancels the evaluation that
// exists, which the step would wait for (startStep). The two are one critical section, so
// that an evaluation that begins after it is refused (beginEval) until armStep has run,
// and the only evaluation that the step can find in front of it, or in the stop that it
// resumes, is one that was cancelled here.
//
// A step that WhileStopped would refuse with ErrReentrant, because it is called from the
// function that the owner of the stop is running, returns that error and cancels nothing:
// it has no business with the evaluation of another goroutine. The check is exact, since
// the goroutine is the owner or is not whatever the others do, and it is made under the
// same lock that the request is counted and the evaluation cancelled with.
func (e *Engine) beginStepRequest() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.state == StateStopped && !e.cur.resume && e.onOwnerLocked() {
		return ErrReentrant
	}
	e.step.Requests++
	e.cancelEvalLocked(ErrEvalCancelled)
	return nil
}

// endStepRequest ends a request that beginStepRequest counted.
func (e *Engine) endStepRequest() {
	e.mu.Lock()
	e.step.Requests--
	e.mu.Unlock()
}

// armStep starts the step and commits the resume of the stop. It runs in the stop, on
// the goroutine that owns it. It returns the channel that is closed when the stop has
// ended. It ends the request for the step when it returns, with the resume committed or
// the step refused, and before the owner can end the stop.
func (e *Engine) armStep(coroutineID uint32, kind stepKind, g StepGranularity) (<-chan struct{}, error) {
	defer e.endStepRequest()

	co, err := e.coroutineInStop(coroutineID)
	if err != nil {
		return nil, err
	}
	st := stepState{Kind: kind, CoID: coroutineID, Depth: co.NumFrames()}
	if kind == stepOut {
		st.Ret = e.pendingReturn(co)
		st.Caller = e.stepCallerOf(co)
	} else {
		st.Gran = g
		st.File, st.Line = e.stepStart(co)
	}

	e.mu.Lock()
	defer e.mu.Unlock()
	rec := e.cur
	if rec == nil || !rec.established || rec.resume {
		// A resume was committed after this function was queued, and is what the
		// stop ends by: it runs before the stop ends, which is the rule for every
		// function that waits for the stop.
		return nil, ErrNotStopped
	}
	e.step.Cur = st
	e.step.Reported = nil
	// The trap is set now, and not left to the end of the stop: once the hold is
	// released the scheduler can dispatch a coroutine while the owner is still ending
	// the stop, and it must not run an instruction without the trap.
	e.syncTrapLocked()
	return e.resumeLocked(rec), nil
}

// stepCallerOf returns the frame that a step out of the innermost frame of the coroutine
// ends in: the nearest frame below it that runs Bag3l code, past the frames of native
// functions. If there is none the depth is 0. If a frame cannot be read the answer is
// the one below the innermost frame, with no identity: any frame at that depth is taken
// for it, and a frame above it, between it and the stepping one, ends the step.
func (e *Engine) stepCallerOf(co vm.DebugCoroutine) stepCaller {
	n := co.NumFrames()
	for i := 1; i < n; i++ {
		df, err := co.Frame(i)
		if err != nil {
			return stepCaller{Depth: n - 1}
		}
		info, err := df.Info()
		if err != nil {
			return stepCaller{Depth: n - 1}
		}
		if info.Fn != nil {
			return stepCaller{Depth: n - i, Fn: info.Fn, Iter: info.Iter, BP: info.BP}
		}
	}
	return stepCaller{}
}

// stepStart returns the source position that line granularity compares with: that of
// the innermost Bag3l frame of the coroutine, which for a coroutine in a native
// function is the instruction that called it. It returns an empty position for a
// coroutine with no such frame, and for an instruction the compiler synthesized.
func (e *Engine) stepStart(co vm.DebugCoroutine) (file string, line int) {
	for i := range co.NumFrames() {
		df, err := co.Frame(i)
		if err != nil {
			return "", 0
		}
		info, err := df.Info()
		if err != nil {
			return "", 0
		}
		if info.Fn == nil {
			continue
		}
		loc, ok := e.index.LocationOf(info.Fn, info.IP)
		if !ok {
			return "", 0
		}
		return loc.File, loc.Line
	}
	return "", 0
}
