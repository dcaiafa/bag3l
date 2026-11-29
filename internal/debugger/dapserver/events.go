package dapserver

import (
	"errors"
	"sync"

	"github.com/dcaiafa/bag3l/internal/debugger"
	"github.com/dcaiafa/bag3l/internal/debugger/dapwire"
	"github.com/google/go-dap"
)

// ErrSinkAttached is returned when an EventSink is given to a second server.
var ErrSinkAttached = errors.New("dapserver: the event sink is attached already")

// EventSink connects an engine to a server that does not exist yet. The engine
// takes its event handler when it is created (debugger.Config.OnEvent), and the
// server takes the engine when it is created, so each needs the other first. The
// embedder breaks the circle with a sink: it gives sink.Handle to the engine, and
// the sink to the server, which attaches to it.
//
//	sink := dapserver.NewEventSink()
//	eng, err := debugger.New(debugger.Config{
//		VM: m, Program: prog, WaitForStart: true, OnEvent: sink.Handle,
//	})
//	if err != nil { ... }
//	srv, err := dapserver.New(dapserver.Config{Engine: eng, Events: sink, Addr: addr, ...})
//	if err != nil { ... }
//	go m.Run(nil)
//	err = srv.Start()
//
// The events that the engine delivers before the server attaches (the engine
// starts delivering when the VM runs, which is normally after New) are kept, and
// handed to the server, in order, when it attaches: none is lost, so the server's
// picture of the program is complete from the first event. Events are delivered
// one at a time, as the engine does.
type EventSink struct {
	mu       sync.Mutex
	attached bool
	target   func(debugger.Event)
	pending  []debugger.Event
}

// NewEventSink returns a sink with no server attached.
func NewEventSink() *EventSink {
	return &EventSink{}
}

// Handle is the engine's OnEvent. It is called from the engine's event goroutine,
// one event at a time.
func (k *EventSink) Handle(ev debugger.Event) {
	k.mu.Lock()
	target := k.target
	if target == nil {
		// Nobody to deliver to yet, or the events that were kept are being
		// delivered: this one goes after them.
		k.pending = append(k.pending, ev)
		k.mu.Unlock()
		return
	}
	k.mu.Unlock()
	target(ev)
}

// Attach makes target receive the events. It is what a server calls from New. The
// events kept so far are delivered before it returns, in order, and so is any
// event that arrives meanwhile: the events never overtake each other. It fails
// with ErrSinkAttached if a target was attached already.
func (k *EventSink) Attach(target func(debugger.Event)) error {
	if target == nil {
		return errors.New("dapserver: no event target")
	}
	k.mu.Lock()
	if k.attached {
		k.mu.Unlock()
		return ErrSinkAttached
	}
	k.attached = true
	for {
		if len(k.pending) == 0 {
			k.target = target
			k.mu.Unlock()
			return nil
		}
		batch := k.pending
		k.pending = nil
		k.mu.Unlock()
		for _, ev := range batch {
			target(ev)
		}
		k.mu.Lock()
	}
}

// translateEvent returns the DAP event for an engine event (spec 13.4), and false
// for an engine event that has none. A stop stops every thread: the engine is
// all-stop. A stop at an error has the kind of the error as its description and its
// message as its text (exec_exception.go), and a stop at data breakpoints what changed
// (exec_data.go).
func translateEvent(ev debugger.Event) (dap.EventMessage, bool) {
	switch ev := ev.(type) {
	case debugger.Stopped:
		body := dap.StoppedEventBody{
			Reason:            ev.Reason.String(),
			ThreadId:          int(ev.CoroutineID),
			AllThreadsStopped: true,
			HitBreakpointIds:  hitBreakpointIDs(ev.HitBreakpointIDs),
		}
		if ev.Error != nil {
			body.Description = exceptionKind(ev.Error)
			body.Text = exceptionText(ev.Error.Message)
		}
		if len(ev.Data) > 0 {
			body.Description, body.Text = dataStopText(ev.Data)
		}
		return &dap.StoppedEvent{Event: dapwire.EventHeader("stopped"), Body: body}, true
	case debugger.Continued:
		return &dap.ContinuedEvent{
			Event: dapwire.EventHeader("continued"),
			Body: dap.ContinuedEventBody{
				ThreadId:            int(ev.CoroutineID),
				AllThreadsContinued: true,
			},
		}, true
	case debugger.CoroutineStarted:
		return threadEvent("started", ev.ID), true
	case debugger.CoroutineExited:
		return threadEvent("exited", ev.ID), true
	case debugger.Exited:
		return exitedEvent(ev.Err), true
	case debugger.Terminated:
		return terminatedEvent(), true
	default:
		return nil, false
	}
}

// hitBreakpointIDs is the hitBreakpointIds of a stopped event: the ids of the
// breakpoints that caused the stop, in the form DAP has them. It is nil, which the
// event leaves out, for a stop that no breakpoint caused.
func hitBreakpointIDs(ids []debugger.BreakpointID) []int {
	if len(ids) == 0 {
		return nil
	}
	out := make([]int, len(ids))
	for i, id := range ids {
		out[i] = int(id)
	}
	return out
}

func threadEvent(reason string, id uint32) dap.EventMessage {
	return &dap.ThreadEvent{
		Event: dapwire.EventHeader("thread"),
		Body:  dap.ThreadEventBody{Reason: reason, ThreadId: int(id)},
	}
}

func exitedEvent(err error) dap.EventMessage {
	return &dap.ExitedEvent{
		Event: dapwire.EventHeader("exited"),
		Body:  dap.ExitedEventBody{ExitCode: exitCode(err)},
	}
}

func terminatedEvent() dap.EventMessage {
	return &dap.TerminatedEvent{Event: dapwire.EventHeader("terminated")}
}

// exitCode is the exit code reported in the exited event for the error that
// VM.Run returned: 0 when the program ended normally and 1 when it ended with an
// error, whatever the error, which is what the bag3l command does (it exits 1
// when Run returns an error). Termination by the debugger is an error like the
// others. The command-line task, which knows what the process will really exit
// with, may refine it.
func exitCode(err error) int {
	if err == nil {
		return 0
	}
	return 1
}

// engineMirror is the server's picture of the program as the engine's events
// tell it, in the order they were delivered: whether it is stopped, and whether
// it has exited. A client that attaches later is brought up to date from it. It
// is not safe for concurrent use: the hub's lock guards it.
type engineMirror struct {
	stop       *debugger.StopInfo
	exited     bool
	exitCode   int
	terminated bool
}

// Apply records the effect of ev.
func (m *engineMirror) Apply(ev debugger.Event) {
	switch ev := ev.(type) {
	case debugger.Stopped:
		info := ev.Info()
		m.stop = &info
	case debugger.Continued:
		m.stop = nil
	case debugger.Exited:
		m.stop = nil
		m.exited = true
		m.exitCode = exitCode(ev.Err)
	case debugger.Terminated:
		m.terminated = true
	}
}

// Sync returns the events that bring a client that has seen none up to date: the
// stop the program is in, or, once it has exited, the exit and the end of the
// session. It returns nothing for a program that runs.
func (m *engineMirror) Sync() []dap.EventMessage {
	var events []dap.EventMessage
	switch {
	case m.exited:
		events = append(events, &dap.ExitedEvent{
			Event: dapwire.EventHeader("exited"),
			Body:  dap.ExitedEventBody{ExitCode: m.exitCode},
		})
		if m.terminated {
			events = append(events, terminatedEvent())
		}
	case m.stop != nil:
		ev, _ := translateEvent(debugger.Stopped(*m.stop))
		events = append(events, ev)
	}
	return events
}

// Terminated reports whether the end of the program's session has been seen.
func (m *engineMirror) Terminated() bool { return m.terminated }
