package doc

import (
	"fmt"
	"strings"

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
	commentPackage commentTarget = iota
	commentFunc                  // A function: the doc of its first overload that has one.
	commentNote                  // The note of an overload: the doc of a later one.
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
	case commentConst:
		return "a constant"
	case commentType:
		return "a type"
	case commentStruct:
		return "a struct"
	}
	return "a struct field"
}

// tagAllowed reports whether the doc comment of target can have the tag name
// (section 4.3 of specs/docs.md). A package can have none: the model has no
// place for them.
func tagAllowed(target commentTarget, name string) bool {
	switch target {
	case commentFunc:
		return name != tagTypename
	case commentNote:
		return name == tagParam || name == tagReturn || name == tagDefault
	case commentType:
		return name == tagSee || name == tagKeywords || name == tagDeprecated || name == tagTypename
	case commentConst, commentStruct, commentField:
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
	Body []*Block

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
//	@default NAME TEXT      Arg, Text (as written)
//	@see ID, ID...          List
//	@keywords WORD, ...     List
//	@typename NAME          Arg
//	@deprecated TEXT        Inlines
type commentTag struct {
	Name string // Without the "@".
	Line int    // The line of the file that the tag starts on.

	Arg     string
	Inlines []*Inline
	Text    string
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
// and is not in a fenced code block. A tag's text continues on the lines
// indented by two spaces or more; a blank line ends it, and a line that is
// neither a tag nor part of one is prose after the tags, which is an error.
// Doc.Text maps line by line to the file, so every diagnostic has the line of
// the file that it is about.
func commentParse(file string, doc *ast.Doc, target commentTarget) (*commentDoc, []Diag) {
	lines := commentLines(doc.Text)
	split := commentTagStart(lines)
	first := doc.Pos.Line
	c := &commentDoc{}

	prose := strings.Join(lines[:split], "\n")
	body, diags := ParseMarkdown(prose, Source{File: file, Line: first}, 3)
	if target == commentNote {
		c.Body = body
	} else {
		var summaryDiags []Diag
		c.Summary, c.Body, summaryDiags = commentSplitSummary(file, first, body)
		diags = append(diags, summaryDiags...)
	}

	tags, splitDiags := commentSplitTags(file, lines, split, first)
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
		tagDiags, ok := t.parse(file)
		diags = append(diags, tagDiags...)
		if !ok {
			continue
		}
		key := t.key()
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
	return Diag{Pos: Source{File: file, Line: line}, Severity: Error, Msg: fmt.Sprintf(format, args...)}
}

// commentLines returns the lines of the text of a doc comment. The parser of the
// spec leaves a "\r" that is in the middle of a line, and the Markdown parser
// would start a line there, moving every line that follows.
func commentLines(text string) []string {
	return strings.Split(strings.ReplaceAll(text, "\r", " "), "\n")
}

// commentTagStart returns the index of the first line of lines that begins with
// @ and is not in a fenced code block (an example may have a line that begins
// with @), or len(lines) if there is none. The fences are the ones that the
// Markdown parser sees.
func commentTagStart(lines []string) int {
	var fence mdFence
	open := false
	for i, line := range lines {
		switch {
		case open:
			open = !mdFenceClose(line, fence)
		case strings.HasPrefix(line, "@"):
			return i
		default:
			fence, open = mdFenceOpen(line)
		}
	}
	return len(lines)
}

// commentSplitSummary takes the summary, which is the first paragraph, off the
// blocks of the prose of a doc comment that starts on the given line.
func commentSplitSummary(file string, line int, blocks []*Block) (string, []*Block, []Diag) {
	if len(blocks) == 0 {
		return "", blocks, []Diag{commentError(file, line,
			"the doc comment has no summary: it must start with a sentence that ends in a period")}
	}
	first := blocks[0]
	if first.T != blockPara {
		return "", blocks, []Diag{commentError(file, first.Pos.Line,
			"the doc comment must start with its summary, a paragraph that ends in a period")}
	}
	summary := PlainText(first.C)
	var diags []Diag
	if !strings.HasSuffix(strings.TrimSpace(summary), ".") {
		diags = append(diags, commentError(file, first.Pos.Line, "the summary (the first paragraph) must end in a period"))
	}
	return summary, blocks[1:], diags
}

// commentSplitTags returns the tags of lines[from:], which is where the tags
// start, as lines of a comment whose first line is the line first of the file.
func commentSplitTags(file string, lines []string, from, first int) ([]*commentTag, []Diag) {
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
			cur.add(strings.TrimSpace(line), n)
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
	t.add(rest, n)
	return t
}

// add adds s, a trimmed line of the text of the tag that is on the given line of
// the file, to its text.
func (t *commentTag) add(s string, line int) {
	switch {
	case s == "":
	case t.raw == "":
		t.raw, t.rawLine = s, line
	default:
		t.raw += "\n" + s
	}
}

// key returns what makes the tag the same as another one that cannot be given
// twice: "param x", "return". A tag that can be given twice (@see, @keywords,
// @error) has none.
func (t *commentTag) key() string {
	switch t.Name {
	case tagParam, tagDefault:
		return t.Name + " " + t.Arg
	case tagReturn, tagDeprecated, tagTypename:
		return t.Name
	}
	return ""
}

// parse parses the arguments of the tag, which is known, from its text. It
// returns false if the tag is not usable: it lacks an argument.
func (t *commentTag) parse(file string) ([]Diag, bool) {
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
		if t.Name == tagDefault {
			t.Text = strings.ReplaceAll(rest, "\n", " ")
		} else {
			t.Inlines, diags = ParseInlines(rest, Source{File: file, Line: restLine})
		}
	case tagReturn, tagDeprecated:
		if t.raw == "" {
			return malformed()
		}
		t.Inlines, diags = ParseInlines(t.raw, Source{File: file, Line: t.rawLine})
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
