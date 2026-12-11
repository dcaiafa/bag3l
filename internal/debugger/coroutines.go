package debugger

import (
	"fmt"

	"github.com/dcaiafa/bag3l/internal/vm"
)

// This file is the list of the coroutines of a stopped program (specs/debugger.md,
// section 12.1): what the threads request of the DAP and the Coroutines pane of a
// client show. It belongs to the data view and follows its rules (frames.go):
// Coroutines is valid only while the engine is Stopped, fails with an error that
// satisfies errors.Is(err, ErrNotStopped) otherwise, runs as a function of
// WhileStopped, and so may be called from any goroutine and not from inside a
// function that WhileStopped or AtSafepoint is running (ErrReentrant). It gives out
// frame ids, as Frames does, so it is one of the functions that touch the handle
// table (handles.go) in a stop, and the table's rule holds for it.
//
// The list holds the live coroutines. A coroutine that has exited is not in it: the
// CoroutineExited event tells of the exit, and a client that wants to go on showing
// the coroutine as exited (spec 12.1 names that state) keeps it itself. The call
// stack, the scopes and the variables of a coroutine are read with Frames, Scopes
// and Children whatever its state: a blocked or ready coroutine is as inspectable as
// the running one.

// mainCoroutineID is the id of the main coroutine. The VM creates it first, and the
// id of a coroutine is the id of its fiber, which the scheduler numbers from 1.
const mainCoroutineID uint32 = 1

// Coroutine describes a live coroutine of a stopped program, as Coroutines lists
// it. It is plain data.
type Coroutine struct {
	// ID is the id of the coroutine's fiber, which is also its thread id for a DAP
	// client. The main coroutine is 1. Ids are not reused, and are not always
	// consecutive.
	ID uint32

	// Name is what a client shows: main for the main coroutine, and
	// "co <ID>: <Entry>" for any other.
	Name string

	// State is running for the coroutine that hit the stop, ready for one that waits
	// to be dispatched, which the stop forbids (it handed over to a coroutine it
	// started, or the native function it was blocked in has returned), and blocked for
	// one that is inside a native function that has not returned. When the world
	// stopped idle (StopInfo.Idle) no coroutine is running. A blocked coroutine
	// becomes ready when its native function returns, which a stop does not prevent
	// (spec 7.5, 12.1): the state is that of the instant the list was made, and a list
	// made later in the same stop can show a coroutine ready that this one shows
	// blocked, and never the other way round.
	State vm.CoroutineState

	// BlockedIn is the native function the coroutine is blocked in, the one its
	// innermost frame runs, named as the frame of a native function is (Frame.Name:
	// dbg.block, sleep). It is empty unless State is blocked: a coroutine whose native
	// function has returned is ready, and has none.
	BlockedIn string

	// Entry is the function the coroutine started with, which is the function of its
	// outermost frame, named as that frame is (frames_names.go): <program> for the
	// main coroutine, <lambda> for a function literal, and the function's name
	// otherwise.
	Entry string

	// Top is the innermost frame of the coroutine that runs Bag3l code, which is where
	// the coroutine is: for the running coroutine the frame it stopped in, and for a
	// blocked or ready one the caller of the native function it is inside, at the
	// call. It is the frame that Frames lists for the coroutine, with the same
	// FrameID, so Scopes takes it directly. Its Index says where it is on the stack:
	// the native frames above it have lower ones.
	Top Frame
}

// Coroutines lists the live coroutines of the stopped program, ordered by id (spec
// 12.1): the one that hit the stop, those that wait to be dispatched, and those that
// are blocked in native functions. Each has its name, its state, the native function
// it is blocked in, the function it started with and the frame it is in (Coroutine).
// A coroutine that has exited is not in the list.
//
// It is valid only while the engine is Stopped, like Frames, and returns an error
// that satisfies errors.Is(err, ErrNotStopped) otherwise: the program is running or
// about to, has not started, or has exited; for the last two the error also matches
// ErrNotStarted or ErrExited. Asking again in the same stop gives the same frame ids,
// which are good until the program runs again, like those of Frames, and the same
// states, except where a blocked coroutine has become ready. The cost is that of
// listing the coroutines, and one frame for each.
func (e *Engine) Coroutines() (list []Coroutine, err error) {
	var lerr error
	err = e.inStop(func() {
		list, lerr = e.coroutinesInStop()
	})
	if err != nil {
		return nil, err
	}
	if lerr != nil {
		return nil, lerr
	}
	return list, nil
}

// coroutinesInStop is Coroutines for code that is in a stop already. It lists the
// coroutines once, with the states of one instant (VM.DebugCoroutines), and reads
// the rest from their stacks, which a blocked or ready coroutine does not change
// while the world is stopped: so what is said about a coroutine agrees with the state
// it is listed in, even if its native function has returned since.
func (e *Engine) coroutinesInStop() ([]Coroutine, error) {
	all := e.vm.DebugCoroutines()
	list := make([]Coroutine, 0, len(all))
	for _, co := range all {
		c, err := e.describeCoroutine(co)
		if err != nil {
			return nil, fmt.Errorf("coroutine %d: %w", co.ID(), err)
		}
		list = append(list, c)
	}
	return list, nil
}

// describeCoroutine describes a coroutine of the inspection API.
func (e *Engine) describeCoroutine(co vm.DebugCoroutine) (Coroutine, error) {
	info := co.Info()
	c := Coroutine{ID: info.ID, State: info.State}
	if info.Entry != nil {
		c.Entry = e.values.FrameName(info.Entry)
	}
	c.Name = coroutineName(info.ID, c.Entry)
	if info.BlockedIn != nil {
		c.BlockedIn = e.values.NativeName(info.BlockedIn)
	}

	// The innermost frame that runs Bag3l code. The native frames above it are few:
	// each is a native function that called another.
	for i := range info.NumFrames {
		df, err := co.Frame(i)
		if err != nil {
			return Coroutine{}, err
		}
		fi, err := df.Info()
		if err != nil {
			return Coroutine{}, err
		}
		if fi.Fn != nil {
			c.Top = e.frameOf(info.ID, fi)
			break
		}
	}
	return c, nil
}

// coroutineName returns the name of a coroutine (spec 12.1): main for the main
// coroutine, and "co <id>: <entry function>" for any other.
func coroutineName(id uint32, entry string) string {
	if id == mainCoroutineID {
		return "main"
	}
	return fmt.Sprintf("co %d: %s", id, entry)
}
