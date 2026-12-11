package dapserver

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"sync"

	"github.com/dcaiafa/bag3l/internal/debugger"
	"github.com/dcaiafa/bag3l/internal/debugger/dapwire"
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/google/go-dap"
)

// This file is the threads of the client, which are the coroutines of the program
// (specs/debugger.md section 12.1): the threads request, and the record of the
// coroutines that it answers from while the program runs.
//
// The engine can list the coroutines only at a stop (Engine.Coroutines), and a client
// asks for the threads whenever it likes, the program running too. So the group keeps
// a record of its own, fed by the engine's events (the thread events that the client
// is sent are the same events): a coroutine is in it from its start event to its exit
// event. At a stop the engine's list is the truth, and the request is answered from
// it, with the names it gives.

// threadRecord is the server's own record of the coroutines of the program that are
// alive: a coroutine is in it from the CoroutineStarted event to the CoroutineExited
// event. It also keeps the names that the engine has given the coroutines at stops,
// which are the only place a name with the entry function of the coroutine comes from
// (the events carry the id alone). It is safe for concurrent use. Create it with
// newThreadRecord.
type threadRecord struct {
	mu    sync.Mutex
	live  map[uint32]struct{}
	names map[uint32]string
}

func newThreadRecord() *threadRecord {
	return &threadRecord{
		live:  make(map[uint32]struct{}),
		names: make(map[uint32]string),
	}
}

// threadInfo is a coroutine as the record has it.
type threadInfo struct {
	ID   uint32
	Name string
}

// Started records that the coroutine started.
func (r *threadRecord) Started(id uint32) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.live[id] = struct{}{}
}

// Exited records that the coroutine has exited, and returns the name it is known
// by: the one the engine gave it at a stop, if there was one, or main for the main
// coroutine and "co <id>" for any other.
func (r *threadRecord) Exited(id uint32) string {
	r.mu.Lock()
	defer r.mu.Unlock()
	name := r.nameLocked(id)
	delete(r.live, id)
	delete(r.names, id)
	return name
}

// List returns the coroutines that are alive, by id.
func (r *threadRecord) List() []threadInfo {
	r.mu.Lock()
	defer r.mu.Unlock()
	list := make([]threadInfo, 0, len(r.live))
	for id := range r.live {
		list = append(list, threadInfo{ID: id, Name: r.nameLocked(id)})
	}
	slices.SortFunc(list, func(a, b threadInfo) int { return cmp.Compare(a.ID, b.ID) })
	return list
}

// Learn takes in the names that the engine gave the coroutines in a list it made at
// a stop, for the coroutines that are in the record. It neither adds a coroutine to
// the record nor takes one away: that is for the events, which are in order, and the
// list may be older than an event that the record has seen (a coroutine that exited
// after the stop that the list was made in, and that it would bring back).
func (r *threadRecord) Learn(list []debugger.Coroutine) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, c := range list {
		_, alive := r.live[c.ID]
		if alive {
			r.names[c.ID] = c.Name
		}
	}
}

// nameLocked returns the name of a coroutine. r.mu must be held.
func (r *threadRecord) nameLocked(id uint32) string {
	name, ok := r.names[id]
	switch {
	case ok:
		return name
	case id == 1:
		return "main"
	default:
		return fmt.Sprintf("co %d", id)
	}
}

// threads answers the threads request. At a stop it is the engine's list of the live
// coroutines, with the names that has: "main", and "co <id>: <entry function>". At any
// other time, the program running, not started or exited, it is the record's, which
// knows the coroutines by their ids and, for the ones it has seen at a stop, their
// names; the others are "co <id>". A program that has exited has no threads.
func (g *execution) threads(rc *RequestContext, req *dap.ThreadsRequest) (*dap.ThreadsResponse, error) {
	var list []threadInfo
	_, stopped := g.eng.CurrentStop()
	if stopped {
		live, err := engineCall(g, rc, g.eng.Coroutines)
		switch {
		case err == nil:
			g.record.Learn(live)
			list = make([]threadInfo, len(live))
			for i, c := range live {
				list[i] = threadInfo{ID: c.ID, Name: c.Name}
			}
		case errors.Is(err, debugger.ErrNotStopped):
			// The program was resumed since the look: what it is doing now is not for the
			// engine to say.
		default:
			return nil, err
		}
	}
	if list == nil {
		list = g.record.List()
	}

	threads := make([]dap.Thread, len(list))
	for i, t := range list {
		threads[i] = dap.Thread{Id: int(t.ID), Name: t.Name}
	}
	return &dap.ThreadsResponse{Body: dap.ThreadsResponseBody{Threads: threads}}, nil
}

// onEngineEvent is the group's observer of the engine's events (Server.OnEngineEvent):
// it keeps the record of the coroutines, tells the client why a coroutine ended
// with an error, and tells it of a watchpoint that the engine removed.
//
// The thread event has no field for the error (DAP has none), so an output event of
// the console category, which names the coroutine and gives the error's message, is
// sent besides it. It goes before the thread event, since the observer is called
// before the event is forwarded. An exit that the debugger caused by terminating the
// program is not an error to tell: every coroutine ends that way, and the client asked
// for it.
func (g *execution) onEngineEvent(ev debugger.Event) {
	switch ev := ev.(type) {
	case debugger.WatchpointRemoved:
		g.watchpointRemoved(ev)
	case debugger.CoroutineStarted:
		g.record.Started(ev.ID)
	case debugger.CoroutineExited:
		name := g.record.Exited(ev.ID)
		if ev.Err == nil || errors.Is(ev.Err, debugger.ErrTerminated) {
			return
		}
		g.srv.SendEvent(&dap.OutputEvent{
			Event: dapwire.EventHeader("output"),
			Body: dap.OutputEventBody{
				Category: "console",
				Output:   fmt.Sprintf("coroutine %q ended with an error: %s\n", name, coroutineError(ev.Err)),
			},
		})
	}
}

// coroutineError returns the message of the error a coroutine ended with: the error of
// the program without the stack of the place it was raised, which the error's text
// has after the message.
func coroutineError(err error) string {
	var rerr *vm.RuntimeError
	if errors.As(err, &rerr) {
		return rerr.Message()
	}
	return err.Error()
}
