# Tasks: the documentation system

The design is `specs/docs.md`; section numbers and D-numbers below refer to it.
This plan is its phase 1 (section 9): the system, and a sample of documentation
that exercises every part of it. Serving the documentation (`bag3l doc`, the
TUI, the website) is not part of it.

## How to run this

- Seven tasks, four waves:
  1. **T1 and T2 in parallel.** T1 stays in `internal/stub`; T2 creates
     `internal/doc`. They share no file.
  2. **T3 and T4 in parallel**, after both are merged. Both add files to
     `internal/doc` and none of the same ones (T3: `spec*.go`, `comment*.go`;
     T4: `docfile*.go`). The only shared file is `model.go`, which neither
     should need to touch; if one must, it adds fields and the tech lead merges.
  3. **T5**, after T3 and T4.
  4. **T6 and T7 in parallel**, after T5. T6 adds a test to `internal/doc`;
     T7 writes doc comments in `lib/` and files in `docs/`. After both are
     merged, `make test` runs T7's examples through T6's test: that run is the
     acceptance of the plan.
- Full test command: `make test` (it runs the suite a second time with
  `-tags bag3ldebug`). Every task leaves it green. Test output is noisy by design
  (see "Tests" in `CLAUDE.md`): judge a run by its `FAIL` / `ok` lines.
- Go code follows the `go-language` skill (no `if err := f(); err != nil`, files
  in snake case, `gofmt -w`, tests through the public API only). Tests use
  `testify/require`, as the rest of the repository does.
- `internal/doc` reads sources only (T2 of the design): it must not import `lib`,
  `internal/vm` or `internal/compiler`. Only its tests may (T6 imports
  `internal/btesting`).
- Generated files: after editing `internal/stub/parser2/parser.lox`, run `lox .`
  in that directory and commit the `*.gen.go`. The lox documentation is in
  `/home/dcaiafa/src/my/lox/docs/markdown` (`parser_reference.md`,
  `go_reference.md`). After T1, `go generate ./lib/...` must leave every
  `*.stubgen.go` byte for byte unchanged (S4).
- The JSON is never committed (O1). Do not add `docs.json` or any output of
  `docgen` to the repository.
- **The design is the contract.** Where a task leaves a detail open, take the
  reading of `specs/docs.md` that is simplest. Where the design and the code
  disagree (a rule that cannot be implemented as written, a spec that does not
  parse), the junior stops and reports; the tech lead decides and records the
  decision in `specs/docs.md`.

## The API of `internal/doc`

T2 to T6 build one package. Its exported API is fixed here so that the tasks
agree; a task may add unexported helpers freely, and exported ones only if a
test needs them.

```go
package doc

const Schema = 1

// The model: what docgen writes as JSON (section 7.2). Field names are the
// JSON keys in snake case; empty optional fields are omitted.
type Docs struct {
	Schema   int        `json:"schema"`
	Packages []*Package `json:"packages"`
	Entities []*Entity  `json:"entities"`
	Topics   []*Topic   `json:"topics"`
}

type Source struct {
	File string `json:"file"` // relative to the repository root, with "/"
	Line int    `json:"line"`
}

type Package struct {
	ID         string   // "str", "encoding/json", "global"
	Documented bool
	Summary    string   // plain text
	Doc        []*Block
	Members    []string // entity ids, sorted
	Source     Source
}

// Entity kinds.
const (
	KindFunc        = "func"
	KindConst       = "const"
	KindType        = "type"
	KindStruct      = "struct"
	KindField       = "field"
	KindBuiltinType = "builtin_type"
)

type Entity struct {
	ID         string
	Kind       string
	Package    string // "" for a builtin type
	Name       string
	Documented bool
	Summary    string
	Doc        []*Block
	Overloads  []*Overload  // func
	Errors     []*ErrorDoc  // func
	Type       *TypeRef     // const, field
	TypeName   string       // type: @typename
	TakenBy    []string     // type, struct, builtin_type: function ids
	Fields     []string     // struct: field entity ids, in declaration order
	See        []string
	Keywords   []string
	Deprecated []*Inline
	Source     Source
}

type Overload struct {
	Signature      string // "replace(s Str, old Regex, rep Str) Str"
	Params         []*Param
	Returns        []*TypeRef
	VariadicReturn bool
	Return         []*Inline // @return
	Note           []*Block
	Source         Source
}

type Param struct {
	Name     string
	Type     *TypeRef
	Variadic bool
	Default  *string   // nil: no default; otherwise Bag3l text
	Doc      []*Inline // @param
}

type TypeRef struct {
	Type     string // an entity id once resolved ("Str", "time.Duration")
	Nullable bool
}

type ErrorDoc struct {
	Type string // "error.NotFound"
	Doc  []*Inline
}

type Topic struct {
	ID       string // "topic:errors"
	Title    string
	Section  string // language | library | programs | tools
	Order    int
	Summary  string
	Keywords []string
	Related  []string
	Headings []*Heading
	Doc      []*Block
	Source   Source
}

type Heading struct {
	Anchor string
	Level  int
	Title  string
}

// Block and Inline are the tree of section 7.3; T is the "t" of the JSON.
type Block struct {
	T       string      `json:"t"`
	Level   int         `json:"level,omitempty"`
	Anchor  string      `json:"anchor,omitempty"`
	Lang    string      `json:"lang,omitempty"`
	Text    string      `json:"text,omitempty"`
	Output  *string     `json:"output,omitempty"`
	Ordered bool        `json:"ordered,omitempty"`
	Items   [][]*Block  `json:"items,omitempty"`
	Head    [][]*Inline `json:"head,omitempty"`
	Rows    [][][]*Inline `json:"rows,omitempty"`
	C       []*Inline   `json:"c,omitempty"`
	Pos     Source      `json:"-"`
}

type Inline struct {
	T    string    `json:"t"`
	S    string    `json:"s,omitempty"`
	ID   string    `json:"id,omitempty"`   // ref: the target as written, then the canonical id
	Href string    `json:"href,omitempty"` // url
	C    []*Inline `json:"c,omitempty"`
	Pos  Source    `json:"-"`
}

// Diagnostics.
type Severity int

const (
	Error Severity = iota
	Warning
)

type Diag struct {
	Pos      Source
	Severity Severity
	Msg      string
}

func (d Diag) String() string // "lib/str/str.stubgen:12: error: ..."
func HasErrors(diags []Diag) bool

// T2: the Markdown subset (section 6) and helpers.
func ParseMarkdown(src string, at Source, minHeading int) ([]*Block, []Diag)
func ParseInlines(src string, at Source) ([]*Inline, []Diag)
func PlainText(inlines []*Inline) string
func Anchor(title string) string

// T3: one .stubgen spec, before cross-package resolution.
type Spec struct {
	Package  *Package
	Entities []*Entity // TypeRef.Type, See and ErrorDoc.Type hold names as written
	Types    []*SpecType
}

type SpecType struct {
	Name   string // the stubgen name ("Duration")
	GoPkg  string // Go import path; "" when the Go type is the spec's own
	GoName string
	Pos    Source
}

func LoadSpec(file, pkgID string, src []byte) (*Spec, []Diag)

// T4: doc files.
func LoadTopic(file string, src []byte) (*Topic, []Diag)
func LoadType(file string, src []byte) (*Entity, []Diag)

// T5: the whole repository.
func Build(root string) (*Docs, []Diag)

type Example struct {
	Where  string  // the id of the entity, package or topic it belongs to
	Pos    Source
	Code   string
	Output *string // nil: compile only
}

func (d *Docs) Examples() []Example
```

The JSON tags of the model structs above are omitted for brevity except where
they matter (`Block`, `Inline`): every field gets a snake case tag
(`documented`, `taken_by`, `variadic_return`, ...), and optional fields
(`overloads`, `errors`, `type`, `typename`, `taken_by`, `fields`, `see`,
`keywords`, `deprecated`, `default`, `return`, `note`, `doc` of a param) get
`omitempty`. `Docs.Packages`, `Entities` and `Topics` are always present, even
empty.

## Tasks

- [ ] **T1 stubgen: doc comments.** Design section 4.1.
  - `internal/stub/parser2/parser.lox`: a `COMMENT` token, `'//' ~[\n]*`, in the
    default mode only (a `//` inside a string stays part of the string). The
    grammar does not mention it. Regenerate with `lox .`.
  - `internal/stub/parser2/parser.go`: `Parse` reads tokens through a wrapper
    lexer (like `internal/parser/lexer.go` wraps `simplelexer`) that removes
    `COMMENT` tokens before the parser sees them and records each one: its text,
    its line, and whether a token precedes it on its line (a trailing comment).
  - Positions: `ast.Unit`, `ConstDecl`, `ImportDecl`, `TypeDecl`, `StructDecl`,
    `StructField` and `FuncDecl` get a `Pos token.Pos`, the position of their
    first token (the keyword; the field's name). Set it in the actions.
  - `ast.Doc` (today an empty struct, and already a field of `FuncDecl`)
    becomes `{Text string; Pos token.Pos}`: `Text` is the comment lines without
    `//` and one following space, joined with `\n`; `Pos` is the position of
    its first line. Add a `Doc *Doc` to `Unit`, `ConstDecl`, `TypeDecl`,
    `StructDecl` and `StructField`. `ImportDecl` gets none.
  - After parsing, `Parse` attaches comments: a run of consecutive comment
    lines, none of them trailing, whose last line is the line just before a
    declaration's `Pos`, is that declaration's `Doc`. Every other comment is
    dropped. The doc of `Unit` is the run before `package`.
  - The generator ignores `Doc`. `go generate ./lib/...` and
    `go generate ./internal/stub/...` leave every `*.stubgen.go` unchanged.
  - Tests in `internal/stub/parser2` (`parser_test.go`): a doc comment on each
    kind of declaration and on a struct field; a blank line between comment and
    declaration means no doc; a trailing comment on the line before a
    declaration is not its doc; a comment between two overloads attaches to the
    second; `//` inside a quoted and inside a backtick string is not a comment;
    `#` outside a string is still a lexical error; a comment at the end of the
    file and a file of only comments after `package`.
  - Docs: `internal/stub/README.md` and `internal/stub/stubgen/README.md`: the
    sentence "A `.stubgen` file has no comments" becomes the rule of `//`
    comments and doc comments, pointing to `specs/docs.md` section 4.

- [ ] **T2 `internal/doc`: the model and the Markdown subset.** Design
  sections 6, 7.2 and 7.3, and "The API of `internal/doc`" above.
  - `internal/doc/doc.go`: the package comment (what the package is; points to
    `specs/docs.md`). `model.go`: the model types, `Schema`, the kinds. A
    `diag.go`: `Diag`, `Severity`, `String`, `HasErrors`.
  - `markdown.go`: `ParseMarkdown` parses the subset of section 6 into blocks.
    `at` is the position of the first line of `src`; every `Block` and `Inline`
    gets its `Pos` (line accuracy is enough). `minHeading` is the lowest
    heading level allowed (2 for topics, 3 for doc comments); a heading below
    it is an error.
    - Blocks: paragraphs (single newlines are spaces), ATX headings (with
      `Anchor` set by `Anchor`), bullet (`-`, `*`) and numbered (`1.`) lists
      with nesting by indentation, fenced code blocks (```` ``` ```` with a
      language; a fence without a language is an error), GitHub tables.
    - An `output` block right after a `b3` block becomes that block's `Output`;
      an `output` block anywhere else is an error.
    - Inlines: text, code spans, `*em*` / `_em_`, `**strong**`, `[id]`,
      `[text][id]` (type `ref`, `ID` as written), `[text](https://...)` and
      `http://` (type `url`), `\` escapes of punctuation. A link whose target
      is neither an id nor an `http(s)` URL (a relative file) is an error.
      `ParseMarkdown` does not resolve ids: T5 does.
    - Errors for what is outside the subset: raw HTML (a `<` that starts a tag),
      images (`![`), footnotes (`[^`), setext headings, indented code blocks,
      an unclosed fence.
  - `ParseInlines`: one paragraph of inlines, for the text of a tag; a block
    construct in it is an error.
  - `PlainText`: the text of inlines with all markup dropped (a `ref` with no
    text shows its id).
  - `Anchor`: lower case; letters and digits kept, runs of spaces and `-`
    become one `-`, anything else dropped (`"Faults and defers"` →
    `"faults-and-defers"`).
  - Tests in `internal/doc` (`markdown_test.go`): each block and inline
    construct, nesting of lists, the `output` folding, each error, `Pos` lines
    of blocks after a fence, `Anchor`, and the JSON encoding of one small
    tree (the `t` keys and the omitted empty fields).

- [ ] **T3 `internal/doc`: specs.** Depends on T1 and T2. Design sections 4.1
  to 4.4.
  - `comment.go`: parses the `Text` of an `ast.Doc` into summary, body and
    tags. The first paragraph is the summary (`PlainText` of it); it must end
    in a period (error otherwise). The tags start at the first line that begins
    with `@`; a tag's text continues on lines indented by two or more spaces;
    prose after the first tag is an error. The body is parsed with
    `ParseMarkdown(…, minHeading=3)`, each tag's text with `ParseInlines`.
    Lines of the comment map to lines of the file, so diagnostics point at the
    right line.
  - `spec.go`: `LoadSpec(file, pkgID, src)` parses with
    `internal/stub/parser2` (collect its errors as `Diag`s through an
    `errlogger.ErrLogger` that records them) and walks the AST. It does not run
    the generator's `Check` pass.
    - `package` → `Package` (summary, doc, `Documented`, `Source`; `Members`
      filled by T5).
    - Functions: one `Entity` per name, overloads in source order. The first
      overload with a doc gives the entity's summary, `Doc` and tags; a doc on
      a later overload is its `Note`, and may carry only `@param`, `@return`
      and `@default`, which apply to that overload (section 4.2). A note's first
      paragraph has no summary rule.
    - `Signature`: the declaration as written, without `func` and without
      defaults: `name(p1 T1, p2 ...T2?) R` / `(R1, R2)` / `...Any`.
    - `@param NAME`: NAME must be a parameter of some overload (of that
      overload, on a note); its `Doc` goes on every matching `Param` of the
      overloads it applies to. A note's `@param` wins over the function's.
    - Defaults (section 4.4): derivable when the expression is an integer
      (optionally negative), `nil`, `true`, `false`, or a Go interpreted string
      whose escapes are only `\n`, `\t`, `\"` and `\\` (shown as the same
      text). Otherwise the overload needs `@default NAME TEXT`
      (`Default` = TEXT as written); its absence is an error. `@default` for a
      parameter that has a derivable default, or none, is an error.
    - `@return` → `Overload.Return` (the function's applies to every overload
      without its own). `@error TYPE TEXT` → `Errors` (TYPE as written).
      `@see` and `@keywords`: comma-separated lists. `@deprecated TEXT`.
      `@typename` only on a type. Unknown tags, and tags on an entity that
      cannot have them (`@param` on a const, `@error` on a type), are errors.
    - Constants → `KindConst` with `Type`. `type` declarations → `KindType`
      entities only when the Go type is the spec's own (`GoPkg == ""`); every
      `type` declaration also goes into `Spec.Types`. Structs → `KindStruct`
      with `Fields`, and one `KindField` entity per field
      (`<pkg>.<Struct>.<field>`, with `Type`).
    - Ids: `<pkgID>.<name>`. `Documented` is whether the entity has a doc.
  - Tests in `internal/doc` (`spec_test.go`, `comment_test.go`) on small
    inline specs: each rule above, including a function whose first overload
    has no doc (the `avg` case of section 4.2), a note's `@param` overriding
    the function's, every kind of default, each error, and diagnostic lines.

- [ ] **T4 `internal/doc`: doc files.** Depends on T2. Design sections 5.2 and
  5.3.
  - `docfile.go`: `LoadTopic` and `LoadType`. A file starts with a front
    matter between two `---` lines, decoded with `gopkg.in/yaml.v3` with
    `KnownFields(true)` (an unknown key is an error); the rest is the body.
    Diagnostics carry the line of the file.
  - Topic: `id`, `title`, `summary`, `section` are required; `id` matches
    `[a-z0-9-]+` and equals the file name without `.md`; `section` is one of
    `language`, `library`, `programs`, `tools`; `order` defaults to 0 (T5
    sorts by order, then title); `keywords` and `related` optional. `ID` is
    `topic:<id>`. The body is parsed with `minHeading=2`, and `Headings` lists
    its headings in order. Two headings with one anchor in a topic is an error.
  - Type: `name` (required, equals the file name), `summary` (required),
    `keywords`, `related` (into `See`). `ID` is the name, `Kind` is
    `KindBuiltinType`, `Package` is empty, `Documented` is true. The body is
    parsed with `minHeading=2`, as a topic's: a type page is a page of its own,
    not nested under anything.
  - A summary must end in a period, as in T3.
  - Tests in `internal/doc` (`docfile_test.go`): a valid topic and type; each
    missing field; an unknown key; a bad id; an id that is not the file name; a
    bad section; heading anchors and their duplicates; lines of diagnostics
    in the body.

- [ ] **T5 `internal/doc`: build, resolve, check; `docgen`.** Depends on T3 and
  T4. Design sections 4.4, 7.1, 8.1 and 8.2.
  - `build.go`: `Build(root)`:
    - Discover: every directory under `root/lib` that holds a `*.stubgen`,
      except `lib/intrinsic`; its package id is its path under `lib/`. Every
      `*.md` under `root/docs`: `docs/topics/*.md` are topics,
      `docs/types/*.md` types, any other is an error. A missing `docs/` is not
      an error.
    - Types (section 4.4, "A type's owner"): a `SpecType` with `GoPkg ==
      "github.com/dcaiafa/bag3l/lib/<p>"` refers to `<p>.<GoName>`, which must
      be a type entity of `<p>` (error otherwise). A `GoPkg` outside `lib`
      (`internal/vm`) makes the type an entity of the declaring package; when
      several packages declare the same Go type, the one that is not `global`
      owns it and the others refer to it; more than one left is an error.
    - Every `TypeRef` becomes an id: a builtin value type (`Any`, `Bool`,
      `Callable`, `Float`, `Int`, `Iter`, `List`, `Map`, `Reader`, `Regex`,
      `Str`, `Writer`) stays as it is; a struct or a `type` of the spec maps to
      its owner's id. An unknown name is an error. `Signature` keeps the names
      as written.
    - `TakenBy`: for each type, struct and builtin type entity, the ids of the
      functions with an overload whose first parameter is of that type, sorted.
      `Members`: the entity ids of the package, sorted.
    - Resolve every `ref` inline (in all blocks and inlines of the model), `See`,
      `Related` and `ErrorDoc.Type` to canonical ids (section 7.1): an exact id;
      a `global` member without `global.`; `topic:` omitted when no entity or
      package has that id; `topic:x#anchor` requires the anchor among the
      topic's `Headings`. Package ids are valid targets. Anything else is an
      error at the inline's `Pos` (the entity's `Source` for `See` and
      `Errors`).
    - `ErrorDoc.Type` must resolve to a `KindConst` of package `error` whose
      `Type` is `error.ErrorType`.
    - Duplicates: two topics with one id; one keyword in the `keywords` of two
      topics (D12).
    - Warnings (section 8.2): an entity or package without a doc; a function
      with two or more parameters (counted over its overloads) and a parameter
      without a doc; a summary over 100 characters; a documented function with
      no `b3` example; a topic that no `ref`, `See` or `Related` points to.
    - Sort packages and entities by id, topics by section, order, title. Set
      `Schema`.
  - `Examples()`: every `b3` code block of the model (package, entity and
    overload-note docs, topic and type docs), in the order above, with the id
    it belongs to.
  - `internal/doc/docgen/main.go`: flags `-root` (default `.`), `-o` (default
    standard output), `-lint` (also print warnings), `-check` (do not write).
    Prints errors (and warnings with `-lint`) as `Diag.String()` to standard
    error, one per line; exits 1 if there is an error, without writing.
    Writes the JSON with `json.MarshalIndent` and two spaces, and a final
    newline.
  - Tests in `internal/doc`:
    - `build_test.go`: fixture repositories under `testdata/build/<case>/`
      (`lib/...` with specs, `docs/...`): type owners (a type re-declared in
      `global`, a Go type outside `lib` in two packages), type ids in
      signatures, each resolution form and each resolution error, `@error`
      with a non-error type, a stray `.md`, duplicate topic ids and keywords,
      each warning, `TakenBy`, `Members`, ordering, and `Examples()`.
    - `repo_test.go`: `TestDocsCheck` runs `Build("../..")` and fails on any
      error, listing them. (Warnings are expected: almost nothing is
      documented yet.)
    - `docgen`: one test that runs `main`'s logic on a fixture and checks the
      exit status and that the output decodes into `Docs`.
  - Check by hand: `go run ./internal/doc/docgen -lint -o /dev/null` from the
    repository root prints only warnings, one per undocumented entity, and
    exits 0. Report how many warnings, and whether any looks wrong.

- [ ] **T6 `internal/doc`: run the examples.** Depends on T5. Design section
  8.3.
  - `examples_test.go`, package `doc_test`: `TestDocExamples` runs
    `Build("../..")` (failing on errors) and, for each `Example`, a subtest
    named after `Where` and its index: with `Output`, run the program through
    `internal/btesting` and compare with `Output` (both trimmed, as
    `btesting.RunO` does); without, compile only (`btesting.CompileSource`).
    A failure names the example's `Pos`.
  - The same test on a fixture under `testdata/examples/` (a spec with a
    passing example, a failing one, a compile-only one) to show that a wrong
    output and a compile error fail: drive it with a `testing.TB` that records
    failures, as `internal/btesting/compile_test.go` does, so the suite stays
    green.
  - Until T7 lands there are no examples in the repository, and
    `TestDocExamples` runs no subtest.

- [ ] **T7 The sample.** Depends on T5 (to check), merged with T6 (to run the
  examples). Design section 9, phase 1. Write documentation that is true:
  read the implementation of each function, and let the examples prove what
  the prose claims. Summaries follow D9.
  - `lib/str/str.stubgen`: the package doc (with a link to `[Str]`);
    `to_upper` (with an example and output); `replace` (a function doc with
    `@param` for each parameter, one example per form, and a note on the
    `Callable` overload saying what the callable receives and returns); `lines`
    (doc, example) and the struct `LinesOptions` with its field
    `max_line_size` documented. The `-1` default of `replace` and `split` is
    derived.
  - `lib/global/global.stubgen`: `range`, with its three overloads (a function
    doc and examples that show each form).
  - `lib/file/file.stubgen`: `read_all`, with `@error error.NotFound` (the
    file does not exist) and `@error error.IO` (any other failure to read it),
    as `core.IOError` classifies them; the `File` overload reads a file that
    is already open and closes it. The type `File`: doc and `@typename File`.
  - `lib/io/io.stubgen`: `to_crlf`, whose default (`#goruntime.GOOS ==
    "windows"`) needs `@default convert` (`true` on Windows, `false`
    elsewhere).
  - `lib/time/time.stubgen`: the type `Time`, with `@typename time`.
  - `docs/topics/errors.md`: a topic on errors, `try` and `catch`, from the
    user's view of `specs/errors.md` section 1 (error types, `throw`, `catch e
    of T`, library error types, faults), with level-2 headings, `b3`
    examples that run, and links to `[error.new]`, `[error.is]`,
    `[file.read_all]` and `[error.NotFound]`; `keywords: [try, catch, throw]`.
    `file.read_all` gets `@see topic:errors#…` to one of its headings.
  - `docs/types/Str.md`: the builtin type `Str` (immutable bytes, indexing,
    concatenation, comparison), linking to `[str]`.
  - The error constants that the topic links to (`error.NotFound`, `error.IO`,
    `error.new`, `error.is`) need not be documented: a link to an
    undocumented entity is valid.
  - `go run ./internal/doc/docgen -lint -o /tmp/x.json` shows no warning for
    the entities above except "no example" on types and constants, and
    `make test` passes with the examples running (after T6 is merged).
  - Docs: `CLAUDE.md`:
    - Under "Common commands": `go run ./internal/doc/docgen -lint -o
      out.json` builds and checks the documentation; `go test ./internal/doc`
      checks it and runs its examples.
    - Under "Builtin library", a short "Documentation" paragraph: a builtin is
      documented by a doc comment on its declaration in the spec (rules in
      `specs/docs.md` section 4); topics are `docs/topics/`, builtin types
      `docs/types/`; the JSON is not committed.
    - In "To add a builtin to `lib/<pkg>`", a step after 1: give it a doc
      comment with a summary and an example.
    - Under "Architecture", one line for `internal/doc`.

## Review

After T7 and T6 are merged, a fresh agent reviews the whole of `internal/doc`
and the sample against `specs/docs.md`: every check of section 8.2 is
implemented and tested, the JSON matches sections 7.2 and 7.3, and the sample's
prose agrees with the code it documents. Findings go to the tech lead; fixes
are tasks of their own.
