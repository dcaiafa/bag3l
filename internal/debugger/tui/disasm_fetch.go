package tui

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/dcaiafa/bag3l/internal/debugger/cmdlang"
	"github.com/dcaiafa/bag3l/internal/debugger/cmds"
	"github.com/google/go-dap"
)

// This file is how the Disassembly pane gets the function that it shows: what it asks for, when, and what
// it does with the answer. The pane asks the executor for a disassemble command, which lists the whole
// function (the debuggee gives its instructions, and which function holds an address), and the session
// for the lines of source that the listing interleaves. It does that in one request made with Env.Async, so
// that the answer of a request about a stop that the program has left since is dropped by the root.

// disasmSourceTimeout is how long the lines of source of a listing are waited for, once its instructions
// are here: a listing that has no text for its source rows is no worse than a debuggee that is slow.
const disasmSourceTimeout = 3 * time.Second

// disasmTarget is a function to show, and where in it to put the cursor.
type disasmTarget struct {
	// Loc is the location that disassemble is asked for: "*" and an address, which is the function that
	// has it, or a name.
	Loc string

	// Cursor is the address of the instruction that the cursor goes to when the listing is here, if
	// HasCursor. Without it the cursor goes to the execution point if the listing has it, and else to the top.
	Cursor    uint64
	HasCursor bool
}

// disasmRequest is the tag of a request for a listing.
type disasmRequest struct {
	// Seq is the number of the request: an answer is taken only if no other was asked for since.
	Seq    int
	Target disasmTarget

	// Pin says that the user asked for the function, and not the selected frame.
	Pin bool
}

// disasmLocAddr returns the address that a location of the form "*0x..." is.
func disasmLocAddr(loc string) (uint64, bool) {
	rest, ok := strings.CutPrefix(loc, "*")
	if !ok {
		return 0, false
	}
	return disasmParseAddr(rest)
}

// refresh makes the pane show what it should, and returns the request that it takes, if it takes one: the
// function that the user asked for, if they did, and else the one of the selected frame. A pane that is
// hidden asks for nothing, and does when it becomes visible; neither does one while a stop is being
// read, which client.Stopped ends.
func (p *DisassemblyPane) refresh() tea.Cmd {
	if !p.visible || p.fetching() {
		return nil
	}
	switch {
	case p.ask != nil:
		return p.show(*p.ask, true)
	case p.pin != nil:
		return p.show(*p.pin, true)
	}
	f := p.frame
	if !f.Listable() {
		return nil
	}
	return p.show(disasmTarget{Loc: "*" + disasmFormatAddr(f.Addr), Cursor: f.Addr, HasCursor: true}, false)
}

// show puts the target on the screen: at once if the listing that the pane has is it (the program stepped
// in the same function, or went to another frame of it), and else with a request. A function that the
// user asked for is what the pane follows from the moment that it is shown.
func (p *DisassemblyPane) show(t disasmTarget, pin bool) tea.Cmd {
	if p.listing != nil && p.listing.Holds(t) {
		p.failed = ""
		if pin {
			p.pin, p.ask = &t, nil
		}
		p.place(t)
		return nil
	}
	return p.fetch(t, pin)
}

// disasmMargin is how many rows the pane keeps in view above and below an instruction that it goes to: one
// that is nearer than that to the edge of the window is brought to its middle, so that the instructions that
// are about to run can be read.
const disasmMargin = 3

// place puts the cursor where the target says: on its instruction; else on the execution point, if the
// listing has it; else at the top.
func (p *DisassemblyPane) place(t disasmTarget) {
	row, ok := 0, false
	if t.HasCursor {
		row, ok = p.listing.RowOf(t.Cursor)
	}
	if !ok && p.frame.Listable() {
		row, _ = p.listing.RowOf(p.frame.Addr)
	}
	p.sc.SetCursor(row)
	lo, hi := p.sc.Visible()
	margin := min(disasmMargin, p.h/4)
	if row < lo+margin || row >= hi-margin {
		p.sc.Center(row)
	}
}

// fetch returns the request for the listing of the target.
func (p *DisassemblyPane) fetch(t disasmTarget, pin bool) tea.Cmd {
	cmd, err := cmdlang.ParseLine("disassemble " + t.Loc)
	if err != nil {
		return p.failure(err, pin)
	}
	p.seq++
	p.want, p.wantEpoch = p.seq, p.env.Epoch()
	tag := disasmRequest{Seq: p.seq, Target: t, Pin: pin}
	ex, sess := p.env.Executor(), p.env.Session()
	return p.env.Async(PaneDisassembly, tag, func(ctx context.Context) (any, error) {
		res, err := ex.Execute(ctx, cmd)
		if err != nil {
			return nil, err
		}
		d, ok := res.(cmds.Disassembly)
		if !ok {
			return nil, fmt.Errorf("disassemble answered %T, which is not a listing", res)
		}
		return newDisasmListing(d, disasmTexts(ctx, sess, d), t.Loc), nil
	})
}

// loading reports whether the pane waits for a listing: a request that was made in this epoch is not
// answered yet. One that the epoch left behind is dropped by the root, and never answered.
func (p *DisassemblyPane) loading() bool {
	return p.want != 0 && p.wantEpoch == p.env.Epoch()
}

// listed takes the answer to a request for a listing. The answer of a request that another has
// replaced is of no interest.
func (p *DisassemblyPane) listed(tag disasmRequest, m ResponseMsg) tea.Cmd {
	if tag.Seq != p.seq {
		return nil
	}
	p.want = 0
	if m.Err != nil {
		return p.failure(m.Err, tag.Pin)
	}
	l, ok := m.Value.(*disasmListing)
	if !ok {
		return nil
	}
	p.failed = ""
	if tag.Pin {
		t := tag.Target
		p.pin, p.ask = &t, nil
	}
	p.setListing(l)
	p.place(tag.Target)
	return nil
}

// failure handles a request that gave no listing. A function that the user asked for and that cannot be
// shown is told on the status bar and the pane stays as it was; one that the frame asked for leaves
// nothing to show, and the pane says why.
func (p *DisassemblyPane) failure(err error, pin bool) tea.Cmd {
	text := err.Error()
	if errors.Is(err, context.Canceled) {
		text = "cancelled"
	}
	if pin {
		p.ask = nil
		return p.env.FlashError(text)
	}
	p.dropListing()
	p.failed = SanitizeText(text)
	return nil
}

// pinTo shows the function that the user asked for, until the program stops or another frame is selected.
func (p *DisassemblyPane) pinTo(t disasmTarget) tea.Cmd {
	p.ask = &t
	return p.refresh()
}

// followFrame goes back to the selected frame: the cursor goes to its instruction, in the function of the
// frame, which is asked for if the pane shows another.
func (p *DisassemblyPane) followFrame() tea.Cmd {
	f := p.frame
	switch {
	case !f.Valid:
		return p.env.Flash("no execution point: the program is not stopped")
	case !f.Listable():
		return p.env.Flash(f.UnlistedText())
	}
	p.pin, p.ask, p.failed = nil, nil, ""
	return p.refresh()
}

// browse asks for the function to show, with the one-shot prompt: a name ("count", "str.split"), or any
// other location that disassemble takes ("*0x0000000001000017", "wc.b3:12").
func (p *DisassemblyPane) browse() tea.Cmd {
	return p.env.PromptWith(PromptMsg{
		Label: "disassemble ",
		Submit: func(text string) tea.Cmd {
			text = strings.TrimSpace(text)
			if text == "" {
				return nil
			}
			return p.pinTo(disasmTarget{Loc: text})
		},
	})
}

// disasmTexts reads the lines of the files that the instructions of d come from, from the session, which has
// each file once whatever it is asked for. A file that cannot be read is left out, and so are all of them
// when the debuggee takes more than disasmSourceTimeout.
func disasmTexts(ctx context.Context, s Session, d cmds.Disassembly) map[string][]string {
	var files []string
	for _, in := range d.Instructions {
		if in.File != "" && in.Line > 0 && !slices.Contains(files, in.File) {
			files = append(files, in.File)
		}
	}
	if len(files) == 0 {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, disasmSourceTimeout)
	defer cancel()
	sources := s.Sources()
	texts := make(map[string][]string, len(files))
	for _, file := range files {
		i := slices.IndexFunc(sources, func(src dap.Source) bool { return src.Path == file })
		if i < 0 {
			continue
		}
		text, err := s.SourceText(ctx, sources[i])
		if err != nil {
			continue
		}
		texts[file] = strings.Split(text, "\n")
	}
	return texts
}
