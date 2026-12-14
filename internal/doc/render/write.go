package render

import (
	"io"
	"strings"
)

// The control sequences of WriteANSI: the start of a SGR sequence, and the
// sequence that ends the style of a span.
const (
	sgrStart = "\x1b["
	sgrReset = "\x1b[0m"
)

// WritePlain writes lines as text: the text of the spans of each line, and a
// line feed after it. It never writes an escape sequence, whatever the styles
// are, so it is what a program gets when its output is not a terminal (section
// 6.2 of specs/doc_cli.md: no style at all, R7).
func WritePlain(w io.Writer, lines []Line) error {
	var b strings.Builder
	for _, l := range lines {
		for _, s := range l.Spans {
			b.WriteString(s.Text)
		}
		b.WriteByte('\n')
	}
	return writeString(w, b.String())
}

// WriteANSI writes lines as WritePlain does, with the style of each span in SGR
// sequences (section 6.2 of specs/doc_cli.md): bold is 1, dim 2, italic 3 and
// underline 4, and Code is cyan, 36. The attributes of a span that has several
// styles are in one sequence, in that order, and a reset follows the span, so a
// style never goes past it, or past the end of a line. A span with no style has
// no sequence around it.
//
// With color false the attributes stay and the color of Code goes (NO_COLOR): a
// span that is only Code is written as plain text.
func WriteANSI(w io.Writer, lines []Line, color bool) error {
	var b strings.Builder
	for _, l := range lines {
		for _, s := range l.Spans {
			params := sgr(s.Style, color)
			if params == "" || s.Text == "" {
				b.WriteString(s.Text)
				continue
			}
			b.WriteString(sgrStart + params + "m")
			b.WriteString(s.Text)
			b.WriteString(sgrReset)
		}
		b.WriteByte('\n')
	}
	return writeString(w, b.String())
}

// sgr returns the parameters of the SGR sequence that shows style, separated by
// ";", and "" when style has none: it is plain, or it is Code and color is false.
func sgr(style Style, color bool) string {
	var params []string
	if style&Bold != 0 {
		params = append(params, "1")
	}
	if style&Dim != 0 {
		params = append(params, "2")
	}
	if style&Italic != 0 {
		params = append(params, "3")
	}
	if style&Underline != 0 {
		params = append(params, "4")
	}
	if style&Code != 0 && color {
		params = append(params, "36")
	}
	return strings.Join(params, ";")
}

// writeString writes text to w in one call, and nothing when there is none.
func writeString(w io.Writer, text string) error {
	if text == "" {
		return nil
	}
	_, err := io.WriteString(w, text)
	return err
}
