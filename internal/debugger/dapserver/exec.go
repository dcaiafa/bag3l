package dapserver

import (
	"errors"
	"sync"

	"github.com/dcaiafa/bag3l/internal/debugger"
)

// RegisterExecution registers the requests that run the program and look into it
// (specs/debugger.md section 13.3), and what goes with them: the breakpoints
// (setBreakpoints, setFunctionBreakpoints, setInstructionBreakpoints), the error filters
// and what a stop at an error tells (setExceptionBreakpoints, exceptionInfo), the data
// breakpoints (dataBreakpointInfo, setDataBreakpoints: exec_data.go), the coroutines
// (threads), the stack and the variables (stackTrace, scopes, variables, setVariable), the
// evaluation of expressions (evaluate, setExpression, completions: the files eval*.go) and
// the execution (continue, next, stepIn, stepOut, pause). Each request is a thin map of one
// engine operation onto DAP, in the files of this group, whose comments have the rules of
// each.
//
// The registration also has the group's part of the life of a client:
//
//   - a client that detaches cleanly (disconnect without terminateDebuggee) has every
//     breakpoint removed before the program goes on, so that it does not stop at one
//     with nobody to resume it (spec 5), the data breakpoints and the table of their dataIds
//     with them. A client that is lost has none of that done: the breakpoints stay, and the
//     next client takes them over;
//   - the group keeps its own record of the coroutines, from the engine's events (see
//     Server.OnEngineEvent), which is what threads answers from while the program
//     runs, and the output event with the error that a coroutine ended with; and tells the
//     client of a watchpoint that the engine removed, with a breakpoint event. Call
//     RegisterExecution before the program runs, or the record misses the coroutines
//     that started before.
//
// Positions are the client's. Lines and columns count as its initialize request said,
// and a column is in UTF-16 code units, and not the bytes of the position table (see
// exec_columns.go), which needs the text of the sources: the compiler keeps it when the
// debugger is on.
//
// Every request that waits on the engine returns when the context of the request is
// done (engineCall): a disconnect waits for the handler that runs.
//
// The breakpoint event is sent only to say that a watchpoint was removed: nothing binds
// late, so the binding of no other breakpoint changes.
//
// It fails if a request it registers is registered already, or is one the server
// handles itself.
func RegisterExecution(srv *Server, eng *debugger.Engine) error {
	if srv == nil {
		return errors.New("dapserver: RegisterExecution: no server")
	}
	if eng == nil {
		return errors.New("dapserver: RegisterExecution: no engine")
	}
	return newExecution(srv, eng).Register()
}

// execution is the handler group of RegisterExecution.
type execution struct {
	srv *Server
	eng *debugger.Engine

	// sources has the files of the program, and cols converts positions with their
	// text. They are made once, since the program does not change.
	sources *sourceTable
	cols    *sourceLines

	// record is the group's own record of the coroutines that are alive.
	record *threadRecord

	// data is the table of the dataIds that dataBreakpointInfo gave out.
	data *dataTable

	// inflight counts the calls of the engine that handlers have started and that are
	// still running, which includes the ones that a handler gave up on (engineCall).
	inflight sync.WaitGroup
}

func newExecution(srv *Server, eng *debugger.Engine) *execution {
	src := newSourceTable(eng)
	return &execution{
		srv:     srv,
		eng:     eng,
		sources: src,
		cols:    newSourceLines(src.Text),
		record:  newThreadRecord(),
		data:    newDataTable(),
	}
}

// Register registers the group's requests, its observer of the engine's events and its
// hook for a client that detaches.
func (g *execution) Register() error {
	s := g.srv
	err := errors.Join(
		Register(s, "setBreakpoints", g.setBreakpoints),
		Register(s, "setFunctionBreakpoints", g.setFunctionBreakpoints),
		Register(s, "setInstructionBreakpoints", g.setInstructionBreakpoints),
		Register(s, "setExceptionBreakpoints", g.setExceptionBreakpoints),
		Register(s, "exceptionInfo", g.exceptionInfo),
		Register(s, "dataBreakpointInfo", g.dataBreakpointInfo, DoNotHoldEvents()),
		Register(s, "setDataBreakpoints", g.setDataBreakpoints),
		Register(s, "threads", g.threads),
		Register(s, "stackTrace", g.stackTrace),
		Register(s, "scopes", g.scopes),
		Register(s, "variables", g.variables),
		Register(s, "setVariable", g.setVariable, DoNotHoldEvents()),
		Register(s, "evaluate", g.evaluate, DoNotHoldEvents()),
		Register(s, "setExpression", g.setExpression, DoNotHoldEvents()),
		Register(s, "completions", g.completions, DoNotHoldEvents()),
		Register(s, "continue", g.resume),
		Register(s, "next", g.next),
		Register(s, "stepIn", g.stepIn),
		Register(s, "stepOut", g.stepOut),
		Register(s, "pause", g.pause, Immediate()),
	)
	if err != nil {
		return err
	}
	s.OnEngineEvent(g.onEngineEvent)
	s.OnDetach(g.onDetach)
	return nil
}
