package client

import (
	"context"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/google/go-dap"
)

// This file is the breakpoint list and the watch expressions. The list is the
// session's own, and it is the truth about what the user asked for: what the debuggee
// made of each request is kept beside it, and replaced whenever the request is sent
// again. DAP sets breakpoints as whole sets, which is how they are sent: the source
// breakpoints of one file at a time, and the function breakpoints and the instruction
// breakpoints each as one set. A set has the enabled entries only (DAP cannot say that
// one is disabled), so the debuggee knows a disabled breakpoint as it knows a deleted
// one, and the ids that it gives come and go. The ids of the list are the session's,
// and are never reused. Because the list says all of it, it can be sent to another
// debuggee (Reattach).

// BreakpointKind is the kind of a breakpoint. The error and data breakpoints are not
// in the list yet.
type BreakpointKind int

// The kinds of breakpoint.
const (
	SourceBreakpoint BreakpointKind = iota + 1
	FunctionBreakpoint
	InstructionBreakpoint
)

// Location is where the debuggee bound a breakpoint.
type Location struct {
	File    string // The recorded path, and the line and column of the client's (spec 13.3).
	Line    int
	Column  int
	Address string // That of the first instruction.
}

// Breakpoint is an entry of the breakpoint list.
type Breakpoint struct {
	ID      int // The user's: the debuggee's id is not.
	Kind    BreakpointKind
	Enabled bool

	// What was asked for: the File (as the compiler recorded it), Line and Column of a
	// source breakpoint (Column 0 is none), the Function name of a function breakpoint,
	// or the Address of an instruction breakpoint.
	File     string
	Line     int
	Column   int
	Function string
	Address  string

	// What the debuggee made of the request when it was last sent: whether it was bound,
	// why not, and where. A disabled breakpoint has what it had when it was enabled.
	Verified bool
	Message  string
	Bound    Location

	// Hits is the number of stops that named the breakpoint since the session was made.
	Hits int

	serverID int // The debuggee's id, which its stopped event names. 0 if it has none.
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

// forget drops what another debuggee said about the breakpoint.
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

// Breakpoints returns the breakpoint list, by id.
func (s *Session) Breakpoints() []Breakpoint {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.bps)
}

// AddSourceBreakpoint adds an enabled source breakpoint, and sends the set of its file
// (spec 9.1). file is a path of the program, or one that ends with a unique one as a
// suffix, as the debuggee takes it: spellings of one file are one file to the list too.
// The column is the client's (from 1, in UTF-16 units), and 0 is the first statement of
// the line.
//
// The operations on the breakpoints work in every state of the program. A breakpoint
// that the debuggee cannot bind is listed unverified, with its message, and is no
// error. If the request fails (the connection has ended) the breakpoint is listed all
// the same, unverified, with the error as its message, and the error is returned with
// it: Reattach sends the list.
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
// sets that it touched, and then sends those. All of it is one operation: no other
// change of the list, and no other sending, is made meanwhile, so the debuggee ends up
// with what the list says.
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
	return s.syncAll(ctx, conn, groups)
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
// in it, and records the answers. s.bpMu must be held.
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
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	for i, b := range asked {
		a := dap.Breakpoint{Message: "the debuggee gave no answer for this breakpoint"}
		switch {
		case err != nil:
			a.Message = err.Error()
		case i < len(answers):
			a = answers[i]
		}
		j := slices.IndexFunc(s.bps, func(x Breakpoint) bool { return x.ID == b.ID })
		if j >= 0 {
			s.bps[j].answer(a)
		}
	}
	s.notify(BreakpointsChanged{})
	return err
}

// fileKey returns the recorded path of the file that name stands for, which is the key
// of its set: name itself, or the only recorded path that ends with name or that name
// ends with (spec 9.1). Any other name is returned as it is: the debuggee says what it
// makes of it.
func (s *Session) fileKey(name string) string {
	name = path.Clean(name)
	s.mu.Lock()
	defer s.mu.Unlock()
	found, matches := "", 0
	for _, src := range s.sources {
		if src.Path == name {
			return name
		}
		if strings.HasSuffix(src.Path, "/"+name) || strings.HasSuffix(name, "/"+src.Path) {
			found = src.Path
			matches++
		}
	}
	if matches == 1 {
		return found
	}
	return name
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
