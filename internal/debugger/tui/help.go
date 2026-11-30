package tui

import (
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// This file is the help overlay (spec 16.3, F1 and ?): a box over the screen that lists the key
// bindings in force for the pane that has the focus, which it is generated from the key map for, so
// that a key that was remapped is the key that it shows. It has what the overlay is made of
// (helpOverlay), the part of the root model that handles its keys, and KeyLabel, which writes a
// key the way that the overlay and the status bar show it.

// A key as a person reads it.

// modifierLabels are the modifiers of a key name, as tea.Key.Keystroke writes them, and their labels.
var modifierLabels = []struct{ prefix, label string }{
	{"ctrl+", "Ctrl-"}, {"alt+", "Alt-"}, {"shift+", "Shift-"},
	{"meta+", "Meta-"}, {"hyper+", "Hyper-"}, {"super+", "Super-"},
}

// namedKeyLabels are the labels of the keys that have a name and not a character, but for the
// function keys, which are "F" and their number. The arrows are the ones that the tables of spec
// 16.3 use.
var namedKeyLabels = map[string]string{
	"enter": "Enter", "tab": "Tab", "backspace": "Backspace", "esc": "Esc", "space": "Space",
	"up": "↑", "down": "↓", "left": "←", "right": "→",
	"insert": "Insert", "delete": "Delete", "pgup": "PgUp", "pgdown": "PgDn", "home": "Home", "end": "End",
}

// KeyLabel returns a key sequence, spelled as a Binding spells it (the names that KeyName makes,
// separated by spaces), as a person reads it: "ctrl+w h" is "Ctrl-w h", "shift+f11" is
// "Shift-F11", "pgdown" is "PgDn", "f1" is "F1" and "up" is "↑". A key that is a character is
// left as it is ("G", "?", "] c"), and so is a name that is not that of a key.
func KeyLabel(seq string) string {
	keys := strings.Fields(seq)
	for i, key := range keys {
		keys[i] = keyLabel(key)
	}
	return strings.Join(keys, " ")
}

// cutModifiers splits the modifiers off a key name: their labels, in the order that the name has
// them, and the rest of the name.
func cutModifiers(name string) (labels []string, rest string) {
	rest = name
	for found := true; found; {
		found = false
		for _, mod := range modifierLabels {
			after, ok := strings.CutPrefix(rest, mod.prefix)
			if ok && after != "" {
				labels = append(labels, mod.label)
				rest, found = after, true
				break
			}
		}
	}
	return labels, rest
}

// keyLabel returns the label of one key name: the labels of its modifiers, and the label of the key.
func keyLabel(name string) string {
	mods, rest := cutModifiers(name)
	label, ok := namedKeyLabels[rest]
	switch {
	case ok:
	case isFunctionKey(rest):
		label = "F" + rest[1:]
	default:
		label = rest
	}
	return strings.Join(mods, "") + label
}

// isCharacterSeq reports whether every key of the key sequence is a character, which may be held
// with ctrl or alt ("c", "G", "ctrl+f", "] c"), and not a key that has a name: a function key, an
// arrow, a page key, Enter, Tab. The letters are the primary keys of the key map (spec 16.3).
func isCharacterSeq(seq string) bool {
	for _, name := range strings.Fields(seq) {
		_, rest := cutModifiers(name)
		if namedKeys[rest] {
			return false
		}
	}
	return true
}

// letterKeysFirst returns the key sequences of a binding in the order that the help lists them: the
// ones that are characters first ("c" before "f5", "ctrl+f" before "pgdown"), each kind in the
// order that the binding has them.
func letterKeysFirst(seqs []string) []string {
	out := make([]string, 0, len(seqs))
	for _, seq := range seqs {
		if isCharacterSeq(seq) {
			out = append(out, seq)
		}
	}
	for _, seq := range seqs {
		if !isCharacterSeq(seq) {
			out = append(out, seq)
		}
	}
	return out
}

// splitChord returns the two keys of a chord whose second key is a letter or a digit.
func splitChord(seq string) (first, last string, ok bool) {
	keys := strings.Fields(seq)
	if len(keys) != 2 {
		return "", "", false
	}
	r, size := utf8.DecodeRuneInString(keys[1])
	if size != len(keys[1]) || !(unicode.IsLetter(r) || unicode.IsDigit(r)) {
		return "", "", false
	}
	return keys[0], keys[1], true
}

// compactKeys returns the labels of the key sequences of a row, one for each, except that the
// chords that follow each other, start with the same key and end in a letter or a digit are written
// as one: "Ctrl-w h/j/k/l" for the four of them, so that a row does not take a line for each.
func compactKeys(seqs []string) []string {
	var out []string
	for i := 0; i < len(seqs); {
		first, last, ok := splitChord(seqs[i])
		if !ok {
			out = append(out, KeyLabel(seqs[i]))
			i++
			continue
		}
		ends := []string{last}
		i++
		for i < len(seqs) {
			next, end, ok := splitChord(seqs[i])
			if !ok || next != first {
				break
			}
			ends = append(ends, end)
			i++
		}
		out = append(out, KeyLabel(first)+" "+strings.Join(ends, "/"))
	}
	return out
}

// wrapLabels puts the labels in lines of at most width cells, separated by commas, and breaks
// between two labels and never in one.
func wrapLabels(labels []string, width int) []string {
	var lines []string
	cur := ""
	for _, label := range labels {
		switch {
		case cur == "":
			cur = label
		case ansi.StringWidth(cur)+2+ansi.StringWidth(label) <= width:
			cur += ", " + label
		default:
			lines = append(lines, cur+",")
			cur = label
		}
	}
	return append(lines, cur)
}

// The content of the overlay.

// paneNames are the names of the panes, as their titles start.
var paneNames = map[PaneID]string{
	PaneSource: "Source", PaneDisassembly: "Disassembly", PaneVariables: "Variables", PaneWatch: "Watch",
	PaneILStack: "IL Stack", PaneStack: "Stack", PaneCoroutines: "Coroutines", PaneBreakpoints: "Breakpoints",
	PaneOutput: "Output", PaneConsole: "Console",
}

// paneName returns the name of the pane that the help gives it.
func paneName(id PaneID) string {
	name, ok := paneNames[id]
	if !ok {
		return string(id)
	}
	return name
}

// helpRow is a line of the help, before it is laid out: the key sequences of one or more bindings
// that do the same, and what they do.
type helpRow struct {
	action ActionID
	keys   []string // As the bindings spell them.
	text   string
}

// helpSection is a heading of the help and the rows under it.
type helpSection struct {
	title string
	rows  []helpRow
}

// helpSections returns what the help says for the pane that has the focus, from the key map: the
// bindings that are in force there, grouped by scope, nearest first, as the keys are looked up (the
// pane's own, the navigation, the global ones). Bindings that follow each other and do the same
// thing, with the same text (Ctrl-w and each of h, j, k and l), make one row. A scope that has no
// binding in force is left out.
func helpSections(km *KeyMap, pane PaneID) []helpSection {
	rows := make(map[Group][]helpRow)
	for _, b := range km.Bindings() {
		if !b.ActiveIn(pane) {
			continue
		}
		text := SanitizeText(b.Help)
		if text == "" {
			text = string(b.Action)
		}
		list := rows[b.Group]
		last := len(list) - 1
		if last >= 0 && list[last].action == b.Action && list[last].text == text {
			list[last].keys = append(list[last].keys, b.Keys...)
		} else {
			list = append(list, helpRow{action: b.Action, keys: slices.Clone(b.Keys), text: text})
		}
		rows[b.Group] = list
	}
	var out []helpSection
	for _, s := range []struct {
		group Group
		title string
	}{
		{GroupPane, "Keys of the " + paneName(pane) + " pane"},
		{GroupNav, "Navigation, in any pane"},
		{GroupGlobal, "Global keys"},
	} {
		if len(rows[s.group]) > 0 {
			out = append(out, helpSection{title: s.title, rows: rows[s.group]})
		}
	}
	return out
}

// layoutHelp lays the sections out in w cells: a heading for each, in bold, and under it a row for
// each binding, with the keys in a column and what they do after it; a row is as many lines as the
// longer of the two takes. The sections are separated by an empty line.
func layoutHelp(sections []helpSection, w int, th *Theme) []string {
	const indent, gap = 2, 2
	type row struct {
		labels []string
		text   string
	}
	laid := make([][]row, len(sections))
	keysW := 0
	for i, s := range sections {
		for _, r := range s.rows {
			labels := compactKeys(letterKeysFirst(r.keys))
			laid[i] = append(laid[i], row{labels: labels, text: r.text})
			keysW = max(keysW, ansi.StringWidth(strings.Join(labels, ", ")))
		}
	}
	keysW = min(keysW, max(w/3, 12))
	textW := max(w-indent-keysW-gap, 8)

	var lines []string
	for i, s := range sections {
		if i > 0 {
			lines = append(lines, "")
		}
		lines = append(lines, th.Bold.Apply(s.title))
		for _, r := range laid[i] {
			keyLines := wrapLabels(r.labels, keysW)
			textLines := strings.Split(ansi.Wrap(r.text, textW, ""), "\n")
			for j := range max(len(keyLines), len(textLines)) {
				var keys, text string
				if j < len(keyLines) {
					keys = ansi.Truncate(keyLines[j], keysW, "…")
				}
				if j < len(textLines) {
					text = textLines[j]
				}
				pad := strings.Repeat(" ", keysW-ansi.StringWidth(keys)+gap)
				lines = append(lines, strings.Repeat(" ", indent)+th.Accent.Apply(keys)+pad+text)
			}
		}
	}
	return lines
}

// closeKeys returns the keys that close the overlay, for its bottom border: Esc and q, which always
// do, and the keys that open it.
func closeKeys(km *KeyMap) string {
	labels := []string{"Esc", "q"}
	for _, b := range km.Bindings() {
		if b.Action != ActHelp {
			continue
		}
		for _, seq := range letterKeysFirst(b.Keys) {
			label := KeyLabel(seq)
			if !slices.Contains(labels, label) {
				labels = append(labels, label)
			}
		}
	}
	return strings.Join(labels, ", ") + " close"
}

// helpHintOf returns what the status bar says of the help: the label of the key that opens it, and
// "help" ("F1 help"), or nothing if no key opens it. The function key is the one it names when the
// binding has one, as the mockup of spec 16.1 does, and else the first key of the binding.
func helpHintOf(km *KeyMap) string {
	for _, b := range km.Bindings() {
		if b.Action != ActHelp {
			continue
		}
		key := letterKeysFirst(b.Keys)[0]
		for _, seq := range b.Keys {
			if isFunctionKey(seq) {
				key = seq
				break
			}
		}
		return KeyLabel(key) + " help"
	}
	return ""
}

// againKeyOf returns the label of the key that starts the session again (ActRestart): the first
// of its keys that is a character, or the first key if none is, and nothing if no key does.
func againKeyOf(km *KeyMap) string {
	for _, b := range km.Bindings() {
		if b.Action == ActRestart {
			return KeyLabel(letterKeysFirst(b.Keys)[0])
		}
	}
	return ""
}

// helpOverlay is the help overlay while it is open: the box, which is the root model's to place
// (App.helpBox), with the rows of the pane that had the focus when it opened, and how far they
// are scrolled. The keys that it lists are those of that pane: the focus does not move while the
// overlay is open.
type helpOverlay struct {
	th       *Theme
	title    string
	closing  string // How the bottom border says that Esc closes it: "Esc, q, ?, F1 close".
	sections []helpSection
	top      int      // The first line of the body that is shown.
	body     []string // The sections laid out, for bodyW cells.
	bodyW    int
}

// newHelpOverlay returns the overlay of the keys of the pane, from the key map.
func newHelpOverlay(km *KeyMap, th *Theme, pane PaneID) *helpOverlay {
	return &helpOverlay{
		th:       th,
		title:    "Help  keys of the " + paneName(pane) + " pane",
		closing:  closeKeys(km),
		sections: helpSections(km, pane),
	}
}

// Body returns the lines of the overlay laid out for w cells, which it does again only when w has
// changed.
func (h *helpOverlay) Body(w int) []string {
	if h.body == nil || h.bodyW != w {
		h.body, h.bodyW = layoutHelp(h.sections, w, h.th), w
	}
	return h.body
}

// helpPage returns how many lines of the body the box shows: its rows, less the two of the border.
func helpPage(box Rect) int {
	return max(box.H-2, 1)
}

// helpTextWidth returns the width of the lines of the body in the box: the box less the border and
// a space on each side.
func helpTextWidth(box Rect) int {
	return max(box.W-4, 0)
}

// ScrollTo shows the body from the line top, or the nearest line that leaves the box full.
func (h *helpOverlay) ScrollTo(box Rect, top int) {
	h.top = min(max(top, 0), max(len(h.Body(helpTextWidth(box)))-helpPage(box), 0))
}

// Scroll moves the first line shown by delta lines, up if it is negative.
func (h *helpOverlay) Scroll(box Rect, delta int) {
	h.ScrollTo(box, h.top+delta)
}

// ScrollEnd shows the end of the body.
func (h *helpOverlay) ScrollEnd(box Rect) {
	h.ScrollTo(box, len(h.Body(helpTextWidth(box))))
}

// Render returns the rows of the box, one string of box.W cells for each of box.H rows: the border
// with the title at the top and the keys that close it at the bottom, where the position says
// which lines of the body are shown if it does not fit, and the lines of the body between.
func (h *helpOverlay) Render(box Rect) []string {
	body := h.Body(helpTextWidth(box))
	page := helpPage(box)
	h.ScrollTo(box, h.top)
	border := h.th.BorderFocus.Apply("│")
	rows := make([]string, 0, box.H)
	rows = append(rows, h.edge(box.W, "┌", "┐", h.title, h.th.TitleFocus, ""))
	for i := range page {
		var line string
		if h.top+i < len(body) {
			line = body[h.top+i]
		}
		rows = append(rows, border+" "+fitLine(line, helpTextWidth(box))+reset+" "+border)
	}
	position := ""
	if len(body) > page {
		position = fmt.Sprintf("%d-%d of %d", h.top+1, min(h.top+page, len(body)), len(body))
	}
	return append(rows, h.edge(box.W, "└", "┘", h.closing, h.th.Dim, position))
}

// edge returns a row of the border of the box, w cells wide: the corners, the label after the
// first dash, painted, and the tail, dim, before the last one. The label is cut if the row is too
// short for it.
func (h *helpOverlay) edge(w int, left, right, label string, paint Paint, tail string) string {
	tailW := 0
	if tail != "" {
		tailW = ansi.StringWidth(tail) + 2
	}
	label = ansi.Truncate(label, max(w-6-tailW, 0), "…")
	fill := max(w-6-tailW-ansi.StringWidth(label), 0)
	var sb strings.Builder
	sb.WriteString(h.th.BorderFocus.Apply(left + "─"))
	sb.WriteString(" " + paint.Apply(label) + " ")
	sb.WriteString(h.th.BorderFocus.Apply(strings.Repeat("─", fill)))
	if tail != "" {
		sb.WriteString(" " + h.th.Dim.Apply(tail) + " ")
	}
	sb.WriteString(h.th.BorderFocus.Apply("─" + right))
	return sb.String()
}

// The overlay in the root model.

// helpBox returns the rectangle of the overlay, border included: the screen, less a margin of two
// columns and a row all around where the terminal has the room for it. The margin is blank: nothing
// of the screen below shows through it (a character of the first column of a pane did, between the
// border of the screen and the box).
func (a *App) helpBox() Rect {
	mx, my := 0, 0
	if a.w >= 60 && a.h >= 16 {
		mx, my = 2, 1
	}
	return Rect{X: mx, Y: my, W: a.w - 2*mx, H: a.h - 2*my}
}

// openHelp opens the overlay with the keys of the focused pane. The keys typed so far are given up.
func (a *App) openHelp() {
	a.help = newHelpOverlay(a.km, a.theme, a.focus)
	a.parser.Reset()
}

// closeHelp closes the overlay.
func (a *App) closeHelp() {
	a.help = nil
	a.parser.Reset()
}

// helpKey handles a key while the overlay is open, whatever the input state: the overlay has all of
// them, and none reaches a pane, the console line or the key map's global actions. Esc and q close
// it, and so do the keys that are bound to the help action (F1 and ?, in the default map), which
// toggle it; the navigation keys scroll it, with the count and the chords that the key parser
// understands ("5j", "gg", "G"). The other keys do nothing.
func (a *App) helpKey(name string) tea.Cmd {
	if name == "esc" || name == "q" {
		a.closeHelp()
		return nil
	}
	m := a.parser.Feed(name, a.focus)
	if m.Kind != MatchFound {
		return nil
	}
	box := a.helpBox()
	page := helpPage(box)
	for _, act := range m.Actions {
		n := max(act.Count, 1)
		switch act.ID {
		case ActHelp:
			a.closeHelp()
		case ActNavDown:
			a.help.Scroll(box, n)
		case ActNavUp:
			a.help.Scroll(box, -n)
		case ActNavHalfDown:
			a.help.Scroll(box, n*max(page/2, 1))
		case ActNavHalfUp:
			a.help.Scroll(box, -n*max(page/2, 1))
		case ActNavPageDown:
			a.help.Scroll(box, n*page)
		case ActNavPageUp:
			a.help.Scroll(box, -n*page)
		case ActNavTop:
			a.help.ScrollTo(box, act.Count-1)
		case ActNavBottom:
			if act.Count > 0 {
				a.help.ScrollTo(box, act.Count-1)
			} else {
				a.help.ScrollEnd(box)
			}
		default:
			continue
		}
		return nil
	}
	return nil
}

// overlayHelp returns the frame of the screen while the overlay is open: the box, and blank cells around
// it, in the width and the height of the screen. Nothing of the screen below is in it.
func (a *App) overlayHelp() string {
	box := a.helpBox()
	rows := a.help.Render(box)
	blank := strings.Repeat(" ", a.w)
	left, right := strings.Repeat(" ", box.X), strings.Repeat(" ", max(a.w-box.X-box.W, 0))
	lines := make([]string, a.h)
	for y := range lines {
		i := y - box.Y
		if i < 0 || i >= len(rows) {
			lines[y] = blank
			continue
		}
		lines[y] = left + rows[i] + right
	}
	return strings.Join(lines, "\n")
}
