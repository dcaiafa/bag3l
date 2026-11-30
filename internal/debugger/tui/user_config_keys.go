package tui

import (
	"fmt"
	"slices"
	"strings"

	"github.com/dcaiafa/bag3l/internal/debugger/config"
)

// This file applies the keys section of the configuration file (spec 14.1) to a key map. An entry says
// the keys of one action, and takes the place of the bindings of the map that have the same group, action
// and argument: the actions are fixed, and an entry changes their keys only, so one that names no action
// of the map is a mistake. The map that results must work (KeyMap.Validate), and what is wrong, with the
// entries and with the map, is said at the place in the file of the key that is at fault.

// userBinding is a binding of the key map that the file makes, and where it comes from.
type userBinding struct {
	Binding Binding

	// Entry is the index of the entry of the file that made the binding, and -1 for a binding of the
	// map that the entries were applied to. Keys has, for an entry's binding, the index in the Keys of
	// the entry of each key sequence of Binding.Keys.
	Entry int
	Keys  []int
}

// userKeyMap returns the key map that the entries make of the bindings of base. Each entry takes the place of
// the bindings that have its group, action and argument, at the position of the first of them, with the keys
// that it lists (and, unless it says otherwise, the help text and the MayDecline flag of the binding that it
// replaces); an entry whose keys are empty leaves the action with none.
//
// What is wrong with the entries is recorded in probs, and they are applied as far as they are right, so that the
// conflicts that the rest of the file makes are found as well: an entry that has a key that is not one still
// takes the place of the bindings of its action, so that no conflict is reported with a binding that the user
// was replacing. The error is not a mistake of the file: it says that the map that was made is not valid, which
// the checks of the entries should have prevented.
func userKeyMap(base []Binding, entries []config.Binding, probs *userProblems) (*KeyMap, error) {
	replaced := make(map[int]bool)        // The bindings of base that an entry takes the place of.
	insert := make(map[int][]userBinding) // Where a binding of base was: what takes its place.
	for i, e := range entries {
		at := userMatches(base, e, probs)
		if len(at) == 0 {
			continue
		}
		for _, j := range at {
			replaced[j] = true
		}
		panes := userPanes(base, at, e, probs)
		keys := userKeys(e, probs)
		if len(keys) == 0 || (Group(e.Group) == GroupPane && len(panes) == 0) {
			continue // An entry that takes the keys of an action away: nothing takes the place.
		}
		old := base[at[0]]
		b := Binding{Group: Group(e.Group), Panes: panes, Action: ActionID(e.Action), Arg: e.Arg, Help: old.Help, MayDecline: old.MayDecline}
		for _, k := range keys {
			b.Keys = append(b.Keys, e.Keys[k])
		}
		if e.Help != "" {
			b.Help = e.Help
		}
		if e.MayDecline != nil {
			b.MayDecline = *e.MayDecline
		}
		insert[at[0]] = append(insert[at[0]], userBinding{Binding: b, Entry: i, Keys: keys})
	}

	var made []userBinding
	for i, b := range base {
		made = append(made, insert[i]...)
		if !replaced[i] {
			made = append(made, userBinding{Binding: b.Clone(), Entry: -1})
		}
	}
	bindings := make([]Binding, len(made))
	for i, m := range made {
		bindings[i] = m.Binding
	}
	km, err := NewKeyMap(bindings)
	if err != nil {
		return nil, fmt.Errorf("tui: the key map that the configuration makes is not valid: %w", err)
	}
	for _, c := range km.Validate() {
		userConflict(c, made, entries, probs)
	}
	return km, nil
}

// userMatches returns the bindings of base that the entry takes the place of, which are those of its group,
// action and argument. It returns none, and records which of the three is not one of the map's, if there are
// no such bindings.
func userMatches(base []Binding, e config.Binding, probs *userProblems) []int {
	group, action := Group(e.Group), ActionID(e.Action)
	var inGroup, withArg []int
	for i, b := range base {
		if b.Group != group || b.Action != action {
			continue
		}
		inGroup = append(inGroup, i)
		if b.Arg == e.Arg {
			withArg = append(withArg, i)
		}
	}
	switch {
	case len(withArg) > 0:
		return withArg
	case len(inGroup) > 0:
		var args []string
		for _, i := range inGroup {
			arg := base[i].Arg
			if arg != "" && !slices.Contains(args, arg) {
				args = append(args, arg)
			}
		}
		switch {
		case len(args) == 0:
			probs.Add(e.Pos, "the action %s takes no argument", e.Action)
		case e.Arg == "":
			probs.Add(e.Pos, "the action %s needs an argument (%s)", e.Action, strings.Join(args, ", "))
		default:
			probs.Add(e.Pos, "unknown argument %q of the action %s (the arguments are %s)", e.Arg, e.Action, strings.Join(args, ", "))
		}
		return nil
	}

	var groups []string
	for _, b := range base {
		if b.Action == action && !slices.Contains(groups, string(b.Group)) {
			groups = append(groups, string(b.Group))
		}
	}
	if len(groups) > 0 {
		probs.Add(e.ActionPos, "the action %s is not in the group %s (it is in %s)", e.Action, e.Group, strings.Join(groups, ", "))
		return nil
	}
	var actions []string
	for _, b := range base {
		if b.Group == group && !slices.Contains(actions, string(b.Action)) {
			actions = append(actions, string(b.Action))
		}
	}
	probs.Add(e.ActionPos, "unknown action %q (the actions of the group %s are %s)", e.Action, e.Group, strings.Join(actions, ", "))
	return nil
}

// userPanes returns the panes of an entry of the group pane. The action works in the panes that the bindings
// it takes the place of (at) are for, and in no other: one that is listed for another pane would have a key that
// does nothing, and the help would list it, so it is a mistake, said at the entry.
func userPanes(base []Binding, at []int, e config.Binding, probs *userProblems) []PaneID {
	if Group(e.Group) != GroupPane {
		return nil
	}
	var allowed []PaneID
	for _, i := range at {
		for _, p := range base[i].Panes {
			if !slices.Contains(allowed, p) {
				allowed = append(allowed, p)
			}
		}
	}
	var panes []PaneID
	var refused []string
	for _, name := range e.Panes {
		pane := PaneID(name)
		switch {
		case !slices.Contains(allowed, pane):
			refused = append(refused, name)
		case !slices.Contains(panes, pane):
			panes = append(panes, pane)
		}
	}
	if len(refused) > 0 {
		names := make([]string, len(allowed))
		for i, p := range allowed {
			names[i] = string(p)
		}
		probs.Add(e.Pos, "the action %s does not work in the pane %s (the panes where it does are %s)",
			e.Action, strings.Join(refused, ", "), strings.Join(names, ", "))
	}
	return panes
}

// userKeys returns the index of each key sequence of the entry that is one, and records the others at their
// place in the file.
func userKeys(e config.Binding, probs *userProblems) []int {
	var keys []int
	for i, key := range e.Keys {
		err := checkKeySequence(key)
		if err != nil {
			probs.Add(userKeyPos(e, i), "%v", err)
			continue
		}
		keys = append(keys, i)
	}
	return keys
}

// userKeyPos returns the position of key i of the entry: the entry's own if the position of the key is
// not known (the entry was not made by config).
func userKeyPos(e config.Binding, i int) config.Pos {
	if i < len(e.KeyPos) {
		return e.KeyPos[i]
	}
	return e.Pos
}

// userSide is one of the two bindings of a conflict.
type userSide struct {
	// Keys is the key sequence of the binding that is in the conflict, as Conflict has it, and What is
	// what the binding does ("view.zoom, global").
	Keys string
	What string

	// Entry is the index of the entry of the file that made the binding, or -1 if it is a binding of the
	// map that the entries were applied to, which the file did not say. Pos is where the key sequence is
	// in the file, and EntryPos where the entry is: they are not known if Entry is -1.
	Entry    int
	Pos      config.Pos
	EntryPos config.Pos
}

// userFind returns the side of a conflict that is the binding b with the key sequence keys, and says
// where the file has it. The binding is one of made, which Validate copied: it is found by what it says.
func userFind(made []userBinding, b Binding, keys string, entries []config.Binding) userSide {
	side := userSide{Keys: keys, What: userWhat(b), Entry: -1}
	for _, m := range made {
		if m.Entry < 0 || !userSameBinding(m.Binding, b) {
			continue
		}
		e := entries[m.Entry]
		side.Entry, side.Pos, side.EntryPos = m.Entry, e.Pos, e.Pos
		for k, seq := range m.Binding.Keys {
			if strings.Join(strings.Fields(seq), " ") == keys {
				side.Pos = userKeyPos(e, m.Keys[k])
				break
			}
		}
		break
	}
	return side
}

// userSameBinding reports whether two bindings say the same.
func userSameBinding(a, b Binding) bool {
	return a.Group == b.Group && a.Action == b.Action && a.Arg == b.Arg && a.Help == b.Help && a.MayDecline == b.MayDecline &&
		slices.Equal(a.Panes, b.Panes) && slices.Equal(a.Keys, b.Keys)
}

// userWhat says what a binding does, for a message: the action, and the group, or the panes of a pane binding.
func userWhat(b Binding) string {
	if b.Group != GroupPane {
		return fmt.Sprintf("%s, %s", b.Action, b.Group)
	}
	panes := make([]string, len(b.Panes))
	for i, p := range b.Panes {
		panes[i] = string(p)
	}
	return fmt.Sprintf("%s, pane %s", b.Action, strings.Join(panes, "/"))
}

// userConflict records a conflict that KeyMap.Validate found, at the key that the file has to change: the one of
// the binding that comes from the file or, when both do, the one of the first. A conflict that the file has no
// part in is not the file's mistake, and is left out. The message names both key sequences and where the
// other one is.
func userConflict(c Conflict, made []userBinding, entries []config.Binding, probs *userProblems) {
	a := userFind(made, c.A, c.Keys, entries)
	b := userSide{Entry: -1}
	if c.Kind != ConflictCount {
		b = userFind(made, c.B, c.OtherKeys, entries)
	}
	at := a
	if a.Entry < 0 {
		at = b
	}
	if at.Entry < 0 {
		return
	}
	// describe names a side: its key sequence, what it does, and where it is unless the message is at it.
	describe := func(s userSide) string {
		text := fmt.Sprintf("%q (%s)", s.Keys, s.What)
		switch {
		case s.Entry == at.Entry && s.Pos == at.Pos:
			// The message is at this side: the line and the keys say where it is.
		case s.Entry < 0:
			text += " in the default map"
		default:
			text += fmt.Sprintf(" in %s (line %d)", s.EntryPos.Path, s.EntryPos.Line)
		}
		return text
	}
	switch c.Kind {
	case ConflictPrefix:
		probs.Add(at.Pos, "%s is the start of %s, so it can never fire", describe(a), describe(b))
	case ConflictShadow:
		probs.Add(at.Pos, "%s hides %s, so it can never run", describe(a), describe(b))
	case ConflictCount:
		probs.Add(at.Pos, "%s starts with a digit, so a count (12G, 5j) could not be typed", describe(a))
	}
}
