package tui

import (
	"context"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/dcaiafa/bag3l/internal/debugger/client"
	"github.com/google/go-dap"
)

// This file is the inline values of the Source pane (spec 16.2): after a stop, each line of the function that
// the selected frame is in that assigns variables shows their current values at its end, dimmed. They are off
// until Config.InlineValues or the key of ActInlineValues turns them on.
//
// The values are those of the frame, read with the requests that the Variables pane makes (scopes, and the
// variables of the scopes Locals and Captures), in one request of Env.Async: it is dropped by the root if the
// program ran, or another frame was selected, before it was answered, and the pane drops what it showed as soon
// as the program runs. The lines and the names are the file's (see OwnedLines and Assigned), which the pane has
// lexed already.

const (
	sourceInlineCaptures = "Captures" // The other scope that the values are read from, after Locals.
	sourceInlineMax      = 200        // How many variables of a scope are read.
	sourceInlineKeep     = 200        // How many cells of a value are kept: the rest is cut when it is read.
	sourceInlineGap      = 2          // The cells between the end of a line and its values.
	sourceInlineRoom     = 20         // The values are cut to the room that a line leaves in the pane if it has this much.
)

// sourceInlineTag is the tag of the request for the values of a frame: Seq is the number that the pane gave it,
// and an answer is taken only if it is the number of the last request; Frame is the frame that it is for.
type sourceInlineTag struct {
	Seq   int
	Frame sourceInlineFrame
}

// sourceInlineFrame is the frame that the values are of: the file it is in, and where in it.
type sourceInlineFrame struct {
	Path      string
	Line, Col int
}

// sourceValues is what the Source pane keeps for its inline values, which it reads and changes.
type sourceValues struct {
	On    bool            // Shown, or not.
	Ready bool            // The stop has been read (client.Stopped), so that its frames can be.
	Dirty bool            // A request was not made because the pane is hidden: make it when it is not.
	Seq   int             // The number of the last request, which moves when what was asked or shown is of no use.
	Set   *sourceValueSet // The values of the frame, once they are answered. Nil if there are none.
}

// Drop forgets the values, and the answer of a request that is in flight.
func (in *sourceValues) Drop() {
	in.Seq++
	in.Set = nil
}

// sourceValueSet is the values of the variables of a frame, as text that is safe to show, and the text that
// lines of the file that the frame is in have of them. It is made by newSourceValueSet and does not change, but
// for what it makes of the file when a line is first drawn: it has the lines that are the function's own, and the
// text of each line that was drawn.
type sourceValueSet struct {
	frame  sourceInlineFrame
	values map[string]string

	file  *sourceFile
	owned []bool
	texts map[int]string
}

// newSourceValueSet returns the values of the frame, by the name of the variable.
func newSourceValueSet(frame sourceInlineFrame, values map[string]string) *sourceValueSet {
	return &sourceValueSet{frame: frame, values: values}
}

// Text returns the text that line i of the file f shows at its end: the names that it assigns and that have a
// value, as in » n = 3, line = "a b c", and "" if it shows none. Only the lines of the function that the
// frame is in show values, and only in its file. It is "" for no set at all.
func (s *sourceValueSet) Text(f *sourceFile, i int) string {
	if s == nil || len(s.values) == 0 || f == nil || f.Path() != s.frame.Path || i < 0 || i >= f.Len() {
		return ""
	}
	if s.file != f {
		s.file, s.owned, s.texts = f, f.OwnedLines(s.frame.Line, s.frame.Col), make(map[int]string)
	}
	text, made := s.texts[i]
	if made {
		return text
	}
	if s.owned[i] {
		var parts []string
		for _, name := range f.Assigned(i) {
			value, ok := s.values[name]
			if ok {
				parts = append(parts, name+" = "+value)
			}
		}
		if len(parts) > 0 {
			text = "» " + strings.Join(parts, ", ")
		}
	}
	s.texts[i] = text
	return text
}

// toggleInline is the key of ActInlineValues: it shows the values, or takes them away, and says which.
func (p *SourcePane) toggleInline() tea.Cmd {
	p.values.On = !p.values.On
	say := "inline values off"
	if p.values.On {
		say = "inline values on"
	}
	return tea.Batch(p.env.Flash(say), p.inlineRefresh())
}

// extrasUpdate is Update for what the files source_extras_*.go have: it follows the stop for the inline values,
// takes the answers of the requests for them and for "gd", and forgets a picker that ended. It sees a message after
// the rest of the pane did.
func (p *SourcePane) extrasUpdate(msg tea.Msg) tea.Cmd {
	in := &p.values
	switch m := msg.(type) {
	case ResyncMsg:
		in.Ready = p.env.Session().State().Kind == client.StateStopped
		return p.inlineRefresh()
	case AreaMsg:
		if m.Visible && in.Dirty {
			return p.inlineRefresh()
		}
	case client.StateChanged:
		in.Ready = false // The program ran, or stopped and the stop has not been read yet.
		in.Drop()
	case client.Disconnected:
		in.Ready = false
		in.Drop()
	case client.Stopped:
		in.Ready = true
		return p.inlineRefresh()
	case client.SelectionChanged:
		if in.Ready { // Before the Stopped it is the stop that is being read.
			return p.inlineRefresh()
		}
	case ResponseMsg:
		switch tag := m.Tag.(type) {
		case sourceInlineTag:
			p.inlineAnswered(tag, m)
		case sourceDefTag:
			return p.defAnswered(tag, m)
		}
	case sourcePickerEnded:
		p.pickerEnded(m)
	}
	return nil
}

// inlineRefresh drops the values and asks for those of the selected frame, if they are shown, the pane is
// visible and the frame has a file; a pane that is hidden asks when it is not.
func (p *SourcePane) inlineRefresh() tea.Cmd {
	in := &p.values
	in.Drop()
	if !in.On {
		return nil
	}
	if !p.visible {
		in.Dirty = true
		return nil
	}
	in.Dirty = false
	s := p.env.Session()
	frame, ok := s.SelectedFrame()
	if !ok || !in.Ready || !sourceHasSource(frame) {
		return nil
	}
	tag := sourceInlineTag{Seq: in.Seq, Frame: sourceInlineFrame{Path: frame.Source.Path, Line: frame.Line, Col: frame.Column}}
	return p.env.Async(PaneSource, tag, func(ctx context.Context) (any, error) {
		return sourceInlineFetch(ctx, s, frame)
	})
}

// inlineAnswered takes the values of a frame. The answer of a request that is not the last is of no use, and an
// error leaves the lines as they are: the values are an aid, and not worth a message at every stop.
func (p *SourcePane) inlineAnswered(tag sourceInlineTag, m ResponseMsg) {
	if tag.Seq != p.values.Seq || m.Err != nil {
		return
	}
	values, _ := m.Value.(map[string]string)
	p.values.Set = newSourceValueSet(tag.Frame, values)
}

// sourceInlineFetch reads the values of the variables of a frame: its Locals and then its Captures, so that a
// name has the value that the frame would find for it. A value is the summary that the debuggee gives, made safe
// to show and cut to a length that is kept. It runs on the goroutine of the request, and fails with
// client.ErrStale if the program ran meanwhile.
func sourceInlineFetch(ctx context.Context, s Session, frame dap.StackFrame) (map[string]string, error) {
	values := make(map[string]string)
	err := s.Query(ctx, func(ctx context.Context, conn *client.Conn) error {
		if conn == nil {
			return sourceErrNoConn
		}
		scopes, err := conn.Scopes(ctx, frame.Id)
		if err != nil {
			return err
		}
		for _, name := range []string{variablesLocals, sourceInlineCaptures} {
			i := slices.IndexFunc(scopes, func(sc dap.Scope) bool { return sc.Name == name })
			if i < 0 || scopes[i].VariablesReference <= 0 || scopes[i].NamedVariables+scopes[i].IndexedVariables == 0 {
				continue // There is no such scope, or it has no variables to ask for.
			}
			vars, err := conn.Variables(ctx, dap.VariablesArguments{VariablesReference: scopes[i].VariablesReference, Count: sourceInlineMax})
			if err != nil {
				return err
			}
			for _, v := range vars {
				_, seen := values[v.Name]
				if !seen {
					values[v.Name] = ansi.Truncate(SanitizeText(v.Value), sourceInlineKeep, "…")
				}
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return values, nil
}

// inlineSuffix returns what line i of the file ends with in the window of w cells: the gap, and the values of the
// line in the dim paint, cut to the room that the line leaves if there is some (so that the cut shows), and else
// to the width of the pane, which a window that is scrolled to the right shows. It is "" for a line that has none.
func (p *SourcePane) inlineSuffix(i, w int) string {
	text := p.values.Set.Text(p.file, i)
	if text == "" {
		return ""
	}
	limit := w - p.gutterWidth() - sourceInlineGap
	room := limit - ansi.StringWidth(p.file.Text(i, p.marks.Inline(i+1)))
	if room >= sourceInlineRoom {
		limit = room
	}
	if limit <= 0 {
		return ""
	}
	return p.env.Theme().Dim.Apply(strings.Repeat(" ", sourceInlineGap) + ansi.Truncate(text, limit, "…"))
}
