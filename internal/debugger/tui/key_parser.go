package tui

import (
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
)

// KeyName returns the name that the key map uses for a key press: what a Binding spells in its
// Keys. It is the text that the key types ("g", "G", "?", "é"), or else the name of the key with
// the modifiers that were held, in the order ctrl, alt, shift, meta, hyper, super, joined by
// "+": "ctrl+w", "f11", "shift+f11", "shift+tab", "pgup", "enter", "esc", "space".
//
// The names are those of tea.Key.String, so that the same key has one name whether the terminal
// says that shift was held (the Kitty keyboard protocol does, the legacy encoding does not):
// with shift alone, a key that makes a character is named by that character ("G", ":"), and not
// "shift+g", and a letter pressed with ctrl or alt is named by the lower case letter ("ctrl+w").
func KeyName(k tea.Key) string {
	mod := k.Mod &^ (tea.ModCapsLock | tea.ModNumLock | tea.ModScrollLock)
	if k.Text != "" && k.Text != " " && mod&^tea.ModShift == 0 {
		return k.Text
	}
	if mod == tea.ModShift {
		if k.ShiftedCode != 0 && unicode.IsPrint(k.ShiftedCode) && k.ShiftedCode != ' ' {
			return string(k.ShiftedCode)
		}
		if unicode.IsLetter(k.Code) {
			return string(unicode.ToUpper(k.Code))
		}
	}
	return k.Keystroke()
}

// maxCount is the largest count prefix: a longer number is held at it.
const maxCount = 99999

// MatchKind says what a key did in the KeyParser.
type MatchKind int

const (
	// MatchNone: the key, with the ones typed before it, is not bound. The parser forgets all of
	// them, as vim does, and the next key starts afresh.
	MatchNone MatchKind = iota

	// MatchPending: the keys typed so far are a count, or the start of a longer key sequence.
	// More keys are needed; there is no timeout.
	MatchPending

	// MatchFound: a complete key sequence. Actions has what it is bound to.
	MatchFound
)

// Match is the result of a key given to KeyParser.Feed.
type Match struct {
	// Kind says what the key did.
	Kind MatchKind

	// Count is the number typed before the keys, 0 if none.
	Count int

	// Keys is the key sequence typed after the count, as a binding spells it: "g", "ctrl+w h".
	// For MatchNone it is what was dropped.
	Keys string

	// Pending is what KeyParser.Pending says after this key: the keys typed so far, as vim's
	// showcmd shows them ("12g", "^W"), for the status bar. It is empty unless Kind is MatchPending.
	Pending string

	// Actions is what the key sequence is bound to, for MatchFound: every binding of the sequence
	// that is in force in the pane, nearest scope first (pane, navigation, global), each with the
	// Count; there is at least one. The dispatcher offers them in order. The root model carries
	// out a global action; the other actions are offered to the focused pane, which says whether
	// it handled each, and if it did not, and the action has MayDecline, the dispatcher goes on to
	// the next. The first action that is carried out or handled ends the match, and so does one
	// that the pane did not handle but cannot decline.
	Actions []Action
}

// KeyParser turns the keys of the Normal input state into actions: it holds a count prefix and
// a chord (a key sequence of several keys, such as "g g", "] c" and "ctrl+w h") typed so far,
// and looks them up in the KeyMap. It is a state machine with no timers and no I/O, which the
// root model feeds one key at a time with the name that KeyName gives. Only the Normal state
// uses it: in the Command state the keys go to the prompt.
//
//   - Digits typed at the start of a sequence make the count ("12G", "5j", "3gg"); "0" only
//     adds to a count that has begun, so "0" alone is not a count. A count stops at 99,999. If
//     a binding that is in force in the pane starts with the digit, the digit is that binding's
//     and not a count; KeyMap.Validate reports such a map.
//   - Any other key adds to the chord. When the chord is bound and no longer one starts with
//     it, the parser returns MatchFound; when the chord is the start of one or more, it waits
//     with MatchPending; when it is neither, it returns MatchNone and forgets the keys and the count. There
//     is no timeout: a chord waits until the next key or Reset. A chord that is bound and is also the
//     start of a longer one waits as well, and the shorter binding never fires; Validate reports
//     that too.
//   - Esc is a key like any other. The default map binds it to ActCancel, and, typed after the
//     start of a chord, it makes MatchNone: that is how a half-typed chord is abandoned.
type KeyParser struct {
	km    *KeyMap
	seq   []string
	count int
}

// NewKeyParser returns a parser with nothing typed, for the key map.
func NewKeyParser(km *KeyMap) *KeyParser {
	return &KeyParser{km: km}
}

// Feed gives the parser a key, named as KeyName does, typed while the pane has the focus: the
// key map is read for that pane, and the bindings of the other panes do not count.
func (p *KeyParser) Feed(key string, pane PaneID) Match {
	if len(p.seq) == 0 && len(key) == 1 && '0' <= key[0] && key[0] <= '9' &&
		(key != "0" || p.count > 0) && !p.km.StartsWith(key, pane) {
		p.count = min(p.count*10+int(key[0]-'0'), maxCount)
		return Match{Kind: MatchPending, Count: p.count, Pending: p.Pending()}
	}
	p.seq = append(p.seq, key)
	keys := strings.Join(p.seq, " ")
	actions, more := p.km.Resolve(p.seq, pane, p.count)
	count := p.count
	switch {
	case more:
		return Match{Kind: MatchPending, Count: count, Keys: keys, Pending: p.Pending()}
	case len(actions) > 0:
		p.Reset()
		return Match{Kind: MatchFound, Count: count, Keys: keys, Actions: actions}
	}
	p.Reset()
	return Match{Kind: MatchNone, Count: count, Keys: keys}
}

// Reset forgets the count and the keys typed so far. The root model calls it when the keys
// can no longer be what the user began: when the input state changes, an overlay opens, or the
// focus moves by other means than keys.
func (p *KeyParser) Reset() {
	p.seq = p.seq[:0]
	p.count = 0
}

// Idle reports whether nothing is pending: no count and no part of a chord.
func (p *KeyParser) Idle() bool {
	return len(p.seq) == 0 && p.count == 0
}

// Pending returns the count and the keys typed so far, as vim's showcmd shows them: "12g",
// "^W" for ctrl+w, and the name of a longer key in angle brackets, "<pgup>". It is empty if
// Idle. The status bar shows it.
func (p *KeyParser) Pending() string {
	var sb strings.Builder
	if p.count > 0 {
		sb.WriteString(strconv.Itoa(p.count))
	}
	for _, key := range p.seq {
		sb.WriteString(showKey(key))
	}
	return sb.String()
}

// showKey returns a key name as Pending shows it.
func showKey(key string) string {
	name, ok := strings.CutPrefix(key, "ctrl+")
	if ok && utf8.RuneCountInString(name) == 1 {
		return "^" + strings.ToUpper(name)
	}
	if utf8.RuneCountInString(key) == 1 {
		return key
	}
	return "<" + key + ">"
}
