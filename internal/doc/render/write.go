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
// underline 4, and Code is cyan, 36. A Keyword is bold and magenta, 1 and 35, a
// String green, 32, a Number cyan, 36, and a Comment dim and italic, 2 and 3
// (section 7.6 of specs/docs-tui.md). Neighbors of one Style, whatever their
// links, are written as one run. What a run is shown with is in one sequence, the
// attributes first, in that order, and then the color, and a reset follows the
// run, so a style never goes past it, or past the end of a line. A run with no
// style has no sequence around it.
//
// With color false the attributes stay and the colors go (NO_COLOR): a Keyword is
// bold, a Comment dim and italic, and a span that is only Code, String or Number
// is written as plain text.
func WriteANSI(w io.Writer, lines []Line, color bool) error {
	var b strings.Builder
	for _, l := range lines {
		for i := 0; i < len(l.Spans); {
			style := l.Spans[i].Style
			text := ""
			for ; i < len(l.Spans) && l.Spans[i].Style == style; i++ {
				text += l.Spans[i].Text
			}
			params := sgr(style, color)
			if params == "" || text == "" {
				b.WriteString(text)
				continue
			}
			b.WriteString(sgrStart + params + "m")
			b.WriteString(text)
			b.WriteString(sgrReset)
		}
		b.WriteByte('\n')
	}
	return writeString(w, b.String())
}

// sgr returns the parameters of the SGR sequence that shows style, separated by
// ";": the attributes, and then the color when color is true. It returns "" when
// there are none, as for plain text, and for a style that is only a color when
// color is false.
func sgr(style Style, color bool) string {
	var params []string
	if style&(Bold|Keyword) != 0 {
		params = append(params, "1")
	}
	if style&(Dim|Comment) != 0 {
		params = append(params, "2")
	}
	if style&(Italic|Comment) != 0 {
		params = append(params, "3")
	}
	if style&Underline != 0 {
		params = append(params, "4")
	}
	if color {
		switch {
		case style&Keyword != 0:
			params = append(params, "35")
		case style&String != 0:
			params = append(params, "32")
		case style&(Code|Number) != 0:
			params = append(params, "36")
		}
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
