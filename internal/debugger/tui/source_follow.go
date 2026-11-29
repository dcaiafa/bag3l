package tui

import (
	"context"
	"math"
	"slices"

	tea "charm.land/bubbletea/v2"
	"github.com/dcaiafa/bag3l/internal/debugger/client"
	"github.com/dcaiafa/bag3l/internal/debugger/filematch"
	"github.com/google/go-dap"
)

// This file is how the Source pane knows what to show: the frame that the session has selected, the
// file of it, which is asked for, and the places that other panes ask to see.

// sourceSpot is a place in a file of the program, where a frame is.
type sourceSpot struct {
	Src  dap.Source
	Line int
}

// LineIn returns the line of the spot if it is in the file that has the path, and 0 if it is in
// another, or if there is no spot.
func (s sourceSpot) LineIn(path string) int {
	if s.Src.Path != path {
		return 0
	}
	return s.Line
}

// sourceWant is the place that the pane was last asked to show: the file (Key says which version of
// it), what to call it while it is not shown, and the line to put the cursor on when it is.
type sourceWant struct {
	Key   string
	Title string
	Line  int
}

// sourceLoad is the tag of the request for the text of a file: Key says which, as sourceKey does.
type sourceLoad struct{ Key string }

// sourceHasSource reports whether the frame is in a file of the program, and not a native function.
func sourceHasSource(f dap.StackFrame) bool {
	return f.Source != nil && f.Source.Path != ""
}

// moved is what the pane does when a stop was read, or another frame or coroutine was selected: it
// follows the selection if it is visible, and else it will when it is.
func (p *SourcePane) moved() tea.Cmd {
	if !p.visible {
		p.stale = true
		return nil
	}
	return p.follow()
}

// noFrame forgets where the program is: it is running, or is gone, or has not been read yet.
func (p *SourcePane) noFrame() {
	p.top, p.sel = sourceSpot{}, sourceSpot{}
	p.noSource, p.frameName, p.native = false, "", false
}

// follow reads the selected frame from the session and shows it: the file of the frame, the cursor on
// its line, and the marks of the execution point and of the frame. It reads the session and not the
// notification that made it call, which is how late the pane may be. A frame with no source leaves the
// file that is shown, and is said on the first row.
func (p *SourcePane) follow() tea.Cmd {
	p.stale = false
	p.noFrame()
	s := p.env.Session()
	if s.State().Kind != client.StateStopped {
		return nil
	}
	stack, sel := s.Stack(), s.Selection()
	if sel.Coroutine == 0 || sel.Frame < 0 || sel.Frame >= len(stack.Frames) {
		return nil // The stop has not been read, or the program has run again.
	}
	top := slices.IndexFunc(stack.Frames, sourceHasSource)
	if top >= 0 {
		p.top = sourceSpot{Src: *stack.Frames[top].Source, Line: stack.Frames[top].Line}
	}
	f := stack.Frames[sel.Frame]
	if !sourceHasSource(f) {
		p.noSource, p.frameName, p.native = true, f.Name, f.PresentationHint == "subtle"
		return nil
	}
	if sel.Frame != top {
		p.sel = sourceSpot{Src: *f.Source, Line: f.Line}
	}
	return p.show(*f.Source, f.Line)
}

// execPoint is the key that goes back to the frame that is selected, after the cursor was moved or
// another file was shown.
func (p *SourcePane) execPoint() (bool, tea.Cmd) {
	if p.env.Session().State().Kind != client.StateStopped {
		return true, p.env.Flash("the program is not stopped")
	}
	return true, p.follow()
}

// show makes the pane show the line of the file of the source, asking for its text if it is not the
// file that is shown.
func (p *SourcePane) show(src dap.Source, line int) tea.Cmd {
	key := sourceKey(src)
	p.want = sourceWant{Key: key, Title: SanitizeText(src.Path), Line: line}
	p.failed = ""
	if p.file != nil && p.file.Key() == key {
		p.place(line)
		return nil
	}
	if p.loading[key] {
		return nil // The answer puts the cursor where the last request said.
	}
	p.loading[key] = true
	th, s := p.env.Theme(), p.env.Session()
	return p.env.Call(PaneSource, sourceLoad{Key: key}, func(ctx context.Context) (any, error) {
		text, err := s.SourceText(ctx, src)
		if err != nil {
			return nil, err
		}
		return newSourceFile(th, src, text), nil
	})
}

// loaded takes the answer to a request for the text of a file: it is shown, if it is the file that the
// pane was last asked for, and else the user has gone on to another one, and it is dropped.
func (p *SourcePane) loaded(tag sourceLoad, m ResponseMsg) tea.Cmd {
	delete(p.loading, tag.Key)
	if tag.Key != p.want.Key {
		return nil
	}
	if m.Err != nil {
		p.failed = SanitizeText(m.Err.Error())
		return p.env.FlashError("cannot read " + p.want.Title + ": " + m.Err.Error())
	}
	f, ok := m.Value.(*sourceFile)
	if !ok {
		return nil
	}
	p.file = f
	p.layout()
	p.sc.SetGutter(p.gutterWidth())
	p.refreshMarks()
	p.sc.SetRows(f.Len())
	p.place(p.want.Line)
	return nil
}

// place puts the cursor on the line of the file that is shown, from 1, which scrolls to it if it is not
// in view, and the window back to the first column. A line of 0 leaves the cursor where it is.
func (p *SourcePane) place(line int) {
	p.layout()
	p.sc.Handle(Action{ID: ActNavLeft, Count: math.MaxInt32})
	if line > 0 {
		p.sc.SetCursor(line - 1)
	}
}

// refreshMarks reads the breakpoints of the session, and what they say of the file that is shown.
func (p *SourcePane) refreshMarks() {
	old := p.marks
	p.marks = newSourceMarks(p.file, p.env.Session().Breakpoints())
	if p.file != nil && !old.SameInline(p.marks) {
		p.sc.SetRows(p.file.Len()) // The marks are in the text: the search looks at it again.
	}
}

// goTo shows the place of a GotoMsg: the file, if it names one, and the line.
func (p *SourcePane) goTo(m GotoMsg) tea.Cmd {
	if m.File == "" {
		if p.file != nil {
			p.place(m.Line)
		}
		return nil
	}
	src, ok := p.sourceNamed(m.File)
	if !ok {
		return p.env.FlashError("no source file " + m.File)
	}
	return p.show(src, m.Line)
}

// sourceNamed returns the source of the program that the name stands for, as a breakpoint finds it
// (filematch): the recorded path, or the end of it. It reports false if there is none, or more than one.
func (p *SourcePane) sourceNamed(name string) (dap.Source, bool) {
	sources := p.env.Session().Sources()
	paths := make([]string, len(sources))
	for i, src := range sources {
		paths[i] = src.Path
	}
	found := filematch.NewSet(paths).Match(name)
	if len(found) != 1 {
		return dap.Source{}, false
	}
	return sources[slices.Index(paths, found[0])], true
}
