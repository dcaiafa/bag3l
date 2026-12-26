package viewer

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/doc/render"
	"github.com/stretchr/testify/require"
)

func TestThemePaint(t *testing.T) {
	// Lip Gloss writes the underline twice: with the attributes and at the end.
	tests := []struct {
		name          string
		look          look
		colored, gray string // What switches the paint on, with and without colors.
	}{
		{"nothing", look{}, "", ""},
		{"bold", look{Style: render.Bold}, "\x1b[1m", "\x1b[1m"},
		{"italic", look{Style: render.Italic}, "\x1b[3m", "\x1b[3m"},
		{"dim", look{Style: render.Dim}, "\x1b[2m", "\x1b[2m"},
		{"bold and italic", look{Style: render.Bold | render.Italic}, "\x1b[1;3m", "\x1b[1;3m"},
		{"underline is ignored", look{Style: render.Underline}, "", ""},
		{"inline code", look{Style: render.Code}, "\x1b[36m", ""},
		{"keyword", look{Style: render.Keyword}, "\x1b[1;35m", "\x1b[1m"},
		{"string", look{Style: render.String}, "\x1b[32m", ""},
		{"number", look{Style: render.Number}, "\x1b[36m", ""},
		{"comment", look{Style: render.Comment}, "\x1b[3;2m", "\x1b[3;2m"},
		{"link", look{Link: true}, "\x1b[4;94;4m", "\x1b[4;4m"},
		{"link of the prose", look{Style: render.Underline, Link: true}, "\x1b[4;94;4m", "\x1b[4;4m"},
		{"link in code", look{Style: render.Code, Link: true}, "\x1b[4;94;4m", "\x1b[4;4m"},
		{"match", look{Match: true}, "\x1b[1;4;33;4m", "\x1b[1;3;4;4m"},
		{"match in a link", look{Link: true, Match: true}, "\x1b[1;4;33;4m", "\x1b[1;3;4;4m"},
		{
			"match in a type of a signature",
			look{Style: render.Bold, Link: true, Match: true},
			"\x1b[1;4;33;4m", "\x1b[1;3;4;4m",
		},
		{"match in a comment", look{Style: render.Comment, Match: true}, "\x1b[1;3;4;2;33;4m", "\x1b[1;3;4;2;4m"},
		{"current", look{Current: true}, "\x1b[7m", "\x1b[7m"},
		{"current string", look{Style: render.String, Current: true}, "\x1b[7;32m", "\x1b[7m"},
		{"current link", look{Link: true, Current: true}, "\x1b[4;7;94;4m", "\x1b[4;7;4m"},
		{"bold current link", look{Style: render.Bold, Link: true, Current: true}, "\x1b[1;4;7;94;4m", "\x1b[1;4;7;4m"},
		{"all", look{Style: render.Code, Link: true, Match: true, Current: true}, "\x1b[1;4;7;33;4m", "\x1b[1;3;4;7;4m"},
	}

	colored, gray := newTheme(true), newTheme(false)
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.colored, colored.Paint(tc.look).Open(), "with colors")
			require.Equal(t, tc.gray, gray.Paint(tc.look).Open(), "without colors")
			// A paint that is kept is the same one.
			require.Equal(t, tc.colored, colored.Paint(tc.look).Open(), "with colors, again")
		})
	}
}

func TestThemePaintIsKept(t *testing.T) {
	th := newTheme(true)
	l := look{Style: render.Keyword, Match: true}
	th.Paint(l)

	// Making a paint allocates, and finding one does not.
	require.Zero(t, testing.AllocsPerRun(10, func() { th.Paint(l) }))
}
