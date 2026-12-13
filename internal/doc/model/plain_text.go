package model

import "strings"

// PlainText returns the text of inlines with all the markup dropped. A ref that
// has no text of its own shows its id. It is here, and not in internal/doc,
// because the binary needs it for the search (section 4.4 of specs/doc_cli.md).
func PlainText(inlines []*Inline) string {
	var b strings.Builder
	writePlainText(&b, inlines)
	return b.String()
}

// writePlainText writes the text of inlines to b, as PlainText says.
func writePlainText(b *strings.Builder, inlines []*Inline) {
	for _, in := range inlines {
		switch {
		case in == nil:
		case in.T == InlineText || in.T == InlineCode:
			b.WriteString(in.S)
		case in.T == InlineRef && len(in.C) == 0:
			b.WriteString(in.ID)
		default:
			writePlainText(b, in.C)
		}
	}
}
