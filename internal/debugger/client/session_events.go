package client

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"

	"github.com/dcaiafa/bag3l/internal/debugger/dapwire"
	"github.com/google/go-dap"
)

// This file is what the session makes of the events of the debuggee, which it takes in
// order on one goroutine, and the selection of a stop.

// run takes the events of conn until the connection ends, and reports the end.
func (s *Session) run(conn *Conn) {
	for ev := range conn.Events() {
		s.handle(conn, ev)
	}
	s.ended(conn)
}

func (s *Session) handle(conn *Conn, ev dap.EventMessage) {
	switch ev := ev.(type) {
	case *dap.StoppedEvent:
		s.stopped(conn, ev.Body)
	case *dap.ContinuedEvent:
		s.resume(0)
	case *dap.ExitedEvent:
		s.exited(ev.Body.ExitCode)
	case *dap.ThreadEvent:
		s.thread(ev.Body)
	case *dap.OutputEvent:
		category := ev.Body.Category
		if category == "" {
			category = "console" // DAP's default.
		}
		s.mu.Lock()
		s.notify(Output{Category: category, Text: ev.Body.Output})
		s.mu.Unlock()
	}
}

// setState changes the run state, and tells the subscribers. s.mu must be held.
func (s *Session) setState(st RunState) {
	s.state = st
	s.notify(StateChanged{State: st.clone()})
}

// leaveStop drops what a stop showed, which the program running makes out of date: the
// selection, the stack and what the coroutines were doing. s.mu must be held.
func (s *Session) leaveStop() {
	s.selection, s.stack, s.chosen = Selection{}, Stack{}, false
	for i := range s.coroutines {
		c := &s.coroutines[i]
		c.State, c.BlockedIn, c.Top = "", "", nil
	}
}

// stopped is the event of a stop. The program is stopped from now on, and the session
// fetches what the stop shows: the coroutines, and the stack of the one that stopped,
// of which it selects the top frame of Bag3l code (spec 14). The two requests go
// together; if the program runs before they are answered, or the user selects something
// meanwhile, the answers do not overwrite that.
func (s *Session) stopped(conn *Conn, b dap.StoppedEventBody) {
	s.mu.Lock()
	s.gen++
	gen := s.gen
	s.leaveStop()
	stop := StopInfo{
		Reason:      b.Reason,
		Description: b.Description,
		Text:        b.Text,
		CoroutineID: b.ThreadId,
		Breakpoints: s.countHits(b.HitBreakpointIds),
	}
	s.setState(RunState{Kind: StateStopped, Stop: stop})
	s.mu.Unlock()

	var (
		list    []dapwire.CoroutineInfo
		page    dap.StackTraceResponseBody
		listErr error
		pageErr error
		wg      sync.WaitGroup
	)
	wg.Go(func() { list, listErr = conn.Coroutines(context.Background()) })
	wg.Go(func() {
		page, pageErr = conn.StackTrace(context.Background(), dap.StackTraceArguments{ThreadId: b.ThreadId})
	})
	wg.Wait()

	failed := errors.Join(listErr, pageErr)
	if errors.Is(failed, ErrNotStopped) || conn.Err() != nil {
		return // The program has run on, or the connection has ended: the events say so next.
	}
	s.applyIfCurrent(gen, func() {
		if listErr == nil {
			s.coroutines = coroutinesOf(list)
		}
		if pageErr == nil && !s.chosen {
			s.selectLocked(b.ThreadId, page)
		}
		s.notify(Stopped{Stop: stop.clone(), Err: failed})
	})
}

// countHits counts a hit for each breakpoint that the debuggee names, and returns
// their ids. s.mu must be held.
func (s *Session) countHits(serverIDs []int) []int {
	var ids []int
	for i := range s.bps {
		b := &s.bps[i]
		if b.serverID != 0 && slices.Contains(serverIDs, b.serverID) {
			b.Hits++
			ids = append(ids, b.ID)
		}
	}
	return ids
}

// resume ends the stop that the program is in: it runs now, and what the stop showed is
// gone. It does nothing if the program is not stopped or, when gen is not 0, if it is
// not in the stop of that generation, which is to say that the events have told of the
// resume already, and of what followed.
func (s *Session) resume(gen uint64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state.Kind != StateStopped || (gen != 0 && gen != s.gen) {
		return
	}
	s.gen++
	s.leaveStop()
	s.setState(RunState{Kind: StateRunning})
}

// exited is the event of the end of the program.
func (s *Session) exited(code int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.gen++
	s.leaveStop()
	s.coroutines = nil
	s.setState(RunState{Kind: StateExited, ExitCode: code})
}

// thread is the event of the start or the end of a coroutine, which keeps the list of
// the last stop right until the next stop makes it again.
func (s *Session) thread(b dap.ThreadEventBody) {
	s.mu.Lock()
	defer s.mu.Unlock()
	i := slices.IndexFunc(s.coroutines, func(c Coroutine) bool { return c.ID == b.ThreadId })
	switch b.Reason {
	case "started":
		if i < 0 {
			name := fmt.Sprintf("co %d", b.ThreadId)
			if b.ThreadId == 1 {
				name = "main"
			}
			s.coroutines = append(s.coroutines, Coroutine{ID: b.ThreadId, Name: name})
		}
		s.notify(CoroutineStarted{ID: b.ThreadId})
	case "exited":
		if i >= 0 {
			s.coroutines[i].Exited = true
		}
		s.notify(CoroutineExited{ID: b.ThreadId})
	}
}

// ended is the end of the connection. The session is disconnected, and keeps what it
// knows, which a front end may go on showing. A program that had exited, and an end that
// is the expected one after it, leave the state as the exit.
func (s *Session) ended(conn *Conn) {
	err := conn.Err()
	if err == nil {
		err = ErrClosed
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state.Kind != StateExited || !errors.Is(err, ErrClosed) {
		s.gen++
		s.setState(RunState{Kind: StateDisconnected, Err: err})
	}
	s.notify(Disconnected{Err: err})
}

// selectLocked selects the stack of a coroutine, and its top frame of Bag3l code. s.mu
// must be held.
func (s *Session) selectLocked(coroutine int, page dap.StackTraceResponseBody) {
	s.stack = Stack{Coroutine: coroutine, Frames: page.StackFrames, Total: max(page.TotalFrames, len(page.StackFrames))}
	s.selection = Selection{Coroutine: coroutine, Frame: topBag3lFrame(page.StackFrames)}
	s.notify(SelectionChanged{Selection: s.selection})
}

// Coroutines returns the coroutines: the list of the last stop, as the thread events
// have changed it since. It is empty before the first stop.
func (s *Session) Coroutines() []Coroutine {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := slices.Clone(s.coroutines)
	for i := range out {
		if out[i].Top != nil {
			top := cloneFrame(*out[i].Top)
			out[i].Top = &top
		}
	}
	return out
}

// Selection returns the selected coroutine and frame. It is empty while the program is
// not stopped, and until the stop has been fetched (see Stopped).
func (s *Session) Selection() Selection {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.selection
}

// Stack returns the call stack of the selected coroutine.
func (s *Session) Stack() Stack {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := s.stack
	st.Frames = cloneFrames(st.Frames)
	return st
}

// SelectedFrame returns the selected frame, if there is one.
func (s *Session) SelectedFrame() (dap.StackFrame, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.selection.Frame >= len(s.stack.Frames) {
		return dap.StackFrame{}, false
	}
	return cloneFrame(s.stack.Frames[s.selection.Frame]), true
}

// SelectCoroutine selects a coroutine: it fetches its stack, and selects its top frame of
// Bag3l code. The commands that need a frame use the selection (spec 14), and the step
// operations step this coroutine; selecting it does not change which one runs next
// (spec 12.1). The program has to be stopped and the stop fetched (see Stopped). If the
// program runs before the stack is back the error is ErrStale, and nothing changes.
func (s *Session) SelectCoroutine(ctx context.Context, id int) error {
	ref, err := s.needStop("coroutine")
	if err != nil {
		return err
	}
	s.mu.Lock()
	known := slices.ContainsFunc(s.coroutines, func(c Coroutine) bool { return c.ID == id })
	s.mu.Unlock()
	if !known {
		return fmt.Errorf("%w: %d", ErrNoSuchCoroutine, id)
	}
	page, err := ref.conn.StackTrace(ctx, dap.StackTraceArguments{ThreadId: id})
	if err != nil {
		return err
	}
	applied := s.applyIfCurrent(ref.gen, func() {
		s.chosen = true
		s.selectLocked(id, page)
	})
	if !applied {
		return ErrStale
	}
	return nil
}

// SelectFrame selects a frame of the stack of the selected coroutine, by its index: 0
// is the innermost. A frame of a native function can be selected, which the default of a
// stop never is.
func (s *Session) SelectFrame(index int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state.Kind != StateStopped {
		return s.stateErrorLocked("frame")
	}
	if index < 0 || index >= len(s.stack.Frames) {
		return fmt.Errorf("%w: %d (%d of the %d frames are loaded)", ErrNoSuchFrame, index, len(s.stack.Frames), s.stack.Total)
	}
	s.chosen = true
	s.selection.Frame = index
	s.notify(SelectionChanged{Selection: s.selection})
	return nil
}
