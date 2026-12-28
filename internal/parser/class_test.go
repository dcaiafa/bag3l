package parser_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/parser"
	"github.com/stretchr/testify/require"
)

func TestClassOf(t *testing.T) {
	tests := []struct {
		name string
		typ  int
		want parser.Class
	}{
		{"keyword", parser.FUNC, parser.ClassKeyword},
		{"keyword literal", parser.NIL, parser.ClassKeyword},
		{"keyword that is an operator", parser.IS, parser.ClassKeyword},
		{"keyword that is also a valid key", parser.MATCH, parser.ClassKeyword},
		{"metadata directive", parser.PARAM, parser.ClassKeyword},
		{"string", parser.STRING, parser.ClassString},
		{"regex", parser.REGEX, parser.ClassString},
		{"part of an f-string", parser.FBSTR_LITERAL, parser.ClassString},
		{"part of an exec literal", parser.EXEC_LITERAL, parser.ClassString},
		{"number", parser.NUMBER, parser.ClassNumber},
		{"shebang", parser.SHEBANG, parser.ClassComment},
		{"name", parser.ID, parser.ClassNone},
		{"line break", parser.NEWLINE, parser.ClassNone},
		{"punctuation", parser.OPAREN, parser.ClassNone},
		{"space of an exec literal", parser.EXEC_WS, parser.ClassNone},
		{"end of the text", parser.EOF, parser.ClassNone},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			require.Equal(t, test.want, parser.ClassOf(test.typ))
		})
	}
}

// The tokens of a program that Tokens lexed have the classes that a highlighter needs.
func TestClassOfTokens(t *testing.T) {
	text := "#!/usr/bin/env bag3l\n" +
		"var n = f(10, 'c') // note\n" +
		"f\"a\\n{n}\" + e`ls {n}`\n"
	spans, err := parser.Tokens([]byte(text))
	require.NoError(t, err)

	type token struct {
		Text  string
		Class parser.Class
	}
	var got []token
	for _, s := range spans {
		got = append(got, token{text[s.Start:s.End], parser.ClassOf(s.Type)})
	}

	want := []token{
		{"#!/usr/bin/env bag3l\n", parser.ClassComment},
		{"var", parser.ClassKeyword},
		{"n", parser.ClassNone},
		{"=", parser.ClassNone},
		{"f", parser.ClassNone},
		{"(", parser.ClassNone},
		{"10", parser.ClassNumber},
		{",", parser.ClassNone},
		{"'c'", parser.ClassString},
		{")", parser.ClassNone},
		{"\n", parser.ClassNone},
		{"f\"", parser.ClassString},
		{"a", parser.ClassString},
		{"\\n", parser.ClassString},
		{"{", parser.ClassNone},
		{"n", parser.ClassNone},
		{"}", parser.ClassNone},
		{"\"", parser.ClassString},
		{"+", parser.ClassNone},
		{"e`", parser.ClassString},
		{"ls", parser.ClassString},
		{" ", parser.ClassNone},
		{"{", parser.ClassNone},
		{"n", parser.ClassNone},
		{"}", parser.ClassNone},
		{"`", parser.ClassString},
		{"\n", parser.ClassNone},
	}
	require.Equal(t, want, got)
}
