package tuikit

import (
	"unicode"

	tea "charm.land/bubbletea/v2"
)

// KeyName returns the name of a key press: what a key binding spells. It is the text that the key
// types ("g", "G", "?", "é"), or else the name of the key with the modifiers that were held, in the
// order ctrl, alt, shift, meta, hyper, super, joined by "+": "ctrl+w", "f11", "shift+f11",
// "shift+tab", "pgup", "enter", "esc", "space".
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
