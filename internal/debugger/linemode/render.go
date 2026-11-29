package linemode

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/dcaiafa/bag3l/internal/debugger/cmds"
)

// renderer turns what the front end has to show into text, and keeps no other state than
// what it needs for that. The text renderer is the one for a person (and for a tool that
// reads a transcript), and the JSON renderer (render_json.go) is the one for --json. The
// front end calls it with its lock held, so it is not safe for concurrent use, and does
// not need to be.
type renderer interface {
	// result renders the answer of a command. command is the canonical name of the command
	// that it answers, and is empty for a stop or the exit that no command waited for. at
	// is what the front end looked up for the frame that the result shows (the one of a
	// Stop, of frame, up and down, and of coroutine), and is nil for the other results.
	result(command string, res cmds.Result, at *place) string

	// failure renders the error of a command. where says where in a script it was, and is
	// empty for a command that was typed.
	failure(where string, err error) string

	// output renders what the debuggee wrote: category is the one of the output event
	// ("stdout", "stderr" or "console"), and the text is not necessarily whole lines.
	output(category, text string) string

	// notice renders a message of the front end.
	notice(text string) string

	// coroutine renders the start (or the end) of the coroutine with the id.
	coroutine(id int, started bool) string

	// removed renders the removal of a watchpoint that the debuggee did by itself.
	removed(w cmds.WatchpointRemoved) string

	// disconnected renders the loss of the connection to the debuggee, whose cause is err.
	disconnected(err error) string

	// endLine ends the line of the output of the debuggee that has no end yet, if there is
	// one: what the front end writes next starts a line.
	endLine() string
}

// place is a frame with what the front end looks up to show it: the arguments of its
// function, and the line of the source that it is at, or in IL mode its instruction.
type place struct {
	frame cmds.Frame

	args    []cmds.Variable
	hasArgs bool

	source    string // The text of the line frame.Line.
	hasSource bool

	instr    string // The text of the instruction, and its place in the function.
	ip       int
	hasInstr bool

	// displays are the display expressions that a stop shows after its lines, evaluated
	// for it; displaysErr says why they are not, if they could not be.
	displays    []cmds.Display
	displaysErr error
}

// describe is the frame as a stop shows it: "count (path="notes.txt") at wc.b3:11".
func (p *place) describe() string {
	s := Sanitize(p.frame.Function)
	if p.hasArgs {
		parts := make([]string, len(p.args))
		for i, v := range p.args {
			parts[i] = Sanitize(v.Name) + "=" + Sanitize(v.Value)
		}
		s += " (" + strings.Join(parts, ", ") + ")"
	}
	if p.frame.File != "" && p.frame.Line > 0 {
		s += fmt.Sprintf(" at %s:%d", Sanitize(p.frame.File), p.frame.Line)
	}
	return s
}

// writeLine writes the line of source that the frame is at, or its instruction.
func (p *place) writeLine(b *strings.Builder) {
	switch {
	case p.hasInstr:
		fmt.Fprintf(b, "%s+%d\t%s\n", Sanitize(p.frame.Function), p.ip, Sanitize(p.instr))
	case p.hasSource:
		fmt.Fprintf(b, "%d\t%s\n", p.frame.Line, Sanitize(p.source))
	}
}

// textRenderer is the renderer of line mode: plain text, for a person, or for a tool that
// reads the text of a transcript.
type textRenderer struct {
	// terminal says that the output is a terminal: what the debuggee wrote is shown as it
	// is. Otherwise each of its lines is prefixed with its stream, out| or err| (spec 17).
	terminal bool

	inLine bool   // A line of the output of the debuggee has no end yet...
	tag    string // ...and this is its prefix.
}

func (r *textRenderer) endLine() string {
	if !r.inLine {
		return ""
	}
	r.inLine = false
	return "\n"
}

func (r *textRenderer) notice(text string) string {
	return r.endLine() + Sanitize(text) + "\n"
}

// coroutine shows nothing: a person is told of the coroutines by the commands that list them.
func (r *textRenderer) coroutine(id int, started bool) string { return "" }

// removed tells that a watchpoint is gone, and why: "Watchpoint 2 (n) was removed: the frame of
// the variable has exited".
func (r *textRenderer) removed(w cmds.WatchpointRemoved) string {
	return r.notice(fmt.Sprintf("Watchpoint %d (%s) was removed: %s", w.Breakpoint.ID, w.Breakpoint.Target.Expr, w.Reason))
}

func (r *textRenderer) disconnected(err error) string {
	return r.notice("Lost the connection to the debuggee: " + err.Error())
}

func (r *textRenderer) failure(where string, err error) string {
	return r.endLine() + "Error: " + Sanitize(where+err.Error()) + "\n"
}

func (r *textRenderer) output(category, text string) string {
	tag := ""
	if !r.terminal {
		tag = map[string]string{"stdout": "out|", "stderr": "err|"}[category]
	}
	var b strings.Builder
	if r.inLine && r.tag != tag {
		b.WriteString(r.endLine()) // Another stream, or a notice of the debuggee: its own line.
	}
	text = Sanitize(text)
	for text != "" {
		line, rest, found := strings.Cut(text, "\n")
		if !r.inLine {
			b.WriteString(tag)
		}
		b.WriteString(line)
		r.inLine, r.tag = !found, tag
		if found {
			b.WriteByte('\n')
		}
		text = rest
	}
	return b.String()
}

// result renders an answer with the function of its type below.
func (r *textRenderer) result(command string, res cmds.Result, at *place) string {
	switch res.(type) {
	case cmds.Quit, cmds.RunScript, cmds.ConfirmationNeeded:
		return "" // The front end acts on these, and has nothing to show.
	}
	var b strings.Builder
	b.WriteString(r.endLine())
	switch res := res.(type) {
	case cmds.Stop:
		writeStop(&b, res, at)
	case cmds.Exited:
		writeExited(&b, res)
	case cmds.Detached:
		b.WriteString("Detached; the program keeps running\n")
	case cmds.Reconnected:
		b.WriteString("Connected to the debuggee again\n")
	case cmds.Signaled:
		writeSignaled(&b, res)
	case cmds.StdinSent:
		writeStdinSent(&b, res)
	case cmds.BreakpointAdded:
		writeBreakpointAdded(&b, res)
	case cmds.WatchpointAdded:
		writeWatchpointAdded(&b, res)
	case cmds.BreakpointList:
		writeBreakpoints(&b, res)
	case cmds.Deleted:
		writeDeleted(&b, res)
	case cmds.Toggled:
		writeToggled(&b, res)
	case cmds.Backtrace:
		writeBacktrace(&b, res)
	case cmds.SelectedFrame:
		writeFrame(&b, res.Frame, at)
	case cmds.CoroutineList:
		writeCoroutines(&b, res)
	case cmds.SelectedCoroutine:
		writeCoroutine(&b, res, at)
	case cmds.VariableList:
		writeVariables(&b, res)
	case cmds.SourceListing:
		writeListing(&b, res)
	case cmds.Disassembly:
		writeDisassembly(&b, res)
	case cmds.SourceList:
		writeSources(&b, res)
	case cmds.FunctionList:
		writeFunctions(&b, res)
	case cmds.PackageList:
		writePackages(&b, res)
	case cmds.Status:
		writeStatus(&b, res)
	case cmds.Printed:
		writePrinted(&b, res)
	case cmds.Assigned:
		writeAssigned(&b, res)
	case cmds.TypeOf:
		writeTypeOf(&b, res)
	case cmds.DisplayAdded:
		writeDisplayAdded(&b, res)
	case cmds.Undisplayed:
		writeUndisplayed(&b, res)
	case cmds.ErrorFilterList:
		writeErrorFilters(&b, res)
	case cmds.ModeSet:
		fmt.Fprintf(&b, "Mode: %s\n", res.Mode)
	case cmds.Help:
		b.WriteString(strings.TrimRight(res.Text, "\n") + "\n")
	default:
		fmt.Fprintf(&b, "(an answer of kind %q, which line mode cannot show)\n", res.Kind())
	}
	return b.String()
}

// question is what the front end asks the user of a command that needs consent.
func question(c cmds.ConfirmationNeeded) string {
	switch c.Action {
	case cmds.ConfirmDeleteAll:
		if c.Count == 1 {
			return "Delete the breakpoint?"
		}
		return fmt.Sprintf("Delete all %d breakpoints?", c.Count)
	case cmds.ConfirmDetachStopped:
		return "The program is stopped, and quitting lets it run. Quit anyway?"
	default:
		return c.Command + ": are you sure?"
	}
}

// writeStop writes the notice of a stop (spec 17): a line with the reason and where, then
// the line of source (or the instruction), then what a watchpoint changed, then $ret for
// finish, then the display expressions.
func writeStop(b *strings.Builder, s cmds.Stop, at *place) {
	label := stopLabel(s)
	if at == nil {
		b.WriteString(label + "\n")
	} else {
		b.WriteString(label + ", " + at.describe() + "\n")
		at.writeLine(b)
	}
	for _, c := range s.Changes {
		writeChange(b, c)
	}
	for _, v := range s.Ret {
		fmt.Fprintf(b, "Value returned is %s = %s\n", Sanitize(v.Name), Sanitize(v.Value))
	}
	if at != nil {
		writeDisplays(b, at.displays)
	}
}

// writeChange writes what a watchpoint changed, as "Watchpoint 1: n changed from 0 to 4".
func writeChange(b *strings.Builder, c cmds.StopChange) {
	what := Sanitize(c.Expr) + " changed from " + valueText(c.Old) + " to " + valueText(c.New)
	if c.Breakpoint > 0 {
		what = fmt.Sprintf("Watchpoint %d: %s", c.Breakpoint, what)
	}
	b.WriteString(what + "\n")
}

// valueText is a value that a watched location had: the summary of the debuggee, or <absent>
// for a location that had none (an entry that was deleted, an index past the end).
func valueText(v cmds.DataValue) string {
	if v.Absent {
		return "<absent>"
	}
	return Sanitize(v.Value)
}

// stopLabel says why the program stopped.
func stopLabel(s cmds.Stop) string {
	switch s.Reason {
	case "":
		return "Stopped"
	case "entry":
		return "Entry"
	case "step":
		return "Step"
	case "pause":
		return "Paused"
	case "breakpoint", "function breakpoint", "instruction breakpoint":
		return idList("Breakpoint", s.Breakpoints)
	case "data breakpoint":
		return idList("Watchpoint", s.Breakpoints)
	case "exception":
		return errorLabel(s)
	default:
		return Sanitize(strings.ToUpper(s.Reason[:1]) + s.Reason[1:])
	}
}

// errorLabel says which error a stop at an error is at: the kind of the error, which is the
// description of the stop, and its message, which is its text: "Runtime error: divide by
// zero". A debuggee that says neither has "Error".
func errorLabel(s cmds.Stop) string {
	kind := Sanitize(s.Description)
	if kind == "" {
		kind = "error"
	}
	first, size := utf8.DecodeRuneInString(kind)
	label := string(unicode.ToUpper(first)) + kind[size:]
	if s.Text != "" {
		label += ": " + Sanitize(s.Text)
	}
	return label
}

// idList is the noun and the ids: "Breakpoint 1", "Breakpoints 1 and 2", "Breakpoints 1, 2
// and 3", and the noun alone if there are none.
func idList(noun string, ids []int) string {
	parts := make([]string, len(ids))
	for i, id := range ids {
		parts[i] = strconv.Itoa(id)
	}
	switch len(ids) {
	case 0:
		return noun
	case 1:
		return noun + " " + parts[0]
	}
	last := len(parts) - 1
	return noun + "s " + strings.Join(parts[:last], ", ") + " and " + parts[last]
}

// writeErrorFilters writes the error filters that catch answers, a line for each: the name
// and on or off.
func writeErrorFilters(b *strings.Builder, l cmds.ErrorFilterList) {
	rows := make([][]string, len(l.Filters))
	for i, f := range l.Filters {
		state := "off"
		if f.On {
			state = "on"
		}
		rows[i] = []string{Sanitize(f.Name), state}
	}
	b.WriteString(table(rows))
}

func writeExited(b *strings.Builder, e cmds.Exited) {
	fmt.Fprintf(b, "Program exited with code %d\n", e.ExitCode)
}

func writeSignaled(b *strings.Builder, s cmds.Signaled) {
	fmt.Fprintf(b, "Sent %s to the debuggee\n", s.Signal)
}

func writeStdinSent(b *strings.Builder, s cmds.StdinSent) {
	fmt.Fprintf(b, "Sent %d bytes to the standard input of the debuggee\n", s.Bytes)
}

func writeDeleted(b *strings.Builder, d cmds.Deleted) {
	if len(d.IDs) == 0 {
		b.WriteString("No breakpoints\n")
		return
	}
	fmt.Fprintf(b, "Deleted %s\n", idList("breakpoint", d.IDs))
}

func writeToggled(b *strings.Builder, t cmds.Toggled) {
	verb := map[bool]string{true: "Enabled", false: "Disabled"}[t.Enabled]
	fmt.Fprintf(b, "%s %s\n", verb, idList("breakpoint", t.IDs))
}

func writeBreakpointAdded(b *strings.Builder, added cmds.BreakpointAdded) {
	bp := added.Breakpoint
	if bp.Verified {
		fmt.Fprintf(b, "Breakpoint %d at %s\n", bp.ID, boundText(bp))
		return
	}
	fmt.Fprintf(b, "Breakpoint %d (%s) is not bound%s\n", bp.ID, targetText(bp.Target), messageText(bp))
}

// writeWatchpointAdded writes the answer of watch: "Watchpoint 1: n (local of main)", or that
// the debuggee did not bind it.
func writeWatchpointAdded(b *strings.Builder, added cmds.WatchpointAdded) {
	bp := added.Breakpoint
	if bp.Verified {
		fmt.Fprintf(b, "Watchpoint %d: %s\n", bp.ID, watchedText(bp))
		return
	}
	fmt.Fprintf(b, "Watchpoint %d (%s) is not bound%s\n", bp.ID, Sanitize(bp.Target.Expr), messageText(bp))
}

// watchedText is what a watchpoint watches: the description that the debuggee gave of the
// location, and what was written if it gave none.
func watchedText(bp cmds.Breakpoint) string {
	if bp.Description != "" {
		return Sanitize(bp.Description)
	}
	return Sanitize(bp.Target.Expr)
}

// writeBreakpoints writes the breakpoint list as a table.
func writeBreakpoints(b *strings.Builder, l cmds.BreakpointList) {
	if len(l.Breakpoints) == 0 {
		b.WriteString("No breakpoints\n")
		return
	}
	rows := [][]string{{"Num", "Enb", "Hits", "What"}}
	for _, bp := range l.Breakpoints {
		enabled := map[bool]string{true: "y", false: "n"}[bp.Enabled]
		what := boundText(bp)
		switch {
		case bp.Target.Kind == cmds.TargetData && bp.Verified:
			what = "watch " + watchedText(bp)
		case !bp.Verified:
			what = targetText(bp.Target) + " (not bound" + strings.TrimPrefix(messageText(bp), ":") + ")"
		}
		rows = append(rows, []string{strconv.Itoa(bp.ID), enabled, strconv.Itoa(bp.Hits), what})
	}
	b.WriteString(table(rows))
}

// boundText is where a breakpoint is: "wc.b3:11 (count)".
func boundText(bp cmds.Breakpoint) string {
	var s string
	switch {
	case bp.Bound.File != "" && bp.Bound.Line > 0:
		s = fmt.Sprintf("%s:%d", Sanitize(bp.Bound.File), bp.Bound.Line)
	case bp.Bound.Address != "":
		s = bp.Bound.Address
	default:
		s = targetText(bp.Target)
	}
	if bp.InFunction != "" {
		s += " (" + Sanitize(bp.InFunction) + ")"
	}
	return s
}

// targetText is what a breakpoint was asked for.
func targetText(t cmds.Target) string {
	switch t.Kind {
	case cmds.TargetSource:
		s := fmt.Sprintf("%s:%d", Sanitize(t.File), t.Line)
		if t.Column > 0 {
			s += fmt.Sprintf(":%d", t.Column)
		}
		return s
	case cmds.TargetFunction:
		return Sanitize(t.Function)
	case cmds.TargetData:
		return "watch " + Sanitize(t.Expr)
	default:
		return "*" + t.Address
	}
}

// messageText is why the debuggee did not bind a breakpoint, after a colon.
func messageText(bp cmds.Breakpoint) string {
	if bp.Message == "" {
		return ""
	}
	return ": " + Sanitize(bp.Message)
}

// writeBacktrace writes the stacks. The columns are the example of spec 17.
func writeBacktrace(b *strings.Builder, bt cmds.Backtrace) {
	for i, st := range bt.Stacks {
		if bt.All {
			if i > 0 {
				b.WriteByte('\n')
			}
			fmt.Fprintf(b, "Coroutine %d (%s)\n", st.Coroutine, Sanitize(shortName(st.Name)))
		}
		width := 10
		for _, f := range st.Frames {
			width = max(width, utf8.RuneCountInString(Sanitize(f.Function)))
		}
		for _, f := range st.Frames {
			loc := ""
			switch {
			case f.Native:
				loc = "(native)"
			case f.File != "" && f.Line > 0:
				loc = fmt.Sprintf("%s:%d", Sanitize(f.File), f.Line)
			}
			line := fmt.Sprintf("#%-2d %-*s %s", f.Index, width, Sanitize(f.Function), loc)
			b.WriteString(strings.TrimRight(line, " ") + "\n")
		}
		if st.Total > len(st.Frames) {
			fmt.Fprintf(b, "(%d more frames)\n", st.Total-len(st.Frames))
		}
	}
}

// writeFrame writes a frame the way frame, up and down show it: its number, where it is,
// and its line of source.
func writeFrame(b *strings.Builder, f cmds.Frame, at *place) {
	if at == nil {
		at = &place{frame: f}
	}
	fmt.Fprintf(b, "#%d  %s\n", f.Index, at.describe())
	at.writeLine(b)
}

// shortName is the name of a coroutine without its id: "co 2: worker" is "worker".
func shortName(name string) string {
	rest, ok := strings.CutPrefix(name, "co ")
	if !ok {
		return name
	}
	_, after, found := strings.Cut(rest, ": ")
	if !found {
		return name
	}
	return after
}

// coroutineState is "running", "blocked in dbg.block" and so on.
func coroutineState(c cmds.Coroutine) string {
	if c.BlockedIn != "" {
		return c.State + " in " + Sanitize(c.BlockedIn)
	}
	return c.State
}

// writeCoroutine writes the coroutine that coroutine shows, and its selected frame.
func writeCoroutine(b *strings.Builder, sc cmds.SelectedCoroutine, at *place) {
	c := sc.Coroutine
	fmt.Fprintf(b, "Coroutine %d (%s) is %s\n", c.ID, Sanitize(shortName(c.Name)), coroutineState(c))
	if sc.Frame != nil {
		writeFrame(b, *sc.Frame, at)
	}
}

func writeCoroutines(b *strings.Builder, l cmds.CoroutineList) {
	rows := [][]string{}
	for _, c := range l.Coroutines {
		mark := " "
		if c.Selected {
			mark = "*"
		}
		where := ""
		if c.Function != "" {
			where = Sanitize(c.Function)
			if c.File != "" && c.Line > 0 {
				where += fmt.Sprintf(" at %s:%d", Sanitize(c.File), c.Line)
			}
		}
		rows = append(rows, []string{fmt.Sprintf("%s%2d", mark, c.ID), Sanitize(shortName(c.Name)), coroutineState(c), where})
	}
	b.WriteString(table(rows))
}

// writeVariables writes "name = value", with the names aligned.
func writeVariables(b *strings.Builder, list cmds.VariableList) {
	if len(list.Variables) == 0 {
		fmt.Fprintf(b, "No %s\n", strings.ToLower(list.Scope))
		return
	}
	width := 0
	for _, v := range list.Variables {
		width = max(width, utf8.RuneCountInString(Sanitize(v.Name)))
	}
	for _, v := range list.Variables {
		fmt.Fprintf(b, "%-*s = %s\n", width, Sanitize(v.Name), Sanitize(v.Value))
	}
	if list.Total > len(list.Variables) {
		fmt.Fprintf(b, "(%d more not shown)\n", list.Total-len(list.Variables))
	}
}

// marks is the two characters that a line of a listing starts with: B if a breakpoint is
// at it, and > if the selected frame is.
func marks(breakpoints []int, current bool) string {
	m := []byte("  ")
	if len(breakpoints) > 0 {
		m[0] = 'B'
	}
	if current {
		m[1] = '>'
	}
	return string(m)
}

func writeListing(b *strings.Builder, l cmds.SourceListing) {
	width := 1
	if len(l.Lines) > 0 {
		width = len(strconv.Itoa(l.Lines[len(l.Lines)-1].Number))
	}
	for _, line := range l.Lines {
		fmt.Fprintf(b, "%s %*d\t%s\n", marks(line.Breakpoints, line.Current), width, line.Number, Sanitize(line.Text))
	}
}

func writeDisassembly(b *strings.Builder, d cmds.Disassembly) {
	fmt.Fprintf(b, "Dump of %s", Sanitize(d.Function))
	if d.File != "" && d.Line > 0 {
		fmt.Fprintf(b, " (%s:%d)", Sanitize(d.File), d.Line)
	}
	b.WriteString("\n")
	width := len(strconv.Itoa(max(len(d.Instructions)-1, 0)))
	rows := [][]string{}
	for i, in := range d.Instructions {
		loc := ""
		if in.File != "" && in.Line > 0 {
			loc = fmt.Sprintf("%s:%d", Sanitize(in.File), in.Line)
		}
		rows = append(rows, []string{fmt.Sprintf("%s %*d", marks(in.Breakpoints, in.Current), width, i), Sanitize(in.Text), loc})
	}
	b.WriteString(table(rows))
	if d.Total > len(d.Instructions) {
		fmt.Fprintf(b, "(%d more instructions)\n", d.Total-len(d.Instructions))
	}
}

func writeSources(b *strings.Builder, l cmds.SourceList) {
	rows := [][]string{}
	for _, src := range l.Sources {
		sum := ""
		if src.Checksum != "" {
			sum = "sha256:" + src.Checksum[:min(len(src.Checksum), 12)]
		}
		rows = append(rows, []string{Sanitize(src.Path), sum})
	}
	b.WriteString(table(rows))
}

func writeFunctions(b *strings.Builder, l cmds.FunctionList) {
	rows := [][]string{{"Function", "Location", "Kind", "Instructions"}}
	for _, f := range l.Functions {
		loc := "-"
		if f.File != "" && f.Line > 0 {
			loc = fmt.Sprintf("%s:%d", Sanitize(f.File), f.Line)
		}
		rows = append(rows, []string{Sanitize(f.Name), loc, Sanitize(f.Kind), strconv.Itoa(f.Instructions)})
	}
	b.WriteString(table(rows))
}

// writePackages writes the packages of the program: the builtin ones on one line, and
// the others with their imports and globals. Of the imports, the ones that every file
// has (the builtin packages) are left out.
func writePackages(b *strings.Builder, l cmds.PackageList) {
	var builtin []string
	for _, p := range l.Packages {
		if p.Builtin {
			builtin = append(builtin, Sanitize(p.Name))
			continue
		}
		b.WriteString(Sanitize(p.Name) + "\n")
		for _, imp := range p.Imports {
			if imp.File == "" {
				continue
			}
			named := Sanitize(imp.Name)
			if imp.Name != imp.Package {
				named += " = " + Sanitize(imp.Package)
			}
			fmt.Fprintf(b, "  import %s (%s)\n", named, Sanitize(imp.File))
		}
		for _, g := range p.Globals {
			fmt.Fprintf(b, "  global %s", Sanitize(g.Name))
			if g.File != "" && g.Line > 0 {
				fmt.Fprintf(b, " (%s:%d)", Sanitize(g.File), g.Line)
			}
			b.WriteString("\n")
		}
	}
	if len(builtin) > 0 {
		b.WriteString("Builtin packages: " + strings.Join(builtin, ", ") + "\n")
	}
}

func writeStatus(b *strings.Builder, s cmds.Status) {
	fmt.Fprintf(b, "State: %s", s.State)
	switch {
	case s.Stop != nil:
		fmt.Fprintf(b, " (%s)", Sanitize(s.Stop.Reason))
	case s.Exited != nil:
		fmt.Fprintf(b, " (exit code %d)", s.Exited.ExitCode)
	case s.Error != "":
		fmt.Fprintf(b, " (%s)", Sanitize(s.Error))
	}
	b.WriteString("\n")
	if s.Selected != nil && s.Selected.Frame != nil {
		fmt.Fprintf(b, "Selected: coroutine %d, frame #%d %s\n", s.Selected.Coroutine.ID, s.Selected.Frame.Index,
			(&place{frame: *s.Selected.Frame}).describe())
	}
	fmt.Fprintf(b, "Mode: %s\n", s.Mode)
	d := s.Debuggee
	switch {
	case d != nil:
		fmt.Fprintf(b, "Program: %s\n", Sanitize(strings.Join(append([]string{d.Program}, d.Args...), " ")))
		fmt.Fprintf(b, "Directory: %s\n", Sanitize(d.WorkingDirectory))
		fmt.Fprintf(b, "Debuggee: bag3l %s, debugger protocol %d, %s\n", Sanitize(d.VMVersion), d.ProtocolVersion, Sanitize(d.State))
	case s.DebuggeeError != "":
		fmt.Fprintf(b, "Debuggee: not available (%s)\n", Sanitize(s.DebuggeeError))
	}
}

// table formats rows as lines: every cell but the last of a row is padded to the width of
// the widest in its column, and the columns are two spaces apart.
func table(rows [][]string) string {
	var widths []int
	for _, row := range rows {
		for i, cell := range row {
			if i == len(widths) {
				widths = append(widths, 0)
			}
			widths[i] = max(widths[i], utf8.RuneCountInString(cell))
		}
	}
	var b strings.Builder
	for _, row := range rows {
		var line strings.Builder
		for i, cell := range row {
			line.WriteString(cell)
			if i < len(row)-1 {
				line.WriteString(strings.Repeat(" ", widths[i]-utf8.RuneCountInString(cell)+2))
			}
		}
		b.WriteString(strings.TrimRight(line.String(), " ") + "\n")
	}
	return b.String()
}
