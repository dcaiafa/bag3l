package doc

import (
	"fmt"
	"strings"

	"github.com/dcaiafa/bag3l/internal/doc/model"
	"github.com/dcaiafa/bag3l/internal/stub/ast"
)

// This file takes a doc comment apart (section 4 of specs/docs.md): the prose,
// which starts with the summary, and the tags that end it. What the tags mean
// for a function, an overload or a constant is the business of spec.go.

// The tags of a doc comment, without the "@".
const (
	tagParam      = "param"
	tagReturn     = "return"
	tagError      = "error"
	tagDefault    = "default"
	tagSee        = "see"
	tagKeywords   = "keywords"
	tagTypename   = "typename"
	tagDeprecated = "deprecated"
)

// tagUsage is how each tag is written. It is also the list of the tags there are.
var tagUsage = map[string]string{
	tagParam:      "@param NAME TEXT",
	tagReturn:     "@return TEXT",
	tagError:      "@error TYPE TEXT",
	tagDefault:    "@default NAME TEXT",
	tagSee:        "@see ID, ID...",
	tagKeywords:   "@keywords WORD, WORD...",
	tagTypename:   "@typename NAME",
	tagDeprecated: "@deprecated TEXT",
}

// commentTarget is what a doc comment documents, which decides the tags that it
// can have.
type commentTarget int

const (
	commentPackage         commentTarget = iota
	commentFunc                          // A function: the doc of its first overload that has one.
	commentNote                          // The note of an overload: the doc of a later one.
	commentConstructorNote               // The note of an overload of a constructor: any doc of it.
	commentConst
	commentType
	commentStruct
	commentField
)

func (c commentTarget) String() string {
	switch c {
	case commentPackage:
		return "a package"
	case commentFunc:
		return "a function"
	case commentNote:
		return "the note of an overload"
	case commentConstructorNote:
		return "the note of a constructor"
	case commentConst:
		return "a constant"
	case commentType:
		return "a type"
	case commentStruct:
		return "a struct"
	}
	return "a struct field"
}

// Note reports whether the doc comment is a note, which has no summary.
func (c commentTarget) Note() bool {
	return c == commentNote || c == commentConstructorNote
}

// tagAllowed reports whether the doc comment of target can have the tag name
// (section 4.3 of specs/docs.md).
func tagAllowed(target commentTarget, name string) bool {
	switch target {
	case commentFunc:
		return name != tagTypename
	case commentNote:
		return name == tagParam || name == tagReturn || name == tagDefault
	case commentConstructorNote:
		// A constructor has no doc of its own that could say what it raises.
		return name == tagError || tagAllowed(commentNote, name)
	case commentType:
		return name == tagSee || name == tagKeywords || name == tagDeprecated || name == tagTypename
	case commentPackage, commentConst, commentStruct, commentField:
		return name == tagSee || name == tagKeywords || name == tagDeprecated
	}
	return false
}

// commentDoc is a doc comment taken apart.
type commentDoc struct {
	// Summary is the plain text of the first paragraph of the prose. A note has
	// none.
	Summary string

	// Body is the blocks of the prose, without the summary.
	Body []*model.Block

	// Tags are the tags, in order. Those that are unknown, that the comment
	// cannot have, or that are incomplete or repeated, are not here: they are
	// reported.
	Tags []*commentTag
}

// commentTag is a tag of a doc comment. The arguments that a tag has depend on
// it:
//
//	@param NAME TEXT        Arg, Inlines
//	@return TEXT            Inlines
//	@error TYPE TEXT        Arg, Inlines
//	@default NAME TEXT      Arg, Inlines
//	@see ID, ID...          List
//	@keywords WORD, ...     List
//	@typename NAME          Arg
//	@deprecated TEXT        Inlines
type commentTag struct {
	Name string // Without the "@".
	Line int    // The line of the file that the tag starts on.

	Arg     string
	Inlines []*model.Inline
	List    []string

	// raw is what follows the name of the tag: the rest of its line, and its
	// continuation lines, trimmed and one on each line. rawLine is the line of
	// the file that it starts on.
	raw     string
	rawLine int
}

// commentParse takes doc, the doc comment of a declaration of the file, apart.
// The prose before the first tag is parsed with ParseMarkdown, and its first
// paragraph is the summary, which must end in a period (a note has none, and
// keeps all its blocks). The tags start at the first line that begins with @
// and is not in the code of a fenced block, as the Markdown parser sees the
// blocks. A tag's text continues on the lines indented by two spaces or more; a
// blank line ends it, and a line that is neither a tag nor part of one is prose
// after the tags, which is an error. A line that begins with a tag after white
// space, in the prose or in the text of a tag, is an error too: a tag starts
// right after the "// ". In the text of a tag the line is left out of it, and
// the lines that follow it still continue the tag. A line in the code of a
// fenced block is never reported. Doc.Text maps line by line to the file, so
// every diagnostic has the line of the file that it is about.
func commentParse(file string, doc *ast.Doc, target commentTarget) (*commentDoc, []Diag) {
	lines := commentLines(doc.Text)
	code := commentCodeLines(lines)
	split := commentTagStart(lines, code)
	first := doc.Pos.Line
	c := &commentDoc{}

	prose := strings.Join(lines[:split], "\n")
	body, diags := ParseMarkdown(prose, model.Source{File: file, Line: first}, 3)
	diags = append(diags, commentMisplacedTags(file, lines[:split], first, code)...)
	if target.Note() {
		c.Body = body
	} else {
		var summaryDiags []Diag
		c.Summary, c.Body, summaryDiags = commentSplitSummary(file, first, body)
		diags = append(diags, summaryDiags...)
	}

	tags, splitDiags := commentSplitTags(file, lines, code, split, first)
	diags = append(diags, splitDiags...)
	seen := make(map[string]bool)
	for _, t := range tags {
		_, known := tagUsage[t.Name]
		switch {
		case !known:
			diags = append(diags, commentError(file, t.Line,
				"unknown tag @%s: the tags are @param, @return, @error, @default, @see, @keywords, @typename and @deprecated", t.Name))
			continue
		case !tagAllowed(target, t.Name):
			diags = append(diags, commentError(file, t.Line, "@%s cannot be used on %v", t.Name, target))
			continue
		}
		tagDiags, ok := t.Parse(file)
		diags = append(diags, tagDiags...)
		if !ok {
			continue
		}
		key := t.Key()
		if key != "" {
			if seen[key] {
				diags = append(diags, commentError(file, t.Line, "@%s is given twice", key))
				continue
			}
			seen[key] = true
		}
		c.Tags = append(c.Tags, t)
	}
	return c, diags
}

func commentError(file string, line int, format string, args ...any) Diag {
	return Diag{Pos: model.Source{File: file, Line: line}, Severity: Error, Msg: fmt.Sprintf(format, args...)}
}

// commentLines returns the lines of the text of a doc comment. The parser of the
// spec leaves a "\r" that is in the middle of a line, and the Markdown parser
// would start a line there, moving every line that follows.
func commentLines(text string) []string {
	return strings.Split(strings.ReplaceAll(text, "\r", " "), "\n")
}

// commentCodeLines returns, for each of lines, whether the Markdown parser sees
// it as a line of the code of a fenced code block, at any depth: the content of
// a list item is parsed as blocks, so a fence that opens on the marker line of
// an item is a fence, and one that is never closed ends with its item.
func commentCodeLines(lines []string) []bool {
	mlines := make([]mdLine, len(lines))
	for i, line := range lines {
		mlines[i] = mdLine{Num: i, Text: line}
	}
	p := newMDBlockParser("", 1)
	p.Parse(mlines)
	code := make([]bool, len(lines))
	for _, span := range p.CodeLines() {
		for n := span[0]; n <= span[1]; n++ {
			code[n] = true
		}
	}
	return code
}

// commentTagStart returns the index of the first line of lines that begins with
// @ and is not in the code of a fenced block (an example may have a line that
// begins with @), or len(lines) if there is none. code says which lines are
// code, as commentCodeLines does.
func commentTagStart(lines []string, code []bool) int {
	for i, line := range lines {
		if strings.HasPrefix(line, "@") && !code[i] {
			return i
		}
	}
	return len(lines)
}

// commentMisplacedTags reports each line of prose, the lines of a comment before
// its tags (the first of them is the line first of the file), that is not in the
// code of a fenced block and begins, after white space, with @ and the name of a
// tag. code says which lines are code, as commentCodeLines does. A comment
// written with two spaces after "//" has every tag one column to the right, and
// they would all be prose, without a word.
func commentMisplacedTags(file string, prose []string, first int, code []bool) []Diag {
	var diags []Diag
	for i, line := range prose {
		if code[i] {
			continue
		}
		d, misplaced := commentMisplaced(file, line, first+i)
		if misplaced {
			diags = append(diags, d)
		}
	}
	return diags
}

// commentMisplaced returns the error for line, which is on line n of the file,
// if it begins with @ and the name of a tag after white space: a tag starts
// right after the "// ". The name is the word that follows the @, up to a space,
// a tab or the end of the line. It returns false for any other line.
func commentMisplaced(file, line string, n int) (Diag, bool) {
	name, ok := strings.CutPrefix(strings.TrimLeft(line, " \t"), "@")
	if !ok {
		return Diag{}, false
	}
	end := strings.IndexAny(name, " \t")
	if end >= 0 {
		name = name[:end]
	}
	_, known := tagUsage[name]
	if !known {
		return Diag{}, false
	}
	return commentError(file, n,
		"the tag @%s is misplaced: a tag starts right after the \"// \", with no space before the @", name), true
}

// commentSplitSummary takes the summary, which is the first paragraph, off the
// blocks of the prose of a doc comment that starts on the given line.
func commentSplitSummary(file string, line int, blocks []*model.Block) (string, []*model.Block, []Diag) {
	if len(blocks) == 0 {
		return "", blocks, []Diag{commentError(file, line,
			"the doc comment has no summary: it must start with a sentence that ends in a period")}
	}
	first := blocks[0]
	if first.T != model.BlockPara {
		return "", blocks, []Diag{commentError(file, first.Pos.Line,
			"the doc comment must start with its summary, a paragraph that ends in a period")}
	}
	summary := model.PlainText(first.C)
	var diags []Diag
	if !strings.HasSuffix(strings.TrimSpace(summary), ".") {
		diags = append(diags, commentError(file, first.Pos.Line, "the summary (the first paragraph) must end in a period"))
	}
	return summary, blocks[1:], diags
}

// commentSplitTags returns the tags of lines[from:], which is where the tags
// start, as lines of a comment whose first line is the line first of the file.
// code says which lines are code, as commentCodeLines does. A line that continues
// a tag and begins with a tag after white space is reported, and left out of the
// text of the tag, which the lines that follow it still continue; but one in the
// code of a fenced block is not reported, and is part of the text as any other.
func commentSplitTags(file string, lines []string, code []bool, from, first int) ([]*commentTag, []Diag) {
	var tags []*commentTag
	var diags []Diag
	var cur *commentTag // The tag that an indented line continues.
	prose := false      // The last line was reported as prose after the tags.
	for i := from; i < len(lines); i++ {
		line := lines[i]
		n := first + i
		cols, _ := mdIndent(line)
		switch {
		case mdBlank(line):
			cur, prose = nil, false
		case line[0] == '@':
			cur, prose = commentNewTag(line, n), false
			tags = append(tags, cur)
		case cur != nil && cols >= 2:
			d, misplaced := commentMisplaced(file, line, n)
			if misplaced && !code[i] {
				diags = append(diags, d)
			} else {
				cur.Add(strings.TrimSpace(line), n)
			}
		default:
			cur = nil
			if !prose {
				diags = append(diags, commentError(file, n,
					"prose after the tags: the tags end the comment, and the text of a tag continues on lines indented by two spaces"))
				prose = true
			}
		}
	}
	return tags, diags
}

// commentNewTag returns the tag that the line begins, which is on line n of the
// file and begins with @.
func commentNewTag(line string, n int) *commentTag {
	name, rest := line[1:], ""
	i := strings.IndexAny(line, " \t")
	if i >= 0 {
		name, rest = line[1:i], strings.TrimSpace(line[i:])
	}
	t := &commentTag{Name: name, Line: n}
	t.Add(rest, n)
	return t
}

// Add adds s, a trimmed line of the text of the tag that is on the given line of
// the file, to its text.
func (t *commentTag) Add(s string, line int) {
	switch {
	case s == "":
	case t.raw == "":
		t.raw, t.rawLine = s, line
	default:
		t.raw += "\n" + s
	}
}

// Key returns what makes the tag the same as another one that cannot be given
// twice: "param x", "return". A tag that can be given twice (@see, @keywords,
// @error) has none.
func (t *commentTag) Key() string {
	switch t.Name {
	case tagParam, tagDefault:
		return t.Name + " " + t.Arg
	case tagReturn, tagDeprecated, tagTypename:
		return t.Name
	}
	return ""
}

// Parse parses the arguments of the tag, which is known, from its text. It
// returns false if the tag is not usable: it lacks an argument.
func (t *commentTag) Parse(file string) ([]Diag, bool) {
	malformed := func() ([]Diag, bool) {
		return []Diag{commentError(file, t.Line, "the tag @%s is malformed: write %s", t.Name, tagUsage[t.Name])}, false
	}
	var diags []Diag
	switch t.Name {
	case tagParam, tagError, tagDefault:
		arg, rest, restLine := commentCutWord(t.raw, t.rawLine)
		if arg == "" || rest == "" {
			return malformed()
		}
		t.Arg = arg
		t.Inlines, diags = ParseInlines(rest, model.Source{File: file, Line: restLine})
	case tagReturn, tagDeprecated:
		if t.raw == "" {
			return malformed()
		}
		t.Inlines, diags = ParseInlines(t.raw, model.Source{File: file, Line: t.rawLine})
	case tagSee, tagKeywords:
		for _, item := range strings.Split(strings.ReplaceAll(t.raw, "\n", " "), ",") {
			item = strings.TrimSpace(item)
			if item == "" {
				return malformed()
			}
			t.List = append(t.List, item)
		}
	case tagTypename:
		if len(strings.Fields(t.raw)) != 1 {
			return malformed()
		}
		t.Arg = t.raw
	}
	return diags, true
}

// commentCutWord cuts the first word off text, which is on the given line of
// the file and has its lines joined with "\n". It returns the word, what
// follows it (which can start on a later line: restLine) and is trimmed.
func commentCutWord(text string, line int) (word, rest string, restLine int) {
	end := strings.IndexAny(text, " \t\n")
	if end < 0 {
		return text, "", line
	}
	trimmed := strings.TrimLeft(text[end:], " \t\n")
	skipped := text[end : len(text)-len(trimmed)]
	return text[:end], trimmed, line + strings.Count(skipped, "\n")
}
