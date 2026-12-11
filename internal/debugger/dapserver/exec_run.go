package dapserver

import (
	"fmt"

	"github.com/dcaiafa/bag3l/internal/debugger"
	"github.com/dcaiafa/bag3l/internal/debugger/dapwire"
	"github.com/google/go-dap"
)

// This file is the requests that make the program run (specs/debugger.md sections 8
// and 13.3): continue, next, stepIn, stepOut and pause. They answer when the engine has
// committed to what they ask, not when it has happened: the program runs on, and what
// comes of it, the stop at the end of a step or the pause, is the stopped event that
// the server forwards from the engine. The server holds the events while a request is
// handled, so the response is always written before the continued and the stopped
// events that the request causes.
//
// They fail as the engine's methods do when the program is not in the state they
// need, and the dispatcher gives the failure the message that spec 13.3 fixes
// (errorDetail): "notStopped" for a program that runs, which is what every request that
// needs a stop says. pause is the one that is for a program that runs, and does nothing
// for one that is stopped already.

// resume answers continue: every coroutine goes on, which the response says whatever
// the thread of the request (the debugger stops and resumes all of them: spec 8). The
// threadId and singleThread of the request are not used: single-thread execution is a
// capability the debugger does not have.
func (g *execution) resume(rc *RequestContext, req *dap.ContinueRequest) (*dap.ContinueResponse, error) {
	err := engineDo(g, rc, g.eng.Continue)
	if err != nil {
		return nil, err
	}
	return &dap.ContinueResponse{Body: dap.ContinueResponseBody{AllThreadsContinued: true}}, nil
}

// next answers next: a step over in the coroutine of the request, the other coroutines
// running meanwhile (spec 8).
func (g *execution) next(rc *RequestContext, req *dap.NextRequest) (*dap.NextResponse, error) {
	err := g.step(rc, req.Arguments.ThreadId, req.Arguments.Granularity, g.eng.StepOver)
	if err != nil {
		return nil, err
	}
	return &dap.NextResponse{}, nil
}

// stepIn answers stepIn: a step into. The target of the request, which the debugger
// has no list of (it does not advertise it), is not used.
func (g *execution) stepIn(rc *RequestContext, req *dap.StepInRequest) (*dap.StepInResponse, error) {
	err := g.step(rc, req.Arguments.ThreadId, req.Arguments.Granularity, g.eng.StepInto)
	if err != nil {
		return nil, err
	}
	return &dap.StepInResponse{}, nil
}

// stepOut answers stepOut: a step out. A step out has no granularity, and the
// engine ignores the one it is given.
func (g *execution) stepOut(rc *RequestContext, req *dap.StepOutRequest) (*dap.StepOutResponse, error) {
	err := g.step(rc, req.Arguments.ThreadId, req.Arguments.Granularity, g.eng.StepOut)
	if err != nil {
		return nil, err
	}
	return &dap.StepOutResponse{}, nil
}

// step is the body of the three stepping requests: run starts the step of the engine
// for the coroutine of the thread, with the granularity of the request.
func (g *execution) step(
	rc *RequestContext,
	thread int,
	granularity dap.SteppingGranularity,
	run func(coroutine uint32, granularity debugger.StepGranularity) error,
) error {
	co, err := threadID(thread)
	if err != nil {
		return err
	}
	gran, err := stepGranularity(granularity)
	if err != nil {
		return err
	}
	err = engineDo(g, rc, func() error { return run(co, gran) })
	return engineFailure(err)
}

// stepGranularity returns the granularity of the engine that the one of a request
// names. DAP's default, which a request that names none has, is the statement.
func stepGranularity(g dap.SteppingGranularity) (debugger.StepGranularity, error) {
	switch g {
	case "", "statement":
		return debugger.GranularityStatement, nil
	case "line":
		return debugger.GranularityLine, nil
	case "instruction":
		return debugger.GranularityInstruction, nil
	}
	return 0, &RequestError{
		Message: "invalid request",
		ID:      dapwire.ErrIDInvalidRequest,
		Format:  fmt.Sprintf("unknown stepping granularity %q: it is statement, line or instruction", string(g)),
	}
}

// pause answers pause: the engine registers the request, and the program stops, with a
// stopped event of the reason "pause", when it next can: before the next instruction
// of the coroutine that runs, or at once if none does (spec 8). The threadId is not
// used: the program stops as a whole. A program that is stopped already says nothing.
//
// It is registered Immediate: it must reach the engine while a slow request, an
// evaluation of user code, is being handled, which is when it is wanted most.
func (g *execution) pause(rc *RequestContext, req *dap.PauseRequest) (*dap.PauseResponse, error) {
	err := engineDo(g, rc, g.eng.Pause)
	if err != nil {
		return nil, err
	}
	return &dap.PauseResponse{}, nil
}
