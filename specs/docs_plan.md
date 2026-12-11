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
  3. **T5**, after T3 and T4. The tech lead split it in two for its size, run
     one after the other: **T5a** (build and resolve), then **T5b** (warnings,
     `docgen`, the check of the repository).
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
- **Tech lead notes.** A bullet that starts with "Tech lead:" under a task is a
  decision taken while running the plan (a detail the task left open, or a
  correction). It is part of the task's specification, and wins over the text
  above it. "Status and handoff" at the end of this file says what each merged
  task built.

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
	See        []string  // tech lead: added by T3, as Keywords and Deprecated
	Keywords   []string
	Deprecated []*Inline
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
	Start   int         `json:"start,omitempty"` // tech lead: added by T2's review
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
	Entity *Entity // tech lead: the declaration's KindType entity; see T3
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

- [x] **T1 stubgen: doc comments.** Design section 4.1.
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
  - Tech lead: a comment is trailing when the token before it *ends* on its
    line. A backtick string can span lines, so compare with the line of the
    token's last byte, not of its first.

- [x] **T2 `internal/doc`: the model and the Markdown subset.** Design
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
  - Tech lead: the JSON is what the Go types of "The API of `internal/doc`"
    encode to, also where the abridged example of design section 7.2 differs:
    a `Param`'s `type` is a nested `TypeRef` object (`{"type": "Str",
    "nullable": false}`), and exactly the fields listed after the API get
    `omitempty`, no others.
  - Tech lead: every unescaped `[...]` outside code is a link (design D4 and
    the end of section 6). A link target (the `x` of `[x]` and of `[text][x]`)
    must look like an id, `[A-Za-z0-9_][A-Za-z0-9_./:#-]*`; anything else
    (`[see below]`, `[ ]`) is an error whose message says to escape the
    bracket. In `[text](target)` the target must start with `http://` or
    `https://`. A bare URL in the text is plain text, not a link.
  - Tech lead: an underscore inside a word (`max_line_size`) is literal text,
    never emphasis, and a delimiter with no match is literal text. Prose names
    snake case identifiers all the time: test it.
  - Tech lead: what the task does not list as an error is ordinary text (a line
    that starts with `>`, a `---` line after a blank line, two trailing
    spaces). Add no errors of your own.
  - Tech lead: a list item holds blocks (`Items` is `[][]*Block`): its text,
    then whatever is indented to the item's content (a nested list, a fenced
    code block, another paragraph). Parsing the item's lines, with that
    indentation removed, as blocks gives this.

- [x] **T3 `internal/doc`: specs.** Depends on T1 and T2. Design sections 4.1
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
  - Tech lead: `Doc` is the body, without the summary. Parse the prose before
    the tags with `ParseMarkdown`; its first block must be a paragraph, whose
    `PlainText` is the summary, and the blocks after it are `Doc`. A comment
    with no prose (tags only) has no summary: an error. A note keeps all its
    blocks.
  - Tech lead: a line inside a fenced code block never starts the tags (an
    example may have a line that begins with `@`): test it. Blank lines
    between tags are allowed.
  - Tech lead: `@default NAME` on the function doc applies to every overload
    that has a parameter NAME whose default cannot be derived, and is an error
    when there is none. On a note it applies to that overload only, and wins
    over the function's.
  - Tech lead: `SpecType` has one more field than the first version of the
    API, `Entity`. Build a `KindType` entity (id `<pkgID>.<Name>`, with its
    doc and tags) for *every* `type` declaration and put it in
    `SpecType.Entity`; append it to `Spec.Entities` only when `GoPkg == ""`,
    as above. Without it a type whose Go type is outside `lib`
    (`error.ErrorType`), which T5a makes an entity, could not be documented.
  - Tech lead: T4 runs in parallel and adds files to this package. Start the
    name of every unexported package-level identifier you add with `spec`,
    `comment` or `tag`, so that the two cannot clash.

- [x] **T4 `internal/doc`: doc files.** Depends on T2. Design sections 5.2 and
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
  - Tech lead: `keywords` and `related` are kept as written (T5a resolves
    them). A file with no front matter, or one that is not closed, is an
    error. An error of the YAML decoder carries the line of the file too.
  - Tech lead: T3 runs in parallel and adds files to this package. Start the
    name of every unexported package-level identifier you add with `docfile`
    or `frontMatter`, so that the two cannot clash.
  - Tech lead: a heading of a topic whose anchor is empty (a title with no
    letter or digit, like ``## `+` ``) is an error too: nothing could link to
    it.

- **T5 `internal/doc`: build, resolve, check; `docgen`.** Depends on T3 and
  T4. Design sections 4.4, 7.1, 8.1 and 8.2. Split by the tech lead into T5a
  and T5b, which together are the T5 of the first version of this plan; T5b
  also takes the doc of `io.to_crlf` from T7 (see there).

- [x] **T5a `internal/doc`: build and resolve.** Depends on T3 and T4. Design
  sections 4.4, 7.1, 7.2, 8.1 and the errors of 8.2.
  - `build.go` (more files named `build_*.go` if it grows): `Build(root)`:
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
    - Sort packages and entities by id, topics by section, order, title. Set
      `Schema`.
  - `Examples()`: every `b3` code block of the model (package, entity and
    overload-note docs, topic and type docs), in the order above, with the id
    it belongs to.
  - Tests in `internal/doc`, `build_test.go`: fixture repositories under
    `testdata/build/<case>/` (`lib/...` with specs, `docs/...`): type owners
    (a type re-declared in `global`, a Go type outside `lib` in two packages),
    type ids in signatures, each resolution form and each resolution error,
    `@error` with a non-error type, a stray `.md`, duplicate topic ids and
    keywords, `TakenBy`, `Members`, ordering, and `Examples()`.
  - Tech lead: a type's owner is found by its Go type, as the design says, not
    by its stubgen name: `GoPkg` `.../lib/<p>` with `GoName` `G` refers to the
    `type` declaration of `<p>` that is its own (`GoPkg == ""`) and has
    `GoName == G`, and the id is `<p>.<that declaration's Name>`. The `*` of a
    declaration plays no part.
  - Tech lead: the entity of a `type` that the declaring package owns but
    whose Go type is outside `lib` is its `SpecType.Entity` (T3 parsed its doc
    there): add it to the entities. A doc comment on a `type` declaration
    that only refers to another package's type is an error ("documented where
    it is owned"), at the declaration.
  - Tech lead: `Members` leaves out the `KindField` entities: a struct lists
    its fields in `Fields`.
  - Tech lead: the JSON has no `null` where a list is expected. `Build`
    returns `Packages`, `Entities` and `Topics` non-nil, and makes every nil
    slice of a field without `omitempty` (`doc`, `members`, `params`,
    `returns`, `headings`, `related`, ...) an empty one.
  - Tech lead: `Build` returns its diagnostics sorted by file, then line.
  - Tech lead: resolution order is the order of the bullet above: the exact
    id first (so `[list]` is the package, and the builtin is `[global.list]`
    if both exist). A `#anchor` is allowed on a topic only, with or without
    `topic:`.
  - Tech lead: `Package` has `See`, `Keywords` and `Deprecated` since T3.
    Resolve `Package.See` and the inlines of `Package.Deprecated` as an
    entity's.
  - Tech lead: the loaders return a value even when they report errors. Keep
    it in the model unless it has no id, so that one mistake does not cause
    other errors (a link to a topic whose front matter has a typo): the JSON
    is never written when there is an error.
  - Tech lead: drop duplicate diagnostics (same file, line, severity and
    message). T3 clones the text of a function-level `@param` or `@return`
    for each overload, so a link in it that does not resolve is met once per
    overload.
  - Tech lead: `Build` on this repository reports two errors until T5b fixes
    them, one for each overload of `io.to_crlf` (`lib/io/io.stubgen:13` and
    `:14`): a default that cannot be derived and no `@default`.
    Run `Build` on the repository root once, with a throwaway program or test
    that you do not commit, and list in your report every error it gives. Do
    not commit a test that builds the repository: that is T5b's.

- [x] **T5b `internal/doc`: warnings, `docgen`, the check of the repository.**
  Depends on T5a. Design sections 8.1 (step 7), 8.2 (warnings) and 8.3.
  - `lint.go`: the warnings of section 8.2, which `Build` adds to its
    diagnostics: an entity or package without a doc; a function with two or
    more parameters (counted over its overloads) and a parameter without a
    doc; a summary over 100 characters; a documented function with no `b3`
    example; a topic that no `ref`, `See` or `Related` points to.
  - `internal/doc/docgen/main.go`: flags `-root` (default `.`), `-o` (default
    standard output), `-lint` (also print warnings), `-check` (do not write).
    Prints errors (and warnings with `-lint`) as `Diag.String()` to standard
    error, one per line; exits 1 if there is an error, without writing.
    Writes the JSON with `json.MarshalIndent` and two spaces, and a final
    newline.
  - `lib/io/io.stubgen`: the doc comment of `to_crlf` (moved here from T7,
    because `TestDocsCheck` cannot pass without it): its default
    (`#goruntime.GOOS == "windows"`) needs `@default convert` (`true` on
    Windows, `false` elsewhere). Write documentation that is true, as T7
    says: read the implementation in `lib/io`, give it a summary (D9), a
    `@param` for each parameter, and a `b3` example with its output that
    passes `convert` explicitly, so that it prints the same on every system.
    `go generate ./lib/io/` must leave `io.stubgen.go` unchanged.
  - Tests in `internal/doc`:
    - `lint_test.go`: each warning, on fixtures under `testdata/build/`.
    - `repo_test.go`: `TestDocsCheck` runs `Build("../..")` and fails on any
      error, listing them. (Warnings are expected: almost nothing is
      documented yet.)
    - `docgen`: one test that runs `main`'s logic on a fixture and checks the
      exit status and that the output decodes into `Docs`.
  - Check by hand: `go run ./internal/doc/docgen -lint -o /dev/null` from the
    repository root prints only warnings, one per undocumented entity, and
    exits 0. Report how many warnings, and whether any looks wrong.
  - Tech lead: an undocumented entity gets one warning, the missing doc. The
    warnings about parameters and about the example are for documented
    functions only. "Two or more parameters" counts the distinct parameter
    names over the overloads. A summary's length is counted in characters
    (runes), not bytes. An example in an overload's note counts as the
    function's.

- [x] **T6 `internal/doc`: run the examples.** Depends on T5. Design section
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
  - Tech lead: that is no longer so. T5b documented `io.to_crlf`, whose
    example `TestDocExamples` runs.
  - Tech lead: `btesting.Run` and `RunO` take a `*testing.T`. Widen them to
    `testing.TB` if the recording `testing.TB` needs it: their callers do not
    change.

- [x] **T7 The sample.** Depends on T5 (to check), merged with T6 (to run the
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
  - `lib/io/io.stubgen`: `to_crlf` is documented by T5b, not here (the tech
    lead moved it: the repository does not pass `TestDocsCheck` without its
    `@default`). Leave it as T5b wrote it.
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
  - Tech lead: a link resolves only to something that exists. Of the builtin
    value types only `Str` has a page after this task, so `[Str]` is a link
    and `[Int]`, `[List]`, ... are errors: write those as code (`` `Int` ``).
  - Tech lead: what the system checks, beyond the first version of this plan
    (design sections 4.3, 5.2, 6 and 8.2 have it all): a tag starts right
    after the `// `; a code block's language is `b3`, `output`, `sh` or
    `text`; a `|` inside a table cell is written `\|`; a front matter value
    that starts with `!` is quoted; every unescaped bracket in prose is a
    link.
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

## Fix round

A fresh agent reviewed `comment.go`, `spec.go`, `docfile.go` and `build*.go`
after T5a, as one had reviewed T2. These are its findings that are fixed before
T6 and T7, with the bug that T5a's junior found (F1). Three groups, which touch
different files and run in parallel.

Group A, `comment.go` (with `comment_test.go`, `spec_test.go`, and a helper in
`markdown_block.go` if F1 needs one):

- [x] **F1 The tags start by the block structure.** `commentTagStart` scans
  for fences line by line, and does not see what the Markdown parser sees. A
  doc comment with a list item whose fence opens on the marker line
  (``- ```b3``), then `@see Str` after a blank line: the closing fence opens a
  phantom fence, `See` stays empty, and the body gets a paragraph `@see Str`,
  with no diagnostic. The rule: the tags start at the first line that begins
  with `@` and is not inside a fenced code block, as the block parser sees the
  lines before it. A fence inside a list item ends with the item at the
  latest, so a line in the first column is never inside it; only a fence at
  the top level that is still open holds such a line.
- [x] **F2 A misplaced tag is an error.** A comment written with two spaces
  after `//` has every tag one column to the right, and they all become prose
  without a word (`//  @param a the a.`). A line of the prose that is outside
  a code block and whose first characters, after white space, are `@` and the
  name of a tag (`@param`, `@see`, ...) is an error: a tag starts right after
  the `// `. Design 8.2: "an unknown or misplaced tag".
- [x] **F8a Tests that were missing:** a line indented by one space after a
  tag is prose after the tags (the continuation needs two); `@param x`,
  `@deprecated` and `@typename` given twice.

Group B, `docfile.go` (with `docfile_test.go`):

- [x] **F3 The values of a front matter are checked strictly.** Today
  `keywords: [!info, !param, flag]` gives `["", "", "flag"]` (a `!` starts a
  YAML tag), `order: 1.5` gives 1, `order: 010` gives 8, `keywords: [null, ~,
  none]` gives `["none"]`, and `summary: !info declares ...` loses its first
  word, all without a diagnostic. `!info`, `!param` and `!flag` are words that
  a topic will want as keywords. The rule: a value of `id`, `name`, `title`,
  `summary`, `section`, and each element of `keywords` and `related`, is a
  scalar that YAML reads as a string, a number or a boolean, kept as its text
  as written; a null, an empty value, a value with a tag (`!info`) and a list
  or a map where a string goes are errors, at the line of the value, and the
  message says to quote it. `order` is an integer written in decimal (`-3`,
  `0`, `30`): anything else is an error. `keywords` and `related` are lists.
  Decoding the front matter into a `yaml.Node` and walking its pairs gives
  the line of every key and value, also of one with no value (`title:` on line
  3 is reported at line 1 today), and the unknown and the repeated keys.
- [x] **F4 A page keeps its id when its front matter is wrong.** The id of a
  topic and the name of a type must be the file name, so when the front
  matter does not give one (it does not decode, or the key is missing) the
  loader takes it from the file name. The page then stays in the model, and
  a link to it resolves instead of being one more error.

Group C, `build*.go` (with `build_test.go`, `testdata/build`), and one spec:

- [x] **F5 A type page is for a builtin value type.** `docs/types/File.md`
  with `name: File` gives an entity `File` of kind `builtin_type`, with no
  diagnostic. The name of a type page must be one of the builtin value types
  (the ones of design C2 and `Any`: `Any`, `Bool`, `Callable`, `Float`, `Int`,
  `Iter`, `List`, `Map`, `Reader`, `Regex`, `Str`, `Writer`, `nil`); any other
  is an error at the first line of the file.
- [x] **F6 An id is of one thing.** Two packages with one id (two `.stubgen`
  files in one directory), and two entities with one id (`type X *X` and
  `const X Int = ...` in one spec) are errors, at the second one. Today the
  model holds both and a link finds one of them.
- [x] **F7 `lib/path/filepath/filepath.stubgen` declares `from_slash` twice**
  (line 9, `from_slash(p Str) Str`, and line 16, `from_slash(path Str) Str`).
  The generator reaches only the first (there is no `from_slash1`), so the
  model shows two overloads of a function that has one. Delete line 16.
  `go generate ./lib/path/filepath/` must leave `filepath.stubgen.go`
  unchanged, and `lib/testdata/exports.golden` does not change.
- [x] **F8c Tests that were missing** (each mutation passes the suite today):
  the order of resolution (a topic whose id is also the name of a builtin, and
  one whose id is also a package: `[name]` is the builtin, and the package);
  the owner of a type found by its Go type when its stubgen name differs
  (`type File *fileHandle` in one package, `type F *".../lib/<p>".fileHandle`
  in another); the doc comment on the declaration that does not own a Go type
  outside `lib` (two packages declare it); an `@error` that names a constant
  of type `error.ErrorType` of a package that is not `error`.

Not fixed, and recorded in the design instead: a default of `nil` is derived
also for a parameter that is not nullable (design 4.4).

## Review

After T7 and T6 are merged, a fresh agent reviews the whole of `internal/doc`
and the sample against `specs/docs.md`: every check of section 8.2 is
implemented and tested, the JSON matches sections 7.2 and 7.3, and the sample's
prose agrees with the code it documents. Findings go to the tech lead; fixes
are tasks of their own.

### Findings

The review ran on the finished branch. Its answers: every check of section 8.2
is implemented, and each fails a test when it is removed as a whole (M1 and M3
are the holes); the JSON matches sections 7.1 and 7.2, and differs from 7.3 in
H1 and M2; the sample's prose agrees with the code except H2, H3, L1 and L2.
Fix round 2 fixed H2, H3, M1 and M3. H1 and M2 are fixed on the branch of R1,
which is not merged yet ("Status and handoff" says what it waits for). The low
findings are not fixed: each is a task of its own, or a decision for the
design.

- [ ] **H1 The JSON omits keys of blocks and inlines that section 7.3 gives
  without a `?`.** `{"t":"ref","id":"p.f"}` has no `c`, a bullet list no
  `ordered`, a table with no row no `rows`, an empty code block no `text`, a
  heading with an empty anchor no `anchor`. The `omitempty` tags are the ones
  of "The API of `internal/doc`" above, and `markdown_test.go` pins the
  shapes: the design and this plan disagree, and one of them has to change.
- [x] **H2 `str.lines`: a `\r` that ends the input is dropped.** The doc says
  "A line ends with `\n` or `\r\n`, and the ending is not part of it";
  `str.lines("a\r")` gives a line of 1 byte (`bufio.ScanLines`).
- [x] **H3 `time.Time`: "Any other use of an operator on a time is a fault"**
  is false for `not`, `and` and `or`, which take a time without a fault.
- [x] **M1 A tag indented by two spaces or more after another tag becomes the
  text of that tag**, with no diagnostic (`comment.go`, the continuation
  rule): `@param a the a.` followed by `  @param b the b.` documents `a` with
  both lines, and `b` with nothing. Section 8.2 makes a tag that does not
  start its line an error; the check covers the prose before the tags only.
- [ ] **M2 A numbered list that starts at 0 loses its start**: `omitempty`
  drops `"start": 0`, so it reads as a list that starts at 1.
- [x] **M3 Sub-cases of section 8.2 that no test would miss if they were
  removed:** 22 of the 30 pairs of a tag and an entity that cannot have it; an
  unknown type of a constant and of a field; the `related` of a type page; a
  link in the header of a table; a front matter key that is a list or a map.
- [ ] **L1 `docs/topics/errors.md`**: the message of an error with neither a
  description nor a detail is `<no message>`, which the page does not say.
- [ ] **L2 `file.read_all`**: a path under a regular file (`ENOTDIR`) is an
  `error.IO`, not the `error.NotFound` of "A file that does not exist".
- [ ] **L3 Front matter**: a YAML comment and an anchor still change a value
  without a diagnostic (`title: Faults #2 and more` is `Faults`, `keywords:
  [&and b]` is `["b"]`).
- [ ] **L4 Two topics cannot share any keyword**, though section 5.2 states
  the rule for the keywords of the language, and O3 calls keywords search
  aliases.
- [ ] **L5 `docs/topics/x.MD` and `y.markdown` are skipped** without a
  diagnostic; section 5.1 says that nothing else goes under `docs/`.
- [ ] **L6 Design 7.1** says that the spec's `package "json"` gives only the
  last element; the specs say `package "encoding/json"`, and `docgen` never
  reads that name (`package "strings"` in `lib/str` builds as `str`).

Left open by the tech lead, for the design (they are recorded where they
apply, and are not findings of the review):

- A default of `nil` is shown for 12 overloads whose parameter rejects `nil`
  (design 4.4 now says what it means).
- A builtin value type without a page has no entity: `[Int]` is an error, and
  the type ids of the signatures (`Int`, `List`, ...) name nothing until their
  pages are written.
- A link in a summary is not kept, so it is not checked.
- `global.Iterator` is an entity of the builtins, next to the builtin value
  type `Iter`, because `global.stubgen` declares it for `next`.
- stubgen accepts a function declared twice with the same parameter types, and
  reaches only the first (`from_slash` was one). `str.trim_suffix` names its
  second parameter `prefix`.
- Nothing ignores the `out.json` that the command of `CLAUDE.md` writes: the
  repository has no `.gitignore`.

## Fix round 2

The high and medium findings of the review (H1 to H3, M1 to M3), as four
tasks. They touch different files and run in parallel; every rule of "How to
run this" holds. The low findings (L1 to L6) and the questions left open stay
where they are.

- **R1 and the design.** H1 is decided for the design: section 7.3 is the
  contract, so the code changes and 7.3 does not, except for the sentence that
  R1 adds. A front end switches on `t` and reads the keys of that `t` without
  checking that they are there.

Files: R1 `model.go`, `markdown*.go`, `markdown_test.go`, `docgen` and its
test, `specs/docs.md` 7.3. R2 `comment.go`, `comment_test.go`. R3 only new
test files (`*_gaps_test.go`) and new fixture directories under
`testdata/build/`. R4 `lib/str/str.stubgen`, `lib/time/time.stubgen`.

- [ ] **R1 Blocks and inlines are encoded as section 7.3 shows them (H1,
  M2).**
  - `Block` and `Inline` get a `MarshalJSON` that writes exactly the keys of
    their `t`, in the order of 7.3, and no other key:
    - `p`: `t`, `c`.
    - `h`: `t`, `level`, `anchor`, `c`.
    - `code`: `t`, `lang`, `text`, and `output` only when `Output` is not nil.
    - `list`: `t`, `ordered`, `start` only as described below, `items`.
    - `table`: `t`, `head`, `rows`.
    - inline `text` and `code`: `t`, `s`.
    - `em` and `strong`: `t`, `c`.
    - `ref`: `t`, `id`, `c`.
    - `url`: `t`, `href`, `c`.
  - A key that 7.3 gives without `?` is always written, also when it is empty:
    `""`, `false`, `0`, and `[]` for a list, never `null`. So a `[id]` link
    has `"c": []`, a bullet list `"ordered": false`, a table with no row
    `"rows": []`, an empty code block `"text": ""`.
  - M2: `Block.Start` becomes the number of the first item of every ordered
    list (1 for a list written `1.`, 0 for one written `0.`), and stays 0 for a
    bullet list. `start` is written for an ordered list whose `Start` is not 1,
    so a list that starts at 0 has `"start": 0`. Update the comment on `Block`
    in `model.go`, and every place in `markdown*.go` that sets or reads
    `Start`.
  - Decoding the JSON back into `Docs` is not required to give the same
    values (`docgen`'s test only checks that the output decodes); it must
    still decode without error. Keep the struct tags for that.
  - An unknown `t` is a bug of the package: `MarshalJSON` returns an error.
  - Tests (`markdown_test.go`): replace the shapes it pins today with the ones
    above. One JSON test per kind of block and of inline, each with its empty
    case (`[id]`, a bullet list, a table with only a header, an empty code
    block, a code block with and without output), a list that starts at 0, one
    that starts at 1 and one at 3.
  - `specs/docs.md` 7.3: after the grammar, one sentence: every key shown
    without `?` is always written, as `""`, `false`, `0` or `[]` when it is
    empty.
  - Tech lead: `MarshalJSON` has a value receiver on both types, so that a
    `Block` and a `*Block` encode alike. Each kind is a local struct with the
    keys of its `t`, encoded by `encoding/json`. A nil list is `[]` at every
    depth (an item, a row, a cell), and the value that is encoded is not
    changed. `start` is written only when `Ordered` is true and `Start` is
    not 1.
  - Tech lead: the file list above lacks `spec_test.go`. Line 178
    (`TestLoadSpecPackage`) pins the `deprecated` of a package, which has a
    `[str]` link, as `{"t":"ref","id":"str"}`; with R1 it is
    `{"t":"ref","id":"str","c":[]}`. It is the only shape of a block or an
    inline that a test outside `markdown_test.go` pins. R1 is not merged
    until that line is changed: see "Status and handoff".

- [x] **R2 A tag indented inside the tags is an error (M1).** In the tags of a
  doc comment, a line that continues a tag (indented by two spaces or more)
  and whose first characters, after white space, are `@` and the name of a
  tag (`@param`, `@return`, `@default`, `@error`, `@see`, `@keywords`,
  `@deprecated`, `@typename`) is an error at its line, with the message of the
  misplaced tag before the tags (F2): a tag starts right after the `// `. The
  line is then not added to the text of the tag before it. A continuation line
  that starts with `@` and a word that is not a tag name stays text. Inside a
  fenced block nothing changes.
  - Tests (`comment_test.go`): `@param a the a.` followed by `  @param b the
    b.` is an error at the second line, and `a`'s doc is only `the a.`; the
    same with every tag name; `  @foo bar` after a tag is text of that tag;
    the line of the diagnostic in a comment that does not start on line 1.
  - Update the comment of `commentParse`.
  - Tech lead: the line that is reported is skipped and nothing else changes.
    The tag before it is still the one that the following indented lines
    continue, so one mistake gives one diagnostic. "Inside a fenced block" is
    a line that `commentCodeLines` marks as code: it is not checked, in the
    tags as in the prose. Design 4.3 now states the rule for both places.

- [x] **R3 Tests for the sub-cases of section 8.2 that no test covers
  (M3).** Each new test must fail when the check it covers is removed: for
  each one, delete or disable the check, see the test fail, and restore it
  (do not commit the mutation). Put them in new files so that R1 and R2 do
  not conflict: `spec_gaps_test.go`, `docfile_gaps_test.go`,
  `build_gaps_test.go`, with fixtures in new directories under
  `testdata/build/`.
  - Every pair of a tag and an entity that cannot have it (section 4.3 and
    `tagAllowed` in `comment.go`), as one table-driven test: each tag on a
    package, a function, a note of a later overload, a constant, a type, a
    struct and a field, with the expected error or none. The review counted 22
    of the 30 forbidden pairs untested; the table covers all of them and the
    allowed ones too.
  - An unknown type as the type of a constant, and of a struct field: an error
    at the declaration's line.
  - The `related` of a type page (`docs/types/*.md`) that resolves to nothing:
    an error. And one that resolves, which lands in the entity's `See`.
  - A link in the header of a table that resolves to nothing: an error at the
    table's line.
  - A front matter key whose value is a list or a map where a string goes
    (`title: [a, b]`, `summary: {a: b}`), and a scalar where a list goes
    (`keywords: try`): an error at the line of the value.
  - If a test shows that a check does not do what section 8.2 says, stop and
    report it rather than changing the check.
  - Tech lead: no check disagreed with section 8.2. M3's "front matter key
    that is a list or a map" was the key itself (`[a, b]: c`), which no test
    reached; `TestLoadTopicFrontMatterValues` already failed without the
    checks of the three values that this task lists. The new test covers the
    values and the key. The error for the `related` of a type page is at line
    1 of the page, as it is for a topic.

- [x] **R4 The sample says what the code does (H2, H3).** As in T7: read the
  implementation, and let an example prove each claim.
  - `lib/str/str.stubgen`, the doc of `lines`: a `\r` that ends the input is
    dropped as well (`bufio.ScanLines` in `lines0`, `lib/str/str.go`).
    Rewrite the sentence on line endings so that it is true, and add the case
    of `"a\r"` to an example with its `output`. Do not change `lines0`.
  - `lib/time/time.stubgen`, the doc of `Time`: "Any other use of an operator
    on a time is a fault" is false for `not`, `and` and `or`. Find in
    `internal/vm` which operators a time takes (the binary operators of the
    `Time` value and the VM's truth test), and say it as it is: which
    operators are a fault on a time, and how a time behaves in a condition.
    Show the condition case in an example.
  - `go generate ./lib/str/ ./lib/time/` leaves both `*.stubgen.go`
    unchanged, and `TestDocExamples` runs the new examples.
  - Tech lead: `%` is not an operator of the language (`mod` is a builtin),
    and a `+` in front of a value is dropped by the compiler, so the doc of
    `Time` lists neither. A fault ends the program and no clause catches it,
    so no example can show one: the junior and the tech lead ran each claim
    about a fault by hand, and the example shows the condition only.

## Status and handoff

The tech lead keeps this section: what each merged task built that later tasks
use, and what turned out different from the plan.

- **T1** (merged). `parser.Parse` of `internal/stub/parser2` attaches the doc
  comments. `ast.Unit`, `ConstDecl`, `TypeDecl`, `StructDecl`, `StructField`
  and `FuncDecl` have `Doc *ast.Doc` and `Pos token.Pos` (`internal/token`:
  `Filename`, `Line`, `Col`); `ImportDecl` has `Pos` only. `Doc` is nil when
  there is no doc comment. `Doc.Text` is the comment lines without `//`, one
  following space and the `\r` of a CRLF file, joined with `\n`, so line `i`
  of `Text` (from 0) is line `Doc.Pos.Line + i` of the file. A comment
  documents one declaration: before a struct written on one line
  (`struct S { a Int }`) it is the struct's, not also its first field's.
- **T2** (merged, then reviewed by a fresh agent and fixed). `internal/doc`
  has the model (`model.go`), `Diag` (`diag.go`) and the Markdown subset
  (`markdown*.go`). For the tasks that use it:
  - `ParseMarkdown(src, at, minHeading)` and `ParseInlines(src, at)` never
    return a nil slice, and report every problem as a `Diag` with the line of
    the file: `at.Line` is the line of the first line of `src`. The tree that
    comes with an error is well formed, but not meant to be used.
  - `ParseInlines` trims each line of its input, so the continuation lines of
    a tag can be passed with their indentation.
  - The values of `Block.T` and `Inline.T` are the unexported constants of
    `model.go` (`blockPara`, `blockHeading`, `blockCode`, `blockList`,
    `blockTable`; `inlineText`, `inlineCode`, `inlineEm`, `inlineStrong`,
    `inlineRef`, `inlineURL`): use them, not string literals.
  - A code block's `Lang` is `b3`, `sh` or `text` (an `output` block is folded
    into the `Output` of the `b3` block before it, also inside a list item),
    and its `Text` has no final newline. Blocks nest: the items of a list
    hold blocks.
  - A `ref` inline holds its target as written in `ID`; `C` is empty for
    `[id]`. `PlainText` of it is then the id.
  - `Block` has one field more than the first version of the API: `Start`,
    the number of the first item of an ordered list when it is not 1.
  - The unexported package-level identifiers of the parser start with `md`.
  - Known limits, left alone: a tab inside a list item's indentation can be
    reported as an indented code block; pathological input (tens of thousands
    of `[` or of emphasis pairs in one paragraph) takes seconds.
- **T4** (merged). `LoadTopic(file, src)` and `LoadType(file, src)`, in
  `docfile.go`. For the tasks that use them:
  - Both always return a value, filled as far as the file could be read, and
    diagnostics sorted by line. What comes with an error is not meant to be
    used.
  - `Topic.ID` is `topic:<id>`. `Keywords` and `Related` (the `See` of a
    type) are as written, and nil when the key is absent; `Headings` and
    `Doc` are never nil. `Source.Line` is 1.
  - `Summary` is the plain text of the front matter's `summary`, which is
    parsed as inline text of the subset and must end in a period. A link in a
    summary is not kept, so nothing checks that it resolves; the same holds
    for the summary of a doc comment.
  - `Headings` lists the headings of the body in the order of the text, also
    the ones inside list items. An empty anchor and a repeated one are errors,
    in topics only: a type page has no `Headings`.
  - Known limit: `yaml.v3` reports some syntax errors of the front matter one
    line early.
- **T3** (merged). `LoadSpec(file, pkgID, src)`, in `spec.go`, with
  `comment.go` for the doc comments. For the tasks that use it:
  - It always returns a non-nil `Spec`, and diagnostics sorted by line. A spec
    that does not parse gives a `Spec` with no entity and a `Package` that is
    only its id and its file.
  - `Spec.Entities` is in the order of the declarations: a struct is followed
    by its fields, and a function is one entity, at the place of its first
    overload. A field's `Name` is its own name (`read`) and its id is
    `<pkg>.<Struct>.<field>`.
  - Names are as written, for T5a to resolve: every `TypeRef.Type`
    (parameters, returns, the type of a constant and of a field), `See` of an
    entity and of a package, `ErrorDoc.Type`, and the `ID` of every `ref`
    inline.
  - `Package` has three fields more than the first version of the API: `See`,
    `Keywords` and `Deprecated`. A package doc can carry `@see`, `@keywords`
    and `@deprecated`, as the design's "any" says.
  - `SpecType.Entity` is set for every `type` declaration, and is in
    `Spec.Entities` only when `GoPkg == ""`. Its `Documented` says whether the
    declaration has a doc comment.
  - `Doc` (entity, package), `Overload.Params`, `Overload.Returns` and
    `Package.Members` are never nil. The optional ones (`Note`, `Return`, a
    parameter's `Doc`, `See`, ...) are nil when absent.
  - The inlines of a function-level `@param` or `@return` are cloned for each
    overload they apply to.
  - A default that cannot be derived and has no `@default` is one error per
    overload, at the line of the parameter.
  - `Summary` is the plain text of the first paragraph, and `Doc` the blocks
    after it. A note (`Overload.Note`) keeps all its blocks.
- **T5a** (merged). `Build(root)`, `Example` and `(*Docs).Examples()`, in
  `build.go`, with `build_types.go` (the owner of each type, the ids of the
  types of the signatures) and `build_resolve.go` (links, `@see`, `related`,
  `@error`). For the tasks that use them:
  - `Build` reads through `os.DirFS(root)`, so every `Source.File` is relative
    to the root, with `/`. It never returns nil, and its diagnostics are
    sorted by file and then line, without duplicates.
  - The place for the warnings of T5b is `buildRun.Run` in `build.go`, after
    `checkTopics` and before `buildNoNils`; `r.add` takes diagnostics.
    `buildAllProse`, `buildEachBlock`, `buildEachInline` and
    `buildEachInlineOfBlocks` (`build_resolve.go`) walk the prose of the
    model, and `buildIndex` finds what an id is.
  - `Examples()` lists the `b3` blocks of the packages, then of the entities
    (a function's doc, then the notes of its overloads; the builtin types are
    entities), then of the topics. `Where` is the id (the function's, for a
    note) and `Pos` the line of the opening fence.
  - The fixtures are `testdata/build/ok` (a valid repository) and
    `testdata/build/errors` (one case of each error).
  - On this repository `Build` finds 23 packages and 222 entities (179
    functions, 12 constants, 9 types, 6 structs, 16 fields), no topic, and the
    two errors of `io.to_crlf` that T5b fixes.
  - Known bug, to fix before T7: `commentTagStart` (`comment.go`, T3) does not
    see the block structure. When a list item of a doc comment holds a fenced
    block whose opening fence it does not recognize, the closing fence opens a
    phantom one, and the tags that follow become prose without a diagnostic.
- **T5b** (merged). `lint.go` (the warnings), the command
  `internal/doc/docgen`, `TestDocsCheck` (`repo_test.go`), and the doc comment
  of `io.to_crlf` in `lib/io/io.stubgen`, which is the model of a documented
  function for T7. For the tasks that follow:
  - `Build` returns the warnings only when there is no error. A test that
    wants the errors of a fixture filters with `buildErrorsOf`
    (`build_test.go`).
  - The check by hand, `go run ./internal/doc/docgen -lint -o /dev/null`, on
    this repository: exit 0, no error, 244 warnings, all "has no doc comment"
    (178 functions, 23 packages, 16 fields, 12 constants, 9 types, 6 structs).
  - The warning about a missing example is for functions only. A type or a
    constant never gets it, so the sample of T7 has no warning at all.
  - `docgen` exits 1 when there is an error, and then writes nothing; 2 for a
    bad command line.
- **Fix round** (merged, groups A, B and C). After it:
  - The tags of a doc comment are found by the block structure, and a tag
    that does not start right after the `// ` is an error.
  - The front matter is read from its YAML nodes, value by value (design
    5.2). A page always has an id: the name of its file when the front matter
    gives none.
  - `Build` also reports a page of `docs/types` that is not for a builtin
    value type, and two packages or two entities with one id.
  - `lib/path/filepath/filepath.stubgen` no longer declares `from_slash`
    twice. The generated file did not change.
  - The known bug of the T5a entry (the phantom fence) is fixed.
- **T6** (merged). `TestDocExamples` (`examples_test.go`) runs every example
  of the repository: one subtest for each, named `<Where>/<N>` with N counted
  from 0 among the examples of that `Where` (`go test ./internal/doc -run
  '^TestDocExamples$/str.replace/1'`). An example with an `output` block goes
  through `btesting.RunO`, one without through `btesting.CompileSource`. A
  failure starts with the file and the line of the example's opening fence,
  relative to the root of the repository. `btesting.Run` and `RunO` take a
  `testing.TB`.
- **T7** (merged). The sample: doc comments in `lib/str/str.stubgen` (the
  package, `to_upper`, `replace`, `lines`, `LinesOptions` and its field),
  `lib/global/global.stubgen` (`range`), `lib/file/file.stubgen` (`File`,
  `read_all`) and `lib/time/time.stubgen` (`Time`); `docs/topics/errors.md`;
  `docs/types/Str.md`; and the four additions to `CLAUDE.md`. With T6 merged,
  `make test` runs its examples: 29 in the repository, 28 of them with an
  `output` block, all passing in both passes. `go run ./internal/doc/docgen
  -lint -o /dev/null` exits 0 with no error and 234 warnings, all "has no doc
  comment".
- **Every task of the plan is merged.** What is left is the review below, whose
  findings are not fixed here.
- **Fix round 2** (R2, R3 and R4 merged; R1 is not yet). After it:
  - R1 is implemented on the branch `task/r1-json-shapes` (two commits: the
    code with its tests, then the sentence of design 7.3) and is **not
    merged**. One test is red on it: `TestLoadSpecPackage`, at the line of
    `spec_test.go` that the tech lead's note under R1 gives. That file was
    outside the files the junior was given; the permission system denied its
    edit of it, and the junior asked the tech lead to make the edit instead.
    An action that was denied is the user's to allow, so the tech lead did not
    make it. What is left once the user allows it: change that one expectation
    on the branch, merge the branch (a trial merge on top of R2 to R4 was
    clean, and that test was the only failure of `internal/doc`), run
    `make test`, and mark R1, H1 and M2.
    - The tech lead read the diff line by line, and checked with a script the
      JSON that `docgen` writes from the branch, for this repository and for
      the fixture `ok`: every block and inline has exactly the keys of 7.3, in
      its order, and nothing is `null`.
    - For the tasks that follow, once it is merged: `Block.Start` is the
      number of the first item of every ordered list, and 0 for a bullet list;
      the struct tags of `Block` and `Inline` are for decoding only; a nil
      pointer in a list of blocks or inlines still encodes as `null` (the
      parser makes none); `Schema` stays 1.
  - No fresh agent reviewed the tasks of this round: the tech lead read each
    diff line by line, ran the mutations of R3 again and the claims of R4 by
    hand. Seen once while testing the trial merge, and not part of this
    round: `TestConnectionLostWhileStopped` (`internal/debugger/dapserver`)
    failed with "close of closed channel" in its connection-lost hook, which
    closes a channel each time it runs; it passed 600 runs on its own.
  - R4: the doc of `str.lines` counts a `\r` that ends the input among the
    line endings, and the doc of `time.Time` says which operators are a fault
    on a time and that a time is true in a condition, with a second example
    (`time.Time/1`). `TestDocExamples` now runs 30 examples, all passing in
    both passes, and `docgen -lint` still exits 0 with 234 warnings, all "has
    no doc comment". Not changed, and still true as far as it goes: the doc of
    `max_line_size` says that the `\r` of a `\r\n` counts toward the limit; a
    `\r` that ends the input counts too.
  - R3: `TestSpecGapsTagsOnKinds` (`spec_gaps_test.go`: the 56 pairs of a tag
    and a kind of doc comment, one subtest each, such as `param/const`),
    `TestDocfileGapsFrontMatterShapes` (`docfile_gaps_test.go`) and
    `TestBuildGaps` (`build_gaps_test.go`, on the fixture
    `testdata/build/gaps`: four errors, each in a file of its own). The junior
    and then the tech lead removed each check in turn and saw its test fail:
    with `tagAllowed` always true the 30 forbidden pairs fail, with it always
    false the 26 allowed ones. The helpers of these files start with `gaps`.
  - R2: a line that continues a tag and begins, after white space, with `@`
    and the name of a tag is an error, "the tag @x is misplaced", and is left
    out of the text of the tag. `commentMisplaced` (`comment.go`) holds the
    rule and the message, for the prose and for the tags. A tag whose only
    text was on such a line is then also reported as malformed (`@return`
    followed by `  @see Str`).
