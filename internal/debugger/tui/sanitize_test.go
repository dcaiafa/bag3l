package tui_test

import (
	"strings"
	"testing"

	"github.com/dcaiafa/bag3l/internal/debugger/tui"
	"github.com/stretchr/testify/require"
)

// SanitizeText removes what a terminal would act on, whole, and keeps the text: escape sequences
// of every kind, the other control characters, the line breaks, and what is not UTF-8.
func TestSanitizeText(t *testing.T) {
	tests := []struct {
		name, in, want string
	}{
		{"plain", "var n = 0", "var n = 0"},
		{"text that is not ASCII", "héllo, 日本", "héllo, 日本"},
		{"newline", "a\nb\n", "ab"},
		{"tab", "a\tb", "a    b"},
		{"carriage return", "abc\rxyz\r\n", "abcxyz"},
		{"other controls", "a\x00b\x07c\x08d\x7fe\x0bf", "abcdef"},
		{"color", "\x1b[31mred\x1b[0m", "red"},
		{"cursor and screen", "a\x1b[2J\x1b[1;1Hb\x1b[?25lc", "abc"},
		{"csi with more than 32 parameters", "a\x1b[" + strings.Repeat("1;", 40) + "1mb", "ab"},
		{"title ended by bel", "a\x1b]0;pwned\x07b", "ab"},
		{"title ended by st", "a\x1b]0;pwned\x1b\\b", "ab"},
		{"other strings", "1\x1bPdcs\x1b\\2\x1bXsos\x07\x1b^pm\x07\x1b_apc\x07" + "3", "123"},
		{"two bytes", "a\x1b7b\x1bMc\x1b(Bd", "abcd"},
		{"c1 controls", "a\u009b31mb\u009d0;title\u0007c\u0085d", "abcd"},
		{"unterminated string ends at the line", "a\x1b]0;title\nb", "ab"},
		{"escape at the end", "a\x1b", "a"},
		{"escape that starts nothing", "a\x1b\nb", "ab"},
		{"invalid utf-8", "a\xffb\xc3", "a�b�"},
		{"replacement character stays", "a�b", "a�b"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, tui.SanitizeText(tt.in))
		})
	}
}

// Text that has nothing to remove is returned as it is, which is nearly all of it, and costs no
// allocation.
func TestSanitizeTextDoesNotAllocateForPlainText(t *testing.T) {
	for _, s := range []string{"var n = 0", "héllo, 日本"} {
		allocs := testing.AllocsPerRun(100, func() {
			if tui.SanitizeText(s) != s {
				t.Fatalf("%q changed", s)
			}
		})
		require.Zero(t, allocs, "%q", s)
	}
}
