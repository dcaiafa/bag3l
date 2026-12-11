package debugger

import (
	"errors"
	"fmt"

	"github.com/dcaiafa/bag3l/internal/vm"
)

// This file is the first of the engine's data view of a stopped program: the call
// stacks (specs/debugger.md, sections 10 and 13.3, stackTrace). The others are
// scopes.go (the scopes of a frame) and variables.go (the variables in them, and
// setting them), on top of the handle table of handles.go and the rendering of
// values.go.
//
// # The rules of the data view
//
// Every exported method of it (Frames, Scopes, Children, SetChild) is valid only
// while the engine is Stopped, and fails with an error that satisfies
// errors.Is(err, ErrNotStopped) otherwise: the program is running or about to,
// has not started, or has exited; when it is the last two the error also matches
// ErrNotStarted or ErrExited. Each runs as a function of WhileStopped, so it
// executes on the goroutine that owns the stop, one at a time with every other
// function that is waiting, and may be called from any goroutine: the event
// handler's, or many at once. It must not be called from inside a function that
// WhileStopped or AtSafepoint is running (ErrReentrant), which is what code that is
// already in a stop does not need: each has an InStop counterpart, which later
// tasks call from inside the stop they are in.
//
// Handles (FrameID, Handle) are good until the stop ends: Continue, a step,
// Terminate, the program exiting. After that they fail with ErrStaleHandle and are
// never resolved against a later stop (handles.go).
//
// The data view works on any live coroutine, not only the one that stopped: a
// blocked coroutine's call stack ends in the native function it is blocked in, and
// every frame has the scopes of any other.

// Frame is a frame of a coroutine's call stack, as a debugger shows it. It is
// plain data.
type Frame struct {
	// ID is the frame's id for Scopes, good until the program runs again. It is
	// positive, and the same frame has the same id every time it is listed in one
	// stop.
	ID FrameID

	// CoroutineID is the coroutine the frame belongs to and Index the frame's
	// position on its call stack from the innermost, which is 0.
	CoroutineID uint32
	Index       int

	// Name is the name of the frame as the user knows it: see frames_names.go. A
	// function is named by its name, a function literal <lambda>, the body of a
	// generator and the thunk of a defer by the function they are part of with
	// (iterator) or (defer) after it, and a native function by the name it is
	// exported under.
	Name string

	// Native says that the frame runs a native function, a function of Go: it has
	// no function, no instruction and no source position, and one scope, Arguments.
	Native bool

	// Fn is the Bag3l function the frame runs. For the body of a generator it is
	// the body, and for the thunk of a defer the thunk, which the compiler made: Name
	// is what the user knows them as. It is nil for a native frame.
	Fn *vm.Fn

	// IP is the frame's instruction pointer: for the innermost frame the
	// instruction about to execute, for any other the call instruction it is
	// running (the one before the instruction the call returns to), and -1 for a
	// native frame. Addr is the address of that instruction (spec 13.3), and 0 for
	// a native frame.
	IP   int
	Addr uint64

	// File, Line and Col are the source position that the position table gives the
	// instruction at IP. Col is the 1-based byte column of a statement start, and 0
	// for any other instruction, which the table gives a line only. An instruction
	// that the compiler synthesized has no position of its own, and takes the nearest
	// one of its function before it (ProgramIndex.PlaceOf), with no column. All three
	// are zero for a native frame, and for a frame that has no position at or before
	// its instruction, as the whole of the program's entry function.
	File      string
	Line, Col int
}

// inStop runs fn in the stop, which is how every exported method of the data view
// starts, and returns the error that says why it could not if the program is not
// stopped: always one that satisfies errors.Is(err, ErrNotStopped).
func (e *Engine) inStop(fn func()) error {
	err := e.WhileStopped(func(StopInfo) { fn() })
	return stoppedError(err)
}

// stoppedError turns the errors of WhileStopped that mean that the program is not
// stopped into one that matches ErrNotStopped, and also the original, so that a
// caller can tell why. Any other error (ErrReentrant, a panic of fn) is unchanged.
func stoppedError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, ErrNotStopped):
		return err
	case errors.Is(err, ErrNotStarted), errors.Is(err, ErrExited):
		return fmt.Errorf("%w (%w)", ErrNotStopped, err)
	}
	return err
}

// pageRange returns the part [lo, hi) of n items that a request for count items
// starting at start asks for. A start below 0 is 0 and one past the end is the end,
// so a page outside the collection is empty. A count of 0 or less asks for all of
// them. No page has more than MaxChildren items, whatever the count: the items of a
// page are built before anything can refuse the page for its size, and the count
// comes from a client.
func pageRange(start, count, n int) (lo, hi int) {
	lo = min(max(start, 0), n)
	if count <= 0 || count > MaxChildren {
		count = MaxChildren
	}
	if count > n-lo {
		return lo, n
	}
	return lo, lo + count
}

// Frames returns the frames of a coroutine's call stack from the innermost, in the
// page that start and count ask for (a count of 0 or less is all of them, and no
// page has more than MaxChildren), and the total number of frames the coroutine
// has, whatever the page. The coroutine is
// any one that is alive: the one that stopped, one that is blocked in a native
// function or one that is ready; for an idle stop the one that the stop reports is
// a blocked one. An id that is not a live coroutine is ErrNoSuchCoroutine.
//
// Frames are named as frames_names.go says, and carry their position from the
// position table. A frame that is not the innermost is at its call instruction, so
// its position is the line of the call. Asking again in the same stop gives the same
// FrameIDs. The cost of a frame grows with its depth, since the inspection API finds
// its registers by walking down from the innermost, so a page of a deep stack
// costs about its size times its depth; the VM's limit is 10,000 frames.
func (e *Engine) Frames(coroutineID uint32, start, count int) (frames []Frame, total int, err error) {
	var ferr error
	err = e.inStop(func() {
		frames, total, ferr = e.framesInStop(coroutineID, start, count)
	})
	if err != nil {
		return nil, 0, err
	}
	if ferr != nil {
		return nil, 0, ferr
	}
	return frames, total, nil
}

// framesInStop is Frames for code that is in a stop already.
func (e *Engine) framesInStop(coroutineID uint32, start, count int) ([]Frame, int, error) {
	co, err := e.coroutineInStop(coroutineID)
	if err != nil {
		return nil, 0, err
	}
	total := co.NumFrames()
	lo, hi := pageRange(start, count, total)

	frames := make([]Frame, 0, hi-lo)
	for i := lo; i < hi; i++ {
		df, err := co.Frame(i)
		if err != nil {
			return nil, 0, err
		}
		info, err := df.Info()
		if err != nil {
			return nil, 0, err
		}
		frames = append(frames, e.frameOf(coroutineID, info))
	}
	return frames, total, nil
}

// frameOf describes the frame that info describes, and gives it its id.
func (e *Engine) frameOf(coroutineID uint32, info vm.DebugFrameInfo) Frame {
	f := Frame{
		ID:          e.handles.Frame(frameRef{CoroutineID: coroutineID, Index: info.Index}),
		CoroutineID: coroutineID,
		Index:       info.Index,
		IP:          info.IP,
	}
	if info.Fn == nil {
		f.Native = true
		f.IP = -1
		f.Name = e.values.NativeName(info.Native)
		return f
	}

	f.Fn = info.Fn
	f.Name = e.values.FrameName(info.Fn)
	loc, ok := e.index.PlaceOf(info.Fn, info.IP)
	if ok {
		f.File, f.Line, f.Col = loc.File, loc.Line, loc.Col
	}
	addr, err := e.index.Addr(info.Fn, info.IP)
	if err == nil {
		f.Addr = addr
	}
	return f
}

// coroutineInStop returns the live coroutine with the id. It lists the coroutines,
// which the stop makes valid, and costs as much as there are of them.
func (e *Engine) coroutineInStop(id uint32) (vm.DebugCoroutine, error) {
	for _, co := range e.vm.DebugCoroutines() {
		if co.ID() == id {
			return co, nil
		}
	}
	return vm.DebugCoroutine{}, fmt.Errorf("%w: %d", ErrNoSuchCoroutine, id)
}

// frameInStop resolves a frame of a coroutine: the handle of the inspection API
// and its description. The frame must still be there, which it is for as long as
// the stop lasts that the reference was made in.
func (e *Engine) frameInStop(ref frameRef) (vm.DebugFrame, vm.DebugFrameInfo, error) {
	co, err := e.coroutineInStop(ref.CoroutineID)
	if err != nil {
		return vm.DebugFrame{}, vm.DebugFrameInfo{}, err
	}
	df, err := co.Frame(ref.Index)
	if err != nil {
		return vm.DebugFrame{}, vm.DebugFrameInfo{}, err
	}
	info, err := df.Info()
	if err != nil {
		return vm.DebugFrame{}, vm.DebugFrameInfo{}, err
	}
	return df, info, nil
}
