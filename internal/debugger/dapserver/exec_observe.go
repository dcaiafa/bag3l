package dapserver

import (
	"runtime/debug"
	"slices"

	"github.com/dcaiafa/bag3l/internal/debugger"
)

// OnEngineEvent registers f to be called with every event of the engine, in the order
// the engine delivers them, whether or not a client is attached. It is how a handler
// group keeps a record that follows the program (the coroutines that are alive) and
// does not depend on a client having been there to see it. f is called on the engine's
// event goroutine, one event at a time, after the server has noted the event and
// before it forwards it to the client, so that whatever the client does on being told
// finds the record up to date. An event that f sends with Server.SendEvent is
// therefore written before the one that caused it.
//
// f sees only the events that come after it is registered, so it is registered
// before the program runs, with the rest of a group's registration. It must not
// block, which would hold up the engine's events, and it must not call Engine.Wait
// (the engine's other methods are fine, as they are for the event handler of the
// engine). A panic in f is logged and does not keep the event from the client, or the
// other functions from seeing it. The functions are called in the order they were
// registered.
func (s *Server) OnEngineEvent(f func(debugger.Event)) { s.hub.AddObserver(f) }

// logf reports an internal error that cannot be returned to anyone, to Config.Logf.
func (s *Server) logf(format string, args ...any) { s.hub.Logf(format, args...) }

// AddObserver registers f: see Server.OnEngineEvent.
func (h *hub) AddObserver(f func(debugger.Event)) {
	if f == nil {
		return
	}
	h.mu.Lock()
	h.observers = append(slices.Clone(h.observers), f)
	h.mu.Unlock()
}

// observe calls the observers with ev. It is called with no lock held.
func (h *hub) observe(ev debugger.Event) {
	h.mu.Lock()
	observers := h.observers
	h.mu.Unlock()

	for _, f := range observers {
		func() {
			defer func() {
				r := recover()
				if r != nil {
					h.logf("dapserver: an observer of the engine's events panicked on %v: %v\n%s", ev, r, debug.Stack())
				}
			}()
			f(ev)
		}()
	}
}
