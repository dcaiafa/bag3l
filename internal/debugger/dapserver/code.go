package dapserver

import (
	"context"
	"errors"
	"fmt"

	"github.com/dcaiafa/bag3l/internal/debugger"
	"github.com/dcaiafa/bag3l/internal/debugger/dapwire"
)

// This file is the handler group of the code and source requests (spec 13.3 and
// 13.5), which answer from the program as it was compiled and from the tables the
// compiler recorded, not from a stop:
//
//   - breakpointLocations (code_locations.go): the statement starts in a range;
//   - disassemble (code_disassemble.go);
//   - source and loadedSources (code_sources.go);
//   - bag3l/coroutines, bag3l/functions, bag3l/functionAt and bag3l/packages
//     (code_custom.go).
//
// They work at any time, whatever the state of the program (disassemble stops the
// program for an instant when it runs, as the breakpoint requests do), except
// bag3l/coroutines, which lists what only a stopped program can say and answers
// "notStopped" otherwise. Positions go through code_columns.go.
//
// The output forwarding of spec 13.1 is another piece (code_output.go): it has to be
// put around the VM's writers before the VM runs, which a handler cannot do.

// maxDisassembleCount is the most instructions that one disassemble request gets.
// A count is client controlled, and a response has to stay under the frame limit.
const maxDisassembleCount = 4096

// codeGroup is what the handlers of the group share. It is never changed after
// RegisterCode: the program it describes does not change either.
type codeGroup struct {
	eng     *debugger.Engine
	ix      *debugger.ProgramIndex
	sources *sourceTable
	cols    *sourceLines
}

// RegisterCode registers the handlers of the code, source and custom requests
// listed above, on srv, for the program of eng. It is called before the server
// starts, and fails if one of the commands has a handler already.
func RegisterCode(srv *Server, eng *debugger.Engine) error {
	if srv == nil || eng == nil {
		return errors.New("dapserver: RegisterCode needs a server and an engine")
	}
	sources := newSourceTable(eng)
	g := &codeGroup{eng: eng, ix: eng.Index(), sources: sources, cols: newSourceLines(sources.Text)}

	registrations := []func() error{
		func() error { return Register(srv, "breakpointLocations", g.breakpointLocations) },
		func() error { return Register(srv, "disassemble", g.disassemble) },
		func() error { return Register(srv, "source", g.source) },
		func() error { return Register(srv, "loadedSources", g.loadedSources) },
		func() error { return Register(srv, dapwire.CmdCoroutines, g.coroutines) },
		func() error { return Register(srv, dapwire.CmdFunctions, g.functions) },
		func() error { return Register(srv, dapwire.CmdFunctionAt, g.functionAt) },
		func() error { return Register(srv, dapwire.CmdPackages, g.packages) },
	}
	for _, register := range registrations {
		err := register()
		if err != nil {
			return err
		}
	}
	return nil
}

// requestError is the error of a request that cannot be answered as it was asked,
// for what is wrong with it (an argument, a name that is not there). The client
// asks these questions on its own account, so it is not told to show the error to
// the user.
func requestError(format string, args ...any) error {
	text := fmt.Sprintf(format, args...)
	return &RequestError{Message: shortMessage(text), Format: text}
}

// lookupError is the error response for an error of a lookup in the index (a file
// or a function that is not there, an address that is not one): requestError, unless
// err is one already.
func lookupError(err error) error {
	var reqErr *RequestError
	if errors.As(err, &reqErr) {
		return err
	}
	return requestError("%v", err)
}

// atSafepoint is Engine.AtSafepoint for a handler: it gives up waiting when the
// session ends, which a handler has to (see RequestContext.Context), and which the
// engine's call cannot do: the program may be in a native function for a long time
// before it reaches a stop. fn then still runs when the stop comes, after the
// handler has returned, so it must touch nothing the handler uses by then.
func (g *codeGroup) atSafepoint(ctx context.Context, fn func()) error {
	done := make(chan error, 1)
	go func() { done <- g.eng.AtSafepoint(fn) }()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}
