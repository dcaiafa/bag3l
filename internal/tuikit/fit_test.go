package tuikit_test

import (
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/dcaiafa/bag3l/internal/tuikit"
	"github.com/stretchr/testify/require"
)

func TestFitLine(t *testing.T) {
	tests := []struct {
		name string
		line string
		w    int
		want string
	}{
		{"exact", "abc", 3, "abc"},
		{"cut", "abcdef", 4, "abcd"},
		{"pad", "ab", 4, "ab  "},
		{"empty", "", 3, "   "},
		{"a wide character at the edge", "ab世", 3, "ab "},
		{"a wide character that fits", "ab世", 4, "ab世"},
		{"a line break", "ab\r\ncd\n", 6, "abcd  "},
		{"escape sequences take no cells", "\x1b[1mab\x1b[m", 3, "\x1b[1mab\x1b[m "},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tuikit.FitLine(tt.line, tt.w)

			require.Equal(t, tt.want, got)
			require.Equal(t, tt.w, ansi.StringWidth(got))
		})
	}
}
