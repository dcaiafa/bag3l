package render

import (
	"slices"

	"github.com/dcaiafa/bag3l/internal/doc/lookup"
	"github.com/dcaiafa/bag3l/internal/doc/model"
)

// The layout of a page (sections 6.1 and 7 of specs/doc_cli.md).
const (
	// pageIndent is where the doc of a page starts, and the content of its
	// sections: 4 columns in from the declaration and the labels, which are at
	// column 0.
	pageIndent = 4

	// pageOverloadIndent is where the content of an overload that OVERLOADS lists
	// starts: 4 columns in from its signature, which is at pageIndent.
	pageOverloadIndent = 2 * pageIndent

	// pageParamGap is the number of spaces that follow the longest name of the
	// rows of parameters (PARAMETERS, and the docs that OVERLOADS lists): the names
	// are padded to the longest plus this.
	pageParamGap = 3

	// pageKeyGap is the same for the types of ERRORS and the keys of SEE ALSO.
	pageKeyGap = 2

	// pageDeprecatedLabel is what the text of a deprecated thing follows.
	pageDeprecatedLabel = "DEPRECATED: "

	// pageMinText is the least room, in cells, that the text of a row has beside
	// its name. Where the names of a section leave less, on a narrow terminal, the
	// text of each row goes under its name.
	pageMinText = 20
)

// Page returns the page of t: the lines that --doc-get prints for it (section 7 of
// specs/doc_cli.md). The page of a function is the one of section 7.1, in order:
//
//   - the declaration, bold, at column 0: the signature of each overload, as
//     section 6.5 says;
//   - DEPRECATED: and its text, bold, when t is deprecated;
//   - the summary, then the doc, at an indent of 4, and the code of the doc at 8;
//   - PARAMETERS, RETURNS, ERRORS and OVERLOADS, each with its label in upper
//     case, bold, at column 0, and its content at 4; a section that has nothing
//     in it is left out;
//   - SEE ALSO: the see of the entity, then the targets of the links of what the
//     page printed (section 6.4), each once and never t itself, as the shortest
//     key and the summary of the thing: the title of a topic, and Title › Heading
//     for a section.
//
// A blank line separates two parts, and there is none at either end. Only what
// section 6.2 names has a style: the declaration, the labels and DEPRECATED: with
// its text are bold, and the prose has the styles of Blocks. A name, a type or a
// key that a section lists is plain. The lines of a section that hold wrapped text
// are Prose, and a declaration and a label are not (see Line).
//
// The other kinds of thing have the skeleton only: sections 7.2 to 7.6 give them
// a page of their own that later files of this package make. Their declaration is
// their id, and what follows is what they all have: DEPRECATED:, the summary and
// the doc of a package or an entity, the doc of a topic, and SEE ALSO. The zero
// Thing has no page.
//
// Page does not change the model, and keeps nothing of the call in the Renderer:
// a Renderer is safe for concurrent use.
func (r *Renderer) Page(t lookup.Thing) []Line {
	p := r.newPass()
	switch t.Kind() {
	case 0:
		return nil
	case lookup.KindFunc:
		return pageFunc(p, t)
	}
	return pageSkeleton(p, t, pageDeclaration(t.ID()), pageHeadOf(t), nil)
}

// pageHead is what the page of every kind says first, about the thing itself: the
// text of DEPRECATED:, the summary, the doc, and the ids that SEE ALSO starts
// with. Its slices are the model's, and are not changed.
type pageHead struct {
	Deprecated []*model.Inline // The text after DEPRECATED:; none when t is not deprecated.
	Summary    string          // Plain text.
	Doc        []*model.Block
	See        []string // Canonical ids.
}

// pageHeadOf returns the head of the page of t. A topic has no summary here
// (section 7.6 of specs/doc_cli.md: it is for listings), and its see is its
// related; a section has no head of its own.
func pageHeadOf(t lookup.Thing) pageHead {
	switch t.Kind() {
	case lookup.KindPackage:
		pkg := t.Package()
		return pageHead{Deprecated: pkg.Deprecated, Summary: pkg.Summary, Doc: pkg.Doc, See: pkg.See}
	case lookup.KindTopic:
		topic := t.Topic()
		return pageHead{Doc: topic.Doc, See: topic.Related}
	case lookup.KindSection:
		return pageHead{}
	}
	e := t.Entity()
	if e == nil {
		return pageHead{}
	}
	return pageHead{Deprecated: e.Deprecated, Summary: e.Summary, Doc: e.Doc, See: e.See}
}

// pageSkeleton lays out the page that every kind shares (section 7 of
// specs/doc_cli.md): the declaration, the head (DEPRECATED:, the summary and the
// doc), the sections that the kind adds, and SEE ALSO, one blank line apart.
//
// The prose of the page is laid out in the order that it is printed in, with the
// pass p, so that SEE ALSO can list the targets of its links in that order and each
// once: sections is called after the head is, and returns the sections of the kind
// in the order of the page, each made with pageSection (or none). A kind with no
// section of its own passes nil. head.See is what SEE ALSO starts with.
func pageSkeleton(p *pass, t lookup.Thing, declaration []Line, head pageHead, sections func() [][]Line) []Line {
	parts := [][]Line{declaration, pageBody(p, head)}
	if sections != nil {
		parts = append(parts, sections()...)
	}
	parts = append(parts, pageSeeAlso(p, t, head.See))
	return pageJoin(parts...)
}

// pageDeclaration returns the declaration of a page (section 6.1 of
// specs/doc_cli.md): one line for each text, bold, at column 0, and never wrapped.
// A declaration is not Prose. A text with nothing in it is no line.
func pageDeclaration(texts ...string) []Line {
	lines := make([]Line, 0, len(texts))
	for _, text := range texts {
		if text != "" {
			lines = append(lines, newLine(false, newSpan(text, Bold)))
		}
	}
	return lines
}

// pageBody lays out the head of a page at pageIndent, one blank line between its
// parts: DEPRECATED: and its text, bold, when the thing is deprecated, then the
// summary, then the doc (section 7 of specs/doc_cli.md).
func pageBody(p *pass, head pageHead) []Line {
	var blocks []*model.Block
	if len(head.Deprecated) > 0 {
		// Inlines takes no base style, so the label and the text are the content of
		// one strong, made here: the bold goes through the lines that the paragraph
		// wraps to, and the model is not changed.
		text := slices.Concat([]*model.Inline{pageText(pageDeprecatedLabel)}, head.Deprecated)
		blocks = append(blocks, pagePara(&model.Inline{T: model.InlineStrong, C: text}))
	}
	if head.Summary != "" {
		blocks = append(blocks, pagePara(pageText(head.Summary)))
	}
	blocks = append(blocks, head.Doc...)
	return p.Blocks(blocks, pageIndent)
}

// pageSection returns a section of a page: its label, bold, at column 0, and then
// its lines, which are at pageIndent or further in (section 6.1 of
// specs/doc_cli.md). The label is printed as it is given: the caller writes it in
// upper case. A section with no line is left out: it returns nil.
func pageSection(label string, lines []Line) []Line {
	if len(lines) == 0 {
		return nil
	}
	return append([]Line{newLine(false, newSpan(label, Bold))}, lines...)
}

// pageJoin returns the parts of a page one after the other, with one blank line
// between two of them, and none at either end (section 6.1 of specs/doc_cli.md). A
// part with no line is not there, so that a blank line is never doubled. The parts
// are not changed.
func pageJoin(parts ...[]Line) []Line {
	var out []Line
	for _, part := range parts {
		if len(part) == 0 {
			continue
		}
		if len(out) > 0 {
			out = append(out, Line{})
		}
		out = append(out, part...)
	}
	return out
}

// pageRow is a row of a section that lists names, each with a text (sections 7.1
// and 7.2 of specs/doc_cli.md): a parameter and its doc, an error type and when it
// is raised, a key and a summary.
type pageRow struct {
	Name string
	Text []*model.Inline // Wrapped under itself; none: the row is its name.
}

// pageRows lays out rows at indent, in one column of names padded to the longest
// of them plus gap, the text of each wrapped under itself (sections 7.1 and 7.2 of
// specs/doc_cli.md). The names are plain. A row with no text is its name alone.
// The text is laid out in the order of the rows, so that its targets are met in
// that order.
//
// Where the names leave the text less than pageMinText cells of the width, which
// a long key does on a narrow terminal, the text is not beside the names: every
// row is its name on a line, and its text under it, pageIndent further in.
//
// The lines that hold text are Prose, as Inlines makes them: but the one that
// holds a word wider than the room. A line that holds a name alone is not.
func pageRows(p *pass, rows []pageRow, indent, gap int) []Line {
	width := 0
	for _, row := range rows {
		width = max(width, cells(row.Name))
	}
	text := indent + width + gap // Where the text starts, on every line of it.
	if p.width-text < pageMinText {
		return pageStackedRows(p, rows, indent)
	}

	var out []Line
	for _, row := range rows {
		name := newSpan(spaces(indent)+padTo(row.Name, width+gap), 0)
		lines := p.Inlines(row.Text, text, text)
		if len(lines) == 0 {
			out = append(out, newLine(false, name))
			continue
		}
		lines[0] = prefixLine(lines[0], name)
		out = append(out, lines...)
	}
	return out
}

// pageStackedRows is pageRows for names that leave no room beside them: each row
// is its name at indent, and its text on the lines after it, at indent plus
// pageIndent.
func pageStackedRows(p *pass, rows []pageRow, indent int) []Line {
	text := indent + pageIndent
	var out []Line
	for _, row := range rows {
		out = append(out, newLine(false, newSpan(spaces(indent)+row.Name, 0)))
		lines := p.Inlines(row.Text, text, text)
		if len(lines) > 0 {
			lines[0] = prefixLine(lines[0], newSpan(spaces(text), 0))
			out = append(out, lines...)
		}
	}
	return out
}

// pageText returns an inline of plain text.
func pageText(s string) *model.Inline {
	return &model.Inline{T: model.InlineText, S: s}
}

// pagePara returns a paragraph of the inlines, which the paragraph uses as they
// are: they are not copied, and not changed.
func pagePara(inlines ...*model.Inline) *model.Block {
	return &model.Block{T: model.BlockPara, C: inlines}
}
