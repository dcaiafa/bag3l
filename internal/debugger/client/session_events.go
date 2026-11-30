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
	case *dap.BreakpointEvent:
		s.breakpointChanged(ev.Body)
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
// selection, the stack, what the coroutines were doing, the ids of the breakpoints
// that it hit and what a data breakpoint changed. s.mu must be held.
func (s *Session) leaveStop() {
	s.selection, s.stack, s.chosen, s.stopIDs, s.stopData = Selection{}, Stack{}, false, nil, nil
	for i := range s.coroutines {
		c := &s.coroutines[i]
		c.State, c.BlockedIn, c.Top = "", "", nil
	}
}

// stopped is the event of a stop. The program is stopped from now on, and the session
// fetches what the stop shows: the coroutines, and the stack of the one that stopped,
// of which it selects the top frame of Bag3l code (spec 14), for a stop at an error,
// which error it is (exceptionInfo: StopInfo.Exception), and for a stop at data breakpoints
// what changed (bag3l/status: StopInfo.Changes). The requests go together; if the
// program runs before they are answered, or the user selects something meanwhile, the
// answers do not overwrite that.
//
// It does not take s.bpMu, which Reattach holds while it waits for this goroutine. So
// it may be told of a breakpoint whose answer, with the id that the event names, is
// not recorded yet: the answer finds it (addLateHits).
func (s *Session) stopped(conn *Conn, b dap.StoppedEventBody) {
	s.mu.Lock()
	s.gen++
	gen := s.gen
	s.leaveStop()
	s.stopIDs = slices.Clone(b.HitBreakpointIds)
	hit := s.breakpointsNamed()
	s.countHits(hit)
	s.setState(RunState{Kind: StateStopped, Stop: StopInfo{
		Reason:      b.Reason,
		Description: b.Description,
		Text:        b.Text,
		CoroutineID: b.ThreadId,
		Breakpoints: hit,
	}})
	s.mu.Unlock()

	var (
		list      []dapwire.CoroutineInfo
		page      dap.StackTraceResponseBody
		listErr   error
		pageErr   error
		info      dap.ExceptionInfoResponseBody
		infoErr   error
		status    dapwire.StatusBody
		statusErr error
		wg        sync.WaitGroup
		atAnError = b.Reason == "exception"
		atData    = b.Reason == dataBreakpointReason
	)
	wg.Go(func() { list, listErr = conn.Coroutines(context.Background()) })
	wg.Go(func() {
		page, pageErr = conn.StackTrace(context.Background(), dap.StackTraceArguments{ThreadId: b.ThreadId})
	})
	if atAnError {
		// Which error it is, and which filter stopped the program, is part of what the stop shows.
		wg.Go(func() { info, infoErr = conn.ExceptionInfo(context.Background(), b.ThreadId) })
	}
	if atData {
		// So is what changed, which DAP has no place for in the event.
		wg.Go(func() { status, statusErr = conn.Status(context.Background()) })
	}
	wg.Wait()

	failed := errors.Join(listErr, pageErr, infoErr, statusErr)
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
		if atAnError && infoErr == nil {
			s.state.Stop.Exception = exceptionInfoOf(info)
		}
		if atData && statusErr == nil {
			s.takeChanges(b, status)
		}
		s.notify(Stopped{Stop: s.state.Stop.clone(), Err: failed})
	})
}

// dataBreakpointReason is the reason of the stopped event of a stop at data breakpoints.
const dataBreakpointReason = "data breakpoint"

// takeChanges makes what the debuggee says in answer to bag3l/status the changes of the
// stop that the program is in, if the answer is about that stop: the program may have
// run, and stopped again, since the event. s.mu must be held.
func (s *Session) takeChanges(b dap.StoppedEventBody, status dapwire.StatusBody) {
	if status.State != dapwire.StateStopped || status.StopReason != b.Reason || status.ThreadID != b.ThreadId {
		return
	}
	s.stopData = status.DataChanges
	s.state.Stop.Changes = s.changesLocked()
}

// changesLocked returns the changes of the stop, from what the debuggee told (which has its
// ids for the watchpoints), with the ids of the list. s.mu must be held.
func (s *Session) changesLocked() []DataChange {
	if len(s.stopData) == 0 {
		return nil
	}
	out := make([]DataChange, len(s.stopData))
	for i, c := range s.stopData {
		out[i] = DataChange{Expr: c.Description, Old: dataValueOf(c.Old), New: dataValueOf(c.New)}
		j := slices.IndexFunc(s.bps, func(x Breakpoint) bool { return x.Kind == DataBreakpoint && x.serverID == c.ID })
		if j >= 0 {
			out[i].Breakpoint = s.bps[j].ID
		}
	}
	return out
}

func dataValueOf(v dapwire.DataValue) DataValue {
	return DataValue{Absent: v.Absent, Value: v.Value, Type: v.Type}
}

// breakpointChanged is the breakpoint event. Of what it can tell (spec 13.4) the debuggee
// says only that it removed a watchpoint, which is what the frame of its variable exiting
// does: the entry leaves the list, and the subscribers are told, with the entry as it was.
// A watchpoint that the list does not have, or that is disabled, is none of the session's.
func (s *Session) breakpointChanged(b dap.BreakpointEventBody) {
	if b.Reason != "removed" || b.Breakpoint.Id == 0 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	i := slices.IndexFunc(s.bps, func(x Breakpoint) bool {
		return x.Kind == DataBreakpoint && x.serverID == b.Breakpoint.Id
	})
	if i < 0 {
		return
	}
	gone := s.bps[i]
	s.bps = slices.Delete(s.bps, i, i+1)
	s.notify(WatchpointRemoved{Breakpoint: gone, Reason: b.Breakpoint.Message})
	s.notify(BreakpointsChanged{})
}

// breakpointsNamed returns the ids of the breakpoints of the list that the debuggee
// names in the stop that the program is in (s.stopIDs), in the order of the list.
// s.mu must be held.
func (s *Session) breakpointsNamed() []int {
	var ids []int
	for _, b := range s.bps {
		if b.serverID != 0 && slices.Contains(s.stopIDs, b.serverID) {
			ids = append(ids, b.ID)
		}
	}
	return ids
}

// countHits counts a hit for each of the breakpoints with the ids. s.mu must be held.
func (s *Session) countHits(ids []int) {
	for i := range s.bps {
		if slices.Contains(ids, s.bps[i].ID) {
			s.bps[i].Hits++
		}
	}
}

// addLateHits adds to the stop that the program is in the breakpoints that it hit and
// that were not known to be hit when it arrived: the event names the ids that the
// debuggee gave, and a breakpoint that was added while the program ran, and was hit at
// once, may be named before the answer that tells the session its id is recorded. Each
// of them gets its hit and is added to the Breakpoints of the stop, which is told
// again (StateChanged): the Stopped that follows has them, if it was not made yet.
// s.mu must be held, and the answers recorded.
func (s *Session) addLateHits() {
	if s.state.Kind != StateStopped {
		return
	}
	var late []int
	for _, id := range s.breakpointsNamed() {
		if !slices.Contains(s.state.Stop.Breakpoints, id) {
			late = append(late, id)
		}
	}
	if len(late) == 0 {
		return
	}
	s.countHits(late)
	s.state.Stop.Breakpoints = append(s.state.Stop.Breakpoints, late...)
	slices.Sort(s.state.Stop.Breakpoints)
	if len(s.stopData) > 0 {
		s.state.Stop.Changes = s.changesLocked()
	}
	s.notify(StateChanged{State: s.state.clone()})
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
