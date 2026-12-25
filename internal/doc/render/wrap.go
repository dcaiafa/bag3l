package render

import (
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// cells returns the width of text in display cells (section 6.1 of
// specs/doc_cli.md): "héllo" is 5, and a wide character, such as a CJK one, is 2.
// Every width of this package is counted with it, never with len or with the
// number of runes, and so should the files that lay out pages and lists.
func cells(text string) int {
	return ansi.StringWidth(text)
}

// lineCells returns the width of l in cells: its spans, as they are written
// plain.
func lineCells(l Line) int {
	n := 0
	for _, s := range l.Spans {
		n += cells(s.Text)
	}
	return n
}

// spaces returns n spaces, and "" when n is not positive.
func spaces(n int) string {
	if n <= 0 {
		return ""
	}
	return strings.Repeat(" ", n)
}

// padTo returns text followed by the spaces that make it w cells wide. It is how
// a column of names is aligned (the names of the parameters of a page, the keys
// of a list). A text that is already w cells wide or more is returned as it is,
// never cut.
func padTo(text string, w int) string {
	return text + spaces(w-cells(text))
}

// word is a run of text that wrapping does not break: the spans of a link in
// brackets, "(", the link and ")", are one word, and so is the text of an inline
// code, spaces included.
type word struct {
	Spans []Span

	// Sep is the space that separates the word from the one before it, with the
	// style and the link that the text that holds the space has: a link of several
	// words is underlined, and can be followed, through its spaces, and the space
	// after it is neither.
	Sep Span
}

// Width returns the width of the word in cells.
func (w word) Width() int {
	n := 0
	for _, s := range w.Spans {
		n += cells(s.Text)
	}
	return n
}

// isBreak reports whether the byte of a text is one where a line can break.
// These are ASCII, so the bytes of a multi-byte character are never one.
func isBreak(b byte) bool {
	return b == ' ' || b == '\t' || b == '\n' || b == '\r'
}

// splitWords cuts the pieces of the text of inlines into words (section 6.3 of
// specs/doc_cli.md: a paragraph is wrapped, and single line breaks are not
// significant). White space between words is one break, however long it is, and
// white space at the ends is dropped. The text of a piece that is Code is kept as
// it is: it is never broken, and it keeps its spaces. A Code piece that is only
// spaces shows nothing, so it is white space like any other, and never a word:
// a word always has something to show, and a line of words is never blank.
//
// The spans of a word have the Link of the pieces that they are cut from. The
// space between two words has the style and the Link that the pieces of the white
// space there have in common, and no Link when they are not all of the same one.
func splitWords(pieces []Span) []word {
	var words []word
	inWord := false // The last word takes more text: no space has come after it.
	inGap := false  // A space has come since the last word.
	var gap Span    // That space: its style and link are what its pieces share.

	add := func(s Span) {
		if !inWord {
			w := word{}
			if len(words) > 0 {
				w.Sep = gap
			}
			words = append(words, w)
			inWord, inGap = true, false
		}
		last := &words[len(words)-1]
		last.Spans = append(last.Spans, s)
	}
	// space is white space in style and of link: the end of the word before it,
	// when there is one.
	space := func(style Style, link *Link) {
		switch {
		case inWord:
			inWord, inGap, gap = false, true, newLinkSpan(" ", style, link)
		case inGap:
			gap.Style &= style
			if gap.Link != link {
				gap.Link = nil
			}
		}
	}

	for _, piece := range pieces {
		if piece.Style&Code != 0 {
			switch {
			case piece.Text == "":
			case strings.TrimSpace(piece.Text) == "":
				space(piece.Style&^Code, piece.Link)
			default:
				add(piece)
			}
			continue
		}
		text := piece.Text
		for i := 0; i < len(text); {
			j := i
			isSpace := isBreak(text[i])
			for j < len(text) && isBreak(text[j]) == isSpace {
				j++
			}
			run := text[i:j]
			i = j

			if !isSpace {
				add(newLinkSpan(run, piece.Style, piece.Link))
				continue
			}
			space(piece.Style, piece.Link)
		}
	}
	return words
}

// wordsCells returns the width of words laid on one line, with a space between
// neighbors.
func wordsCells(words []word) int {
	n := 0
	for i, w := range words {
		if i > 0 {
			n++
		}
		n += w.Width()
	}
	return n
}

// wrap lays words out in lines of at most width cells, greedily: a word goes on
// the line when it fits, with a space before it, and starts the next one when it
// does not. A line always takes a word, so a word that is wider than the room is
// alone on its line, whole, and the line passes the width: it is not Prose (see
// Line).
//
// The first line has room for the width less first cells, which the caller fills
// with what it prints before the text, and it has no indent of its own: it holds
// the text only. Every later line starts with indent spaces that have no style,
// and has room for the width less indent. Every line but the first is Continued.
// wrap returns no line for no words.
func wrap(words []word, first, indent, width int) []Line {
	var lines []Line
	var cur []Span    // The line being made: its words, without the indent.
	start := first    // Where the text of the line starts, counted from column 0.
	used := 0         // How many cells of text the line holds.
	overlong := false // The word that the line holds does not fit.

	flush := func() {
		if len(lines) > 0 {
			cur = append([]Span{newSpan(spaces(indent), 0)}, cur...)
		}
		line := newLine(!overlong, cur...)
		line.Continued = len(lines) > 0
		lines = append(lines, line)
	}
	for _, w := range words {
		wide := w.Width()
		if len(cur) > 0 {
			if start+used+1+wide <= width {
				cur = append(cur, w.Sep)
				cur = append(cur, w.Spans...)
				used += 1 + wide
				continue
			}
			flush()
			cur, used, start = nil, 0, indent
		}
		cur = append(cur, w.Spans...)
		used = wide
		overlong = start+used > width
	}
	if len(cur) > 0 {
		flush()
	}
	return lines
}
