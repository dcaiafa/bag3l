package tui

import (
	"errors"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Group is the scope of a Binding, and its priority: when a key sequence is bound in more than one
// group, the nearest scope comes first, which is the order of the constants below.
type Group string

const (
	// GroupPane bindings are for the panes that Binding.Panes lists, and mean something only
	// there: Enter in Watch is not Enter in Breakpoints. The focused pane is offered the action.
	GroupPane Group = "pane"

	// GroupNav bindings are for every pane ("navigation in any pane", spec 16.3: moving the
	// cursor, scrolling, searching). The focused pane is offered the action.
	GroupNav Group = "navigation"

	// GroupGlobal bindings are not for a pane: the root model carries out the action itself,
	// whichever pane has the focus (stepping, the layout, help, quit).
	GroupGlobal Group = "global"
)

// groupRank orders the groups by priority: lower comes first.
func groupRank(g Group) int {
	switch g {
	case GroupPane:
		return 0
	case GroupNav:
		return 1
	}
	return 2
}

// ActionID names what a key sequence does. The root model and the panes switch on the ID of the
// Action that they receive, and never on a key, so that remapping a key needs no change to a pane.
type ActionID string

// The actions of the default key map, in the order of the tables of spec 16.3.
const (
	// Global actions: carried out by the root model.

	ActCommand          ActionID = "command.open"      // Enter the Command state (the console prompt).
	ActContinue         ActionID = "run.continue"      // Continue.
	ActStepOver         ActionID = "run.step_over"     // Step over: a line in source mode, an instruction in IL mode.
	ActStepInto         ActionID = "run.step_into"     // Step into.
	ActStepOut          ActionID = "run.step_out"      // Step out.
	ActPause            ActionID = "run.pause"         // Pause the program; cancel an evaluation.
	ActRestart          ActionID = "run.restart"       // Start the program again (launch mode); connect again (attach mode).
	ActBreakpointToggle ActionID = "breakpoint.toggle" // Set or clear the breakpoint at the cursor; Count is a column.
	ActBreakpointEnable ActionID = "breakpoint.enable" // Enable or disable the breakpoint at the cursor.
	ActMode             ActionID = "view.mode"         // Toggle source and IL mode.
	ActFrameUp          ActionID = "frame.up"          // Select the frame above (the caller).
	ActFrameDown        ActionID = "frame.down"        // Select the frame below (the callee).
	ActCoroutineNext    ActionID = "coroutine.next"    // Select the next coroutine.
	ActCoroutinePrev    ActionID = "coroutine.prev"    // Select the previous coroutine.
	ActExecPoint        ActionID = "view.exec_point"   // Jump to the execution point.
	ActFocusNext        ActionID = "focus.next"        // Focus the next pane (Screen.Cycle with 1).
	ActFocusPrev        ActionID = "focus.prev"        // Focus the previous pane (Screen.Cycle with -1).
	ActFocusDir         ActionID = "focus.dir"         // Focus the pane in a direction; Arg is one that ParseDir takes.
	ActFocusNumber      ActionID = "focus.number"      // Focus the pane that has the number in Arg.
	ActZoom             ActionID = "view.zoom"         // Zoom the focused pane, or leave the zoom.
	ActHelp             ActionID = "help.toggle"       // Show or hide the help overlay.
	ActRedraw           ActionID = "view.redraw"       // Redraw the screen.
	ActQuit             ActionID = "app.quit"          // Quit, after a confirmation.

	// Navigation actions: offered to the focused pane. Count is the number typed before the
	// keys, 0 if none; where it is not said what it means, the action ignores it.

	ActNavDown     ActionID = "nav.down"      // Down by Count lines, or by one if Count is 0.
	ActNavUp       ActionID = "nav.up"        // Up by Count lines, or by one if Count is 0.
	ActNavLeft     ActionID = "nav.left"      // Scroll left by Count cells (1 if 0); collapse a node in a tree.
	ActNavRight    ActionID = "nav.right"     // Scroll right by Count cells (1 if 0); expand a node in a tree.
	ActNavHalfDown ActionID = "nav.half_down" // Down by half a page.
	ActNavHalfUp   ActionID = "nav.half_up"   // Up by half a page.
	ActNavPageDown ActionID = "nav.page_down" // Down by a page.
	ActNavPageUp   ActionID = "nav.page_up"   // Up by a page.
	ActNavTop      ActionID = "nav.top"       // To the top, or to line Count if Count is not 0 (gg, 12gg).
	ActNavBottom   ActionID = "nav.bottom"    // To the bottom, or to line Count if Count is not 0 (G, 12G).
	ActNavCenter   ActionID = "nav.center"    // Center the cursor line.
	ActSearch      ActionID = "search.start"  // Open the search prompt (forward).
	ActSearchNext  ActionID = "search.next"   // The next match; only while a search is active in the pane.
	ActSearchPrev  ActionID = "search.prev"   // The previous match; only while a search is active in the pane.
	ActCancel      ActionID = "cancel"        // Esc: clear the search of the pane, and whatever else it can cancel.

	// Pane actions: offered to the panes that the bindings name.

	ActOpenFile       ActionID = "source.open_file"       // Source: open a file of the program.
	ActGotoDefinition ActionID = "source.goto_definition" // Source: go to the definition of the function under the cursor.
	ActInlineValues   ActionID = "source.inline_values"   // Source: show or hide the values of the variables that a line assigns, at its end.
	ActPrint          ActionID = "value.print"            // Source, Variables: print what is under the cursor in the console.
	ActWatchCursor    ActionID = "watch.add_cursor"       // Source, Variables: add what is under the cursor to Watch.
	ActTreeToggle     ActionID = "tree.toggle"            // Variables, Watch, IL Stack: expand or collapse the node.
	ActEdit           ActionID = "value.edit"             // Variables, Watch, IL Stack: edit the value.
	ActDataBreakpoint ActionID = "value.data_breakpoint"  // Variables: set a data breakpoint on the entry.
	ActCopy           ActionID = "value.copy"             // Variables: copy the value.
	ActWatchAdd       ActionID = "watch.add"              // Watch: add an expression.
	ActDelete         ActionID = "item.delete"            // Watch, Breakpoints: delete the entry.
	ActSelect         ActionID = "item.select"            // Stack, Coroutines: select the entry.
	ActGoto           ActionID = "item.goto"              // Breakpoints: go to the location of the breakpoint.
	ActStdin          ActionID = "output.stdin"           // Output: type a line for the stdin of the debuggee.
)

// Binding binds key sequences to an action. It has no code in it, so a slice of Bindings is what
// a configuration file decodes into, and what the help overlay is generated from.
type Binding struct {
	// Group is the scope of the binding, and with it the priority.
	Group Group

	// Panes lists the panes that a GroupPane binding is for, and must not be empty for one. It
	// is not used by the other groups, which are for every pane.
	Panes []PaneID

	// Keys are the key sequences that trigger the action. A sequence is a list of key names,
	// as KeyName spells them, separated by spaces: "j", "ctrl+w h", "g g", "f10", "shift+f11",
	// "space". The help overlay lists them in this order, but for the ones that are characters
	// ("c", "ctrl+f"), which it lists before the others ("f5", "pgdown").
	Keys []string

	// Action is what the keys do.
	Action ActionID

	// Arg is an argument of the action: the direction of ActFocusDir, the number of
	// ActFocusNumber.
	Arg string

	// Help is the text of the help overlay.
	Help string

	// MayDecline says that the pane may decline the action, by reporting that it did not handle
	// it, and that the next binding of the same key sequence then runs. It lets one key be two
	// things with no mode: "n" is the next match while the focused pane has a search (the
	// navigation binding), and step over when the pane has none and declines (the global one). A
	// binding that is not marked has no second chance, so KeyMap.Validate takes it for one that
	// hides the bindings after it.
	MayDecline bool
}

// ActiveIn reports whether the binding is in force when the pane has the focus: a GroupPane
// binding is, for the panes that it lists, and the others for every pane.
func (b Binding) ActiveIn(pane PaneID) bool {
	return b.Group != GroupPane || slices.Contains(b.Panes, pane)
}

// Clone returns a copy of b that shares no slice with it, which is what to change when remapping.
func (b Binding) Clone() Binding {
	b.Panes = slices.Clone(b.Panes)
	b.Keys = slices.Clone(b.Keys)
	return b
}

// Action is what a key sequence resolved to, as the pane or the root model receives it.
type Action struct {
	// ID is what to do.
	ID ActionID

	// Arg is the Arg of the binding.
	Arg string

	// Count is the number that was typed before the keys ("12" in "12G"), or 0 if none was.
	Count int

	// Group is the group of the binding. The root model carries out GroupGlobal actions itself and
	// offers the others to the focused pane.
	Group Group

	// Keys is the key sequence that was typed, as the binding spells it, for messages.
	Keys string

	// MayDecline is that of the binding. When the focused pane reports that it did not handle an
	// action that has it, the dispatcher goes on to the next action of the Match; for an
	// action that does not, the match ends there, handled or not.
	MayDecline bool
}

// entry is one key sequence of a binding.
type entry struct {
	Binding int      // The index of the binding in KeyMap.bindings.
	Seq     []string // The key names.
	Key     string   // The sequence as the binding spells it, with the names joined by a space.
}

// KeyMap is the set of key bindings. It is data, so that a configuration file can replace it: the
// root model, the help overlay and the key parser all work from it, and nothing else knows a
// key. Make one with NewKeyMap, or take DefaultKeyMap.
type KeyMap struct {
	bindings []Binding
	entries  []entry // In priority order: by group, then in the order of the bindings.
}

// NewKeyMap returns a KeyMap with the bindings, which it copies. The order of the bindings
// matters: for the same key sequence, the group decides which comes first (pane, navigation,
// global), and within a group the one listed first does. It returns an error that names the
// first binding that cannot work: an unknown group, no keys, a key that has no such name (see
// KeyName), or a pane binding for no pane or for a pane that does not exist.
//
// Bindings that clash are not an error here: Validate lists them.
func NewKeyMap(bindings []Binding) (*KeyMap, error) {
	km := &KeyMap{bindings: make([]Binding, len(bindings))}
	for i, b := range bindings {
		err := checkBinding(b)
		if err != nil {
			return nil, fmt.Errorf("key binding %d (%s): %w", i+1, b.Action, err)
		}
		km.bindings[i] = b.Clone()
		for _, key := range b.Keys {
			seq := strings.Fields(key)
			km.entries = append(km.entries, entry{Binding: i, Seq: seq, Key: strings.Join(seq, " ")})
		}
	}
	sort.SliceStable(km.entries, func(i, j int) bool {
		return groupRank(km.bindings[km.entries[i].Binding].Group) < groupRank(km.bindings[km.entries[j].Binding].Group)
	})
	return km, nil
}

// checkBinding returns why the binding cannot work, if it cannot.
func checkBinding(b Binding) error {
	switch b.Group {
	case GroupPane:
		if len(b.Panes) == 0 {
			return errors.New("a pane binding needs panes")
		}
		for _, p := range b.Panes {
			if !isPane(p) {
				return fmt.Errorf("unknown pane %q", p)
			}
		}
	case GroupNav, GroupGlobal:
	default:
		return fmt.Errorf("unknown group %q", b.Group)
	}
	if b.Action == "" {
		return errors.New("no action")
	}
	if len(b.Keys) == 0 {
		return errors.New("no keys")
	}
	for _, key := range b.Keys {
		err := checkKeySequence(key)
		if err != nil {
			return err
		}
	}
	return nil
}

// checkKeySequence returns why key is not a key sequence, as the bindings spell them.
func checkKeySequence(key string) error {
	seq := strings.Fields(key)
	if len(seq) == 0 {
		return errors.New("an empty key sequence")
	}
	for _, name := range seq {
		err := checkKeyName(name)
		if err != nil && len(seq) > 1 {
			return fmt.Errorf("key %q in the sequence %q: %w", name, key, err)
		}
		if err != nil {
			return fmt.Errorf("key %q: %w", name, err)
		}
	}
	return nil
}

// keyModifiers are the prefixes that a key name can have, in the order that tea.Key.Keystroke
// writes them.
var keyModifiers = []string{"ctrl+", "alt+", "shift+", "meta+", "hyper+", "super+"}

// namedKeys are the keys that have a name and not a character.
var namedKeys = func() map[string]bool {
	m := map[string]bool{}
	for _, name := range strings.Fields("enter tab backspace esc space up down left right insert delete pgup pgdown home end") {
		m[name] = true
	}
	for i := 1; i <= 24; i++ {
		m["f"+strconv.Itoa(i)] = true
	}
	return m
}()

// checkKeyName returns why name is not the name of a key, as KeyName makes them.
func checkKeyName(name string) error {
	rest, shift, other := name, false, false
	for found := true; found; {
		found = false
		for _, mod := range keyModifiers {
			after, ok := strings.CutPrefix(rest, mod)
			if ok && after != "" {
				rest, found = after, true
				shift = shift || mod == "shift+"
				other = other || mod != "shift+"
			}
		}
	}
	if namedKeys[rest] {
		return nil
	}
	r, size := utf8.DecodeRuneInString(rest)
	if size != len(rest) || r == utf8.RuneError || !unicode.IsPrint(r) || unicode.IsSpace(r) {
		return errors.New("there is no such key")
	}
	if shift && !other {
		return errors.New("write the character that shift makes, as in \"G\" for shift+g")
	}
	if (shift || other) && unicode.IsUpper(r) {
		return errors.New("write the letter in lower case")
	}
	return nil
}

// Bindings returns a copy of the bindings, in the order that they were given.
func (km *KeyMap) Bindings() []Binding {
	out := make([]Binding, len(km.bindings))
	for i, b := range km.bindings {
		out[i] = b.Clone()
	}
	return out
}

// Resolve looks up the key sequence seq (key names, as KeyName makes them) for the pane that has
// the focus. It returns the actions that the sequence is bound to in that pane, nearest scope
// first (pane, navigation, global), each with count; and whether the sequence is also the start of
// a longer one, in which case a parser must wait for more keys, and the shorter sequence can
// never fire. KeyParser does that: it is the one that calls Resolve.
func (km *KeyMap) Resolve(seq []string, pane PaneID, count int) (actions []Action, more bool) {
	for _, e := range km.entries {
		b := km.bindings[e.Binding]
		if len(e.Seq) < len(seq) || !slices.Equal(e.Seq[:len(seq)], seq) || !b.ActiveIn(pane) {
			continue
		}
		if len(e.Seq) > len(seq) {
			more = true
			continue
		}
		actions = append(actions, Action{
			ID: b.Action, Arg: b.Arg, Count: count, Group: b.Group, Keys: e.Key, MayDecline: b.MayDecline,
		})
	}
	return actions, more
}

// StartsWith reports whether a binding that is in force in the pane has a key sequence that
// starts with the key.
func (km *KeyMap) StartsWith(key string, pane PaneID) bool {
	for _, e := range km.entries {
		if e.Seq[0] == key && km.bindings[e.Binding].ActiveIn(pane) {
			return true
		}
	}
	return false
}

// ConflictKind says what is wrong with a binding, or with a pair of them.
type ConflictKind int

const (
	// ConflictPrefix: a key sequence is the start of a longer one, in the same pane ("z" and
	// "z z"). The parser has no timeout, so it waits for the rest of the longer sequence, and
	// the shorter one can never fire.
	ConflictPrefix ConflictKind = iota + 1

	// ConflictShadow: the same key sequence is bound to two different actions in the same pane, and
	// the one that is offered first is not marked MayDecline, so the other never runs ("?" as help
	// and as a backward search).
	ConflictShadow

	// ConflictCount: a key sequence starts with a digit from 1 to 9, which would start a count
	// prefix ("12G", "5j"). A binding wins over a count, so counts cannot be typed in the panes
	// where the binding is in force.
	ConflictCount
)

// String returns the name of the kind: "prefix", "shadow" or "count".
func (k ConflictKind) String() string {
	switch k {
	case ConflictPrefix:
		return "prefix"
	case ConflictShadow:
		return "shadow"
	case ConflictCount:
		return "count"
	}
	return "ConflictKind(" + strconv.Itoa(int(k)) + ")"
}

// Conflict is one problem that KeyMap.Validate found.
type Conflict struct {
	// Kind says what is wrong.
	Kind ConflictKind

	// A is a binding, and Keys the key sequence of it that is in conflict: for a prefix, the
	// shorter sequence; for a shadow, the one that is offered first; for a count, the one that
	// starts with the digit.
	A Binding

	// Keys is the key sequence of A, as it is spelled in the binding.
	Keys string

	// B is the other binding: for a prefix, the one with the longer sequence; for a shadow, the one
	// that never runs. A count conflict has no other binding, and B is empty.
	B Binding

	// OtherKeys is the key sequence of B, as it is spelled in the binding.
	OtherKeys string
}

// String describes the conflict, naming the key sequences.
func (c Conflict) String() string {
	a := fmt.Sprintf("%q (%s, %s)", c.Keys, c.A.Action, c.A.Group)
	b := fmt.Sprintf("%q (%s, %s)", c.OtherKeys, c.B.Action, c.B.Group)
	switch c.Kind {
	case ConflictPrefix:
		return fmt.Sprintf("prefix: %s is the start of %s, so it can never fire", a, b)
	case ConflictShadow:
		return fmt.Sprintf("shadow: %s hides %s", a, b)
	case ConflictCount:
		return fmt.Sprintf("count: %s starts with a digit, so counts cannot be typed", a)
	}
	return fmt.Sprintf("%s: %s %s", c.Kind, a, b)
}

// Validate finds the bindings that cannot all work, among those that are in force in the same
// pane (a pane binding does not clash with one for another pane): a sequence that is the start of
// a longer one, the same sequence bound to different actions where the one offered first is not
// marked MayDecline, and a sequence that starts with a digit from 1 to 9. It returns nil for a
// sound map, as the default one is. A configuration that remaps the keys must be refused when
// it returns anything, and say which sequences clash (Conflict.String).
func (km *KeyMap) Validate() []Conflict {
	var out []Conflict
	for i, a := range km.entries {
		ab := km.bindings[a.Binding]
		first := a.Seq[0]
		if len(first) == 1 && '1' <= first[0] && first[0] <= '9' {
			out = append(out, Conflict{Kind: ConflictCount, A: ab.Clone(), Keys: a.Key})
		}
		for _, b := range km.entries[i+1:] {
			bb := km.bindings[b.Binding]
			if a.Binding == b.Binding || !overlap(ab, bb) {
				continue
			}
			switch {
			case a.Key == b.Key:
				if (ab.Action != bb.Action || ab.Arg != bb.Arg) && !ab.MayDecline {
					out = append(out, Conflict{Kind: ConflictShadow, A: ab.Clone(), Keys: a.Key, B: bb.Clone(), OtherKeys: b.Key})
				}
			case len(a.Seq) < len(b.Seq) && slices.Equal(a.Seq, b.Seq[:len(a.Seq)]):
				out = append(out, Conflict{Kind: ConflictPrefix, A: ab.Clone(), Keys: a.Key, B: bb.Clone(), OtherKeys: b.Key})
			case len(b.Seq) < len(a.Seq) && slices.Equal(b.Seq, a.Seq[:len(b.Seq)]):
				out = append(out, Conflict{Kind: ConflictPrefix, A: bb.Clone(), Keys: b.Key, B: ab.Clone(), OtherKeys: a.Key})
			}
		}
	}
	return out
}

// overlap reports whether there is a pane where both bindings are in force.
func overlap(a, b Binding) bool {
	if a.Group != GroupPane || b.Group != GroupPane {
		return true // The bindings of the other groups are in force in every pane, and a pane binding has panes.
	}
	for _, p := range a.Panes {
		if slices.Contains(b.Panes, p) {
			return true
		}
	}
	return false
}

// DefaultKeyMap returns the key map of the three tables of spec 16.3 (global, navigation and
// pane-specific keys), with the changes that the spec makes to remove their conflicts (section
// 16.3, the rules after the tables):
//
//   - the focus by number is "ctrl+w 1" to "ctrl+w 9", and not the bare digits, which start a
//     count ("12G", "5j"); there is no Alt-digit, which terminals use for their own tabs;
//   - zoom is "ctrl+w z", because "z" would be the start of "zz";
//   - "?" is only help, and a backward search is "N" after "/pattern";
//   - "n" and "N" are the next and the previous match while the focused pane has a search, and
//     otherwise "n" steps over: the navigation binding of "n" is marked MayDecline, the pane that
//     has no search declines it, and the global binding of "n" runs;
//   - Esc is ActCancel, which spec 16.3 describes in words ("Esc clears the search").
//
// Every action has a letter or a symbol for its primary key, and the function key is an alias
// that is listed beside it. No key is an Alt combination. The map has no conflicts, so no
// timeout is needed for chords. DefaultKeyMap panics if DefaultBindings does not make a valid key
// map, which is a bug that a test catches.
func DefaultKeyMap() *KeyMap {
	km, err := NewKeyMap(DefaultBindings())
	if err != nil {
		panic("tui: the default key map is not valid: " + err.Error())
	}
	return km
}

// DefaultBindings returns the bindings of DefaultKeyMap, as a new slice that the caller may change:
// it is what a configuration file edits to remap the keys.
func DefaultBindings() []Binding {
	trees := []PaneID{PaneVariables, PaneWatch, PaneILStack}
	b := []Binding{
		// Global keys (spec 16.3).
		{Group: GroupGlobal, Keys: []string{":"}, Action: ActCommand, Help: "Command prompt"},
		{Group: GroupGlobal, Keys: []string{"f5", "c"}, Action: ActContinue, Help: "Continue"},
		{Group: GroupGlobal, Keys: []string{"f10", "n"}, Action: ActStepOver, Help: "Step over (a line in source mode, an instruction in IL mode)"},
		{Group: GroupGlobal, Keys: []string{"f11", "s"}, Action: ActStepInto, Help: "Step into (same rule)"},
		{Group: GroupGlobal, Keys: []string{"shift+f11", "o"}, Action: ActStepOut, Help: "Step out"},
		{Group: GroupGlobal, Keys: []string{"ctrl+c"}, Action: ActPause, Help: "Pause / cancel evaluation"},
		{Group: GroupGlobal, Keys: []string{"R"}, Action: ActRestart, Help: "Restart the program after it ended (launch mode); reconnect after the connection ended (attach mode)"},
		{Group: GroupGlobal, Keys: []string{"f9", "b"}, Action: ActBreakpointToggle, Help: "Toggle breakpoint at the cursor (a column with a count; an IL address in Disassembly)"},
		{Group: GroupGlobal, Keys: []string{"B"}, Action: ActBreakpointEnable, Help: "Enable / disable breakpoint at the cursor"},
		{Group: GroupGlobal, Keys: []string{"m", "f4"}, Action: ActMode, Help: "Toggle source / IL mode"},
		{Group: GroupGlobal, Keys: []string{"K"}, Action: ActFrameUp, Help: "Frame up"},
		{Group: GroupGlobal, Keys: []string{"J"}, Action: ActFrameDown, Help: "Frame down"},
		{Group: GroupGlobal, Keys: []string{"] c"}, Action: ActCoroutineNext, Help: "Next coroutine"},
		{Group: GroupGlobal, Keys: []string{"[ c"}, Action: ActCoroutinePrev, Help: "Previous coroutine"},
		{Group: GroupGlobal, Keys: []string{"."}, Action: ActExecPoint, Help: "Jump to the execution point"},
		{Group: GroupGlobal, Keys: []string{"tab"}, Action: ActFocusNext, Help: "Next pane"},
		{Group: GroupGlobal, Keys: []string{"shift+tab"}, Action: ActFocusPrev, Help: "Previous pane"},
	}
	for _, d := range []struct{ key, dir string }{{"h", "left"}, {"j", "down"}, {"k", "up"}, {"l", "right"}} {
		b = append(b, Binding{Group: GroupGlobal, Keys: []string{"ctrl+w " + d.key}, Action: ActFocusDir, Arg: d.dir, Help: "Focus pane in a direction"})
	}
	for n := 1; n <= 9; n++ {
		b = append(b, Binding{Group: GroupGlobal, Keys: []string{"ctrl+w " + strconv.Itoa(n)}, Action: ActFocusNumber, Arg: strconv.Itoa(n), Help: "Focus pane by number (the number is in its title)"})
	}
	b = append(b,
		Binding{Group: GroupGlobal, Keys: []string{"ctrl+w z"}, Action: ActZoom, Help: "Zoom the focused pane (toggle)"},
		Binding{Group: GroupGlobal, Keys: []string{"f1", "?"}, Action: ActHelp, Help: "Help overlay listing the active bindings"},
		Binding{Group: GroupGlobal, Keys: []string{"ctrl+l"}, Action: ActRedraw, Help: "Redraw"},
		Binding{Group: GroupGlobal, Keys: []string{"q"}, Action: ActQuit, Help: "Quit (with confirmation)"},

		// Navigation in any pane (spec 16.3).
		Binding{Group: GroupNav, Keys: []string{"j", "down"}, Action: ActNavDown, Help: "Line down"},
		Binding{Group: GroupNav, Keys: []string{"k", "up"}, Action: ActNavUp, Help: "Line up"},
		Binding{Group: GroupNav, Keys: []string{"h", "left"}, Action: ActNavLeft, Help: "Scroll left; collapse in trees"},
		Binding{Group: GroupNav, Keys: []string{"l", "right"}, Action: ActNavRight, Help: "Scroll right; expand in trees"},
		Binding{Group: GroupNav, Keys: []string{"ctrl+d"}, Action: ActNavHalfDown, Help: "Half page down"},
		Binding{Group: GroupNav, Keys: []string{"ctrl+u"}, Action: ActNavHalfUp, Help: "Half page up"},
		Binding{Group: GroupNav, Keys: []string{"ctrl+f", "pgdown"}, Action: ActNavPageDown, Help: "Page down"},
		Binding{Group: GroupNav, Keys: []string{"ctrl+b", "pgup"}, Action: ActNavPageUp, Help: "Page up"},
		Binding{Group: GroupNav, Keys: []string{"g g"}, Action: ActNavTop, Help: "Top (line N with a count)"},
		Binding{Group: GroupNav, Keys: []string{"G"}, Action: ActNavBottom, Help: "Bottom (line N with a count)"},
		Binding{Group: GroupNav, Keys: []string{"z z"}, Action: ActNavCenter, Help: "Center the cursor line"},
		Binding{Group: GroupNav, Keys: []string{"/"}, Action: ActSearch, Help: "Search forward"},
		Binding{Group: GroupNav, Keys: []string{"n"}, Action: ActSearchNext, Help: "Next match, while a search is active; otherwise step over", MayDecline: true},
		Binding{Group: GroupNav, Keys: []string{"N"}, Action: ActSearchPrev, Help: "Previous match (a backward search is / and then N)", MayDecline: true},
		Binding{Group: GroupNav, Keys: []string{"esc"}, Action: ActCancel, Help: "Cancel the keys typed so far; clear the search", MayDecline: true},

		// Pane-specific keys (spec 16.3).
		Binding{Group: GroupPane, Panes: []PaneID{PaneSource}, Keys: []string{"g f"}, Action: ActOpenFile, Help: "Open a file from the program (fuzzy picker)"},
		Binding{Group: GroupPane, Panes: []PaneID{PaneSource}, Keys: []string{"g d"}, Action: ActGotoDefinition, Help: "Go to the definition of the function under the cursor"},
		Binding{Group: GroupPane, Panes: []PaneID{PaneSource}, Keys: []string{"v"}, Action: ActInlineValues, Help: "Show / hide the values of the variables a line assigns, at its end (inline values)"},
		Binding{Group: GroupPane, Panes: []PaneID{PaneDisassembly}, Keys: []string{"g d"}, Action: DisasmActionBrowse, Help: "Show another function (asks for its name, or *ADDR)"},
		Binding{Group: GroupPane, Panes: []PaneID{PaneSource, PaneVariables}, Keys: []string{"p"}, Action: ActPrint, Help: "Print the identifier / variable under the cursor in the console"},
		Binding{Group: GroupPane, Panes: []PaneID{PaneSource, PaneVariables}, Keys: []string{"w"}, Action: ActWatchCursor, Help: "Add it to Watch"},
		Binding{Group: GroupPane, Panes: trees, Keys: []string{"enter", "space"}, Action: ActTreeToggle, Help: "Expand / collapse"},
		Binding{Group: GroupPane, Panes: trees, Keys: []string{"e"}, Action: ActEdit, Help: "Edit value"},
		Binding{Group: GroupPane, Panes: []PaneID{PaneVariables}, Keys: []string{"W"}, Action: ActDataBreakpoint, Help: "Set a data breakpoint on the entry"},
		Binding{Group: GroupPane, Panes: []PaneID{PaneVariables}, Keys: []string{"y"}, Action: ActCopy, Help: "Copy value (OSC 52)"},
		Binding{Group: GroupPane, Panes: []PaneID{PaneWatch}, Keys: []string{"a"}, Action: ActWatchAdd, Help: "Add an expression"},
		Binding{Group: GroupPane, Panes: []PaneID{PaneWatch, PaneBreakpoints}, Keys: []string{"d"}, Action: ActDelete, Help: "Delete"},
		Binding{Group: GroupPane, Panes: []PaneID{PaneStack, PaneCoroutines}, Keys: []string{"enter"}, Action: ActSelect, Help: "Select"},
		Binding{Group: GroupPane, Panes: []PaneID{PaneBreakpoints}, Keys: []string{"enter"}, Action: ActGoto, Help: "Go to"},
		Binding{Group: GroupPane, Panes: []PaneID{PaneBreakpoints}, Keys: []string{"space"}, Action: ActBreakpointEnable, Help: "Enable / disable"},
		Binding{Group: GroupPane, Panes: []PaneID{PaneOutput}, Keys: []string{"i"}, Action: ActStdin, Help: "Type a line to the stdin of the debuggee (launch mode)"},
	)
	return b
}
