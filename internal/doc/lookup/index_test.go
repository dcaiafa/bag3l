package lookup_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/doc"
	"github.com/dcaiafa/bag3l/internal/doc/lookup"
	"github.com/dcaiafa/bag3l/internal/doc/model"
	"github.com/stretchr/testify/require"
)

// testDocs returns a small model with what the keys of section 5 of
// specs/doc_cli.md have to tell apart:
//
//   - names that differ by case only (the package str and the builtin type Str;
//     the builtin type Map and the builtin global.map), and a name that two
//     steps find (the package list and global.list);
//   - a topic errors that has two headings, and the topics len and list, whose
//     bare names are those of a builtin of global and of a package.
func testDocs() *model.Docs {
	entity := func(id, kind, pkg, name string) *model.Entity {
		return &model.Entity{ID: id, Kind: kind, Package: pkg, Name: name}
	}
	return &model.Docs{
		Schema: model.Schema,
		Packages: []*model.Package{
			{ID: "str"}, {ID: "list"}, {ID: "global"}, {ID: "encoding/json"},
		},
		Entities: []*model.Entity{
			entity("Str", model.KindBuiltinType, "", "Str"),
			entity("Map", model.KindBuiltinType, "", "Map"),
			entity("global.print", model.KindFunc, "global", "print"),
			entity("global.map", model.KindFunc, "global", "map"),
			entity("global.list", model.KindFunc, "global", "list"),
			entity("global.len", model.KindFunc, "global", "len"),
			entity("time.Time", model.KindType, "time", "Time"),
			entity("time.HOUR", model.KindConst, "time", "HOUR"),
			entity("str.LinesOptions", model.KindStruct, "str", "LinesOptions"),
			entity("str.LinesOptions.max_line_size", model.KindField, "str", "max_line_size"),
		},
		Topics: []*model.Topic{
			{ID: "topic:errors", Title: "Errors, try and catch", Headings: []*model.Heading{
				{Anchor: "error-types", Level: 2, Title: "Error types"},
				{Anchor: "faults", Level: 2, Title: "Faults"},
			}},
			{ID: "topic:len", Title: "Length"},
			{ID: "topic:list", Title: "Lists", Headings: []*model.Heading{
				{Anchor: "slices", Level: 2, Title: "Slices"},
			}},
		},
	}
}

// TestResolve checks the steps of section 5, the anchors and the fallback on
// case. want is the id of the thing that key resolves to, and "" when it
// resolves to nothing.
func TestResolve(t *testing.T) {
	x := lookup.New(testDocs())

	tests := []struct {
		name string
		key  string
		want string
	}{
		// Step 1: as it is.
		{"step 1: a package", "str", "str"},
		{"step 1: a package with a slash", "encoding/json", "encoding/json"},
		{"step 1: an entity", "time.Time", "time.Time"},
		{"step 1: a struct", "str.LinesOptions", "str.LinesOptions"},
		{"step 1: a field", "str.LinesOptions.max_line_size", "str.LinesOptions.max_line_size"},
		{"step 1: a topic", "topic:errors", "topic:errors"},
		{"step 1: a member of global by its id", "global.print", "global.print"},
		{"step 1: the package global", "global", "global"},
		{"step 1 before step 2: the package, not global.list", "list", "list"},
		{"step 1 before step 2: global.list by its id", "global.list", "global.list"},

		// Step 2: as a member of global.
		{"step 2: a builtin", "print", "global.print"},
		{"step 2 before step 3: global.len, not the topic", "len", "global.len"},
		{"step 3 after step 2: the topic by its id", "topic:len", "topic:len"},

		// Step 3: as a topic.
		{"step 3: a topic", "errors", "topic:errors"},
		{"step 3 after step 1: the topic whose name a package has, by its id", "topic:list", "topic:list"},

		// Step 4.
		{"step 4: builtins", "builtins", "global"},

		// An anchor is taken after a topic, and has to be one of its headings.
		{"an anchor on a topic", "errors#faults", "topic:errors#faults"},
		{"an anchor on a topic, the other heading", "errors#error-types", "topic:errors#error-types"},
		{"an anchor on topic:", "topic:errors#faults", "topic:errors#faults"},
		{"a wrong anchor", "errors#nosuch", ""},
		{"a wrong anchor on topic:", "topic:errors#nosuch", ""},
		{"an empty anchor", "errors#", ""},
		{"an anchor on an entity", "print#faults", ""},
		{"an anchor on a package", "str#faults", ""},
		{"an anchor on builtins", "builtins#faults", ""},
		{"an anchor on a topic that a package hides", "list#slices", ""},
		{"an anchor on topic: of that topic", "topic:list#slices", "topic:list#slices"},

		// With no match as it is written, the four steps with case ignored.
		{"case: an entity", "time.time", "time.Time"},
		{"case: a builtin", "Print", "global.print"},
		{"case: builtins", "BUILTINS", "global"},
		{"case: the prefix of a topic", "TOPIC:ERRORS", "topic:errors"},
		{"case: a topic and an anchor", "ERRORS#FAULTS", "topic:errors#faults"},
		{"case: the name of a topic only", "Errors#faults", "topic:errors#faults"},
		{"case: the anchor only", "errors#Faults", "topic:errors#faults"},
		{"case: a package and a builtin type are two things", "STR", ""},
		{"case: a builtin type and a builtin are two things", "MAP", ""},
		{"case: a wrong anchor is wrong", "ERRORS#NOSUCH", ""},

		// What case does not find as it is written is found as it is written.
		{"as written: the package, not the builtin type", "str", "str"},
		{"as written: the builtin type, not the package", "Str", "Str"},
		{"as written: the builtin type, not global.map", "Map", "Map"},
		{"as written: global.map, not the builtin type", "map", "global.map"},

		// Nothing.
		{"nothing: no key", "", ""},
		{"nothing: no such thing", "nosuch", ""},
		{"nothing: no such member of global", "global.nosuch", ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := x.Resolve(tc.key)
			require.Equal(t, tc.want != "", ok, "key %q", tc.key)
			require.Equal(t, tc.want, got.ID(), "key %q", tc.key)
		})
	}
}

// TestThings checks Things, which lists every thing in the order of the model,
// with its kind and its shortest key, and that the key of each thing resolves
// back to it (D6).
func TestThings(t *testing.T) {
	x := lookup.New(testDocs())

	want := []struct {
		id   string
		kind lookup.Kind
		key  string
	}{
		{"str", lookup.KindPackage, "str"},
		{"list", lookup.KindPackage, "list"},
		{"global", lookup.KindPackage, "global"},
		{"encoding/json", lookup.KindPackage, "encoding/json"},
		{"Str", lookup.KindBuiltinType, "Str"},
		{"Map", lookup.KindBuiltinType, "Map"},
		{"global.print", lookup.KindFunc, "print"},
		{"global.map", lookup.KindFunc, "map"},
		// The package list has the bare name, so global.list keeps its prefix.
		{"global.list", lookup.KindFunc, "global.list"},
		{"global.len", lookup.KindFunc, "len"},
		{"time.Time", lookup.KindType, "time.Time"},
		{"time.HOUR", lookup.KindConst, "time.HOUR"},
		{"str.LinesOptions", lookup.KindStruct, "str.LinesOptions"},
		{"str.LinesOptions.max_line_size", lookup.KindField, "str.LinesOptions.max_line_size"},
		{"topic:errors", lookup.KindTopic, "errors"},
		{"topic:errors#error-types", lookup.KindSection, "errors#error-types"},
		{"topic:errors#faults", lookup.KindSection, "errors#faults"},
		// A builtin of global has the bare name of the topic len, and the package
		// list that of the topic list and of its section.
		{"topic:len", lookup.KindTopic, "topic:len"},
		{"topic:list", lookup.KindTopic, "topic:list"},
		{"topic:list#slices", lookup.KindSection, "topic:list#slices"},
	}

	things := x.Things()
	require.Len(t, things, len(want))
	for i, w := range want {
		th := things[i]
		require.Equal(t, w.id, th.ID(), "thing %d", i)
		require.Equal(t, w.kind, th.Kind(), "kind of %s", w.id)
		require.NotZero(t, th.Kind(), "the zero Kind is the one of no thing")
		require.Equal(t, w.key, th.Key(), "key of %s", w.id)

		back, ok := x.Resolve(th.Key())
		require.True(t, ok, "the key %q of %s resolves", th.Key(), w.id)
		require.Equal(t, th, back, "the key %q of %s resolves back", th.Key(), w.id)

		byID, ok := x.Thing(w.id)
		require.True(t, ok, "Thing(%q)", w.id)
		require.Equal(t, th, byID, "Thing(%q)", w.id)
	}

	// The slice is a copy: the index does not change when it does.
	things[0] = lookup.Thing{}
	require.Equal(t, "str", x.Things()[0].ID())
}

// TestThing checks that a Thing is found by its canonical id and by nothing
// else, what its accessors return, and that an entity of an unknown kind is not
// a thing.
func TestThing(t *testing.T) {
	d := testDocs()
	x := lookup.New(d)

	for _, id := range []string{"print", "errors", "errors#faults", "topic:errors#nosuch", "Print", "builtins", ""} {
		th, ok := x.Thing(id)
		require.False(t, ok, "Thing(%q)", id)
		require.Equal(t, lookup.Thing{}, th)
		require.Zero(t, th.Kind())
	}

	pkg, _ := x.Thing("str")
	require.Same(t, d.Packages[0], pkg.Package())
	require.Nil(t, pkg.Entity())
	require.Nil(t, pkg.Topic())
	require.Nil(t, pkg.Heading())

	entity, _ := x.Thing("global.print")
	require.Same(t, d.Entities[2], entity.Entity())
	require.Nil(t, entity.Package())
	require.Nil(t, entity.Topic())
	require.Nil(t, entity.Heading())

	topic, _ := x.Thing("topic:errors")
	require.Same(t, d.Topics[0], topic.Topic())
	require.Nil(t, topic.Package())
	require.Nil(t, topic.Entity())
	require.Nil(t, topic.Heading())

	section, _ := x.Thing("topic:errors#faults")
	require.Same(t, d.Topics[0], section.Topic())
	require.Same(t, d.Topics[0].Headings[1], section.Heading())
	require.Nil(t, section.Package())
	require.Nil(t, section.Entity())

	// An entity of a kind that the model does not define is not a thing.
	odd := lookup.New(&model.Docs{Entities: []*model.Entity{{ID: "odd", Kind: "odd"}}})
	require.Empty(t, odd.Things())
	_, ok := odd.Thing("odd")
	require.False(t, ok)
}

// TestRepositoryModel makes an index of the documentation of this repository, as
// docgen builds it, and checks what keeps lookup in step with the resolver of
// internal/doc (D4): the key of every thing resolves to that thing, and every id
// that the model holds is the id of a thing.
func TestRepositoryModel(t *testing.T) {
	d, diags := doc.Build("../../..")
	var errs []string
	for _, diag := range diags {
		if diag.Severity == doc.Error {
			errs = append(errs, diag.String())
		}
	}
	require.Empty(t, errs, "the documentation has errors")

	x := lookup.New(d)

	// No entity is left out for a kind that the index does not know.
	want := len(d.Packages) + len(d.Entities) + len(d.Topics)
	for _, topic := range d.Topics {
		want += len(topic.Headings)
	}
	things := x.Things()
	require.Len(t, things, want)

	for _, th := range things {
		got, ok := x.Resolve(th.Key())
		require.True(t, ok, "the key %q of %s resolves", th.Key(), th.ID())
		require.Equal(t, th.ID(), got.ID(), "the key %q of %s resolves to another thing", th.Key(), th.ID())

		got, ok = x.Resolve(th.ID())
		require.True(t, ok, "the id %q resolves", th.ID())
		require.Equal(t, th.ID(), got.ID(), "the id %q resolves to another thing", th.ID())
	}

	for _, h := range heldIDs(d) {
		_, ok := x.Thing(h.id)
		require.True(t, ok, "%s holds the id %q, which is the id of no thing", h.where, h.id)
	}
}

// heldID is an id that the model holds, and where it holds it.
type heldID struct {
	where string
	id    string
}

// heldIDs returns every id that d holds, as the members, fields, see, related
// and taken_by lists, the types of the signatures, the package of an entity,
// the error types, and the target of every link of the prose.
func heldIDs(d *model.Docs) []heldID {
	var held []heldID
	add := func(where string, ids ...string) {
		for _, id := range ids {
			held = append(held, heldID{where, id})
		}
	}

	for _, p := range d.Packages {
		add(p.ID, p.Members...)
		add(p.ID, p.See...)
		add(p.ID, blockRefs(p.Doc)...)
		add(p.ID, inlineRefs(p.Deprecated)...)
	}
	for _, e := range d.Entities {
		if e.Package != "" {
			add(e.ID, e.Package)
		}
		if e.Type != nil {
			add(e.ID, e.Type.Type)
		}
		add(e.ID, e.Fields...)
		add(e.ID, e.TakenBy...)
		add(e.ID, e.See...)
		add(e.ID, blockRefs(e.Doc)...)
		add(e.ID, inlineRefs(e.Deprecated)...)
		for _, o := range e.Overloads {
			for _, p := range o.Params {
				add(e.ID, p.Type.Type)
				add(e.ID, inlineRefs(p.Doc)...)
				add(e.ID, inlineRefs(p.DefaultDoc)...)
			}
			for _, r := range o.Returns {
				add(e.ID, r.Type)
			}
			add(e.ID, inlineRefs(o.Return)...)
			add(e.ID, blockRefs(o.Note)...)
		}
		for _, x := range e.Errors {
			add(e.ID, x.Type)
			add(e.ID, inlineRefs(x.Doc)...)
		}
	}
	for _, topic := range d.Topics {
		add(topic.ID, topic.Related...)
		add(topic.ID, blockRefs(topic.Doc)...)
	}
	return held
}

// blockRefs returns the ids of the links of blocks: of their text, of the blocks
// that their list items hold, and of the cells of their tables.
func blockRefs(blocks []*model.Block) []string {
	var ids []string
	for _, b := range blocks {
		ids = append(ids, inlineRefs(b.C)...)
		for _, item := range b.Items {
			ids = append(ids, blockRefs(item)...)
		}
		for _, cell := range b.Head {
			ids = append(ids, inlineRefs(cell)...)
		}
		for _, row := range b.Rows {
			for _, cell := range row {
				ids = append(ids, inlineRefs(cell)...)
			}
		}
	}
	return ids
}

// inlineRefs returns the ids of the links of inlines, and of the ones that they
// hold.
func inlineRefs(inlines []*model.Inline) []string {
	var ids []string
	for _, in := range inlines {
		if in.T == model.InlineRef {
			ids = append(ids, in.ID)
		}
		ids = append(ids, inlineRefs(in.C)...)
	}
	return ids
}
