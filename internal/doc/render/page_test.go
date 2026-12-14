package render_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/dcaiafa/bag3l/internal/doc/lookup"
	"github.com/dcaiafa/bag3l/internal/doc/model"
	"github.com/dcaiafa/bag3l/internal/doc/render"
	"github.com/stretchr/testify/require"
)

// pageRequireGolden requires the page of the thing with the id, plain at the width
// of 80, to be the golden file: the golden files are read as a reader at a terminal
// would read them, next to the examples of sections 1 and 7.1 of specs/doc_cli.md.
func pageRequireGolden(t *testing.T, id, golden string) {
	t.Helper()
	got := plainText(t, pageLines(t, pageFixtureDocs(), 80, id))
	requireNoEscape(t, got)
	requireGolden(t, golden, got)
}

// pageBlank reports whether l is a blank line.
func pageBlank(l render.Line) bool {
	return len(l.Spans) == 0
}

// pageFindLine returns the first line whose text starts with prefix.
func pageFindLine(t *testing.T, lines []render.Line, prefix string) render.Line {
	t.Helper()
	i := slices.IndexFunc(lines, func(l render.Line) bool {
		return strings.HasPrefix(plainText(t, []render.Line{l}), prefix)
	})
	require.GreaterOrEqual(t, i, 0, "no line starts with %q", prefix)
	return lines[i]
}

// TestPageFuncSimple checks the page of the function of section 1 of
// specs/doc_cli.md: one overload, no parameter that has a doc, an example with its
// output, and the two functions that it is related to. Its golden file is that
// example, as the design prints it.
func TestPageFuncSimple(t *testing.T) {
	pageRequireGolden(t, "str.to_upper", "page_func_simple.txt")
}

// TestPageFuncOverloads checks the page of a function of three overloads (section
// 7.1): what each section lists and what it leaves to OVERLOADS, a derived and a
// prose default, the return that three tags say alike, the targets of the links
// in the order of the page after the see, and the example of a note. It is
// rendered plain and styled, and the model is what it was after it.
func TestPageFuncOverloads(t *testing.T) {
	docs := pageFixtureDocs()
	before, err := json.Marshal(docs)
	require.NoError(t, err)

	lines := pageLines(t, docs, 80, "file.read_all")
	plain := plainText(t, lines)
	requireNoEscape(t, plain)
	requireGolden(t, "page_func_overloads.txt", plain)
	requireGolden(t, "page_func_overloads.ansi", ansiText(t, lines, true))

	after, err := json.Marshal(docs)
	require.NoError(t, err)
	require.Equal(t, string(before), string(after), "Page changed the model")

	// What is wrapped text is Prose, and a declaration and a label are not.
	require.False(t, lines[0].Prose, "a declaration")
	require.False(t, pageFindLine(t, lines, "PARAMETERS").Prose, "a label")
	require.False(t, pageFindLine(t, lines, "    file.read_all(f File").Prose, "a signature of OVERLOADS")
	require.True(t, pageFindLine(t, lines, "    name  ").Prose, "a parameter")
	require.True(t, pageFindLine(t, lines, "    error.IO  ").Prose, "an error")
	require.True(t, pageFindLine(t, lines, "    errors  ").Prose, "a thing of SEE ALSO")
	require.True(t, pageFindLine(t, lines, "        max  ").Prose, "a parameter of OVERLOADS")
}

// TestPageFuncDeprecated checks the page of a function that is deprecated: the
// text follows DEPRECATED: in the same paragraph, at the indent of the doc and
// before it, and every span of it is bold, the link and the code of it included, in
// the lines that it wraps to as well.
func TestPageFuncDeprecated(t *testing.T) {
	pageRequireGolden(t, "str.upcase", "page_func_deprecated.txt")

	lines := pageLines(t, pageFixtureDocs(), 80, "str.upcase")
	start := slices.IndexFunc(lines, pageBlank) + 1
	end := start + slices.IndexFunc(lines[start:], pageBlank)
	require.Greater(t, end-start, 1, "the text wraps")
	for _, l := range lines[start:end] {
		require.True(t, l.Prose)
		for _, s := range l.Spans {
			if strings.TrimSpace(s.Text) != "" { // The indent has no style.
				require.NotZero(t, s.Style&render.Bold, "%q is not bold", s.Text)
			}
		}
	}
	require.True(t, strings.HasPrefix(plainText(t, lines[start:end]), "    DEPRECATED: Use "))

	styles := make(map[string]render.Style)
	for _, l := range lines[start:end] {
		for _, s := range l.Spans {
			styles[strings.TrimSpace(s.Text)] = s.Style
		}
	}
	require.Equal(t, render.Bold|render.Underline, styles["str.to_upper"], "the link")
	require.Equal(t, render.Bold|render.Code, styles["to_"], "the code")
}

// TestPageFuncUndocumented checks the page of a function that has no doc (documented
// is false): only its declaration, a line for each overload.
func TestPageFuncUndocumented(t *testing.T) {
	pageRequireGolden(t, "str.reverse", "page_func_undocumented.txt")
}

// TestPageFuncGlobal checks the page of a builtin of global: its signature has no
// package, and a variadic parameter is "...".
func TestPageFuncGlobal(t *testing.T) {
	pageRequireGolden(t, "global.print", "page_func_global.txt")
}

// TestPageFuncJSON checks the page of a function of encoding/json, which takes a
// struct of its own package and a type of another: the package is written as json,
// the struct has no package and the type has its own, and a return that the
// overloads do not say alike is left to OVERLOADS.
func TestPageFuncJSON(t *testing.T) {
	pageRequireGolden(t, "encoding/json.encode", "page_func_json.txt")
}

// TestPageSignatures checks the signature that a page prints for an overload, by the
// rules of section 6.5 of specs/doc_cli.md, as the first line of the page of a
// function that has only that overload.
func TestPageSignatures(t *testing.T) {
	sig := func(pkg string, o *model.Overload) *model.Entity {
		return pageFuncEntity(pkg, "sig", "", o)
	}
	tests := []struct {
		name string
		fn   *model.Entity
		want string
	}{
		{"a builtin of global has no package", sig("global", pageOverload("", pageVariadic(pageParam("args", "Any")))),
			"sig(args ...Any)"},
		{"a function of a package has the package", sig("str", pageOverload("Str", pageParam("s", "Str"))),
			"str.sig(s Str) Str"},
		{"the package is the last element of its id", sig("encoding/json", pageOverload("Str", pageParam("v", "Any"))),
			"json.sig(v Any) Str"},
		{"no parameter, no return", sig("str", pageOverload("")),
			"str.sig()"},
		{"a type of the own package is unqualified", sig("file", pageOverload("file.File", pageParam("f", "file.File"))),
			"file.sig(f File) File"},
		{"so is a struct of the own package", sig("encoding/json", pageOverload("Str", pageParam("opts", "encoding/json.EncodeOptions"))),
			"json.sig(opts EncodeOptions) Str"},
		{"a type of another package is qualified", sig("str", pageOverload("Str", pageParam("t", "time.Time"))),
			"str.sig(t time.Time) Str"},
		{"a type of global is bare", sig("str", pageOverload("global.Iterator", pageParam("it", "global.Iterator"))),
			"str.sig(it Iterator) Iterator"},
		{"also in a builtin of global", sig("global", pageOverload("", pageParam("it", "global.Iterator"))),
			"sig(it Iterator)"},
		{"a builtin value type is bare", sig("time", pageOverload("Bool", pageParam("m", "Map"))),
			"time.sig(m Map) Bool"},
		{"an id that the index does not have is printed as it is",
			sig("str", pageOverload("List", pageParam("x", "mystery.Thing"), pageParam("l", "List"))),
			"str.sig(x mystery.Thing, l List) List"},
		{"? follows a nullable type", sig("str", pageOverload("Iter",
			pageNullable(pageParam("it", "Iter")), pageNullable(pageParam("t", "time.Time")))),
			"str.sig(it Iter?, t time.Time?) Iter"},
		{"a nullable return", sig("str", pageReturnsNullable(pageOverload("Iter"))),
			"str.sig() Iter?"},
		{"a derived default is after the type", sig("str", pageOverload("Str",
			pageDerived(pageParam("n", "Int"), "-1"),
			pageDerived(pageParam("sep", "Str"), `","`),
			pageDerived(pageParam("opts", "Map"), "nil"))),
			`str.sig(n Int = -1, sep Str = ",", opts Map = nil) Str`},
		{"a default in prose is an ellipsis", sig("str", pageOverload("Str",
			pageProse(pageParam("convert", "Bool"), textInline("true on Windows, false elsewhere")))),
			"str.sig(convert Bool = …) Str"},
		{"several returns are in brackets", sig("str", pageReturns(pageOverload(""), false, "Str", "Str", "Bool")),
			"str.sig() (Str, Str, Bool)"},
		{"a variadic return is after ...", sig("str", pageReturns(pageOverload(""), true, "Any")),
			"str.sig() ...Any"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			docs := pageFixtureDocs()
			docs.Entities = append(docs.Entities, tc.fn)
			lines := pageLines(t, docs, 80, tc.fn.ID)
			require.NotEmpty(t, lines)
			require.Equal(t, tc.want+"\n", plainText(t, lines[:1]))
		})
	}
}

// TestPageSharedDocs checks where the page of a function lists the doc of a
// parameter and of a return that its overloads do not all say alike (steps 4, 5 and
// 7 of section 7.1 of specs/doc_cli.md): the doc that more overloads give than give
// any other is listed once, under PARAMETERS or RETURNS, and only an overload that
// says something else has its own under OVERLOADS. Each case is what the page has
// after its summary.
func TestPageSharedDocs(t *testing.T) {
	// The docs of two tags that say the same thing differ by their Pos.
	doc := func(line int, text string) []*model.Inline {
		if text == "" {
			return nil
		}
		return pageAt(line, textInline(text))
	}
	// An overload that takes s and rep, with the docs of rep and of its return.
	overload := func(line int, typ, rep, ret string) *model.Overload {
		o := pageOverload("Str",
			pageParam("s", "Str", doc(line, "the text to search.")...),
			pageParam("rep", typ, doc(line, rep)...))
		o.Return = doc(line, ret)
		return o
	}
	noted := func(o *model.Overload) *model.Overload {
		o.Note = []*model.Block{textBlock("The callable is called once for each match.")}
		return o
	}
	withDefault := func(o *model.Overload, text string) *model.Overload {
		pageProse(o.Params[1], textInline(text))
		return o
	}
	const (
		general  = "what to put in place of each occurrence."
		callable = "the callable that gives it."
		search   = "    s     the text to search.\n" // Beside rep.
		alone    = "    s   the text to search.\n"   // When rep is not listed.
	)

	tests := []struct {
		name      string
		overloads []*model.Overload
		want      string
	}{
		{"the doc that two of three overloads give is shared, and the third has its own",
			[]*model.Overload{
				overload(1, "Str", general, ""),
				overload(2, "Regex", general, ""),
				noted(overload(3, "Callable", callable, "")),
			},
			"PARAMETERS\n" + search +
				"    rep   what to put in place of each occurrence.\n" +
				"\n" +
				"OVERLOADS\n" +
				"    str.shared(s Str, rep Callable) Str\n" +
				"\n" +
				"        The callable is called once for each match.\n" +
				"\n" +
				"        rep   the callable that gives it.\n"},
		{"two overloads that say two things share none",
			[]*model.Overload{
				overload(1, "Str", general, ""),
				overload(2, "Callable", callable, ""),
			},
			"PARAMETERS\n" + alone +
				"\n" +
				"OVERLOADS\n" +
				"    str.shared(s Str, rep Str) Str\n" +
				"\n" +
				"        rep   what to put in place of each occurrence.\n" +
				"\n" +
				"    str.shared(s Str, rep Callable) Str\n" +
				"\n" +
				"        rep   the callable that gives it.\n"},
		{"neither do four that are two and two",
			[]*model.Overload{
				overload(1, "Str", general, ""),
				overload(2, "Callable", callable, ""),
				overload(3, "Regex", general, ""),
				overload(4, "Iter", callable, ""),
			},
			"PARAMETERS\n" + alone +
				"\n" +
				"OVERLOADS\n" +
				"    str.shared(s Str, rep Str) Str\n" +
				"\n" +
				"        rep   what to put in place of each occurrence.\n" +
				"\n" +
				"    str.shared(s Str, rep Callable) Str\n" +
				"\n" +
				"        rep   the callable that gives it.\n" +
				"\n" +
				"    str.shared(s Str, rep Regex) Str\n" +
				"\n" +
				"        rep   what to put in place of each occurrence.\n" +
				"\n" +
				"    str.shared(s Str, rep Iter) Str\n" +
				"\n" +
				"        rep   the callable that gives it.\n"},
		{"a doc that one overload alone gives stays with it",
			[]*model.Overload{
				overload(1, "Str", "", ""),
				overload(2, "Regex", "", ""),
				overload(3, "Callable", callable, ""),
			},
			"PARAMETERS\n" + alone +
				"\n" +
				"OVERLOADS\n" +
				"    str.shared(s Str, rep Callable) Str\n" +
				"\n" +
				"        rep   the callable that gives it.\n"},
		{"a default in prose that one overload alone has stays with it",
			[]*model.Overload{
				overload(1, "Str", general, ""),
				overload(2, "Regex", general, ""),
				withDefault(overload(3, "Callable", general, ""), "the match itself"),
			},
			"PARAMETERS\n" + search +
				"    rep   what to put in place of each occurrence.\n" +
				"\n" +
				"OVERLOADS\n" +
				"    str.shared(s Str, rep Callable = …) Str\n" +
				"\n" +
				"        rep   what to put in place of each occurrence. Default: the match itself\n"},
		{"the return that two of three overloads give is shared, and the third has its own",
			[]*model.Overload{
				overload(1, "Str", general, "the new text."),
				overload(2, "Regex", general, "the new text."),
				overload(3, "Callable", general, "what the callable made."),
			},
			"PARAMETERS\n" + search +
				"    rep   what to put in place of each occurrence.\n" +
				"\n" +
				"RETURNS\n" +
				"    the new text.\n" +
				"\n" +
				"OVERLOADS\n" +
				"    str.shared(s Str, rep Callable) Str\n" +
				"\n" +
				"        Returns: what the callable made.\n"},
		{"a return that one overload alone gives stays with it",
			[]*model.Overload{
				overload(1, "Str", general, ""),
				overload(2, "Regex", general, ""),
				overload(3, "Callable", general, "what the callable made."),
			},
			"PARAMETERS\n" + search +
				"    rep   what to put in place of each occurrence.\n" +
				"\n" +
				"OVERLOADS\n" +
				"    str.shared(s Str, rep Callable) Str\n" +
				"\n" +
				"        Returns: what the callable made.\n"},
		{"what every overload says alike is listed once, and no overload is repeated",
			[]*model.Overload{
				overload(1, "Str", general, "the new text."),
				overload(2, "Regex", general, "the new text."),
			},
			"PARAMETERS\n" + search +
				"    rep   what to put in place of each occurrence.\n" +
				"\n" +
				"RETURNS\n" +
				"    the new text.\n"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			const summary = "    Does it.\n\n"
			docs := pageFixtureDocs()
			docs.Entities = append(docs.Entities, pageFuncEntity("str", "shared", "Does it.", tc.overloads...))
			got := plainText(t, pageLines(t, docs, 80, "str.shared"))
			_, sections, found := strings.Cut(got, summary)
			require.True(t, found, "the page has no summary:\n%s", got)
			require.Equal(t, tc.want, sections)
		})
	}
}

// TestPageShape checks what every page has, whatever it is of, for every thing of
// the fixture at the widest and at the narrowest width: it starts with a
// declaration, which is bold, at column 0 and not Prose; it has no blank line at
// either end, and never two together; no line ends in a space; no Prose line is wider
// than the width, and at 80 nothing is. The model is what it was after all of them,
// and the zero Thing has no page.
func TestPageShape(t *testing.T) {
	docs := pageFixtureDocs()
	before, err := json.Marshal(docs)
	require.NoError(t, err)
	index := lookup.New(docs)

	for _, width := range []int{80, 40} {
		r := render.New(render.Config{Index: index, Width: width})
		require.Empty(t, r.Page(lookup.Thing{}))
		for _, thing := range index.Things() {
			lines := r.Page(thing)
			require.NotEmpty(t, lines, "%s at %d", thing.ID(), width)

			first := lines[0]
			require.NotEmpty(t, first.Spans, thing.ID())
			require.Equal(t, render.Bold, first.Spans[0].Style, "the declaration of %s", thing.ID())
			require.False(t, first.Prose, thing.ID())
			require.False(t, strings.HasPrefix(first.Spans[0].Text, " "), thing.ID())
			require.False(t, pageBlank(lines[len(lines)-1]), "%s ends in a blank line", thing.ID())

			for i, l := range lines {
				text := plainText(t, []render.Line{l})
				if i > 0 && pageBlank(l) {
					require.False(t, pageBlank(lines[i-1]), "%s has two blank lines in a row", thing.ID())
				}
				require.False(t, strings.HasSuffix(strings.TrimSuffix(text, "\n"), " "), "%q", text)
				if l.Prose || width == 80 {
					require.LessOrEqual(t, cellsOfLine(t, l), width, "%s at %d: %q", thing.ID(), width, text)
				}
			}
		}
	}

	after, err := json.Marshal(docs)
	require.NoError(t, err)
	require.Equal(t, string(before), string(after), "Page changed the model")
}
