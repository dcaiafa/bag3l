package doc

import (
	"errors"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// This file reads the doc files of docs/ (section 5 of specs/docs.md). A doc
// file starts with a front matter, YAML between two "---" lines, and the rest
// of it, the body, is written in the Markdown subset.

// docfileMinHeading is the lowest level of heading that the body of a doc file
// can have: the title of the page is level 1.
const docfileMinHeading = 2

// docfileTopicID is what the id of a topic looks like.
var docfileTopicID = regexp.MustCompile(`^[a-z0-9-]+$`)

// docfileSections are the values that the section of a topic can have.
var docfileSections = []string{"language", "library", "programs", "tools"}

// What the message about an unknown key of a front matter says that the keys
// are.
const (
	frontMatterTopicKeys = "the keys of a topic are id, title, summary, section, order, keywords and related"
	frontMatterTypeKeys  = "the keys of a type are name, summary, keywords and related"
)

// LoadTopic reads the doc file of a topic, docs/topics/<id>.md. file is the
// path of the file relative to the repository root, with "/": it is in every
// Source, and its name without ".md" has to be the id that the front matter
// gives.
//
// The front matter has the keys id, title, summary and section (language,
// library, programs or tools), which are required, and order (0 when it is not
// there), keywords and related. A key that is not one of these is an error. The
// ID of the Topic is "topic:<id>". The summary is prose in the Markdown subset,
// as every summary of the model is, and Summary is its plain text. The
// Headings are the headings of the body in the order of the text, also the ones
// in list items; a heading whose anchor is empty or is the anchor of an earlier
// one is an error, since a link could not tell it apart. Keywords and Related
// are as the file has them: Build resolves them.
//
// The diagnostics are in the order of their lines, and each is at a line of the
// file. The Topic is returned also when there are errors, filled with what
// could be read; like what ParseMarkdown returns, it is not meant to be used
// then.
func LoadTopic(file string, src []byte) (*Topic, []Diag) {
	r := newDocfileReport(file)
	t := &Topic{Headings: []*Heading{}, Doc: []*Block{}, Source: Source{File: file, Line: 1}}
	parts := docfileSplit(r, src)
	if parts == nil {
		return t, r.Diags()
	}

	var fm frontMatterTopic
	valid := frontMatterDecode(r, parts.Front, &fm, frontMatterTopicKeys)
	if fm.ID.Value != "" {
		t.ID = "topic:" + fm.ID.Value
	}
	t.Title = fm.Title.Value
	t.Section = fm.Section.Value
	t.Order = fm.Order
	t.Summary = r.Summary(&fm.Summary)
	t.Keywords = fm.Keywords
	t.Related = fm.Related
	if valid {
		fm.Check(r, docfileName(file), t.Summary)
	}

	blocks, diags := ParseMarkdown(parts.Body, Source{File: file, Line: parts.BodyLine}, docfileMinHeading)
	r.Add(diags)
	t.Doc = blocks
	t.Headings = docfileHeadings(r, blocks)
	return t, r.Diags()
}

// LoadType reads the doc file of a builtin value type, docs/types/<Name>.md.
// file is as in LoadTopic, and its name without ".md" has to be the name that
// the front matter gives.
//
// The front matter has the keys name and summary, which are required, and
// keywords and related. A key that is not one of these is an error. The Entity
// is of the kind KindBuiltinType: its ID and its Name are the name, it has no
// Package, and it is documented. The summary is as in LoadTopic. Keywords and
// See (the related key) are as the file has them: Build resolves them. The body
// is a page of its own, not nested under anything, so its headings start at
// level 2 as the ones of a topic do.
//
// The diagnostics and the Entity that comes with errors are as in LoadTopic.
func LoadType(file string, src []byte) (*Entity, []Diag) {
	r := newDocfileReport(file)
	e := &Entity{Kind: KindBuiltinType, Documented: true, Doc: []*Block{}, Source: Source{File: file, Line: 1}}
	parts := docfileSplit(r, src)
	if parts == nil {
		return e, r.Diags()
	}

	var fm frontMatterType
	valid := frontMatterDecode(r, parts.Front, &fm, frontMatterTypeKeys)
	e.ID = fm.Name.Value
	e.Name = fm.Name.Value
	e.Summary = r.Summary(&fm.Summary)
	e.Keywords = fm.Keywords
	e.See = fm.Related
	if valid {
		fm.Check(r, docfileName(file), e.Summary)
	}

	blocks, diags := ParseMarkdown(parts.Body, Source{File: file, Line: parts.BodyLine}, docfileMinHeading)
	r.Add(diags)
	e.Doc = blocks
	return e, r.Diags()
}

// docfileName returns the name of a file, without its directory and without
// ".md".
func docfileName(file string) string {
	return strings.TrimSuffix(path.Base(file), ".md")
}

// docfileReport collects the diagnostics of one doc file.
type docfileReport struct {
	file  string
	diags []Diag
}

func newDocfileReport(file string) *docfileReport {
	return &docfileReport{file: file}
}

// Errorf adds an error at a line of the file.
func (r *docfileReport) Errorf(line int, format string, args ...any) {
	r.diags = append(r.diags, Diag{
		Pos:      Source{File: r.file, Line: line},
		Severity: Error,
		Msg:      fmt.Sprintf(format, args...),
	})
}

// Add adds diagnostics that were found elsewhere, such as the ones of
// ParseMarkdown.
func (r *docfileReport) Add(diags []Diag) {
	r.diags = append(r.diags, diags...)
}

// Diags returns the diagnostics in the order of their lines.
func (r *docfileReport) Diags() []Diag {
	return mdSortDiags(r.diags)
}

// Require reports a key that is missing or has no value, and says whether it
// has one.
func (r *docfileReport) Require(key string, f *frontMatterField) bool {
	if f.Value != "" {
		return true
	}
	r.Errorf(f.At(), "the key %q is required and must not be empty", key)
	return false
}

// Summary parses the summary key, which is prose in the Markdown subset like
// every summary of the model, and returns its plain text. What is outside the
// subset is reported at the line of the key.
func (r *docfileReport) Summary(f *frontMatterField) string {
	inlines, diags := ParseInlines(f.Value, Source{File: r.file, Line: f.At()})
	r.Add(diags)
	return PlainText(inlines)
}

// RequireSummary checks the summary key: it is required, and its text is a
// sentence that ends in a period (D9). plain is the text of the key without its
// markup, which is what has to end in the period.
func (r *docfileReport) RequireSummary(f *frontMatterField, plain string) {
	if r.Require("summary", f) && !strings.HasSuffix(plain, ".") {
		r.Errorf(f.At(), "the summary must be a sentence that ends in a period")
	}
}

// docfileParts is a doc file cut in two.
type docfileParts struct {
	// Front is the front matter: the lines of the file from the opening "---"
	// on, up to the one before the closing "---". The opening line stays so
	// that the line numbers of the YAML decoder, which count from the first
	// line that it gets, are the line numbers of the file.
	Front string
	// Body is what follows the closing "---".
	Body string
	// BodyLine is the line of the file that Body starts at.
	BodyLine int
}

// docfileSplit cuts src into its front matter and its body. A file that has no
// front matter (it does not start with a "---" line) or whose front matter is
// not closed is reported to r, and has no parts.
func docfileSplit(r *docfileReport, src []byte) *docfileParts {
	lines := mdSplitLines(string(src), 1) // There is at least one line.
	if !docfileDelimiter(lines[0].Text) {
		r.Errorf(1, "no front matter: the file must start with a line ---, then the keys, then a line ---")
		return nil
	}
	end := 1
	for end < len(lines) && !docfileDelimiter(lines[end].Text) {
		end++
	}
	if end == len(lines) {
		r.Errorf(1, "the front matter is not closed: the closing --- line is missing")
		return nil
	}
	return &docfileParts{
		Front:    docfileJoin(lines[:end]),
		Body:     docfileJoin(lines[end+1:]),
		BodyLine: lines[end].Num + 1,
	}
}

// docfileDelimiter reports whether a line is a "---" line, the start or the end
// of a front matter.
func docfileDelimiter(s string) bool {
	return strings.TrimRight(s, " \t") == "---"
}

// docfileJoin returns the text of lines, as one string.
func docfileJoin(lines []mdLine) string {
	texts := make([]string, len(lines))
	for i, l := range lines {
		texts[i] = l.Text
	}
	return strings.Join(texts, "\n")
}

// docfileHeadings returns the headings of blocks, and reports the ones that no
// link could target: a heading whose anchor is empty (its title has no letter
// or digit), and one whose anchor an earlier heading has.
func docfileHeadings(r *docfileReport, blocks []*Block) []*Heading {
	headings := []*Heading{}
	// The line of the first heading that has each anchor.
	lines := map[string]int{}
	for _, b := range docfileHeadingBlocks(blocks) {
		title := PlainText(b.C)
		headings = append(headings, &Heading{Anchor: b.Anchor, Level: b.Level, Title: title})
		if b.Anchor == "" {
			r.Errorf(b.Pos.Line, "the heading %q has no anchor: its title needs a letter or a digit, or no link could target it", title)
			continue
		}
		first, seen := lines[b.Anchor]
		if seen {
			r.Errorf(b.Pos.Line, "the heading %q has the anchor %q, which the heading on line %d has too", title, b.Anchor, first)
			continue
		}
		lines[b.Anchor] = b.Pos.Line
	}
	return headings
}

// docfileHeadingBlocks returns the heading blocks of blocks in the order of the
// text. A list item holds blocks, which can be headings too.
func docfileHeadingBlocks(blocks []*Block) []*Block {
	var out []*Block
	for _, b := range blocks {
		switch b.T {
		case blockHeading:
			out = append(out, b)
		case blockList:
			for _, item := range b.Items {
				out = append(out, docfileHeadingBlocks(item)...)
			}
		}
	}
	return out
}

// frontMatterField is a key of a front matter whose value is a string: the
// string, without the white space around it, and the line of the file that it
// is on. Line is 0 when the key is missing, and also when it has no value: the
// YAML package does not give a null to UnmarshalYAML.
type frontMatterField struct {
	Value string
	Line  int
}

// UnmarshalYAML implements yaml.Unmarshaler.
func (f *frontMatterField) UnmarshalYAML(n *yaml.Node) error {
	f.Line = n.Line
	err := n.Decode(&f.Value)
	f.Value = strings.TrimSpace(f.Value)
	return err
}

// At returns the line to report a problem with the key at: the line of its
// value, or the first line of the file when it has none.
func (f *frontMatterField) At() int {
	if f.Line == 0 {
		return 1
	}
	return f.Line
}

// frontMatterTopic is the front matter of a topic.
type frontMatterTopic struct {
	ID       frontMatterField `yaml:"id"`
	Title    frontMatterField `yaml:"title"`
	Summary  frontMatterField `yaml:"summary"`
	Section  frontMatterField `yaml:"section"`
	Order    int              `yaml:"order"`
	Keywords []string         `yaml:"keywords"`
	Related  []string         `yaml:"related"`
}

// Check reports what is wrong with the values of a front matter that decoded.
// name is the name of the file, without ".md", and summary is the plain text of
// the summary.
func (fm *frontMatterTopic) Check(r *docfileReport, name, summary string) {
	if r.Require("id", &fm.ID) {
		switch {
		case !docfileTopicID.MatchString(fm.ID.Value):
			r.Errorf(fm.ID.At(), "the id %q is not valid: use lower case letters, digits and hyphens", fm.ID.Value)
		case fm.ID.Value != name:
			r.Errorf(fm.ID.At(), "the id %q must be the name of the file, %q", fm.ID.Value, name)
		}
	}
	r.Require("title", &fm.Title)
	r.RequireSummary(&fm.Summary, summary)
	if r.Require("section", &fm.Section) && !slices.Contains(docfileSections, fm.Section.Value) {
		r.Errorf(fm.Section.At(), "the section %q is not one of %s", fm.Section.Value, strings.Join(docfileSections, ", "))
	}
}

// frontMatterType is the front matter of a builtin value type.
type frontMatterType struct {
	Name     frontMatterField `yaml:"name"`
	Summary  frontMatterField `yaml:"summary"`
	Keywords []string         `yaml:"keywords"`
	Related  []string         `yaml:"related"`
}

// Check is the Check of frontMatterTopic, for a type.
func (fm *frontMatterType) Check(r *docfileReport, name, summary string) {
	if r.Require("name", &fm.Name) && fm.Name.Value != name {
		r.Errorf(fm.Name.At(), "the name %q must be the name of the file, %q", fm.Name.Value, name)
	}
	r.RequireSummary(&fm.Summary, summary)
}

var (
	// frontMatterAtLine starts a message of the YAML package that says its
	// line.
	frontMatterAtLine = regexp.MustCompile(`^line (\d+): `)
	// frontMatterUnknownField is the message of the YAML package for a key that
	// the struct has no field for.
	frontMatterUnknownField = regexp.MustCompile(`^field (.*) not found in type \S+$`)
)

// frontMatterDecode decodes front, the Front of a docfileParts, into v, a
// pointer to a struct that has a field for each key. It reports to r what is
// wrong with the YAML and says whether there is nothing: a key that v has no
// field for is an error (keys says which ones there are), and so is a value of
// the wrong type. When something is wrong, the values that v holds are not to
// be checked: they may be missing for that reason, and more errors would only
// repeat it.
//
// The line of a message of the YAML package is a line of the file, because
// front starts at the first line of it. The package is not exact about it for
// the syntax errors that its parser finds (as opposed to its scanner): it gives
// the line before the start of the construct that has the error.
func frontMatterDecode(r *docfileReport, front string, v any, keys string) bool {
	dec := yaml.NewDecoder(strings.NewReader(front))
	dec.KnownFields(true)
	err := dec.Decode(v)
	if err == nil {
		return true
	}
	var terr *yaml.TypeError
	if errors.As(err, &terr) {
		for _, msg := range terr.Errors {
			frontMatterReport(r, msg, keys)
		}
	} else {
		frontMatterReport(r, strings.TrimPrefix(err.Error(), "yaml: "), keys)
	}
	return false
}

// frontMatterReport reports to r a message of the YAML package: at the line
// that it says at its start (the first line of the file when it says none), and
// without it.
func frontMatterReport(r *docfileReport, msg, keys string) {
	line := 1
	m := frontMatterAtLine.FindStringSubmatch(msg)
	if m != nil {
		n, err := strconv.Atoi(m[1])
		if err == nil {
			line = n
		}
		msg = msg[len(m[0]):]
	}
	m = frontMatterUnknownField.FindStringSubmatch(msg)
	if m != nil {
		msg = fmt.Sprintf("unknown key %q: %s", m[1], keys)
	}
	r.Errorf(line, "%s", msg)
}
