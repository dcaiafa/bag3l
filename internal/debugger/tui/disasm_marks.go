package tui

import (
	"context"
	"errors"
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/dcaiafa/bag3l/internal/debugger/client"
)

// This file is what the Disassembly pane draws beside the instructions, and what it does to the breakpoints:
// the selected frame, which has the mark of the execution point; the breakpoints that are bound to an
// address, which have a mark of their own; and the keys that set, delete, enable and disable the ones that
// are instruction breakpoints.

// disasmFrame is the selected frame of the session, as the pane follows it.
type disasmFrame struct {
	// Valid says that a frame is selected: the program is stopped, and its stop has been read.
	Valid bool

	// Name is the name of the frame's function, made safe.
	Name string

	// Native says that the frame runs a native function, which has no instructions.
	Native bool

	// Addr is the address of the instruction that the frame is at (the one about to run, for the innermost
	// frame; the call that it is running, for another), if HasAddr.
	Addr    uint64
	HasAddr bool

	// Top says that the frame is the innermost one of Bag3l code: the execution point, where the others
	// are the places that the calls came from.
	Top bool
}

// Listable says that the frame has instructions to list.
func (f disasmFrame) Listable() bool { return f.Valid && !f.Native && f.HasAddr }

// UnlistedText says why a frame that is selected has no instructions to show.
func (f disasmFrame) UnlistedText() string {
	if f.Native {
		return "no instructions: native function " + f.Name
	}
	return "no instructions: the frame " + f.Name + " has no address"
}

// disasmMark is how the breakpoints that are bound to an address look, the strongest of them if there is
// more than one: one that is on, and else one that the debuggee could not bind, and else one that is off.
type disasmMark int

const (
	disasmDisabled disasmMark = iota + 1
	disasmUnbound
	disasmEnabled
)

// syncFrame reads the selected frame from the session. It is called when a notification says that it may
// have changed, so that drawing the pane asks the session for nothing. There is none while a stop is being
// read: the mark of the execution point and the cursor move together, when client.Stopped says that
// the stop is here.
func (p *DisassemblyPane) syncFrame() {
	p.frame = disasmFrame{}
	s := p.env.Session()
	if s.State().Kind != client.StateStopped || p.fetching() {
		return
	}
	f, ok := s.SelectedFrame()
	if !ok {
		return
	}
	p.frame = disasmFrame{Valid: true, Name: SanitizeText(f.Name), Native: f.PresentationHint == "subtle", Top: true}
	p.frame.Addr, p.frame.HasAddr = disasmParseAddr(f.InstructionPointerReference)

	// A stop in a native function selects the first frame of Bag3l code, which is the innermost one
	// there is: only a frame that has another of Bag3l code above it is not the top.
	sel := s.Selection().Frame
	if sel > 0 {
		frames := s.Stack().Frames
		for _, above := range frames[:min(sel, len(frames))] {
			if above.PresentationHint != "subtle" {
				p.frame.Top = false
				break
			}
		}
	}
}

// syncMarks reads the breakpoint list from the session, and keeps the state of the breakpoints that are
// bound to an address: the ones that the debuggee bound to an instruction (a source or function breakpoint
// has the address of the first instruction of its place), and an instruction breakpoint that is not bound,
// at the address that it asked for. A data breakpoint is not bound to code.
func (p *DisassemblyPane) syncMarks() {
	p.marks = nil
	for _, b := range p.env.Session().Breakpoints() {
		var text string
		switch {
		case b.Kind == client.DataBreakpoint:
			continue
		case b.Verified && b.Bound.Address != "":
			text = b.Bound.Address
		case b.Kind == client.InstructionBreakpoint:
			text = b.Address
		default:
			continue
		}
		addr, ok := disasmParseAddr(text)
		if !ok {
			continue
		}
		mark := disasmEnabled
		switch {
		case !b.Enabled:
			mark = disasmDisabled
		case !b.Verified:
			mark = disasmUnbound
		}
		if p.marks == nil {
			p.marks = make(map[uint64]disasmMark)
		}
		p.marks[addr] = max(p.marks[addr], mark)
	}
}

// gutter returns the gutter of an instruction row: a mark in its middle cell, which is that of the execution
// point if the selected frame is at the row and else that of the breakpoints that are at it. A row that has both
// has the mark of the breakpoint in the first cell, so that the execution point stays in its column while the
// program steps over a breakpoint.
func (p *DisassemblyPane) gutter(r *disasmRow) string {
	if r.Address == "" {
		return strings.Repeat(" ", disasmGutter)
	}
	th := p.env.Theme()
	var bp, ip string
	switch p.marks[r.Addr] {
	case disasmEnabled:
		bp = th.Accent.Apply("●")
	case disasmUnbound:
		bp = th.Warning.Apply("◌")
	case disasmDisabled:
		bp = th.Dim.Apply("○")
	}
	f := p.frame
	if f.Listable() && r.Addr == f.Addr {
		ip = th.Accent.Apply("▶")
		if !f.Top {
			ip = th.Accent.Apply("▷")
		}
	}
	switch {
	case ip != "" && bp != "":
		return bp + ip + " "
	case ip != "":
		return " " + ip + " "
	case bp != "":
		return " " + bp + " "
	}
	return strings.Repeat(" ", disasmGutter)
}

// disasmBreakpoint is the tag of a request that changes a breakpoint: what it did, and where.
type disasmBreakpoint struct {
	Verb    string // "set", "delete", "enable" or "disable".
	Address string
}

// cursorInstruction returns the instruction that the cursor is on, or that starts the statement that the
// cursor row says the place of.
func (p *DisassemblyPane) cursorInstruction() (*disasmRow, bool) {
	if !p.showsRows() {
		return nil, false
	}
	return p.listing.InstructionAt(p.sc.Cursor())
}

// instructionBreakpoints returns the instruction breakpoints of the session's list that are at the address,
// which is what a breakpoint set from this pane is: the others that are bound there (a source or a function
// breakpoint) are the Source and Breakpoints panes' to change, and are marked all the same.
func (p *DisassemblyPane) instructionBreakpoints(addr uint64) []client.Breakpoint {
	var out []client.Breakpoint
	for _, b := range p.env.Session().Breakpoints() {
		at, ok := disasmParseAddr(b.Address)
		if b.Kind == client.InstructionBreakpoint && ok && at == addr {
			out = append(out, b)
		}
	}
	return out
}

// toggleBreakpoint (breakpoint.toggle, "b") sets an instruction breakpoint at the cursor, or deletes the
// ones that are there. It declines when the cursor has no instruction.
func (p *DisassemblyPane) toggleBreakpoint() (bool, tea.Cmd) {
	r, ok := p.cursorInstruction()
	if !ok {
		return false, nil
	}
	s, address := p.env.Session(), r.Address
	here := p.instructionBreakpoints(r.Addr)
	if len(here) == 0 {
		return true, p.env.Call(PaneDisassembly, disasmBreakpoint{Verb: "set", Address: address}, func(ctx context.Context) (any, error) {
			_, err := s.AddInstructionBreakpoint(ctx, address)
			return nil, err
		})
	}
	ids := make([]int, len(here))
	for i, b := range here {
		ids[i] = b.ID
	}
	return true, p.env.Call(PaneDisassembly, disasmBreakpoint{Verb: "delete", Address: address}, func(ctx context.Context) (any, error) {
		return nil, s.DeleteBreakpoints(ctx, ids...)
	})
}

// enableBreakpoint (breakpoint.enable, "B") enables the instruction breakpoints at the cursor if one of them
// is disabled, and disables them if all are enabled. It says so on the status bar if there is none, and
// declines when the cursor has no instruction.
func (p *DisassemblyPane) enableBreakpoint() (bool, tea.Cmd) {
	r, ok := p.cursorInstruction()
	if !ok {
		return false, nil
	}
	s, address := p.env.Session(), r.Address
	here := p.instructionBreakpoints(r.Addr)
	if len(here) == 0 {
		return true, p.env.Flash("no instruction breakpoint at " + address)
	}
	var all, off []int
	for _, b := range here {
		all = append(all, b.ID)
		if !b.Enabled {
			off = append(off, b.ID)
		}
	}
	if len(off) > 0 {
		return true, p.env.Call(PaneDisassembly, disasmBreakpoint{Verb: "enable", Address: address}, func(ctx context.Context) (any, error) {
			return nil, s.EnableBreakpoints(ctx, off...)
		})
	}
	return true, p.env.Call(PaneDisassembly, disasmBreakpoint{Verb: "disable", Address: address}, func(ctx context.Context) (any, error) {
		return nil, s.DisableBreakpoints(ctx, all...)
	})
}

// answered takes the answer of a request of the pane. The list of the session has a change that a
// breakpoint request made already, and tells of it, so only a failure is shown; the requests end with the
// application, and then there is nobody to tell.
func (p *DisassemblyPane) answered(m ResponseMsg) tea.Cmd {
	switch tag := m.Tag.(type) {
	case disasmRequest:
		return p.listed(tag, m)
	case disasmBreakpoint:
		if m.Err == nil || errors.Is(m.Err, context.Canceled) {
			return nil
		}
		return p.env.FlashError(fmt.Sprintf("%s breakpoint at %s: %v", tag.Verb, tag.Address, m.Err))
	}
	return nil
}
