package viewer

import (
	"fmt"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/dcaiafa/bag3l/internal/tuikit/tuikittest"
	"github.com/stretchr/testify/require"
)

// typeInLine types the text in the line, a key for each character.
func typeInLine(l *lineInput, text string) {
	for _, key := range tuikittest.TypedKeys(text) {
		l.Key(key)
	}
}

// pressInLine presses the named key the number of times.
func pressInLine(l *lineInput, name string, times int) {
	for range times {
		l.Key(tuikittest.ParseKey(name))
	}
}

func checkLine(t *testing.T, l *lineInput, value, drawn string, cursorX int) {
	t.Helper()
	require.Equal(t, value, l.Value(), "Value()")
	require.Equal(t, drawn, l.Draw(), "Draw()")
	require.Equal(t, cursorX, l.CursorX(), "CursorX()")
}

func TestLineInputEmpty(t *testing.T) {
	l := newLineInput()
	checkLine(t, l, "", "", 0)

	l.SetWidth(4)
	checkLine(t, l, "", "    ", 0)

	l.SetWidth(-1)
	checkLine(t, l, "", "", 0)
}

func TestLineInputEditing(t *testing.T) {
	l := newLineInput()
	l.SetWidth(10)

	typeInLine(l, "ab cd")
	checkLine(t, l, "ab cd", "ab cd     ", 5)

	pressInLine(l, "backspace", 1)
	checkLine(t, l, "ab c", "ab c      ", 4)

	pressInLine(l, "left", 2)
	typeInLine(l, "X")
	checkLine(t, l, "abX c", "abX c     ", 3)
}

func TestLineInputPaste(t *testing.T) {
	l := newLineInput()
	l.SetWidth(20)
	l.SetValue("<>")
	pressInLine(l, "left", 1)

	l.Paste("a\r\nb\rc\nd\te")
	checkLine(t, l, "<a b c d e>", "<a b c d e>         ", 10)
}

func TestLineInputCtrlVChangesNothing(t *testing.T) {
	l := newLineInput()
	l.SetWidth(6)
	l.SetValue("abc")

	pressInLine(l, "ctrl+v", 1)
	checkLine(t, l, "abc", "abc   ", 3)
}

func TestLineInputWideCharacters(t *testing.T) {
	l := newLineInput()
	l.SetWidth(10)
	l.SetValue("日a")
	checkLine(t, l, "日a", "日a       ", 3)

	pressInLine(l, "left", 1)
	checkLine(t, l, "日a", "日a       ", 2)

	pressInLine(l, "left", 1)
	checkLine(t, l, "日a", "日a       ", 0)
}

func TestLineInputLongerThanItsWidth(t *testing.T) {
	l := newLineInput()
	l.SetWidth(5)
	typeInLine(l, "abcdefgh")
	checkLine(t, l, "abcdefgh", "efgh ", 4)

	// The window stays while the cursor is in it.
	pressInLine(l, "left", 4)
	checkLine(t, l, "abcdefgh", "efgh ", 0)

	pressInLine(l, "left", 1)
	checkLine(t, l, "abcdefgh", "defgh", 0)

	pressInLine(l, "home", 1)
	checkLine(t, l, "abcdefgh", "abcde", 0)

	pressInLine(l, "end", 1)
	checkLine(t, l, "abcdefgh", "efgh ", 4)

	// Text that was out of view comes back as the end of the line is deleted.
	pressInLine(l, "backspace", 2)
	checkLine(t, l, "abcdef", "cdef ", 4)
}

func TestLineInputSetValueAfterScrolling(t *testing.T) {
	l := newLineInput()
	l.SetWidth(5)
	l.SetValue("abcdefghijklmnop")
	checkLine(t, l, "abcdefghijklmnop", "mnop ", 4)

	l.SetValue("xy")
	checkLine(t, l, "xy", "xy   ", 2)

	l.SetValue("0123456789")
	checkLine(t, l, "0123456789", "6789 ", 4)
}

func TestLineInputSetWidthAfterSetValue(t *testing.T) {
	l := newLineInput()
	l.SetValue("abcdefghijklmnop")
	l.SetWidth(20)
	pressInLine(l, "left", 3)
	checkLine(t, l, "abcdefghijklmnop", "abcdefghijklmnop    ", 13)

	l.SetWidth(6)
	checkLine(t, l, "abcdefghijklmnop", "ijklmn", 5)

	// A wider line brings back the text that was out of view, as far as its end leaves room.
	l.SetWidth(12)
	checkLine(t, l, "abcdefghijklmnop", "fghijklmnop ", 8)

	l.SetWidth(20)
	checkLine(t, l, "abcdefghijklmnop", "abcdefghijklmnop    ", 13)
}

func TestLineInputWideCharactersTypedInFront(t *testing.T) {
	l := newLineInput()
	l.SetWidth(10)
	l.SetValue("abcdefghi")
	pressInLine(l, "home", 1)

	typeInLine(l, "日日日日")
	checkLine(t, l, "日日日日abcdefghi", "日日日日ab", 8)

	typeInLine(l, "日")
	checkLine(t, l, "日日日日日abcdefghi", "日日日日ab", 8)
}

func TestLineInputCharacterOfSeveralRunes(t *testing.T) {
	// The heart takes two cells with the variation selector, and one without.
	const heart = "\u2764\ufe0f"

	l := newLineInput()
	l.SetWidth(4)
	l.SetValue("abc" + heart + "d")
	pressInLine(l, "home", 1)
	pressInLine(l, "right", 3)
	checkLine(t, l, "abc"+heart+"d", "bc"+heart, 2)
}

func TestLineInputKeycap(t *testing.T) {
	// An ASCII character that the runes after it widen to two cells.
	const keycap = "1\ufe0f\u20e3"

	l := newLineInput()
	l.SetWidth(2)
	l.SetValue("a" + keycap)
	checkLine(t, l, "a"+keycap, "  ", 0)

	pressInLine(l, "home", 1)
	checkLine(t, l, "a"+keycap, "a ", 0)
}

// The text input moves by runes, so that its cursor can be between a letter and its accent.
func TestLineInputCursorInsideACharacter(t *testing.T) {
	const accented = "e\u0301"

	l := newLineInput()
	l.SetWidth(4)
	l.SetValue(accented + "x")
	checkLine(t, l, accented+"x", accented+"x  ", 2)

	pressInLine(l, "left", 2)
	checkLine(t, l, accented+"x", accented+"x  ", 0)
}

// TestLineInputAtEveryWidth walks the cursor over lines of narrow and of wide characters, in inputs
// too small for them and large enough.
func TestLineInputAtEveryWidth(t *testing.T) {
	texts := []string{
		"", "a", "日", "abcdefghijkl", "日本語中文日本語", "a日b本c語d中", "日日abc日日", "abc日",
	}
	for _, text := range texts {
		for width := 1; width <= 20; width++ {
			l := newLineInput()
			l.SetWidth(width)
			l.SetValue(text)

			runes := []rune(text)
			for pos := len(runes); pos >= 0; pos-- {
				checkLineCursor(t, l, width, runes, pos)
				pressInLine(l, "left", 1)
			}
			for pos := 0; pos <= len(runes); pos++ {
				checkLineCursor(t, l, width, runes, pos)
				pressInLine(l, "right", 1)
			}
		}
	}
}

// checkLineCursor checks that the line fills its width, and that the cell of the cursor has the
// character that is at pos, or a blank when there is none or the input is too small for it.
func checkLineCursor(t *testing.T, l *lineInput, width int, text []rune, pos int) {
	t.Helper()

	drawn := l.Draw()
	x := l.CursorX()
	at := fmt.Sprintf("%q, width %d, cursor at %d: Draw() = %q, CursorX() = %d",
		string(text), width, pos, drawn, x)
	require.Equal(t, width, ansi.StringWidth(drawn), at)
	require.GreaterOrEqual(t, x, 0, at)
	require.Less(t, x, width, at)

	want := " "
	if pos < len(text) && ansi.StringWidth(string(text[pos])) <= width {
		want = string(text[pos])
	}
	require.Equal(t, want, ansi.Cut(drawn, x, x+ansi.StringWidth(want)), at)
}

func TestLineInputHasNoStyle(t *testing.T) {
	l := newLineInput()
	l.SetWidth(8)
	l.SetValue("abc")

	require.NotContains(t, l.Draw(), "\x1b", "an escape sequence")
}
