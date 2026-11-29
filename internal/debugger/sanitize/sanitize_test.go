package sanitize_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/debugger/sanitize"
	"github.com/stretchr/testify/require"
)

// The characters that change the direction of the text around them, and the line and paragraph
// separators, are removed like the control characters are; the zero-width joiner stays, since
// emoji and some scripts are made with it.
func TestTextRemovesBidiControlsAndSeparators(t *testing.T) {
	tests := []struct {
		name, in, want string
	}{
		{"embeddings and overrides", "a‪b‫c‬d‭e‮f", "abcdef"},
		{"isolates", "a⁦b⁧c⁨d⁩e", "abcde"},
		{"line separator", "a b", "ab"},
		{"paragraph separator", "a b", "ab"},
		{"nothing else in the text", "‮⁦  ", ""},
		{"a line that reads backwards", "access = ‮sdrawkcab‬;", "access = sdrawkcab;"},
		{"with an escape sequence", "‮\x1b[31mred\x1b[0m⁩", "red"},
		{"the zero-width joiner stays", "\U0001F468‍\U0001F469‍\U0001F467", "\U0001F468‍\U0001F469‍\U0001F467"},
		{"the neighbors of the ranges stay", "‧ ⁥⁪", "‧ ⁥⁪"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, sanitize.Text(tt.in))
		})
	}
}
