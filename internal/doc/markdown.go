package doc

import (
	"cmp"
	"slices"
	"strings"
	"unicode"
)

// ParseMarkdown parses src, which is written in the Markdown subset of section
// 6 of specs/docs.md, into blocks. at is the position of the first line of src:
// every block and inline gets a Pos on the line where it starts (the column is
// not kept). minHeading is the lowest heading level that src may use (2 in a
// topic, 3 in a doc comment): a heading of a smaller level is an error.
//
// A construct outside the subset is an error of the diagnostics, and parsing
// goes on, so that one call reports every problem of src; the blocks that come
// with an error are well formed, but are not meant to be used. The diagnostics
// are in the order of their lines. Links are not resolved: a ref inline holds
// its target as written.
func ParseMarkdown(src string, at Source, minHeading int) ([]*Block, []Diag) {
	p := newMDBlockParser(at.File, minHeading)
	blocks := p.Parse(mdSplitLines(src, at.Line))
	return blocks, mdSortDiags(p.Diags())
}

// ParseInlines parses src, the text of a tag, as one paragraph of inlines. A
// block construct in it (a blank line, a heading, a list, a code block or a
// table) is an error. Like ParseMarkdown, it reports what is outside the subset,
// and does not resolve links.
func ParseInlines(src string, at Source) ([]*Inline, []Diag) {
	lines := mdSplitLines(src, at.Line)
	for i := range lines {
		// The lines of a tag's text are usually indented.
		lines[i].Text = strings.Trim(lines[i].Text, " \t")
	}
	p := newMDBlockParser(at.File, 1)
	blocks := p.Parse(lines)
	diags := p.Diags()
	if len(blocks) == 0 {
		return []*Inline{}, diags
	}
	inlines := []*Inline{}
	var extra *Block // The first block that is not the paragraph.
	if blocks[0].T == blockPara {
		inlines = blocks[0].C
		if len(blocks) > 1 {
			extra = blocks[1]
		}
	} else {
		extra = blocks[0]
	}
	if extra != nil {
		diags = append(diags, Diag{
			Pos:      extra.Pos,
			Severity: Error,
			Msg:      "only inline text is allowed here: not a blank line, a heading, a list, a code block or a table",
		})
	}
	return inlines, mdSortDiags(diags)
}

// mdSortDiags sorts diags by line, keeping the order of the ones on a line.
func mdSortDiags(diags []Diag) []Diag {
	slices.SortStableFunc(diags, func(a, b Diag) int {
		return cmp.Compare(a.Pos.Line, b.Pos.Line)
	})
	return diags
}

// PlainText returns the text of inlines with all the markup dropped. A ref that
// has no text of its own shows its id.
func PlainText(inlines []*Inline) string {
	var b strings.Builder
	mdWritePlainText(&b, inlines)
	return b.String()
}

func mdWritePlainText(b *strings.Builder, inlines []*Inline) {
	for _, in := range inlines {
		switch {
		case in == nil:
		case in.T == inlineText || in.T == inlineCode:
			b.WriteString(in.S)
		case in.T == inlineRef && len(in.C) == 0:
			b.WriteString(in.ID)
		default:
			mdWritePlainText(b, in.C)
		}
	}
}

// Anchor returns the anchor of a heading: the title in lower case, with the
// letters and the digits kept, every run of spaces and hyphens as one hyphen
// between the words, and anything else dropped ("Faults and defers" is
// "faults-and-defers").
func Anchor(title string) string {
	var b strings.Builder
	separate := false
	for _, r := range strings.ToLower(title) {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			if separate && b.Len() > 0 {
				b.WriteByte('-')
			}
			separate = false
			b.WriteRune(r)
		case r == '-' || unicode.IsSpace(r):
			separate = true
		}
	}
	return b.String()
}
