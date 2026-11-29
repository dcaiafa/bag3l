package client

import (
	"context"
	"errors"
	"fmt"
	"path"
	"slices"

	"github.com/dcaiafa/bag3l/internal/debugger/filematch"
	"github.com/google/go-dap"
)

// This file is the breakpoint list and the watch expressions (the display command; they
// are not the data breakpoints, which are watchpoints of the list). The list is the
// session's own, and it is the truth about what the user asked for: what the debuggee
// made of each request is kept beside it, and replaced whenever the request is sent
// again. DAP sets breakpoints as whole sets, which is how they are sent: the source
// breakpoints of one file at a time, and the function breakpoints, the instruction
// breakpoints and the data breakpoints each as one set. A set has the enabled entries only (DAP cannot say that
// one is disabled), so the debuggee knows a disabled breakpoint as it knows a deleted
// one, and the ids that it gives come and go. The ids of the list are the session's,
// and are never reused. Because the list says all of it, it can be sent to another
// debuggee (Reattach).
//
// The debuggee keeps its breakpoints when a connection is lost, and a request may be
// lost, or ended by its context, after it was sent. So the session also keeps the sets
// that it has sent, and the ones whose request failed, and sends those again, empty as
// they may be now: a breakpoint that the list does not have is not left on the debuggee.

// BreakpointKind is the kind of a breakpoint. The error filters are not in the list, they
// have a set of their own (SetErrorFilters).
type BreakpointKind int

// The kinds of breakpoint. A DataBreakpoint is a watchpoint (spec 9.5): it is in the list
// with the others, with an id of the same sequence, and is sent, enabled, disabled and
// deleted like them. What it watches belongs to the program that was running when it was
// asked for: see AddDataBreakpoint.
const (
	SourceBreakpoint BreakpointKind = iota + 1
	FunctionBreakpoint
	InstructionBreakpoint
	DataBreakpoint
)

// Location is where the debuggee bound a breakpoint.
type Location struct {
	// File is the path of the source in the debuggee's answer: the recorded path, for a
	// function or an instruction breakpoint. A source breakpoint is answered with the
	// source that it was sent for, which is its File, the recorded path of its file (see
	// AddSourceBreakpoint). Line and Column are the client's (spec 13.3).
	File    string
	Line    int
	Column  int
	Address string // That of the first instruction.
}

// Breakpoint is an entry of the breakpoint list.
type Breakpoint struct {
	ID      int // The user's: the debuggee's id is not.
	Kind    BreakpointKind
	Enabled bool

	// What was asked for: the File, Line and Column of a source breakpoint (Column 0 is
	// none), the Function name of a function breakpoint, the Address of an instruction
	// breakpoint, or the Expr of a data breakpoint, the lvalue as the user wrote it. File
	// is the path that the compiler recorded, if the name that was given stands for one
	// file of the program (see AddSourceBreakpoint).
	File     string
	Line     int
	Column   int
	Function string
	Address  string
	Expr     string

	// Description is what the debuggee said that a data breakpoint watches when it was asked
	// for it: the location and where it is, such as "n (local of main)" or "xs[2] (element
	// of a list)". It is text of the program, which a front end sanitizes.
	Description string

	// What the debuggee made of the request when it was last sent: whether it was bound,
	// why not, and where. A disabled breakpoint has what it had when it was enabled.
	Verified bool
	Message  string
	Bound    Location

	// Hits is the number of stops that named the breakpoint since the session was made.
	Hits int

	serverID int // The debuggee's id, which its stopped event names. 0 if it has none.

	// dataID is what the debuggee gave for the location of a data breakpoint (the dataId
	// of dataBreakpointInfo), which is what it is sent by. It is for the debuggee that gave it.
	dataID string
}

func (b *Breakpoint) answer(a dap.Breakpoint) {
	b.serverID, b.Verified, b.Message = a.Id, a.Verified, a.Message
	b.Bound = Location{}
	if a.Verified {
		b.Bound = Location{Line: a.Line, Column: a.Column, Address: a.InstructionReference}
		if a.Source != nil {
			b.Bound.File = a.Source.Path
		}
	}
}

// forget drops what another debuggee said about the breakpoint. A data breakpoint keeps its
// dataId, which the debuggee that it is sent to may or may not know (see AddDataBreakpoint).
func (b *Breakpoint) forget() {
	b.serverID, b.Verified, b.Message, b.Bound = 0, false, "", Location{}
}

// bpGroup is a set of breakpoints that the debuggee takes whole.
type bpGroup struct {
	kind BreakpointKind
	file string // Source breakpoints only.
}

func groupOf(b Breakpoint) bpGroup { return bpGroup{kind: b.Kind, file: b.File} }

func addGroup(groups []bpGroup, g bpGroup) []bpGroup {
	if slices.Contains(groups, g) {
		return groups
	}
	return append(groups, g)
}

// enabledGroupsLocked lists the sets that have an enabled breakpoint. s.mu must be held.
func (s *Session) enabledGroupsLocked() []bpGroup {
	var groups []bpGroup
	for _, b := range s.bps {
		if b.Enabled {
			groups = addGroup(groups, groupOf(b))
		}
	}
	return groups
}

// reattachGroupsLocked lists the sets that a new debuggee is sent, in the order they
// go: first the ones that the list has nothing in, which are sent empty (the sets that
// were sent before, and the function and instruction sets, which are always sent), and
// then the ones that have an enabled breakpoint. s.mu and s.bpMu must be held.
func (s *Session) reattachGroupsLocked() []bpGroup {
	enabled := s.enabledGroupsLocked()
	var groups []bpGroup
	for _, g := range slices.Concat(s.sent, []bpGroup{{kind: FunctionBreakpoint}, {kind: InstructionBreakpoint}}) {
		if !slices.Contains(enabled, g) {
			groups = addGroup(groups, g)
		}
	}
	return slices.Concat(groups, enabled)
}

// Breakpoints returns the breakpoint list, by id.
func (s *Session) Breakpoints() []Breakpoint {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.bps)
}

// AddSourceBreakpoint adds an enabled source breakpoint, and sends the set of its file
// (spec 9.1). file is a name for one of the files of the program, and the debuggee
// takes it as filematch says: the path that the compiler recorded, the same path
// written differently (./main.b3, backslashes), or one that ends with it or that it
// ends with, on whole components (a.b3 for dep/a.b3). The list does too, so that every
// spelling of a file is one set, which is sent under the recorded path: that is the
// File of the breakpoint. A name that stands for no file of the program, or for more
// than one, is kept, cleaned, and the debuggee lists the breakpoint unverified and
// says why. The column is the client's (from 1, in UTF-16 units), and 0 is the first
// statement of the line.
//
// The operations on the breakpoints work in every state of the program. A breakpoint
// that the debuggee cannot bind is listed unverified, with its message, and is no
// error. If the request fails (the connection has ended) the breakpoint is listed all
// the same, unverified, with the error as its message (that the program has exited,
// when the connection ended with the session after the exit), and the error is
// returned with it: Reattach sends the list.
func (s *Session) AddSourceBreakpoint(ctx context.Context, file string, line, column int) (Breakpoint, error) {
	return s.add(ctx, Breakpoint{Kind: SourceBreakpoint, File: s.fileKey(file), Line: line, Column: column})
}

// AddFunctionBreakpoint adds an enabled function breakpoint (spec 9.2).
func (s *Session) AddFunctionBreakpoint(ctx context.Context, name string) (Breakpoint, error) {
	return s.add(ctx, Breakpoint{Kind: FunctionBreakpoint, Function: name})
}

// AddInstructionBreakpoint adds an enabled instruction breakpoint (spec 9.3) at an
// address, in the form that disassemble and the stack give (spec 13.3).
func (s *Session) AddInstructionBreakpoint(ctx context.Context, address string) (Breakpoint, error) {
	return s.add(ctx, Breakpoint{Kind: InstructionBreakpoint, Address: address})
}

// DataBreakpointRequest is what AddDataBreakpoint is given: a location that the debuggee
// said can be watched.
type DataBreakpointRequest struct {
	// Expr is the lvalue that the location was asked for with, as the user wrote it.
	Expr string

	// DataID is the dataId that dataBreakpointInfo answered (Conn.DataBreakpointInfo), and
	// Description what it said of the location.
	DataID      string
	Description string
}

// AddDataBreakpoint adds an enabled data breakpoint, a watchpoint (spec 9.5), for a
// location that Conn.DataBreakpointInfo found, and sends the set of them: the debuggee
// stops the program when the value of the location changes, and the program runs several
// times slower while one is enabled. The location of a variable of a frame is good for the
// stop it was found in, so the call is made in it (see Query), with the program not run in
// between.
//
// The data breakpoints are one set, as the function breakpoints are: the debuggee takes the
// enabled ones, and what it made of each (verified or not, why not, its id) is kept with
// the entry. A watchpoint is tied to the program that is running: its location is a
// variable, an element or an entry of that run. The debuggee removes one whose variable is
// gone with its frame, and says so (a WatchpointRemoved notification: the entry leaves
// the list). A Reattach sends the entries with the rest of the list, and what comes of it
// is the debuggee's to say: one that is the same, which the connection was lost to, still
// knows the location and keeps the watchpoint, and one that is another run of the program,
// which is what a restart makes, does not, and lists the entry unverified, with its
// message. It stays in the list, not bound, until it is deleted. It is not set again by
// itself.
func (s *Session) AddDataBreakpoint(ctx context.Context, req DataBreakpointRequest) (Breakpoint, error) {
	return s.add(ctx, Breakpoint{
		Kind: DataBreakpoint, Expr: req.Expr, Description: req.Description, dataID: req.DataID,
	})
}

func (s *Session) add(ctx context.Context, b Breakpoint) (Breakpoint, error) {
	id := 0
	err := s.edit(ctx, func() ([]bpGroup, error) {
		b.ID, b.Enabled = s.nextBP, true
		s.nextBP++
		s.bps = append(s.bps, b)
		id = b.ID
		return []bpGroup{groupOf(b)}, nil
	})
	s.mu.Lock()
	defer s.mu.Unlock()
	i := slices.IndexFunc(s.bps, func(x Breakpoint) bool { return x.ID == id })
	if i < 0 {
		return Breakpoint{}, err
	}
	return s.bps[i], err
}

// EnableBreakpoints enables the breakpoints with the ids, and DisableBreakpoints
// disables them: the debuggee is told as if they were added and deleted. Both fail as
// a whole, with an error that wraps ErrNoSuchBreakpoint, if an id is not in the list.
func (s *Session) EnableBreakpoints(ctx context.Context, ids ...int) error {
	return s.toggle(ctx, true, ids)
}

// DisableBreakpoints: see EnableBreakpoints.
func (s *Session) DisableBreakpoints(ctx context.Context, ids ...int) error {
	return s.toggle(ctx, false, ids)
}

func (s *Session) toggle(ctx context.Context, enabled bool, ids []int) error {
	return s.edit(ctx, func() ([]bpGroup, error) {
		idx, err := s.indexes(ids)
		if err != nil {
			return nil, err
		}
		var groups []bpGroup
		for _, i := range idx {
			b := &s.bps[i]
			if b.Enabled == enabled {
				continue
			}
			b.Enabled = enabled
			if !enabled {
				b.serverID = 0 // The set that is sent next does not have it.
			}
			groups = addGroup(groups, groupOf(*b))
		}
		return groups, nil
	})
}

// DeleteBreakpoints removes the breakpoints with the ids, and sends the sets that had
// them. It fails as a whole, with an error that wraps ErrNoSuchBreakpoint, if an id is
// not in the list.
func (s *Session) DeleteBreakpoints(ctx context.Context, ids ...int) error {
	return s.edit(ctx, func() ([]bpGroup, error) {
		idx, err := s.indexes(ids)
		if err != nil {
			return nil, err
		}
		var groups []bpGroup
		for _, i := range idx {
			if s.bps[i].Enabled { // The debuggee does not know the others.
				groups = addGroup(groups, groupOf(s.bps[i]))
			}
		}
		s.bps = slices.DeleteFunc(s.bps, func(b Breakpoint) bool { return slices.Contains(ids, b.ID) })
		return groups, nil
	})
}

// ClearBreakpoints removes every breakpoint, and sends the empty sets.
func (s *Session) ClearBreakpoints(ctx context.Context) error {
	return s.edit(ctx, func() ([]bpGroup, error) {
		groups := s.enabledGroupsLocked()
		s.bps = nil
		return groups, nil
	})
}

// indexes returns the positions in the list of the breakpoints with the ids. s.mu must
// be held.
func (s *Session) indexes(ids []int) ([]int, error) {
	idx := make([]int, len(ids))
	for k, id := range ids {
		i := slices.IndexFunc(s.bps, func(b Breakpoint) bool { return b.ID == id })
		if i < 0 {
			return nil, fmt.Errorf("%w: %d", ErrNoSuchBreakpoint, id)
		}
		idx[k] = i
	}
	return idx, nil
}

// edit changes the list with change, which is called with s.mu held and returns the
// sets that it touched, and then sends those, after the sets that an earlier request
// left in doubt (see sync), unless the connection has ended: asking it again would only
// fail again, and Reattach sends them. All of it is one operation: no other change of the
// list, and no other sending, is made meanwhile, so the debuggee ends up with what the
// list says.
func (s *Session) edit(ctx context.Context, change func() ([]bpGroup, error)) error {
	s.bpMu.Lock()
	defer s.bpMu.Unlock()
	s.mu.Lock()
	groups, err := change()
	if err == nil {
		s.notify(BreakpointsChanged{})
	}
	conn := s.conn
	s.mu.Unlock()
	if err != nil {
		return err
	}
	if conn.Err() == nil {
		groups = s.withFailed(groups)
	}
	return s.syncAll(ctx, conn, groups)
}

// withFailed returns the sets that an edit sends: the ones that an earlier request left
// in doubt, which it sends again first, and then the ones that it touched. s.bpMu must
// be held.
func (s *Session) withFailed(touched []bpGroup) []bpGroup {
	groups := slices.Clone(s.failed)
	for _, g := range touched {
		groups = addGroup(groups, g)
	}
	return groups
}

// syncAll sends each of the sets, and returns the errors of those that failed.
func (s *Session) syncAll(ctx context.Context, conn *Conn, groups []bpGroup) error {
	var errs []error
	for _, g := range groups {
		errs = append(errs, s.sync(ctx, conn, g))
	}
	return errors.Join(errs...)
}

// sync sends the enabled breakpoints of one set, which replaces what the debuggee had
// in it, and records the answers. It also records that the set was sent, for Reattach,
// and whether the request failed or was ended by its context: it may or may not have
// reached the debuggee, which has what it had in the set, or what was sent, and the
// next edit sends the set again. A stop that the answers name is found (addLateHits).
// s.bpMu must be held.
func (s *Session) sync(ctx context.Context, conn *Conn, g bpGroup) error {
	s.mu.Lock()
	var asked []Breakpoint
	for _, b := range s.bps {
		if b.Enabled && groupOf(b) == g {
			asked = append(asked, b)
		}
	}
	s.mu.Unlock()

	var answers []dap.Breakpoint
	var err error
	switch g.kind {
	case SourceBreakpoint:
		reqs := make([]dap.SourceBreakpoint, len(asked))
		for i, b := range asked {
			reqs[i] = dap.SourceBreakpoint{Line: b.Line, Column: b.Column}
		}
		answers, err = conn.SetBreakpoints(ctx, dap.Source{Path: g.file}, reqs)
	case FunctionBreakpoint:
		reqs := make([]dap.FunctionBreakpoint, len(asked))
		for i, b := range asked {
			reqs[i] = dap.FunctionBreakpoint{Name: b.Function}
		}
		answers, err = conn.SetFunctionBreakpoints(ctx, reqs)
	case InstructionBreakpoint:
		reqs := make([]dap.InstructionBreakpoint, len(asked))
		for i, b := range asked {
			reqs[i] = dap.InstructionBreakpoint{InstructionReference: b.Address}
		}
		answers, err = conn.SetInstructionBreakpoints(ctx, reqs)
	case DataBreakpoint:
		reqs := make([]dap.DataBreakpoint, len(asked))
		for i, b := range asked {
			reqs[i] = dap.DataBreakpoint{DataId: b.dataID, AccessType: "write"}
		}
		answers, err = conn.SetDataBreakpoints(ctx, reqs)
	}

	s.sent = addGroup(s.sent, g)
	s.failed = slices.DeleteFunc(s.failed, func(x bpGroup) bool { return x == g })
	if err != nil {
		s.failed = append(s.failed, g)
	}

	s.holdApply()
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, b := range asked {
		a := dap.Breakpoint{Message: "the debuggee gave no answer for this breakpoint"}
		switch {
		case err != nil:
			a.Message = s.unsentMessage(err)
		case i < len(answers):
			a = answers[i]
		}
		j := slices.IndexFunc(s.bps, func(x Breakpoint) bool { return x.ID == b.ID })
		if j >= 0 {
			s.bps[j].answer(a)
		}
	}
	s.addLateHits()
	s.notify(BreakpointsChanged{})
	return err
}

// unsentMessage is the message of a breakpoint that could not be sent: the error, or,
// when the connection ended because the program had exited, that is what to say. s.mu must
// be held.
func (s *Session) unsentMessage(err error) string {
	if s.state.Kind == StateExited && errors.Is(err, ErrClosed) {
		return ErrExited.Error()
	}
	return err.Error()
}

// fileKey returns the key of the set of the file that name stands for: the path that
// the compiler recorded for it, if it is one file of the program, found as the debuggee
// finds it (filematch has the rules, which are the engine's). The spellings of a file
// have one key, so they are one set, and no set replaces what another has sent for the
// same file. A name that stands for no file, or for more than one, is returned cleaned:
// the debuggee says what it makes of it.
func (s *Session) fileKey(name string) string {
	s.mu.Lock()
	files := s.files
	s.mu.Unlock()
	matches := files.Match(name)
	if len(matches) == 1 {
		return matches[0]
	}
	return path.Clean(name)
}

// fileSet returns the set of the files of the program that the sources list.
func fileSet(sources []dap.Source) *filematch.Set {
	paths := make([]string, len(sources))
	for i, src := range sources {
		paths[i] = src.Path
	}
	return filematch.NewSet(paths)
}

// AddWatch adds a watch expression (the display command). The session only keeps
// them: evaluating them at every stop is for the front end.
func (s *Session) AddWatch(expr string) Watch {
	s.mu.Lock()
	defer s.mu.Unlock()
	w := Watch{ID: s.nextWatch, Expr: expr}
	s.nextWatch++
	s.watches = append(s.watches, w)
	s.notify(WatchesChanged{})
	return w
}

// RemoveWatch removes the watch expression with the id, or all of them if the id is 0,
// and reports whether it removed any.
func (s *Session) RemoveWatch(id int) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := len(s.watches)
	s.watches = slices.DeleteFunc(s.watches, func(w Watch) bool { return id == 0 || w.ID == id })
	if len(s.watches) == n {
		return false
	}
	s.notify(WatchesChanged{})
	return true
}

// Watches returns the watch expressions, by id.
func (s *Session) Watches() []Watch {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.watches)
}
