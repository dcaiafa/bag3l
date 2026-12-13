package lookup_test

import (
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/dcaiafa/bag3l/internal/doc"
	"github.com/dcaiafa/bag3l/internal/doc/lookup"
	"github.com/dcaiafa/bag3l/internal/doc/model"
	"github.com/stretchr/testify/require"
)

// searchEntity returns the entity of the kind that has the id, and for its name
// the last element of the id.
func searchEntity(id, kind, summary string, keywords ...string) *model.Entity {
	name := id[strings.LastIndex(id, ".")+1:]
	return &model.Entity{ID: id, Kind: kind, Name: name, Summary: summary, Keywords: keywords}
}

// searchFunc returns the function that has the id.
func searchFunc(id, summary string, keywords ...string) *model.Entity {
	return searchEntity(id, model.KindFunc, summary, keywords...)
}

// withDoc sets the doc of e to blocks, and returns e.
func withDoc(e *model.Entity, blocks ...*model.Block) *model.Entity {
	e.Doc = blocks
	return e
}

// searchText returns an inline of plain text.
func searchText(s string) *model.Inline {
	return &model.Inline{T: model.InlineText, S: s}
}

// searchPara returns a paragraph of plain text.
func searchPara(s string) *model.Block {
	return &model.Block{T: model.BlockPara, C: []*model.Inline{searchText(s)}}
}

// searchHeading returns a heading of plain text.
func searchHeading(level int, anchor, title string) *model.Block {
	return &model.Block{T: model.BlockHeading, Level: level, Anchor: anchor, C: []*model.Inline{searchText(title)}}
}

// searchCode returns a block of code.
func searchCode(text string) *model.Block {
	return &model.Block{T: model.BlockCode, Lang: "b3", Text: text}
}

// foundKeys returns the keys of matches, each with its tier as "key:tier", in
// order. It is nil when there is no match.
func foundKeys(matches []lookup.Match) []string {
	var keys []string
	for _, m := range matches {
		keys = append(keys, fmt.Sprintf("%s:%d", m.Thing().Key(), m.Tier()))
	}
	return keys
}

// thingKeys returns the keys of things, in order. It is nil when there is none.
func thingKeys(things []lookup.Thing) []string {
	var keys []string
	for _, t := range things {
		keys = append(keys, t.Key())
	}
	return keys
}

// tierDocs returns the model of TestSearchTiers: a thing for each tier of section
// 8.2 of specs/doc_cli.md, and near ones that look as if they match and do not.
// The things are made of the words that the cases of the test search for, and no
// word of one case is a word of the text of another thing, so the results are
// short enough to read.
func tierDocs() *model.Docs {
	return &model.Docs{
		Schema:   model.Schema,
		Packages: []*model.Package{{ID: "encoding/json"}},
		Entities: []*model.Entity{
			searchFunc("global.print", "Writes its arguments to the standard output."),
			searchFunc("global.println", "Writes its arguments and a newline."),
			searchFunc("co.attempt", "Runs a function and returns its error.", "try"),
			withDoc(searchFunc("encoding/json.encode", "Returns the JSON text of a value."),
				searchHeading(3, "escaping", "Escaping"),
				searchPara("Quotes and control characters are written as escape sequences.")),
			searchFunc("str.to_upper", "Returns s with every letter mapped to its upper case."),
			searchFunc("str.shout", "Returns s as a shout.", "upper case"),
			withDoc(searchFunc("str.to_title", "Returns s with every letter mapped to its title case."),
				searchPara("The first letter of each word is mapped to upper case.")),
			withDoc(searchFunc("str.to_lower", "Returns s with every letter mapped to its lower case."),
				searchPara("A letter that is already lower case stays as it is, and uppercase letters are mapped.")),
			searchFunc("file.read_all", "Returns the whole content of a file."),
			searchEntity("Reader", model.KindBuiltinType, "Represents a source of bytes.", "file", "stream"),
			searchFunc("file.open", "Opens a file.", "read", "write"),
			searchFunc("file.stat", "Returns the size of a file, which a program needs permission to read.", "file length"),
			withDoc(searchFunc("file.close", "Closes a file."),
				searchPara("A closed file cannot be read.")),
			withDoc(searchFunc("file.rename", "Renames a file."),
				searchPara("It reads nothing, so reader code is unaffected.")),
			searchFunc("global.len", "Returns the number of elements of a value.", "length", "size"),
			searchFunc("buf.len", "Returns the number of bytes that a buffer holds.", "length"),
			searchFunc("str.lengthen", "Pads s to a given length."),
			searchEntity("Str", model.KindBuiltinType, "Holds text as a sequence of bytes, usually UTF-8.", "string", "text"),
			searchFunc("buf.read_rune", "Reads one character.", "utf-8"),
			withDoc(searchEntity("Bytes", model.KindBuiltinType, "Holds bytes."),
				searchPara("A Str is usually UTF-8 text.")),
		},
		Topics: []*model.Topic{{
			ID:       "topic:errors",
			Title:    "Errors, try and catch",
			Summary:  "How a program raises errors and catches them.",
			Keywords: []string{"try", "catch"},
			Headings: []*model.Heading{
				{Anchor: "error-types", Level: 2, Title: "Error types"},
				{Anchor: "faults", Level: 2, Title: "Faults"},
			},
			Doc: []*model.Block{
				searchHeading(2, "error-types", "Error types"),
				searchPara("An error type is a value that describes a failure."),
				searchHeading(2, "faults", "Faults"),
				searchPara("A fault ends the program, and nothing can retry it."),
			},
		}},
	}
}

// TestSearchTiers checks each tier of the table of section 8.2 of
// specs/doc_cli.md, with a thing that looks as if it matched at that tier and
// does not, and that the tiers from 3 are cumulative: a term of two words whose
// words match different fields. A result is "key:tier", in order.
func TestSearchTiers(t *testing.T) {
	x := lookup.New(tierDocs())

	tests := []struct {
		name string
		term string
		want []string
	}{
		// Tiers 0 to 2 compare the whole term.
		{"0: a key (println only starts with it)", "print", []string{"print:0", "println:3"}},
		{"0: a key is as written (the name, with case ignored, is tier 1)", "Print", []string{"print:1", "println:3"}},
		{"0: a keyword of a topic (a keyword of a function is tier 2)", "try", []string{"errors:0", "co.attempt:2"}},
		{"1: the name (a name that is a word of the key is not)", "json", []string{"encoding/json:1", "encoding/json.encode:3"}},
		{"1: the name, by its words (the summary of to_title has to and upper apart)", "to_upper", []string{"str.to_upper:1", "str.to_title:6"}},
		{"2: a keyword (a keyword of two words, and a longer word of the key, are not)", "length",
			[]string{"len:2", "buf.len:2", "str.lengthen:3", "file.stat:4"}},
		{"2: a title of the doc of an entity", "escaping", []string{"encoding/json.encode:2"}},
		{"2: a title of a heading of a topic (the section has it as its name)", "error types",
			[]string{"errors#error-types:1", "errors:2"}},

		// Tiers 3 to 6 compare each word.
		{"3 and 4: a word of the key, and a word that a keyword has", "upper",
			[]string{"str.to_upper:3", "str.shout:4", "str.to_title:6"}},
		{"4 for a word of the keywords, and for the prefix of one", "len",
			[]string{"len:0", "buf.len:1", "str.lengthen:3", "file.stat:4"}},
		{"3 to 6: the words match different fields", "read file",
			[]string{"file.read_all:3", "Reader:4", "file.open:4", "file.stat:5", "file.close:6"}},
		{"5 and 6: the words are of the summary, or of the body", "utf-8",
			[]string{"buf.read_rune:2", "Str:5", "Bytes:6"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.want, foundKeys(x.Search(tc.term)), "term %q", tc.term)
		})
	}
}

// TestSearchNoWords checks that a term with no word, which is no letter and no
// digit, matches nothing and has no suggestion.
func TestSearchNoWords(t *testing.T) {
	x := lookup.New(tierDocs())

	for _, term := range []string{"", " ", "-_.!", "#", "  \t "} {
		require.Empty(t, x.Search(term), "term %q", term)
		require.Empty(t, x.Suggest(term), "term %q", term)
	}
}

// TestSearchPrefixAndWholeWord checks that keys, keywords and titles match by
// prefix, and the summary and the body by whole word.
func TestSearchPrefixAndWholeWord(t *testing.T) {
	x := lookup.New(&model.Docs{Entities: []*model.Entity{
		searchFunc("str.convert", "Converts a value into a string."),
		searchFunc("str.contains", "Reports whether sub is found in s."),
		searchFunc("buf.size", "Returns the size of a buffer.", "length"),
	}})

	tests := []struct {
		name string
		term string
		want []string
	}{
		{"a summary has whole words: in is not into", "in", []string{"str.contains:5"}},
		{"a keyword matches by prefix: len finds length", "len", []string{"buf.size:4"}},
		{"and not the other way: lengths does not find length", "lengths", nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.want, foundKeys(x.Search(tc.term)), "term %q", tc.term)
		})
	}
}

// TestSearchBody checks what the body is made of (section 8.1 of
// specs/doc_cli.md): the doc and its lists and tables, the notes, the docs of the
// parameters, of their defaults, of the returns and of the errors; and not the
// code blocks.
func TestSearchBody(t *testing.T) {
	text := searchText
	e := withDoc(searchFunc("x.sample", ""),
		searchPara("alpha"),
		&model.Block{T: model.BlockList, Items: [][]*model.Block{
			{searchPara("bravo")},
			{searchPara("item"), {T: model.BlockList, Items: [][]*model.Block{{searchPara("charlie")}}}},
		}},
		&model.Block{T: model.BlockTable,
			Head: [][]*model.Inline{{text("delta")}},
			Rows: [][][]*model.Inline{{{text("echo")}}}},
		searchCode("foxtrot"))
	e.Overloads = []*model.Overload{{
		Note:   []*model.Block{searchPara("golf")},
		Return: []*model.Inline{text("juliet")},
		Params: []*model.Param{{Name: "p", Doc: []*model.Inline{text("hotel")}, DefaultDoc: []*model.Inline{text("india")}}},
	}}
	e.Errors = []*model.ErrorDoc{{Type: "error.IO", Doc: []*model.Inline{text("kilo")}}}
	x := lookup.New(&model.Docs{Entities: []*model.Entity{e}})

	tests := []struct {
		what  string
		word  string
		found bool
	}{
		{"a paragraph", "alpha", true},
		{"a list item", "bravo", true},
		{"an item of a nested list", "charlie", true},
		{"the head of a table", "delta", true},
		{"a cell of a table", "echo", true},
		{"a code block", "foxtrot", false},
		{"the note of an overload", "golf", true},
		{"the doc of a parameter", "hotel", true},
		{"the default of a parameter, in prose", "india", true},
		{"the return of an overload", "juliet", true},
		{"the doc of an error", "kilo", true},
	}
	for _, tc := range tests {
		t.Run(tc.what, func(t *testing.T) {
			var want []string
			if tc.found {
				want = []string{"x.sample:6"}
			}
			require.Equal(t, want, foundKeys(x.Search(tc.word)), "word %q", tc.word)
		})
	}
}

// orderDocs returns the model of TestSearchOrder. The functions are not in the
// order of their keys, so a result that is in it is in it by the rules of section
// 8.2 of specs/doc_cli.md. The words of the three groups, sum, tally, and alpha
// and beta, are in no other group.
func orderDocs() *model.Docs {
	body := func(id, text string) *model.Entity {
		return withDoc(searchFunc(id, ""), searchPara(text))
	}
	return &model.Docs{Entities: []*model.Entity{
		// sum: tier 0 (global.sum), tier 1 (the name) and tier 3 (a word of the key).
		searchFunc("zz.sum", ""),
		searchFunc("a.sum_xyz", ""),
		searchFunc("q.sum", ""),
		searchFunc("bb.sum_x", ""),
		searchFunc("global.sum", ""),
		searchFunc("b.sum_x", ""),
		searchFunc("p.sum", ""),
		searchFunc("a.sum_x", ""),

		// tally: tier 6, with 3, 2 and 1 occurrences.
		body("yy.one", "tally"),
		body("zzz.two", "tally tally"),
		body("x.one", "tally"),
		body("x.three", "tally tally tally"),
		body("y.two", "tally tally"),
		body("x.two", "tally tally"),

		// alpha and beta: tier 6, with the occurrences of both words.
		body("m.t", "beta alpha"),
		body("m.q", "alpha beta beta beta"),
		body("m.s", "alpha alpha alpha"),
		body("m.r", "alpha beta"),
		body("m.p", "alpha alpha beta"),
	}}
}

// TestSearchOrder checks the order of the matches (section 8.2 of
// specs/doc_cli.md): by tier; within the tiers 0 to 5 the shorter key first
// (in bytes, whatever the alphabetical order), then the alphabetical order; within
// tier 6 the most occurrences of the words first, then the same order.
func TestSearchOrder(t *testing.T) {
	x := lookup.New(orderDocs())

	tests := []struct {
		name string
		term string
		want []string
	}{
		{"tiers 0 to 5: the shorter key, then alphabetical", "sum", []string{
			"sum:0",
			"p.sum:1", "q.sum:1", "zz.sum:1",
			"a.sum_x:3", "b.sum_x:3", "bb.sum_x:3", "a.sum_xyz:3",
		}},
		{"tier 6: the occurrences, then the same order", "tally", []string{
			"x.three:6",
			"x.two:6", "y.two:6", "zzz.two:6",
			"x.one:6", "yy.one:6",
		}},
		{"tier 6: the occurrences of all the words, added", "alpha beta", []string{
			"m.q:6", "m.p:6", "m.r:6", "m.t:6",
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.want, foundKeys(x.Search(tc.term)), "term %q", tc.term)
		})
	}
}

// TestSearchSections checks that a section matches by its anchor and its heading
// only, and that the text under it counts for its topic.
func TestSearchSections(t *testing.T) {
	x := lookup.New(&model.Docs{Topics: []*model.Topic{{
		ID:      "topic:errors",
		Title:   "Errors",
		Summary: "How errors work.",
		Headings: []*model.Heading{
			{Anchor: "kinds", Level: 2, Title: "Kinds of error"},
			{Anchor: "faults", Level: 2, Title: "Faults"},
		},
		Doc: []*model.Block{
			searchHeading(2, "kinds", "Kinds of error"),
			searchPara("An error has a type."),
			searchHeading(2, "faults", "Faults"),
			searchPara("Nothing can retry a fault."),
		},
	}}})

	tests := []struct {
		name string
		term string
		want []string
	}{
		{"the text under a heading is the topic's, not the section's", "retry", []string{"errors:6"}},
		{"the anchor of a section, and the heading of the topic", "faults", []string{"errors#faults:1", "errors:2"}},
		{"the heading of a section, which is not its anchor", "kinds of error", []string{"errors:2", "errors#kinds:2"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.want, foundKeys(x.Search(tc.term)), "term %q", tc.term)
		})
	}
}

// suggestDocs returns a model that has the functions with the ids, and nothing
// else.
func suggestDocs(ids ...string) *model.Docs {
	d := &model.Docs{Schema: model.Schema}
	for _, id := range ids {
		d.Entities = append(d.Entities, searchFunc(id, ""))
	}
	return d
}

// TestSuggest checks the suggestions of section 8.4 of specs/doc_cli.md: an edit
// is a letter added, removed or replaced, or two neighbors swapped; one edit is
// allowed, and two for a word of five letters or more; at most three, the closest
// first; no section; and nothing for a word that some key has, which was typed
// right.
func TestSuggest(t *testing.T) {
	// A topic whose section has a word two edits from "erors", and whose own name
	// is one edit from it.
	withSection := suggestDocs()
	withSection.Topics = []*model.Topic{{
		ID:       "topic:errors",
		Title:    "Errors",
		Headings: []*model.Heading{{Anchor: "error-types", Level: 2, Title: "Error types"}},
	}}

	tests := []struct {
		name string
		docs *model.Docs
		term string
		want []string
	}{
		{"one edit: a letter added", suggestDocs("str.to_upper", "str.to_lower", "global.map"), "uper", []string{"str.to_upper"}},
		{"one edit: a letter removed", suggestDocs("global.map", "global.sort"), "maap", []string{"map"}},
		{"one edit: a letter replaced", suggestDocs("global.map", "global.sort"), "mep", []string{"map"}},
		{"one edit: two neighbors swapped", suggestDocs("global.trim", "global.trio"), "tirm", []string{"trim"}},
		{"two edits of a word of five letters", suggestDocs("global.filter", "global.map"), "fites", []string{"filter"}},
		{"two edits of a word of four letters: nothing", suggestDocs("global.trim"), "grin", nil},
		{"the word of the term decides, and not the word of the name", suggestDocs("global.filter"), "fitr", nil},
		{"nothing is close", suggestDocs("global.print"), "zzz", nil},
		{"more than three: the closest first, and three", suggestDocs("global.sorted", "global.port", "global.sorts", "global.sort"),
			"sortt", []string{"sort", "sorts", "port"}},
		{"as close: the shorter key, then alphabetical", suggestDocs("global.trip", "global.tris", "global.trim", "global.trie", "global.trio"),
			"tri", []string{"trie", "trim", "trio"}},
		{"a section is not suggested", withSection, "erors", []string{"errors"}},

		// A word of the term that is a word of some key was typed right.
		{"a word typed right is not looked for", suggestDocs("str.to_lower", "str.to_upper"),
			"to_uper", []string{"str.to_upper"}},
		{"nothing is suggested for being close to a word typed right", suggestDocs("error.new", "global.errors", "error.NotFound"),
			"error.NotFuond", []string{"error.NotFound"}},
		{"all the words typed right: nothing", suggestDocs("str.to_upper", "global.read"), "read upper", nil},
		{"more misspelled words close: closer", suggestDocs("global.read", "global.read_file"),
			"raed fiel", []string{"read_file", "read"}},
		{"then the key that has the words typed right, whatever its length",
			suggestDocs("encoding/csv.encode", "encoding/json.encode", "a.encode"),
			"json.encdoe", []string{"encoding/json.encode", "a.encode", "encoding/csv.encode"}},
		{"and only then the fewer edits", suggestDocs("a.encode", "encoding/json.encodes"),
			"json.encod", []string{"encoding/json.encodes", "a.encode"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			x := lookup.New(tc.docs)
			require.Equal(t, tc.want, thingKeys(x.Suggest(tc.term)), "term %q", tc.term)
		})
	}
}

// searchRepository returns the index of the documentation of this repository, as
// docgen builds it.
func searchRepository(t *testing.T) *lookup.Index {
	t.Helper()
	d, diags := doc.Build("../../..")
	var errs []string
	for _, diag := range diags {
		if diag.Severity == doc.Error {
			errs = append(errs, diag.String())
		}
	}
	require.Empty(t, errs, "the documentation has errors")
	return lookup.New(d)
}

// tierOf returns the tier that the thing with the id matched at, and false when
// it is not among matches.
func tierOf(matches []lookup.Match, id string) (int, bool) {
	for _, m := range matches {
		if m.Thing().ID() == id {
			return m.Tier(), true
		}
	}
	return 0, false
}

// TestSearchRepository checks the examples of specs/doc_cli.md on the
// documentation of this repository.
func TestSearchRepository(t *testing.T) {
	x := searchRepository(t)

	upper := x.Search("upper")
	require.NotEmpty(t, upper)
	require.Equal(t, "str.to_upper", upper[0].Thing().ID(), "upper puts str.to_upper first")

	tier, ok := tierOf(x.Search("try"), "topic:errors")
	require.True(t, ok, "try finds the topic errors")
	require.Equal(t, 0, tier, "try finds the topic errors at tier 0")

	tier, ok = tierOf(x.Search("json"), "encoding/json")
	require.True(t, ok, "json finds encoding/json")
	require.Equal(t, 1, tier, "json finds encoding/json at tier 1")

	require.Contains(t, thingKeys(x.Suggest("uper")), "str.to_upper")
}

// TestSearchConcurrent searches one Index from several goroutines at once,
// before anyone has searched it: the text of its things is made once, by the
// first, and every search reads the same. Run with -race it fails when the text
// is made without a lock.
func TestSearchConcurrent(t *testing.T) {
	want := foundKeys(lookup.New(tierDocs()).Search("read file"))
	require.NotEmpty(t, want)

	x := lookup.New(tierDocs())
	got := make([][]string, 8)
	var wg sync.WaitGroup
	for i := range got {
		wg.Go(func() {
			got[i] = foundKeys(x.Search("read file"))
			x.Suggest("uper")
		})
	}
	wg.Wait()

	for i := range got {
		require.Equal(t, want, got[i], "goroutine %d", i)
	}
}
