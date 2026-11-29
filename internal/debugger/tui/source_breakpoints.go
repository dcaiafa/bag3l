package tui

import (
	"context"
	"errors"
	"fmt"

	tea "charm.land/bubbletea/v2"
	"github.com/dcaiafa/bag3l/internal/debugger/client"
)

// This file is what the Source pane does to the breakpoints: the keys and the click that set, remove,
// enable and disable them at a line, which are requests of the session (Env.Call, since a breakpoint is
// not about a stop), and the answers.

// sourceEdit is the tag of a request that changes the breakpoints.
type sourceEdit struct{}

// toggleKey is "b": it toggles the breakpoints of the cursor line, at the column that the count says.
func (p *SourcePane) toggleKey(col int) (bool, tea.Cmd) {
	if p.file == nil {
		return false, nil
	}
	return true, p.toggleAt(p.sc.Cursor()+1, col)
}

// toggleAt removes the breakpoints that are at the line, from 1, and at the column if it is not 0, or,
// if there are none, adds one there.
func (p *SourcePane) toggleAt(line, col int) tea.Cmd {
	if p.file == nil {
		return nil
	}
	s, path := p.env.Session(), p.file.Path()
	here := p.marks.At(line, col)
	if len(here) == 0 {
		return p.env.Call(PaneSource, sourceEdit{}, func(ctx context.Context) (any, error) {
			return s.AddSourceBreakpoint(ctx, path, line, col)
		})
	}
	ids := make([]int, len(here))
	for i, b := range here {
		ids[i] = b.ID
	}
	return p.env.Call(PaneSource, sourceEdit{}, func(ctx context.Context) (any, error) {
		return nil, s.DeleteBreakpoints(ctx, ids...)
	})
}

// enableKey is "B": it disables the breakpoints of the cursor line that are enabled, or, if none is,
// enables them. The count is a column, as it is for toggleKey.
func (p *SourcePane) enableKey(col int) (bool, tea.Cmd) {
	if p.file == nil {
		return false, nil
	}
	line := p.sc.Cursor() + 1
	here := p.marks.At(line, col)
	if len(here) == 0 {
		return true, p.env.Flash(fmt.Sprintf("no breakpoint on line %d", line))
	}
	var enabled, disabled []int
	for _, b := range here {
		if b.Enabled {
			enabled = append(enabled, b.ID)
		} else {
			disabled = append(disabled, b.ID)
		}
	}
	s := p.env.Session()
	if len(enabled) > 0 {
		return true, p.env.Call(PaneSource, sourceEdit{}, func(ctx context.Context) (any, error) {
			return nil, s.DisableBreakpoints(ctx, enabled...)
		})
	}
	return true, p.env.Call(PaneSource, sourceEdit{}, func(ctx context.Context) (any, error) {
		return nil, s.EnableBreakpoints(ctx, disabled...)
	})
}

// edited takes the answer to a request that changed the breakpoints. The mark of the gutter is the
// answer to a change, since the session tells when the list changes (client.BreakpointsChanged), so
// this only says what the mark does not: that the request failed, that the debuggee could not bind a
// new breakpoint, and that it bound it to another line than the cursor's.
func (p *SourcePane) edited(m ResponseMsg) tea.Cmd {
	if m.Err != nil {
		if sourceGone(m.Err, p.env.Session()) {
			return nil // The list has the change all the same, and a restart sends it.
		}
		return p.env.FlashError(m.Err.Error())
	}
	b, ok := m.Value.(client.Breakpoint)
	switch {
	case !ok:
	case !b.Verified && b.Message != "":
		return p.env.Flash(fmt.Sprintf("breakpoint %d is not bound: %s", b.ID, b.Message))
	case !b.Verified:
		return p.env.Flash(fmt.Sprintf("breakpoint %d is not bound", b.ID))
	case b.Bound.Line > 0 && b.Bound.Line != b.Line:
		return p.env.Flash(fmt.Sprintf("breakpoint %d is at line %d", b.ID, b.Bound.Line))
	}
	return nil
}

// sourceGone reports whether the error is that of a breakpoint that was changed after the program
// exited: the debuggee that went with it cannot be told, and there is nothing to tell it (the command
// language does not count it as a failure either).
func sourceGone(err error, s Session) bool {
	ended := errors.Is(err, client.ErrClosed) || errors.Is(err, client.ErrConnectionLost) || errors.Is(err, client.ErrExited)
	return ended && s.State().Kind == client.StateExited
}
