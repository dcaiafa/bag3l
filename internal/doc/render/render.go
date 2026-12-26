// Package render turns the model of the documentation into lines of styled
// spans (section 9 of specs/doc_cli.md): the prose of a doc, which is blocks and
// inlines (sections 6.1 to 6.4), and the pages and lists that later files of the
// package make of it. A Line is not text yet: WritePlain and WriteANSI are the
// last step, so that a front end that draws the lines itself (the TUI, with
// lipgloss) gets the same lines. It imports the model, the index of lookup, the
// display widths of github.com/charmbracelet/x/ansi and internal/parser, and
// nothing that builds the model (R3). The parser is there for its lexer, which
// highlights the examples (section 8 of specs/docs-tui.md): bag3l has it in any
// case, and what R3 forbids is the code that parses the sources of the
// documentation.
//
// Widths are counted in display cells, never in bytes or runes: "héllo" is 5
// cells wide, and a wide character (CJK) is 2.
package render

import (
	"strings"

	"github.com/dcaiafa/bag3l/internal/doc/lookup"
	"github.com/dcaiafa/bag3l/internal/doc/model"
)

// defaultWidth is the width that prose wraps at when the output is not a
// terminal (section 6.1 of specs/doc_cli.md), and what a Config with no Width
// gets.
const defaultWidth = 80

// Style is a set of the ways that a span is shown (section 6.2 of
// specs/doc_cli.md). The styles are bits, and combine: an em inside a strong is
// Bold|Italic. The zero Style is plain text.
type Style uint16

// The styles of a span. WriteANSI says how each is written; Code, Keyword, String
// and Number have a color. Those after Code are of the tokens of an example
// (section 7.6 of specs/docs-tui.md).
const (
	Bold      Style = 1 << iota // SGR 1.
	Italic                      // SGR 3.
	Underline                   // SGR 4.
	Dim                         // SGR 2.
	Code                        // Inline code: cyan, when there is color.
	Keyword                     // Bold, and magenta.
	String                      // Green.
	Number                      // Cyan.
	Comment                     // Dim and italic.
)

// Span is a run of text in one Style, of one link. Its Text has no line break.
type Span struct {
	Text  string
	Style Style
	Link  *Link // nil: not a link.
}

// Link is one link of a page (sections 5.1 and 8 of specs/docs-tui.md). The spans
// of a link that wraps, or that has several styles, share the pointer, so two
// links to one target that are side by side are still two.
type Link struct {
	ID  string // The canonical id of the target, which Index.Thing takes; "" for URL.
	URL string // An address of the web.
}

// CodeBlock is the text of a code block, as the documentation has it (section 8
// of specs/docs-tui.md). The lines of one block share the pointer. The output of
// an example is a block of its own.
type CodeBlock struct{ Text string }

// Line is one line of output, without its line break. A line with no spans is a
// blank line. The lines that this package makes are in normal form: no span has
// an empty Text, no two neighbors have the same Style and the same Link, and the
// last span does not end in a space, so a blank line has no spans and is never
// spaces. A blank line is not always the zero Line, since one of an example has
// its Code: it is the Spans that say whether a line is blank.
//
// Prose is true for a line of wrapped text: a line of a paragraph, of an item of
// a list or of a table, and a line that Inlines returns. A Prose line is never
// wider than the width of the Renderer that made it, which is what a test of the
// width checks. Wrapping does not break a word, so a word that is wider than the
// room is alone on its line and passes the width, and that line is not Prose: it
// was not wrapped to the width. The lines of a table that is wider than the
// width, though its columns have wrapped as far as their longest words allow, are
// not Prose either. A signature, a heading, a line of code, a label such as
// Output: and a blank line are not Prose, and neither is a row of the list of a
// search.
type Line struct {
	Spans []Span
	Prose bool

	// Continued is true when wrapping made the line: its text goes on from that of
	// the line above, with a space between.
	Continued bool

	// Heading is the level of the heading that the line is, 1 for a declaration and
	// 2 for a label, and 0 when it is none. Anchor is that of a heading of the doc.
	Heading int
	Anchor  string

	// Code is the example that the line is of, or its output; nil for other lines.
	Code *CodeBlock
}

// Config is the input of New. It is not kept.
type Config struct {
	// Index finds the targets of the links (section 6.4 of specs/doc_cli.md): the
	// display name of a link that has no text of its own, and the id of the
	// target. A nil Index finds nothing, so that every such link shows its id.
	Index *lookup.Index

	// Width is what prose wraps at, in display cells, counted from column 0, the
	// indent included. A Width that is not positive is 80, the width of output that
	// is not a terminal.
	Width int
}

// Renderer renders blocks and inlines to lines (sections 6.1 to 6.4 of
// specs/doc_cli.md). It does not change after New, so it is safe for concurrent
// use: every call has a state of its own.
type Renderer struct {
	index *lookup.Index
	width int
}

// New returns a Renderer for cfg.
func New(cfg Config) *Renderer {
	r := &Renderer{index: cfg.Index, width: cfg.Width}
	if r.index == nil {
		r.index = lookup.New(&model.Docs{})
	}
	if r.width <= 0 {
		r.width = defaultWidth
	}
	return r
}

// newSpan returns the span of text in style. The files of this package make
// their spans with it and with newLinkSpan, and their lines with newLine.
func newSpan(text string, style Style) Span {
	return Span{Text: text, Style: style}
}

// newLinkSpan returns the span of text in style that is of link. A nil link is no
// link.
func newLinkSpan(text string, style Style, link *Link) Span {
	return Span{Text: text, Style: style, Link: link}
}

// newLine returns the line of the spans, in normal form: a span with no text is
// left out, neighbors of one Style and one Link (the same pointer) are joined,
// and the spaces at the end of the line are dropped, which is how the padding of
// a column that has nothing after it, or of a label that has no text, goes. With
// no span left it is a blank line, the zero Line: it has no Spans at all, and is
// not Prose whatever prose is. The files of this package make every line that has
// text with it, so that a test can compare lines.
func newLine(prose bool, spans ...Span) Line {
	var out []Span
	for _, s := range spans {
		if s.Text == "" {
			continue
		}
		n := len(out)
		if n > 0 && out[n-1].Style == s.Style && out[n-1].Link == s.Link {
			out[n-1].Text += s.Text
			continue
		}
		out = append(out, s)
	}
	for len(out) > 0 {
		last := &out[len(out)-1]
		last.Text = strings.TrimRight(last.Text, " ")
		if last.Text != "" {
			break
		}
		out = out[:len(out)-1]
	}
	if len(out) == 0 {
		return Line{}
	}
	return Line{Spans: out, Prose: prose}
}

// prefixLine returns l with the spans in front of its own, in normal form. It is
// how a caller puts its label before the first line that Inlines returns, and how
// a block is indented. What else l says of the line is kept, and l is not
// changed.
func prefixLine(l Line, spans ...Span) Line {
	all := make([]Span, 0, len(spans)+len(l.Spans))
	all = append(all, spans...)
	all = append(all, l.Spans...)
	return withSpans(l, all...)
}

// withSpans returns l with the spans, in normal form, in the place of its own.
// What else l says of the line, which newLine does not know, is kept. l is not
// changed.
func withSpans(l Line, spans ...Span) Line {
	normal := newLine(l.Prose, spans...)
	l.Spans, l.Prose = normal.Spans, normal.Prose
	return l
}
