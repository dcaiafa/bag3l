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

	// pageKeyGap is the same for the types of ERRORS and the keys of SEE ALSO, and
	// for the keys of CONTENTS.
	pageKeyGap = 2

	// pageMemberGap is the same for the members of a package (CONSTANTS, TYPES and
	// FUNCTIONS) and the packages of TAKEN BY.
	pageMemberGap = 3

	// pageDeprecatedLabel is what the text of a deprecated thing follows.
	pageDeprecatedLabel = "DEPRECATED: "

	// pageMinText is the least room, in cells, that the text of a row has beside
	// its name. Where the names of a section leave less, on a narrow terminal, the
	// text of each row goes under its name.
	pageMinText = 20
)

// Page returns the page of t: the lines that --doc-get prints for it (section 7 of
// specs/doc_cli.md). Every kind has the shape of the page of a function (section
// 7.1), which pageSkeleton lays out, in order:
//
//   - the declaration, bold, at column 0;
//   - DEPRECATED: and its text, bold, when t is deprecated;
//   - the summary, then the doc, at an indent of 4, and the code of the doc at 8;
//   - the sections of the kind, each with its label in upper case, bold, at column
//     0, and its content at 4; a section that has nothing in it is left out;
//   - SEE ALSO: the see of the thing, then the targets of the links of what the
//     page printed (section 6.4), each once and never t itself, as the shortest
//     key and the summary of the thing: the title of a topic, and Title › Heading
//     for a section.
//
// What each kind has of its own, where KEY is the shortest key of t (D6):
//
//   - a function (7.1): a signature for each overload, as section 6.5 says, then
//     PARAMETERS, RETURNS, ERRORS and OVERLOADS;
//   - a package (7.2): import "str", or builtins (no import needed) for global,
//     then CONSTANTS, TYPES and FUNCTIONS, whose names are in one column;
//   - a type and a builtin value type (7.3): type KEY and a signature for each
//     overload of its constructor, then the line type(v) is "..." when it has a
//     typename, the sections that a function has for its overloads, and TAKEN
//     BY, the functions that take it grouped by package;
//   - a struct (7.4): struct KEY, then FIELDS, each field with its doc, and USED
//     BY, the functions and constructors that have a parameter of its type;
//   - a field (7.4): KEY and its type, then Field of KEY. after the doc;
//   - a constant (7.5): const KEY and its type;
//   - a topic (7.6): its title, then CONTENTS, a key and a title for each of its
//     headings, before the doc; a topic has no summary here, and its SEE ALSO
//     starts with its related and leaves out its own sections;
//   - a section of a topic (7.6): Title › Heading, then what is under the heading
//     up to the next of the same or a higher level, and no SEE ALSO.
//
// A blank line separates two parts, and there is none at either end. Only what
// section 6.2 names has a style: the declaration, the labels and DEPRECATED: with
// its text are bold, and the prose has the styles of Blocks. The lines of a
// section that hold wrapped text are Prose, and a declaration and a label are not
// (see Line). The zero Thing has no page.
//
// What a page names of its own is a link too, when the index has the thing
// (section 5.1 of specs/docs-tui.md): each type of a signature and of the
// declaration of a constant or a field; the key or the name that starts a row of
// SEE ALSO, CONTENTS, USED BY and the members of a package; the package and each
// function of TAKEN BY; the type of an error; the name and the type of a field
// under FIELDS; and the struct in Field of KEY. Such a link has no style of its
// own, because what --doc-get prints must not change, and SEE ALSO does not list
// its target: it lists those of the links of the prose.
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
	case lookup.KindPackage:
		return pagePackage(p, t)
	case lookup.KindType, lookup.KindBuiltinType:
		return pageTypeKind(p, t)
	case lookup.KindStruct:
		return pageStruct(p, t)
	case lookup.KindField:
		return pageField(p, t)
	case lookup.KindConst:
		return pageConst(p, t)
	case lookup.KindTopic:
		return pageTopic(p, t)
	case lookup.KindSection:
		return pageTopicSection(p, t)
	}
	// A kind that the index has and this switch does not, which a later version of
	// lookup may add: the skeleton with the id as the declaration, so that a key
	// still has a page.
	return pageSkeleton(p, t, pageDeclaration([]Span{newSpan(t.ID(), Bold)}), pageHeadOf(t), nil)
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
// The declaration is what starts the page: the lines of pageDeclaration, and what
// a kind puts between them and the head, joined with pageJoin (the line type(v) is
// of a type, and CONTENTS of a topic).
//
// The prose of the page is laid out in the order that it is printed in, with the
// pass p, so that SEE ALSO can list the targets of its links in that order and each
// once: sections is called after the head is, and returns the sections of the kind
// in the order of the page, each made with pageSection (or none). A kind with no
// section of its own passes nil. head.See is what SEE ALSO starts with. The page of
// a section of a topic has no SEE ALSO (section 7.6).
func pageSkeleton(p *pass, t lookup.Thing, declaration []Line, head pageHead, sections func() [][]Line) []Line {
	parts := [][]Line{declaration, pageBody(p, head, pageIndent)}
	if sections != nil {
		parts = append(parts, sections()...)
	}
	if t.Kind() != lookup.KindSection {
		parts = append(parts, pageSeeAlso(p, t, head.See))
	}
	return pageJoin(parts...)
}

// pageDeclaration returns the declaration of a page (section 6.1 of
// specs/doc_cli.md): one line for the spans of each of lines, at column 0, and
// never wrapped. The spans of a declaration are Bold, which the caller makes them.
// Each line is a Heading of level 1. A declaration is not Prose. Spans with no text
// are no line.
func pageDeclaration(lines ...[]Span) []Line {
	out := make([]Line, 0, len(lines))
	for _, spans := range lines {
		line := newLine(false, spans...)
		if len(line.Spans) > 0 {
			line.Heading = 1
			out = append(out, line)
		}
	}
	return out
}

// pageBody lays out the head of a page at indent, one blank line between its
// parts: DEPRECATED: and its text, bold, when the thing is deprecated, then the
// summary, then the doc (section 7 of specs/doc_cli.md). The page of a thing has
// pageIndent, and the entry of a field under FIELDS is further in.
func pageBody(p *pass, head pageHead, indent int) []Line {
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
	return p.Blocks(blocks, indent)
}

// pageSection returns a section of a page: its label, bold, at column 0, and then
// its lines, which are at pageIndent or further in (section 6.1 of
// specs/doc_cli.md). The label is printed as it is given: the caller writes it in
// upper case. It is a Heading of level 2. A section with no line is left out: it
// returns nil.
func pageSection(label string, lines []Line) []Line {
	if len(lines) == 0 {
		return nil
	}
	heading := newLine(false, newSpan(label, Bold))
	heading.Heading = 2
	return append([]Line{heading}, lines...)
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

// pageRow is a row of a section that lists names, each with a text (sections 7.1,
// 7.2 and 7.6 of specs/doc_cli.md): a parameter and its doc, an error type and when
// it is raised, a key and a summary, a key and a title.
type pageRow struct {
	Name string
	Link *Link // The link of the name; nil: the name is no link.

	// TextIndent is how many cells further in than the text of the other rows the
	// text of this row starts, and what it wraps under. The text itself cannot start
	// with spaces, which wrapping drops: the title of a heading of CONTENTS is further
	// in by 2 for each level below 2.
	TextIndent int

	Text []*model.Inline // Wrapped under itself; none: the row is its name.

	// Pieces, when it is not nil, is laid out in the place of Text: it is for a text
	// that has links of the page's own, which are not underlined and are no target,
	// as the links of inlines are.
	Pieces []Span
}

// pageRows lays out rows at indent, in one column of names padded to the longest
// of them plus gap, the text of each wrapped under itself (sections 7.1 and 7.2 of
// specs/doc_cli.md). A name has the Link of its row, which the indent before it
// and the padding after it do not, and its style is plain whether it is a link or
// not, because what --doc-get prints must not change. A row with no text is its
// name alone. The text is laid out in the order of the rows, so that its targets
// are met in that order.
//
// Where the names leave the text less than pageMinText cells of the width, which
// a long key does on a narrow terminal, the text is not beside the names: every
// row is its name on a line, and its text under it, pageIndent further in.
//
// The lines that hold text are Prose, as Inlines makes them: but the one that
// holds a word wider than the room. A line that holds a name alone is not.
func pageRows(p *pass, rows []pageRow, indent, gap int) []Line {
	return pageRowsAligned(p, rows, indent, gap, pageNamesWidth(rows))
}

// pageNamesWidth returns the width in cells of the widest name of the rows of the
// sections, which is the width of the column of names that a page gives to rows
// that are in several sections (section 7.2 of specs/doc_cli.md: the members of a
// package are in one column across CONSTANTS, TYPES and FUNCTIONS).
func pageNamesWidth(sections ...[]pageRow) int {
	width := 0
	for _, rows := range sections {
		for _, row := range rows {
			width = max(width, cells(row.Name))
		}
	}
	return width
}

// pageRowsAligned is pageRows with the width of the column of names given, which is
// at least that of the longest name of rows: the rows of several sections are laid
// out with the width of pageNamesWidth of all of them, so that the text of every
// section starts at one column.
func pageRowsAligned(p *pass, rows []pageRow, indent, gap, names int) []Line {
	text := indent + names + gap // Where the text starts, on every line of it.
	if p.width-text < pageMinText {
		return pageStackedRows(p, rows, indent)
	}

	var out []Line
	for _, row := range rows {
		at := text + row.TextIndent
		name := []Span{
			newSpan(spaces(indent), 0),
			newLinkSpan(row.Name, 0, row.Link),
			newSpan(spaces(names+gap+row.TextIndent-cells(row.Name)), 0),
		}
		lines := pageRowText(p, row, at)
		if len(lines) == 0 {
			out = append(out, newLine(false, name...))
			continue
		}
		lines[0] = prefixLine(lines[0], name...)
		out = append(out, lines...)
	}
	return out
}

// pageStackedRows is pageRows for names that leave no room beside them: each row
// is its name at indent, and its text on the lines after it, at indent plus
// pageIndent, and the TextIndent of the row.
func pageStackedRows(p *pass, rows []pageRow, indent int) []Line {
	var out []Line
	for _, row := range rows {
		text := indent + pageIndent + row.TextIndent
		out = append(out, newLine(false, newSpan(spaces(indent), 0), newLinkSpan(row.Name, 0, row.Link)))
		lines := pageRowText(p, row, text)
		if len(lines) > 0 {
			lines[0] = prefixLine(lines[0], newSpan(spaces(text), 0))
			out = append(out, lines...)
		}
	}
	return out
}

// pageRowText lays out the text of a row that starts at the column at, on every
// line of it. As Inlines does, it leaves the indent of the first line to the
// caller.
func pageRowText(p *pass, row pageRow, at int) []Line {
	if row.Pieces != nil {
		return wrap(splitWords(row.Pieces), at, at, p.width)
	}
	return p.Inlines(row.Text, at, at)
}

// pageJoinSpans returns the spans of lists one after the other, with sep between
// two of them.
func pageJoinSpans(sep Span, lists [][]Span) []Span {
	var out []Span
	for i, list := range lists {
		if i > 0 {
			out = append(out, sep)
		}
		out = append(out, list...)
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
