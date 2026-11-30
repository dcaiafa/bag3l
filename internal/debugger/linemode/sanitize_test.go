package linemode_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/debugger/linemode"
	"github.com/stretchr/testify/require"
)

// Sanitize removes what a terminal would act on, whole, and keeps the text: escape
// sequences of every kind, the other control characters, and what is not UTF-8.
func TestSanitize(t *testing.T) {
	tests := []struct {
		name, in, want string
	}{
		{"plain", "var n = 0", "var n = 0"},
		{"text that is not ASCII", "héllo, 日本", "héllo, 日本"},
		{"newline stays", "a\nb\n", "a\nb\n"},
		{"tab", "a\tb", "a    b"},
		{"carriage return", "abc\rxyz\r\n", "abcxyz\n"},
		{"other controls", "a\x00b\x07c\x08d\x7fe\x0bf", "abcdef"},
		{"color", "\x1b[31mred\x1b[0m", "red"},
		{"cursor and screen", "a\x1b[2J\x1b[1;1Hb\x1b[?25lc", "abc"},
		{"title ended by bel", "a\x1b]0;pwned\x07b", "ab"},
		{"title ended by st", "a\x1b]0;pwned\x1b\\b", "ab"},
		{"other strings", "1\x1bPdcs\x1b\\2\x1bXsos\x07\x1b^pm\x07\x1b_apc\x07" + "3", "123"},
		{"two bytes", "a\x1b7b\x1bMc\x1b(Bd", "abcd"},
		{"c1 controls", "a\u009b31mb\u009d0;title\u0007c\u0085d", "abcd"},
		{"unterminated string ends at the line", "a\x1b]0;title\nb", "a\nb"},
		{"escape at the end", "a\x1b", "a"},
		{"escape that starts nothing", "a\x1b\nb", "a\nb"},
		{"invalid utf-8", "a\xffb\xc3", "a�b�"},
		{"replacement character stays", "a�b", "a�b"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, linemode.Sanitize(tt.in))
		})
	}
}
