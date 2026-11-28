package dapserver

import (
	"errors"
	"fmt"
	"math"
	"runtime/debug"
	"strings"

	"github.com/dcaiafa/bag3l/internal/debugger"
	"github.com/dcaiafa/bag3l/internal/debugger/dapwire"
)

// engineCall runs f, a call of the engine that can wait for the program (a
// safepoint, a stop, a resume), and returns what f returns, or, if the context of the
// request is done first, returns its error at once. A handler that waits on the
// engine must be able to return when its session ends (RequestContext.Context): a
// disconnect waits for the handler that runs, and the engine's methods take no
// context of their own.
//
// f is run on a goroutine of its own, and goes on after the handler has given up. A
// call that was given up is not undone, and may change something that the hook for a
// client that detaches is about to remove (a breakpoint that it sets), so the hook
// waits for every call that is still running before it does: execution.inflight
// counts them. A call that finds the context done already is not made.
//
// A panic in f is not left to end the process, as one on a goroutine of the
// engine's own would: it is logged, with its stack, and answered as an internal
// error, as the dispatcher does for a handler that panics.
func engineCall[T any](g *execution, rc *RequestContext, f func() (T, error)) (T, error) {
	var zero T
	err := rc.Context().Err()
	if err != nil {
		return zero, err
	}

	type result struct {
		val T
		err error
	}
	done := make(chan result, 1)
	g.inflight.Go(func() {
		var res result
		defer func() {
			p := recover()
			if p != nil {
				g.srv.logf("dapserver: a call of the engine for %q panicked: %v\n%s", rc.Command(), p, debug.Stack())
				res = result{err: &RequestError{
					Message:  "internal error",
					ID:       dapwire.ErrIDInternal,
					Format:   fmt.Sprintf("internal error in %s: %v", rc.Command(), p),
					ShowUser: true,
				}}
			}
			done <- res
		}()
		res.val, res.err = f()
	})

	select {
	case res := <-done:
		return res.val, res.err
	case <-rc.Context().Done():
		return zero, rc.Context().Err()
	}
}

// engineDo is engineCall for a call that returns only an error.
func engineDo(g *execution, rc *RequestContext, f func() error) error {
	_, err := engineCall(g, rc, func() (struct{}, error) { return struct{}{}, f() })
	return err
}

// engineFailure turns the errors of the engine's data view that a client can cause
// into the error response that says what it did wrong, with the short message and
// the text of a request error. The errors of a program that is not in the state the
// request needs (debugger.ErrNotStopped and the others) are left as they are: the
// dispatcher gives them the messages that spec 13.3 fixes (errorDetail). A stale
// or invalid reference is not shown to the user: a client that asks about a frame or a
// variable after the program has run again is a race that it handles itself.
func engineFailure(err error) error {
	switch {
	case errors.Is(err, debugger.ErrNoSuchCoroutine):
		return &RequestError{
			Message: "unknown thread",
			Format:  "there is no thread with that id: it has exited, or it never existed",
		}
	case errors.Is(err, debugger.ErrStaleHandle):
		return &RequestError{
			Message: "stale reference",
			Format:  "the reference is from before the program last ran: ask again",
		}
	case errors.Is(err, debugger.ErrInvalidHandle):
		return &RequestError{
			Message: "invalid reference",
			Format:  "the reference was not given out by a stack trace, scopes or variables request",
		}
	}
	return err
}

// variableError is engineFailure for the assignment of a variable, whose refusals
// are for the user to read: the variable is read-only, there is none of that name,
// or the container does not take the value.
func variableError(err error) error {
	switch {
	case errors.Is(err, debugger.ErrNoSuchChild),
		errors.Is(err, debugger.ErrReadOnly),
		errors.Is(err, debugger.ErrNotAssignable):
		text := strings.ReplaceAll(err.Error(), "debugger: ", "")
		return &RequestError{Message: shortMessage(text), Format: text, ShowUser: true}
	}
	return engineFailure(err)
}

// threadID converts the threadId of a request to the id of a coroutine. DAP ids are
// positive: any other is a thread that does not exist.
func threadID(id int) (uint32, error) {
	if id < 1 || uint64(id) > math.MaxUint32 {
		return 0, engineFailure(debugger.ErrNoSuchCoroutine)
	}
	return uint32(id), nil
}
