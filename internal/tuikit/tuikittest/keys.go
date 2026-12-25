// Package tuikittest is the test support of package tuikit: it makes the key presses that a test
// sends to a terminal user interface.
package tuikittest

import (
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
)

// namedKeys are the keys that tuikit.KeyName writes as a word.
var namedKeys = map[string]rune{
	"enter": tea.KeyEnter, "tab": tea.KeyTab, "backspace": tea.KeyBackspace, "esc": tea.KeyEscape,
	"up": tea.KeyUp, "down": tea.KeyDown, "left": tea.KeyLeft, "right": tea.KeyRight,
	"insert": tea.KeyInsert, "delete": tea.KeyDelete, "pgup": tea.KeyPgUp, "pgdown": tea.KeyPgDown,
	"home": tea.KeyHome, "end": tea.KeyEnd,
}

// modifiers are the prefixes of a key name, as tea.Key.Keystroke writes them.
var modifiers = []struct {
	prefix string
	mod    tea.KeyMod
}{
	{"ctrl+", tea.ModCtrl}, {"alt+", tea.ModAlt}, {"shift+", tea.ModShift},
	{"meta+", tea.ModMeta}, {"hyper+", tea.ModHyper}, {"super+", tea.ModSuper},
}

// ParseKey returns the key press that has the name, as tuikit.KeyName spells it and as a key
// binding does: "j", "G", "?", "ctrl+w", "f10", "shift+f11", "enter", "esc", "space". A
// character that has no modifier but shift is the text that it types ("G", ":"), the way a
// terminal reports it, and any other key is its code and its modifiers. A name that is not one
// of those is a mistake in the test, and ParseKey panics.
func ParseKey(name string) tea.KeyPressMsg {
	var mod tea.KeyMod
	rest := name
	for found := true; found; {
		found = false
		for _, m := range modifiers {
			after, ok := strings.CutPrefix(rest, m.prefix)
			if ok && after != "" {
				rest, found = after, true
				mod |= m.mod
			}
		}
	}
	key := tea.Key{Mod: mod}
	code, named := namedKeys[rest]
	switch {
	case named:
		key.Code = code
	case rest == "space":
		key.Code = tea.KeySpace
		if mod == 0 {
			key.Text = " "
		}
	case isFunction(rest):
		n, _ := strconv.Atoi(rest[1:])
		key.Code = tea.KeyF1 + rune(n-1)
	case len([]rune(rest)) == 1:
		key.Code = []rune(rest)[0]
		if mod&^tea.ModShift == 0 {
			key.Text = rest
		}
	default:
		panic("tuikittest: no such key: " + strconv.Quote(name))
	}
	return tea.KeyPressMsg(key)
}

// isFunction reports whether the name is that of a function key, f1 to f24.
func isFunction(name string) bool {
	if len(name) < 2 || name[0] != 'f' {
		return false
	}
	n, err := strconv.Atoi(name[1:])
	return err == nil && n >= 1 && n <= 24
}

// TypedKeys returns the key presses of the text typed: a character each.
func TypedKeys(text string) []tea.KeyPressMsg {
	var keys []tea.KeyPressMsg
	for _, r := range text {
		if r == ' ' {
			keys = append(keys, ParseKey("space"))
			continue
		}
		keys = append(keys, tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	return keys
}
