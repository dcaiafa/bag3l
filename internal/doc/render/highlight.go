package render

import (
	"strings"

	"github.com/dcaiafa/bag3l/internal/parser"
)

// highlight returns the spans of each row of text, a program of Bag3l, which is
// split at "\n" (section 7.6 of specs/docs-tui.md). The spans of a row, joined,
// are the row, so a row with no text has none. A token of several rows, such as a
// raw string, is cut at the line breaks. It returns false, and no rows, when text
// does not lex: a part of a program that is colored would pass for one that the
// language understands.
func highlight(text string) (rows [][]Span, ok bool) {
	tokens, err := parser.Tokens([]byte(text))
	if err != nil {
		return nil, false
	}

	var row []Span
	add := func(part string, style Style) {
		for i, piece := range strings.Split(part, "\n") {
			if i > 0 {
				rows = append(rows, row)
				row = nil
			}
			if piece != "" {
				row = append(row, newSpan(piece, style))
			}
		}
	}
	// What no token covers is white space, and then a comment when anything is
	// left, since the lexer makes no token of one.
	addGap := func(gap string) {
		blanks := len(gap) - len(strings.TrimLeft(gap, " \t\r"))
		add(gap[:blanks], 0)
		add(gap[blanks:], Comment)
	}

	pos := 0
	for _, t := range tokens {
		addGap(text[pos:t.Start])
		add(text[t.Start:t.End], classStyle(parser.ClassOf(t.Type)))
		pos = t.End
	}
	addGap(text[pos:])
	return append(rows, row), true
}

// classStyle returns the Style of the tokens of class, and the plain Style for
// those that are not highlighted.
func classStyle(class parser.Class) Style {
	switch class {
	case parser.ClassKeyword:
		return Keyword
	case parser.ClassString:
		return String
	case parser.ClassNumber:
		return Number
	case parser.ClassComment:
		return Comment
	}
	return 0
}
