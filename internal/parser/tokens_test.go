package parser_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/parser"
	"github.com/stretchr/testify/require"
)

// span makes the Span of the token of the type at [start, end).
func span(typ, start, end int) parser.Span {
	return parser.Span{Type: typ, Start: start, End: end}
}

// Tokens returns the tokens of a text with their offsets, leaves the comments and the whitespace
// between them, and lexes a string with a hole as the parser does.
func TestTokens(t *testing.T) {
	//        0         1         2
	//        0123456789012345678901234 5
	text := "var n = 0 // note\nf\"a{n}\"\n"
	spans, err := parser.Tokens([]byte(text))
	require.NoError(t, err)

	want := []parser.Span{
		span(parser.VAR, 0, 3), span(parser.ID, 4, 5), span(parser.ASSIGN, 6, 7), span(parser.NUMBER, 8, 9),
		span(parser.NEWLINE, 17, 18), // The comment before it is in no span.
		span(parser.FSTR_OPEN, 18, 20), span(parser.FBSTR_LITERAL, 20, 21), span(parser.OCURLY, 21, 22),
		span(parser.ID, 22, 23), span(parser.CCURLY, 23, 24), span(parser.FSTR_CLOSE, 24, 25),
		span(parser.NEWLINE, 25, 26),
	}
	require.Equal(t, want, spans)
}

// A lexical error ends the lexing: the spans before it are returned, with an error that says where.
func TestTokensLexicalError(t *testing.T) {
	spans, err := parser.Tokens([]byte("x = $y\n"))
	require.ErrorContains(t, err, "offset 4: unexpected character '$'")
	require.Equal(t, []parser.Span{span(parser.ID, 0, 1), span(parser.ASSIGN, 2, 3)}, spans)
}
