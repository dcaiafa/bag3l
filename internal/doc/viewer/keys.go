package viewer

import (
	"slices"
	"strings"
)

// action is what a key does on a page. The zero action is none of them.
type action int

const (
	actDown action = iota + 1
	actUp
	actLeft
	actRight
	actLineStart
	actLineEnd
	actHalfDown
	actHalfUp
	actPageDown
	actPageUp
	actTop
	actBottom
	actCenter
	actNextLink
	actPrevLink
	actFollow
	actBack
	actForward
	actParent
	actHome
	actOutline
	actFind
	actNextMatch
	actPrevMatch
	actEndFind
	actSearch
	actCopyExample
	actCopyKey
	actHelp
	actRedraw
	actSuspend
	actQuit
)

// binding gives an action its keys and the text that the help says of it.
type binding struct {
	Keys   []string // As tuikit.KeyName spells them.
	Action action
	Help   string
}

// bindings are the keys of a page (design 6.1). Both the dispatch and the help are made from them,
// so that the two cannot differ (design 6.4).
var bindings = []binding{
	{Keys: []string{"j", "down"}, Action: actDown, Help: "Line down"},
	{Keys: []string{"k", "up"}, Action: actUp, Help: "Line up"},
	{Keys: []string{"h", "left"}, Action: actLeft, Help: "Cell left"},
	{Keys: []string{"l", "right"}, Action: actRight, Help: "Cell right"},
	{Keys: []string{"0"}, Action: actLineStart, Help: "Start of the line"},
	{Keys: []string{"$"}, Action: actLineEnd, Help: "End of the line"},
	{Keys: []string{"ctrl+d"}, Action: actHalfDown, Help: "Half a page down"},
	{Keys: []string{"ctrl+u"}, Action: actHalfUp, Help: "Half a page up"},
	{Keys: []string{"space", "pgdown", "ctrl+f"}, Action: actPageDown, Help: "Page down"},
	{Keys: []string{"pgup", "ctrl+b"}, Action: actPageUp, Help: "Page up"},
	{Keys: []string{"g", "home"}, Action: actTop, Help: "Top"},
	{Keys: []string{"G", "end"}, Action: actBottom, Help: "Bottom"},
	{Keys: []string{"z"}, Action: actCenter, Help: "Put the line of the cursor in the middle"},
	{Keys: []string{"tab"}, Action: actNextLink, Help: "Next link"},
	{Keys: []string{"shift+tab"}, Action: actPrevLink, Help: "Previous link"},
	{Keys: []string{"enter"}, Action: actFollow, Help: "Follow the current link"},
	{Keys: []string{"backspace", "H", "ctrl+o", "alt+left"}, Action: actBack, Help: "Back"},
	{Keys: []string{"L", "alt+right"}, Action: actForward, Help: "Forward"},
	{Keys: []string{"u"}, Action: actParent, Help: "Up: the parent in the header"},
	{Keys: []string{"i"}, Action: actHome, Help: "The home page"},
	{Keys: []string{"o"}, Action: actOutline, Help: "The outline of the page"},
	{Keys: []string{"/"}, Action: actFind, Help: "Search in the page"},
	{Keys: []string{"n"}, Action: actNextMatch, Help: "Next match"},
	{Keys: []string{"N"}, Action: actPrevMatch, Help: "Previous match"},
	{Keys: []string{"esc"}, Action: actEndFind, Help: "End the search in the page"},
	{Keys: []string{"s"}, Action: actSearch, Help: "Search all the documentation"},
	{Keys: []string{"y"}, Action: actCopyExample, Help: "Copy the example under the cursor"},
	{Keys: []string{"Y"}, Action: actCopyKey, Help: "Copy the key of the page"},
	{Keys: []string{"?", "f1"}, Action: actHelp, Help: "Help"},
	{Keys: []string{"ctrl+l"}, Action: actRedraw, Help: "Redraw"},
	{Keys: []string{"ctrl+z"}, Action: actSuspend, Help: "Suspend"},
	{Keys: []string{"q", "ctrl+c"}, Action: actQuit, Help: "Quit"},
}

// actionOf returns the action of a key, named as tuikit.KeyName spells it, and false when the key
// is not bound.
func actionOf(key string) (action, bool) {
	for _, b := range bindings {
		if slices.Contains(b.Keys, key) {
			return b.Action, true
		}
	}
	return 0, false
}

// keyLabel returns the name of a key as the help writes it (design 6.1). The key is named as
// tuikit.KeyName spells it.
func keyLabel(key string) string {
	// The key "+" has nothing on either side of it, and is not a key with a modifier.
	modifier, rest, found := strings.Cut(key, "+")
	if found && rest != "" {
		switch modifier {
		case "ctrl":
			return "Ctrl-" + keyLabel(rest)
		case "alt":
			return "Alt-" + keyLabel(rest)
		case "shift":
			return "Shift-" + keyLabel(rest)
		}
	}
	switch key {
	case "up":
		return "↑"
	case "down":
		return "↓"
	case "left":
		return "←"
	case "right":
		return "→"
	case "space":
		return "Space"
	case "pgup":
		return "PgUp"
	case "pgdown":
		return "PgDn"
	case "home":
		return "Home"
	case "end":
		return "End"
	case "tab":
		return "Tab"
	case "enter":
		return "Enter"
	case "backspace":
		return "Backspace"
	case "esc":
		return "Esc"
	case "f1":
		return "F1"
	}
	return key
}
