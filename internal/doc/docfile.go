package doc

import (
	"fmt"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/dcaiafa/bag3l/internal/doc/model"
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

// LoadTopic reads the doc file of a topic, docs/topics/<id>.md. file is the
// path of the file relative to the repository root, with "/": it is in every
// Source, and its name without ".md" has to be the id that the front matter
// gives.
//
// The front matter has the keys id, title, summary and section (language,
// library, programs or tools), which are required, and order, keywords and
// related. A key that is not one of these, or is given twice, is an error. The
// value of id, title, summary and section, and each element of the lists
// keywords and related, is a string: text, a number or a boolean, kept as its
// text as written, without the white space around it. A null, an empty value,
// a value with a tag (!info) and a list or a map where a string goes are
// errors, which say to write the value in quotes. The order is an integer
// written in decimal, and 0 when it is not there.
//
// The ID of the Topic is "topic:<id>". The id has to be the name of the file,
// so when the front matter gives none (there is no front matter, it cannot be
// read, or its id is missing or is not a string) the loader takes it from the
// name of the file: the page stays a target of links. The summary is prose in
// the Markdown subset, as every summary of the model is, and Summary is its
// plain text. The Headings are the headings of the body in the order of the
// text, also the ones in list items; a heading whose anchor is empty or is the
// anchor of an earlier one is an error, since a link could not tell it apart.
// Keywords and Related are as the file has them: Build resolves them.
//
// The diagnostics are in the order of their lines, and each is at a line of the
// file. The Topic is returned also when there are errors, filled with what
// could be read; like what ParseMarkdown returns, it is not meant to be used
// then.
func LoadTopic(file string, src []byte) (*model.Topic, []Diag) {
	r := newDocfileReport(file)
	name := docfileName(file)
	t := &model.Topic{Headings: []*model.Heading{}, Doc: []*model.Block{}, Source: model.Source{File: file, Line: 1}}
	if name != "" {
		// Until the front matter gives an id, it is the name of the file.
		t.ID = "topic:" + name
	}
	parts := docfileSplit(r, src)
	if parts == nil {
		return t, r.Diags()
	}

	var fm frontMatterTopic
	valid := frontMatterRead(r, parts.Front, "topic", fm.Keys())
	if fm.ID.Text != "" {
		t.ID = "topic:" + fm.ID.Text
	}
	t.Title = fm.Title.Text
	t.Section = fm.Section.Text
	t.Order = fm.Order.Int
	t.Summary = r.Summary(&fm.Summary)
	t.Keywords = fm.Keywords.List
	t.Related = fm.Related.List
	if valid {
		fm.Check(r, name, t.Summary)
	}

	blocks, diags := ParseMarkdown(parts.Body, model.Source{File: file, Line: parts.BodyLine}, docfileMinHeading)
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
// keywords and related. The keys and their values are as in LoadTopic. The
// Entity is of the kind KindBuiltinType: its ID and its Name are the name, it
// has no Package, and it is documented. The name is taken from the name of the
// file when the front matter gives none, as the id of a topic is. The summary
// is as in LoadTopic. Keywords and See (the related key) are as the file has
// them: Build resolves them. The body is a page of its own, not nested under
// anything, so its headings start at level 2 as the ones of a topic do.
//
// The diagnostics and the Entity that comes with errors are as in LoadTopic.
func LoadType(file string, src []byte) (*model.Entity, []Diag) {
	r := newDocfileReport(file)
	name := docfileName(file)
	e := &model.Entity{ID: name, Name: name, Kind: model.KindBuiltinType, Documented: true, Doc: []*model.Block{}, Source: model.Source{File: file, Line: 1}}
	parts := docfileSplit(r, src)
	if parts == nil {
		return e, r.Diags()
	}

	var fm frontMatterType
	valid := frontMatterRead(r, parts.Front, "type", fm.Keys())
	if fm.Name.Text != "" {
		e.ID = fm.Name.Text
		e.Name = fm.Name.Text
	}
	e.Summary = r.Summary(&fm.Summary)
	e.Keywords = fm.Keywords.List
	e.See = fm.Related.List
	if valid {
		fm.Check(r, name, e.Summary)
	}

	blocks, diags := ParseMarkdown(parts.Body, model.Source{File: file, Line: parts.BodyLine}, docfileMinHeading)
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
		Pos:      model.Source{File: r.file, Line: line},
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

// Require reports a key that is missing, and says whether it has a value.
func (r *docfileReport) Require(key string, v *frontMatterValue) bool {
	if v.Text != "" {
		return true
	}
	r.Errorf(v.At(), "the key %q is required and must not be empty", key)
	return false
}

// Summary parses the summary key, which is prose in the Markdown subset like
// every summary of the model, and returns its plain text. What is outside the
// subset is reported at the line of the key.
func (r *docfileReport) Summary(v *frontMatterValue) string {
	inlines, diags := ParseInlines(v.Text, model.Source{File: r.file, Line: v.At()})
	r.Add(diags)
	return model.PlainText(inlines)
}

// RequireSummary checks the summary key: it is required, and its text is a
// sentence that ends in a period (D9). plain is the text of the key without its
// markup, which is what has to end in the period.
func (r *docfileReport) RequireSummary(v *frontMatterValue, plain string) {
	if r.Require("summary", v) && !strings.HasSuffix(plain, ".") {
		r.Errorf(v.At(), "the summary must be a sentence that ends in a period")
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
func docfileHeadings(r *docfileReport, blocks []*model.Block) []*model.Heading {
	headings := []*model.Heading{}
	// The line of the first heading that has each anchor.
	lines := map[string]int{}
	for _, b := range docfileHeadingBlocks(blocks) {
		title := model.PlainText(b.C)
		headings = append(headings, &model.Heading{Anchor: b.Anchor, Level: b.Level, Title: title})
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
func docfileHeadingBlocks(blocks []*model.Block) []*model.Block {
	var out []*model.Block
	for _, b := range blocks {
		switch b.T {
		case model.BlockHeading:
			out = append(out, b)
		case model.BlockList:
			for _, item := range b.Items {
				out = append(out, docfileHeadingBlocks(item)...)
			}
		}
	}
	return out
}

// frontMatterKind says what the value of a key of a front matter is.
type frontMatterKind int

const (
	// frontMatterText is a string: text, a number or a boolean, kept as its
	// text.
	frontMatterText frontMatterKind = iota
	// frontMatterInt is an integer written in decimal.
	frontMatterInt
	// frontMatterList is a list of strings.
	frontMatterList
)

// frontMatterValue is the value of a key of a front matter: Text, Int or List,
// as the kind of the key says. Line is the line of the file that the value is
// on, and 0 when the key is missing or its value is wrong.
type frontMatterValue struct {
	Text string
	Int  int
	List []string
	Line int
}

// At returns the line to report a problem with the key at: the line of its
// value, or the first line of the file when it has none.
func (v *frontMatterValue) At() int {
	if v.Line == 0 {
		return 1
	}
	return v.Line
}

// frontMatterKey is a key that a front matter can have, and the value that
// reading it fills in.
type frontMatterKey struct {
	Name  string
	Kind  frontMatterKind
	Value *frontMatterValue
}

// Read reads n, the value of the key, into the Value of the key, and reports to
// r what is wrong with it. It says whether the value is what the key takes.
func (k *frontMatterKey) Read(r *docfileReport, n *yaml.Node) bool {
	var ok bool
	switch k.Kind {
	case frontMatterInt:
		k.Value.Int, ok = k.readInt(r, n)
	case frontMatterList:
		k.Value.List, ok = k.readList(r, n)
	default:
		k.Value.Text, ok = frontMatterReadText(r, fmt.Sprintf("the key %q", k.Name), n)
	}
	if ok {
		k.Value.Line = n.Line
	}
	return ok
}

// frontMatterDecimal is an integer written in decimal: without a plus sign, and
// without a zero in front, which YAML reads as octal.
var frontMatterDecimal = regexp.MustCompile(`^(0|-?[1-9][0-9]*)$`)

// readInt reads the value of a key that is an integer written in decimal.
func (k *frontMatterKey) readInt(r *docfileReport, n *yaml.Node) (int, bool) {
	isInt := n.Kind == yaml.ScalarNode && n.Style&yaml.TaggedStyle == 0 && n.Tag == "!!int"
	if isInt && frontMatterDecimal.MatchString(n.Value) {
		v, err := strconv.Atoi(n.Value)
		if err == nil {
			return v, true
		}
	}
	r.Errorf(n.Line, "the key %q must be an integer written in decimal, such as 30 or -3", k.Name)
	return 0, false
}

// readList reads the value of a key that is a list of strings. It returns the
// elements that are strings, and says whether all of them are.
func (k *frontMatterKey) readList(r *docfileReport, n *yaml.Node) ([]string, bool) {
	if n.Kind != yaml.SequenceNode {
		r.Errorf(n.Line, "the key %q must be a list, such as [one, two], or [] for none", k.Name)
		return nil, false
	}
	what := fmt.Sprintf("an element of %q", k.Name)
	list := make([]string, 0, len(n.Content))
	ok := true
	for _, item := range n.Content {
		text, itemOK := frontMatterReadText(r, what, item)
		if !itemOK {
			ok = false
			continue
		}
		list = append(list, text)
	}
	return list, ok
}

// frontMatterReadText reads n as a string: a scalar that YAML reads as a
// string, a number or a boolean, which is kept as its text as written, without
// the white space around it. what says what n is in the messages. What YAML
// would read as something else, and loses the text in doing so, is an error at
// the line of n that says to write the value in quotes: a value with a tag
// (!info), a null (null, ~), and a list or a map. So is an empty value.
func frontMatterReadText(r *docfileReport, what string, n *yaml.Node) (string, bool) {
	text := strings.TrimSpace(n.Value)
	switch {
	case n.Kind != yaml.ScalarNode:
		r.Errorf(n.Line, "%s must be text, not %s: write it in quotes to use it as text", what, frontMatterDescribe(n))
	case n.Style&yaml.TaggedStyle != 0:
		r.Errorf(n.Line, "%s has the tag %s: write the value in quotes to use it as text", what, n.Tag)
	case n.Tag == "!!null" && text != "":
		r.Errorf(n.Line, "%s is %s, which YAML reads as no value: write it in quotes to use it as text", what, text)
	case text == "":
		r.Errorf(n.Line, "%s must not be empty", what)
	default:
		return text, true
	}
	return "", false
}

// frontMatterDescribe says what n is, for a message: "text", "a list", "a map"
// or "an alias".
func frontMatterDescribe(n *yaml.Node) string {
	switch n.Kind {
	case yaml.SequenceNode:
		return "a list"
	case yaml.MappingNode:
		return "a map"
	case yaml.AliasNode:
		return "an alias"
	}
	return "text"
}

// frontMatterTopic is the front matter of a topic.
type frontMatterTopic struct {
	ID       frontMatterValue
	Title    frontMatterValue
	Summary  frontMatterValue
	Section  frontMatterValue
	Order    frontMatterValue
	Keywords frontMatterValue
	Related  frontMatterValue
}

// Keys returns the keys that a topic has, in the order that the messages list
// them, with the values that reading them fills in.
func (fm *frontMatterTopic) Keys() []frontMatterKey {
	return []frontMatterKey{
		{"id", frontMatterText, &fm.ID},
		{"title", frontMatterText, &fm.Title},
		{"summary", frontMatterText, &fm.Summary},
		{"section", frontMatterText, &fm.Section},
		{"order", frontMatterInt, &fm.Order},
		{"keywords", frontMatterList, &fm.Keywords},
		{"related", frontMatterList, &fm.Related},
	}
}

// Check reports what is wrong with the values of a front matter that was read.
// name is the name of the file, without ".md", and summary is the plain text of
// the summary.
func (fm *frontMatterTopic) Check(r *docfileReport, name, summary string) {
	if r.Require("id", &fm.ID) {
		switch {
		case !docfileTopicID.MatchString(fm.ID.Text):
			r.Errorf(fm.ID.At(), "the id %q is not valid: use lower case letters, digits and hyphens", fm.ID.Text)
		case fm.ID.Text != name:
			r.Errorf(fm.ID.At(), "the id %q must be the name of the file, %q", fm.ID.Text, name)
		}
	}
	r.Require("title", &fm.Title)
	r.RequireSummary(&fm.Summary, summary)
	if r.Require("section", &fm.Section) && !slices.Contains(docfileSections, fm.Section.Text) {
		r.Errorf(fm.Section.At(), "the section %q is not one of %s", fm.Section.Text, strings.Join(docfileSections, ", "))
	}
}

// frontMatterType is the front matter of a builtin value type.
type frontMatterType struct {
	Name     frontMatterValue
	Summary  frontMatterValue
	Keywords frontMatterValue
	Related  frontMatterValue
}

// Keys is the Keys of frontMatterTopic, for a type.
func (fm *frontMatterType) Keys() []frontMatterKey {
	return []frontMatterKey{
		{"name", frontMatterText, &fm.Name},
		{"summary", frontMatterText, &fm.Summary},
		{"keywords", frontMatterList, &fm.Keywords},
		{"related", frontMatterList, &fm.Related},
	}
}

// Check is the Check of frontMatterTopic, for a type.
func (fm *frontMatterType) Check(r *docfileReport, name, summary string) {
	if r.Require("name", &fm.Name) && fm.Name.Text != name {
		r.Errorf(fm.Name.At(), "the name %q must be the name of the file, %q", fm.Name.Text, name)
	}
	r.RequireSummary(&fm.Summary, summary)
}

// frontMatterAtLine starts a message of the YAML package that says its line.
var frontMatterAtLine = regexp.MustCompile(`^line (\d+): `)

// frontMatterRead reads front, the Front of a docfileParts, into the values of
// keys, which are the keys that a file of the kind noun ("topic" or "type") can
// have. It reports to r what is wrong with the YAML, and says whether there is
// nothing: a syntax error, a key that is not one of keys or is given twice, and
// a value that is not what its key takes are errors. When something is wrong,
// the values that were read are not to be checked: they may be missing for that
// reason, and more errors would only repeat it.
//
// The front matter is decoded into a yaml.Node, which has the line of every key
// and every value, also of one that has no value, and does not drop the keys
// that are repeated, or that nothing reads. The line of a message of the YAML
// package about the syntax is a line of the file, because front starts at the
// first line of it. The package is not exact about it for the syntax errors
// that its parser finds (as opposed to its scanner): it gives the line before
// the start of the construct that has the error.
func frontMatterRead(r *docfileReport, front, noun string, keys []frontMatterKey) bool {
	var node yaml.Node
	err := yaml.Unmarshal([]byte(front), &node)
	if err != nil {
		frontMatterReport(r, strings.TrimPrefix(err.Error(), "yaml: "))
		return false
	}
	// The text starts with "---", so it has a document, with one node in it.
	root := node.Content[0]
	if root.Kind == yaml.ScalarNode && root.Tag == "!!null" {
		return true // An empty front matter has no key.
	}
	if root.Kind != yaml.MappingNode {
		r.Errorf(root.Line, "the front matter must be lines of key: value, not %s", frontMatterDescribe(root))
		return false
	}

	names := frontMatterKeyNames(keys)
	ok := true
	// The line of the first pair that has each key.
	lines := map[string]int{}
	for i := 0; i+1 < len(root.Content); i += 2 {
		key, value := root.Content[i], root.Content[i+1]
		if key.Kind != yaml.ScalarNode {
			r.Errorf(key.Line, "a key must be a word, not %s: the keys of a %s are %s", frontMatterDescribe(key), noun, names)
			ok = false
			continue
		}
		k := frontMatterFind(keys, key.Value)
		if k == nil {
			r.Errorf(key.Line, "unknown key %q: the keys of a %s are %s", key.Value, noun, names)
			ok = false
			continue
		}
		first, repeated := lines[k.Name]
		if repeated {
			r.Errorf(key.Line, "the key %q is repeated: it is also on line %d", k.Name, first)
			ok = false
			continue
		}
		lines[k.Name] = key.Line
		if !k.Read(r, value) {
			ok = false
		}
	}
	return ok
}

// frontMatterFind returns the key of keys that is called name, or nil.
func frontMatterFind(keys []frontMatterKey, name string) *frontMatterKey {
	for i := range keys {
		if keys[i].Name == name {
			return &keys[i]
		}
	}
	return nil
}

// frontMatterKeyNames returns the names of keys, which are at least two, as a
// list in prose: "id, title and summary".
func frontMatterKeyNames(keys []frontMatterKey) string {
	names := make([]string, len(keys))
	for i, k := range keys {
		names[i] = k.Name
	}
	last := len(names) - 1
	return strings.Join(names[:last], ", ") + " and " + names[last]
}

// frontMatterReport reports to r a message of the YAML package about the syntax
// of the front matter: at the line that it says at its start (the first line of
// the file when it says none), and without it.
func frontMatterReport(r *docfileReport, msg string) {
	line := 1
	m := frontMatterAtLine.FindStringSubmatch(msg)
	if m != nil {
		n, err := strconv.Atoi(m[1])
		if err == nil {
			line = n
		}
		msg = msg[len(m[0]):]
	}
	r.Errorf(line, "%s", msg)
}
