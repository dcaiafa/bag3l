# Tasks: the documentation on the command line

The design is `specs/doc_cli.md`; section numbers, R-numbers and D-numbers
below refer to it. `specs/docs.md` is the design of what it builds on (the
sources, `docgen`, the JSON): a task names the sections of it that it needs.

This is the tasks file for a `go-tech-lead` agent. It covers phases 1 to 4 of
section 12: the model, the embedding, `--doc-get` and `--doc-search`. Phase 5
of that section (highlighting, the debugger's `doc NAME`, the TUI browser) is
not part of it.

## Where it starts and where it ends

The plan starts on the branch `doc-cli`, at the commit that adds this file
and the reviewed design. The Go code there is that of `971f6bf`:

- `go test ./...` passes on Linux.
- `internal/doc` holds the model (`model.go`), the Markdown parser, the build
  and the checks; `internal/doc/docgen` writes the JSON, indented. Nothing
  else imports `internal/doc`.
- `go run ./internal/doc/docgen -lint -o /dev/null` exits 0 with one warning
  (a summary of 152 characters, `encoding/json.EncodeOptions.prefix`), which
  this plan leaves alone.
- The model has 23 packages, 235 entities (179 functions, 16 fields, 13
  builtin types, 12 constants, 9 types, 6 structs) and one topic. Its JSON is
  503 KB compact and 93 KB gzipped.
- The prose of a `@default` is in `Param.Default`, as plain text (two
  parameters, both of `io.to_crlf`). No link has a text of its own, every
  heading is of level 2, and nothing is deprecated or undocumented: the
  renderer's fixture has to cover those, since the repository does not.
- There is no `.gitignore`, and the `Makefile` has only `test` and `bench`.

**Acceptance of the plan**, which the tech lead checks after the last phase:

1. `make test` passes (both passes).
2. `make build` writes `./bag3l` and `internal/doc/docdata/docs.json.gz`, and
   `git status --short` prints nothing after it (R4).
3. With that binary, the two commands of section 1 print what the section
   shows, up to the content of the documentation: `./bag3l --doc-search upper`
   and `./bag3l --doc-get str.to_upper`. Piped (`| cat`), the output has no
   escape sequence. Also try one of each kind: `str` (package), `builtins`,
   `time.Time`, `Str`, `str.LinesOptions`, `str.LinesOptions.max_line_size`,
   `time.HOUR`, `errors`, `errors#faults`, `encoding/json.encode` (its
   signature starts with `json.encode(`), `time.time` (case), `nosuchthing`
   (exit 1) and `--doc-search uper` (exit 1, a suggestion).
4. `go build -o /tmp/b ./cmd/bag3l && /tmp/b --doc-get print` prints the
   message of `ErrNoDocs` and exits 2 (R5).
5. `go list -deps -tags bag3ldocs ./cmd/bag3l` names neither
   `github.com/dcaiafa/bag3l/internal/doc` nor `.../internal/stub/parser2`
   (R3).
6. `go.mod` and `go.sum` are unchanged: no new dependency.

## How to run this

- Eleven tasks in five phases. The tasks of a phase run in parallel; a phase
  starts when the one before it is merged and `make test` is green. The
  phases of this file are not those of section 12: they are cut so that the
  tasks of one phase do not depend on each other.

  | Phase | Tasks | Needs |
  | --- | --- | --- |
  | 1 | T1 | nothing |
  | 2 | T2, T3 | T1 |
  | 3 | T4, T5, T6 | T2 (T4, T5), T3 (T5, T6) |
  | 4 | T7, T8 | T5, T6 |
  | 5 | T9, T10, T11 | T7 (T9, T10), T8 and T4 (T10) |

- **Who owns what.** A task creates or edits only the files it lists. Where
  two tasks of a phase add to one package, each has a prefix for its new files
  (given in the task), and neither edits a file the other creates.
- **The APIs below are shapes, not contracts.** Each task that defines a
  package gives the exported API it is expected to have, so that the tasks fit
  together. A junior may rename or reshape it for a reason, and says so in its
  report; the tech lead then writes what changed under "Status and handoff",
  where the later tasks read it. A later task always works from the code that
  was merged, not from the shape in this file.
- Prompt for a junior: the worktree, the task id and this file's path (the
  task is the specification), "Rules for every task", the sections of
  `specs/doc_cli.md` that the task names, and the notes of "Status and
  handoff" that concern it.
- Review of a task: the diff against the sections the task names; the
  examples of the design are the first test of a renderer or of the search.
  Read every golden file that a task adds, as a reader at a terminal would.
- After merging each task: `go build ./... && go test ./internal/doc/...
  ./cmd/bag3l/`. At the end of each phase: `make test`.
- **Tech lead notes.** A bullet that starts with "Tech lead:" under a task is
  a decision taken while running the plan. It is part of the task's
  specification, and wins over the text above it.
- **Stop and ask the user** when a decision of section 3 or a requirement of
  section 2 cannot be kept (the import rule R3 above all), when a task needs a
  new dependency, or when the design says two things that cannot both hold.
  Do not settle those in a tech lead note.

## Rules for every task

1. **Scope.** Create and edit only the files the task lists. Do not change
   `go.mod`, the documentation sources (`lib/**/*.stubgen`, `docs/`), or
   generated files. If the task cannot be done within its files, stop and
   report why.
2. **The design decides.** Read the sections of `specs/doc_cli.md` that the
   task names before writing code. When this file and the design disagree, a
   "Tech lead:" note wins, then the design; report the disagreement. When the
   design is silent, choose the simplest thing that fits its examples, and say
   in the report what you chose.
3. **Imports (R3).** Outside of `_test.go` files:
   - `internal/doc/model` imports the standard library only;
   - `internal/doc/docdata` and `internal/doc/lookup` import `model` and the
     standard library;
   - `internal/doc/render` imports `model`, `lookup`,
     `github.com/charmbracelet/x/ansi` (for display widths) and the standard
     library;
   - none of them, and nothing in `cmd/bag3l`, imports `internal/doc` or
     `internal/stub/parser2`.
   A test may import `internal/doc` to build the repository's model
   (`doc.Build` with the path of the repository root).
4. **Go.** Follow the `go-language` skill: `gofmt -w` on every file you
   touch; file names in snake case; never the simple-statement form of `if`
   (`err := f()` on its own line, then `if err != nil`); a type that has
   invariants has unexported fields, a constructor and accessors; a
   constructor with more than a couple of inputs takes a `Config` struct that
   it does not keep.
5. **Comments.** As the rest of `internal/doc`: every type, function and
   method has a doc comment that says what it is for, and names the section of
   the design that it implements where there is one.
6. **Tests.** Black box (`package x_test`), through the exported API only,
   with `testify/require`, table-driven where the cases are alike. Write the
   tests the task lists; do not add sweeps or matrices beyond them. A golden
   file is rewritten with `-update` (the flag of the package's tests), never by
   hand, and is read before it is committed.
7. **Verify**, from the root of the worktree: `gofmt -l .` prints nothing;
   `go build ./...` and `go vet ./...` pass; `go test` and `go test -tags
   bag3ldebug` pass for the packages of the task and for `./internal/doc/...`
   and `./cmd/bag3l/`. Test output is noisy by design: judge a run by its
   `ok` and `FAIL` lines.
8. **Report**, in 40 lines at most: what was done, the exported API as it
   ended up (when it differs from the shape of the task), what you chose where
   the design was silent, and anything in the design that looked wrong. Commit
   with the `git-commit` skill; do not push.

## Tasks

### Phase 1: the model moves

- [x] **T1 The package `internal/doc/model`.** Sections 4.4 and 9; D3. A move
  with no change of behavior: the JSON that `docgen` writes is the same, byte
  for byte.
  - Before anything else: `go run ./internal/doc/docgen -o /tmp/before.json`.
  - `git mv internal/doc/model.go internal/doc/model/model.go`, as `package
    model`, with a package comment: the Go types of the JSON of
    `specs/docs.md` section 7, which `internal/doc` builds and the binary
    reads.
  - Export the values of `t`: `BlockPara`, `BlockHeading`, `BlockCode`,
    `BlockList`, `BlockTable`, `InlineText`, `InlineCode`, `InlineEm`,
    `InlineStrong`, `InlineRef`, `InlineURL`.
  - Move `PlainText` (and its helper) from `internal/doc/markdown.go` to
    `internal/doc/model/plain_text.go`, and its tests with it.
  - `(*Docs).Examples` in `internal/doc/build.go` becomes the function
    `doc.Examples(d *model.Docs) []Example`.
  - Every other file of `internal/doc` (tests included) and
    `internal/doc/docgen` names the types as `model.Docs`, `model.Block`, ...:
    no type alias, no dot import. Update the package comment of
    `internal/doc/doc.go`.
  - Files: `internal/doc/**`. Nothing else in the repository imports
    `internal/doc`.
  - Tests: none new. `go test ./internal/doc/...` passes, and `go run
    ./internal/doc/docgen -o /tmp/after.json && cmp /tmp/before.json
    /tmp/after.json` prints nothing.

### Phase 2: decoding, and keys

T2 edits `internal/doc/model` and `internal/doc`; T3 only adds
`internal/doc/lookup`.

- [x] **T2 Decoding, and `default_doc`.** Section 4.4; D7; `specs/docs.md`
  sections 4.3 (`@default`), 7.2 (the two default fields) and 7.3 (blocks and
  inlines).
  - `UnmarshalJSON` for `*model.Block` and `*model.Inline`
    (`internal/doc/model/unmarshal.go`). It reads the keys that
    `MarshalJSON` writes for the `t`; a `t` that section 7.3 does not have is
    an error that names it; an ordered list with no `start` has `Start` 1, and
    a bullet list `Start` 0; a `code` block with no `output` has a nil
    `Output`. Decode into a local type without the method, or the decoder
    calls `UnmarshalJSON` forever.
  - `DefaultDoc []*Inline` in `model.Param` (`json:"default_doc,omitempty"`),
    after `Default`. `Default` is then only a derived default.
  - In `internal/doc`: a `@default` is parsed like a `@param` (`comment.go`:
    `Arg` and `Inlines`, no `Text`), `specParam.Give` (`spec.go`) sets
    `DefaultDoc` and leaves `Default` nil, and `buildAllProse`
    (`build_resolve.go`) walks `DefaultDoc`, so that its links are resolved
    and checked like the others. The error for a `@default` on a derived
    default still prints the derived text.
  - `model.Schema` stays 1.
  - Files: `internal/doc/model/*`, and in `internal/doc`: `comment.go`,
    `spec.go`, `build_resolve.go` and the tests that read `Param.Default`
    (`spec_test.go`, and any other that fails).
  - Tests, in `internal/doc/model`: for one value of each kind of block and
    of inline, nested ones included (a list in a list item, `em` in
    `strong`, a table), marshal, unmarshal and marshal again give the same
    bytes; an ordered list written without `start` decodes with `Start` 1; an
    unknown `t` is an error for a block, for an inline, and for one nested in
    a list item. In `internal/doc`: a `@default` gives `DefaultDoc` and no
    `Default`; a link in a `@default` is resolved, and one that resolves to
    nothing is an error.
  - Check: in the output of `docgen`, the two `convert` parameters of
    `io.to_crlf` have `default_doc` and no `default`, and the other 32
    defaults are as before (`jq '[.entities[].overloads[]?.params[] |
    select(.default != null)] | length'` is 32).

- [x] **T3 `lookup`: the index and the keys.** Section 5; D4, D6; R6;
  `specs/docs.md` section 7.1 (ids). New package `internal/doc/lookup`;
  files `index.go`, `thing.go`, `index_test.go`.
  - Shape:

    ```go
    // Index answers what a front end asks of one model.Docs. It does not
    // change the model, and is safe for concurrent use once made.
    type Index struct{ /* unexported */ }

    func New(d *model.Docs) *Index

    // Resolve returns what key names (section 5), the fallback on case
    // included.
    func (x *Index) Resolve(key string) (Thing, bool)

    // Thing returns what has the canonical id, as a ref, a see or a
    // taken_by of the model holds it: "global.print", "topic:errors#faults".
    func (x *Index) Thing(id string) (Thing, bool)

    // Things returns every thing, in the order of the model: the packages,
    // the entities, then each topic followed by its sections.
    func (x *Index) Things() []Thing

    type Kind int // KindPackage, KindFunc, KindConst, KindType,
                  // KindBuiltinType, KindStruct, KindField, KindTopic,
                  // KindSection

    // Thing is a package, an entity, a topic or a section of a topic.
    type Thing struct{ /* unexported */ }

    func (t Thing) Kind() Kind
    func (t Thing) ID() string               // Canonical.
    func (t Thing) Key() string              // The shortest key (D6).
    func (t Thing) Package() *model.Package  // nil unless a package.
    func (t Thing) Entity() *model.Entity    // nil unless an entity.
    func (t Thing) Topic() *model.Topic      // A topic, or the topic of a section.
    func (t Thing) Heading() *model.Heading  // nil unless a section.
    ```

  - The steps of section 5 in order, then the same four with case ignored,
    taken only when they find exactly one thing. An anchor is accepted only
    after a topic, and has to be one of its headings. `builtins` is the
    package `global`, whose own shortest key stays `global`.
  - The shortest key of a thing is computed when the index is made, and is
    the first of its candidates that `Resolve` takes back to the same thing
    (`global.list` keeps its `global.` when a package is called `list`).
  - Tests, on a small model built in the test (packages `str`, `list`,
    `global`, `encoding/json`; entities `Str`, `Map`, `global.print`,
    `global.map`, `global.list`, `time.Time`, `str.LinesOptions` and a field;
    a topic `errors` with two headings): each step of section 5; `builtins`;
    an anchor on a topic, with and without `topic:`, a wrong anchor, and an
    anchor on an entity; case: `time.time`, `Print`, `STR` and `MAP` (two
    things: not found), `str` against `Str` as written; the shortest key of
    each thing, and that it resolves back. One test on the repository's
    model (`doc.Build("../../..")`): every thing's `Key` resolves to that
    thing, and every id that the model holds (`members`, `fields`, `see`,
    `related`, `taken_by`, the types of the signatures, the `id` of every
    `ref`) is found by `Thing`. That is what keeps `lookup` and the resolver
    of `internal/doc` (`build_resolve.go`) in step (D4).
  - Tech lead: T3 runs beside T2, so its worktree has no `Param.DefaultDoc`.
    The tech lead adds the refs of `DefaultDoc` to the test on the
    repository's model once both tasks are merged.

### Phase 3: the file, the prose, the search

T4 touches `internal/doc/docgen`, a new `internal/doc/docdata`, the
`Makefile` and two new tests. T5 adds `internal/doc/render`. T6 adds to
`internal/doc/lookup` in files of its own (prefix `search`), and does not edit
`index.go` or `thing.go` beyond adding a field that `New` fills.

- [x] **T4 The embedded file.** Sections 4.1 to 4.3 and 11 (round trip,
  dependencies); D1, D2; R1 to R5.
  - `internal/doc/docdata`: `docdata.go` (`ErrNoDocs`, `Load`, `Decode`,
    `Encode`, as section 4.2 gives them), `embed_docs.go` (`//go:build
    bag3ldocs`, the `go:embed`) and `embed_nodocs.go` (`//go:build
    !bag3ldocs`). `Encode` is `json.Marshal` and gzip at its best
    compression, with nothing set in the header. `Decode` rejects a `schema`
    other than `model.Schema`, with both numbers in the error. `Load` decodes
    once (`sync.OnceValues`) and returns `ErrNoDocs` when nothing is
    embedded.
  - `docgen`: `-o FILE` writes `docdata.Encode` of the model when FILE ends in
    `.gz`, and the indented JSON otherwise, as now. The bytes are whole
    before the file is written, as now. Update the usage in its package
    comment.
  - `Makefile`: the `build` and `install` targets of section 4.3, in
    `.PHONY`, each with a comment. A new `.gitignore` with
    `internal/doc/docdata/docs.json.gz` and `/bag3l`.
  - Tests:
    - `internal/doc/docdata`: `Decode(Encode(d))` on a small model; `Encode`
      twice gives the same bytes; `Decode` of bytes that are not gzip, of
      gzip that is not JSON, and of another `schema`; in a file with
      `//go:build !bag3ldocs`, `Load` returns an error that `errors.Is`
      `ErrNoDocs`.
    - `internal/doc/round_trip_test.go`: the round trip of section 11, on
      the repository's model (encode, decode, encode: the same bytes).
    - `internal/doc/docgen`: `-o x.json.gz` writes a file that
      `docdata.Decode` reads, and two runs write the same bytes.
    - `cmd/bag3l/deps_test.go`: the dependency test of section 11. It runs
      `go list -e -deps .` and again with `-tags bag3ldocs`, requires that
      the list has `github.com/dcaiafa/bag3l/cmd/bag3l` (so that an empty
      list does not pass) and has neither
      `github.com/dcaiafa/bag3l/internal/doc` nor
      `github.com/dcaiafa/bag3l/internal/stub/parser2`. It passes today,
      before `cmd/bag3l` imports `docdata`, and guards T10.
  - Check by hand: `make build`; the file is about 93 KB; `git status
    --short` shows only the files of the task; `go build ./cmd/bag3l` and
    `go vet ./...` still pass; `go test -tags bag3ldocs
    ./internal/doc/docdata` passes once the file is there.

- [x] **T5 `render`: lines, prose and writers.** Sections 6.1 to 6.4, and
  section 9 (what `render` is); R7. New package `internal/doc/render`; this
  task owns its foundation, which T7, T8 and T9 build on.
  - Shape:

    ```go
    // Style is a set of the ways a span is shown (section 6.2).
    type Style uint8 // Bold, Italic, Underline, Dim, Code: bits, combined.

    type Span struct {
        Text  string
        Style Style
    }

    // Line is one line of output. Prose is true for a line that was wrapped
    // to the width; a signature, a line of code and a row of a list are not.
    type Line struct {
        Spans []Span
        Prose bool
    }

    // Config is the input of New.
    type Config struct {
        Index *lookup.Index
        Width int // What prose wraps at, in display cells.
    }

    type Renderer struct{ /* unexported */ }

    func New(cfg Config) *Renderer

    // Blocks renders blocks at indent. It also returns the ids of the
    // targets of the links that are not shown as their key (section 6.4),
    // in order and each once.
    func (r *Renderer) Blocks(blocks []*model.Block, indent int) ([]Line, []string)

    // Inlines is Blocks for the inlines of a parameter, a return or an
    // error: one paragraph, whose first line starts after first cells and
    // whose other lines are indented by indent.
    func (r *Renderer) Inlines(inlines []*model.Inline, first, indent int) ([]Line, []string)

    func WritePlain(w io.Writer, lines []Line) error

    // WriteANSI writes the lines with SGR sequences. Without color, the
    // attributes stay and the color of Code goes (NO_COLOR).
    func WriteANSI(w io.Writer, lines []Line, color bool) error
    ```

  - Blocks as the table of section 6.3: paragraphs wrapped at the width, a
    blank line between blocks; a heading of level 2 in upper case at column
    0, bold, and one of level 3 or below as written at the indent, bold;
    code at the indent plus 4, never wrapped, with `Output:` and the output
    when there is one; lists with a hanging indent, nested by 2 more,
    numbered from `start`; tables with aligned columns, a line of `-` under
    the head, and the widest column wrapped when the table is too wide.
  - Inlines as section 6.4. A `ref` with no text shows the shortest key of an
    entity or a package, the title of a topic, `Title › Heading` for a
    section, all found through the index; a `url` shows ` (href)` after its
    text when the two differ. Styles: `code` is `Code`, `em` `Italic`,
    `strong` `Bold`, a `ref` and a `url` `Underline`; they combine when
    nested.
  - Widths are display cells (`ansi.StringWidth`), so `héllo` is 5 wide and a
    wide character 2. A word longer than the width is not broken.
  - `WriteANSI`: bold 1, dim 2, italic 3, underline 4, and cyan (36) for
    `Code`; reset at the end of each styled span; no sequence for a span with
    no style, and none at all from `WritePlain`.
  - Files: `render.go` (the types and `New`), `wrap.go`, `blocks.go`,
    `inlines.go`, `write.go`, and for the tests `golden_test.go` (the
    `-update` flag and the comparison, as
    `internal/debugger/linemode/harness_test.go` does it), `fixture_test.go`
    (a model built in Go, with an index) and `testdata/`.
  - Tests: one golden file of the fixture's prose, plain at width 80
    (`testdata/prose.txt`), holding every block (a nested and a numbered
    list from a `start`, a table that fits and one that wraps, code with and
    without output, headings of levels 2, 3 and 4) and every inline (a `ref`
    to an entity, a topic and a section, with and without a text; a `url`
    whose text is its href and one whose is not); the same styled
    (`testdata/prose.ansi`); the same plain at width 40; that the links not
    shown as their key come back, in order and once; that no `Prose` line of
    the plain output is wider than the width; and that text with wide
    characters wraps by cells.
  - Tech lead: T7, T8 and T9 add files to this package, two of them at the
    same time. Give a doc comment to the unexported helpers that they will
    share (the display width of a text, padding to a width, making a span and
    a line), and make the golden comparison of `golden_test.go` a function
    that any test file of the package can call. List both in the report.
  - Tech lead: a word wider than the room is not broken, so the line that
    holds it passes the width. Say in the doc comment of `Line` whether
    `Prose` is true for such a line: the test of T9 on the repository's model
    at width 40 depends on the answer.

- [x] **T6 `lookup`: the search.** Section 8.1, 8.2, 8.4 and 8.5, and the
  part of 7.7 about suggestions. Files: `search.go`, `search_text.go`,
  `search_suggest.go`, `search_test.go` in `internal/doc/lookup`.
  - Shape:

    ```go
    // Match is a thing that a search found, with the tier it matched at
    // (section 8.2): 0 is the best, and 6 is a match in the text only.
    type Match struct{ /* unexported */ }

    func (m Match) Thing() Thing
    func (m Match) Tier() int

    // TierText is the tier of a match that is in the body only.
    const TierText = 6

    // Search returns what matches term, the best first (section 8.2).
    func (x *Index) Search(term string) []Match

    // Suggest returns the things that term may be a misspelling of, at most
    // three, the closest first (section 8.4).
    func (x *Index) Suggest(term string) []Thing
    ```

  - The words of a term, of a key and of a text are cut the same way
    (section 8.1). Keys, keywords and titles match by prefix, summaries and
    bodies by whole word. The text of every thing is computed once, at the
    first search (`model.PlainText`; no code blocks), not when the index is
    made: `--doc-get` of a key that resolves needs none of it.
  - The order within a tier as section 8.2 ends: the shorter key (the
    shortest key of the thing, in bytes), then alphabetical; in tier 6, the
    number of times the words occur in the body first.
  - `Suggest`: the distance counts a letter added, removed or replaced, and
    two neighbors swapped, as one edit each; one edit is allowed, two for a
    word of five letters or more; sections are left out.
  - Tests, on a model built in the test, small enough to read: one case for
    each tier of the table of section 8.2, with a thing that must not match
    at that tier; a term of two words that match different fields; `in`
    against `into` in a summary (no match) and `len` against a keyword
    `length` (a match); a term with no word; the order within tiers 0 to 5
    and within tier 6, ties included; a section matches by its heading and
    not by the text under it; `Suggest` for one edit, a swap, two edits on a
    long word, two edits on a short one (nothing), and more than three
    candidates. On the repository's model, only these: `upper` puts
    `str.to_upper` first, `try` finds the topic `errors` at tier 0, `json`
    finds `encoding/json` at tier 1, and `Suggest("uper")` gives
    `str.to_upper`.
  - Tech lead: the body of a function (section 8.1) includes the text of the
    `default_doc` of its parameters, which a page prints with their docs.
  - Tech lead: the text is computed under a `sync.Once`, so that an `Index`
    stays safe for concurrent use. Section 8.5 of the design now says "at the
    first search" too.

### Phase 4: pages and lists

Both tasks add to `internal/doc/render` and build on what T5 merged. T7's
files have the prefix `page`, T8's the prefix `list`; each has a fixture and
golden files of its own, and neither edits the other's files or
`fixture_test.go` (a task that needs more in the shared fixture adds a
fixture file of its own).

Tech lead: the two tasks add to one package, and to one test package, at the
same time. Every package-level name that T7 adds starts with `page` (`Page`
itself, `pageSignature`, `TestPageFunc`, `pageFixtureDocs`, ...) and every one
that T8 adds with `list` (`ListConfig`, `listKind`, `TestListPiped`, ...),
whatever the file, so that the two merge without a clash; `SearchList` is the
one exception. Neither edits a file that is in the package already: a helper
of T5 that needs a change is reported, not changed. Both use the helpers and
the test helpers of T5 that "Status and handoff" lists, and make every line
with `newLine`.

- [x] **T7 `render`: the page of a function.** Sections 6.5, 7 (its first
  paragraph) and 7.1.
  - `func (r *Renderer) Page(t lookup.Thing) []Line` (`page.go`): the
    skeleton that every kind shares (the declaration, bold; `DEPRECATED:` and
    its text; the summary and the doc at an indent of 4; the sections, each
    under its label and left out when empty; `SEE ALSO`), and the function
    kind. For the kinds of T9 it prints the skeleton with the id as the
    declaration, so that the command of T10 works on every key meanwhile.
  - Signatures (`page_signature.go`) from `params` and `returns`, by the
    rules of section 6.5: the name of the package as a program writes it
    (`json.encode`), nothing for a builtin; a type of the function's own
    package unqualified, any other as its shortest key; `?` after a nullable
    type, `...` before a variadic one and before a variadic return; `= -1`
    for a derived default and `= …` for one that has a `default_doc`. A
    signature is never wrapped.
  - The function page (`page_func.go`), in the order of section 7.1. Where
    the design shows a layout and does not state it, follow its examples:
    - the names of `PARAMETERS` are padded to the longest plus 3, the types of
      `ERRORS` and the keys of `SEE ALSO` to the longest plus 2, and the text
      wraps under itself;
    - `Default: ` and the `default_doc` follow the parameter's doc in the
      same paragraph;
    - two docs are "the same" when they encode to the same JSON, since the
      `Pos` of an inline differs between two tags that say the same thing;
    - an overload in `OVERLOADS` is its signature at 4, then at 8 its note,
      its own parameter docs laid out as in `PARAMETERS`, and its own return
      doc after `Returns: `.
  - `SEE ALSO` (`page_see_also.go`) as step 8 of section 7.1: the `see`, then
    the targets that `Blocks` and `Inlines` returned for the doc and the
    notes; each once, never the thing itself; the shortest key, then the
    summary of an entity or a package, or the title of a topic or section.
  - Tests (`page_test.go`, `page_fixture_test.go`, golden files
    `testdata/page_*.txt`): a function with one overload and an example with
    output; one with three overloads, a note with an example, a parameter
    that a note overrides, a derived and a prose default, `@return`, two
    `@error`, `see`, and a link to a topic in its body; a deprecated one; one
    with no doc; a builtin of `global`; a function of `encoding/json` that
    takes a struct of its own package and a type of another. Each plain at
    width 80, and the second one styled too. The signatures also as a table
    test, without golden files.
  - Tech lead: only what section 6.2 names has a style. A declaration, a
    section label (`PARAMETERS`, `SEE ALSO`, ...) and `DEPRECATED:` with its
    text are bold. A name, a type or a key that a section lists is plain: a
    key under `SEE ALSO` is not underlined. The lines of a section that hold
    wrapped text are `Prose`; a declaration and a label are not.
  - Tech lead: a page renders several pieces of prose (the doc, the docs of
    the parameters, the notes). Use one `pass` for all of them
    (`r.newPass()`), in the order of step 8 of section 7.1, so that the
    targets come back in order and each once.
  - Tech lead: for what the design does not show of a signature (several
    returns, a variadic return), follow the form of the `signature` string of
    the model (`docgen` writes them; `lib/**/*.stubgen` has the sources), with
    the types by the rule of section 6.5. A type that the index does not have
    is printed as its id.
  - Tech lead: the examples of section 7.1 are wrapped by hand, short of the
    width. Prose wraps at the width, so a golden file differs from them in
    its line breaks, and only there.

- [x] **T8 `render`: the list of a search.** Section 8.3, and section 6.2
  for the dim kind.
  - Shape (`list.go`):

    ```go
    // ListConfig is how SearchList lays its list out.
    type ListConfig struct {
        Terminal bool // Cut the summaries at Width, and stop at 20 things.
        Width    int  // The width of the terminal, in cells.
    }

    func (r *Renderer) SearchList(matches []lookup.Match, cfg ListConfig) []Line
    ```

  - One line for each thing: its kind (`package`, `func`, `const`, `type` for
    a type and a builtin type, `struct`, `field`, `topic`, `section`) padded
    to 7 plus 2 and dim, its shortest key padded to the longest of the list
    plus 2, then its summary: the title for a topic, `Title › Heading` for a
    section.
  - The matches of `lookup.TierText` follow a blank line and the label
    `MENTIONED IN`, bold; with no other match the label is the first line.
  - At a terminal a summary that passes the width is cut and ends in `…`, by
    display cells, and after 20 things the list ends with `… and N more`; the
    20 count both groups. Otherwise the summaries are whole and the list
    complete.
  - Tests (`list_test.go`, `list_fixture_test.go`, golden files
    `testdata/list_*.txt`): a list with both groups, piped; the same at a
    terminal of 60 columns, plain and styled; 25 matches at a terminal and
    piped; only matches in the text; a topic and a section; a thing with an
    empty summary; a summary with wide characters cut by cells.
  - Tech lead: in the example of section 8.3, the line that holds only `…`
    stands for lines that the example leaves out. The command prints no such
    line: the last thing listed is followed by `… and N more`.
  - Tech lead: the rows of the list are not `Prose`, and neither is a label.

### Phase 5: the other kinds, the command, the documents

T9 adds files with the prefix `page_` to `internal/doc/render` and edits the
dispatch of `page.go`; T10 works in `cmd/bag3l`; T11 edits documents only.

- [x] **T9 `render`: the other kinds.** Sections 7.2 to 7.6, and the
  rendering test of section 11.
  - One file for each: `page_package.go` (7.2: `import "..."`, or `builtins
    (no import needed)` for `global`; the members by kind, then by name, in
    one column of names padded to the longest plus 3 across the kinds, the
    summary wrapped under itself), `page_type.go` (7.3: `type ID`; the line
    `type(v) is "..."`; `TAKEN BY`, grouped by package in the order of the
    model, `builtins` for `global`, the names wrapped; a builtin value type
    is the same under `type Str`), `page_struct.go` (7.4: the struct with
    `FIELDS` and `USED BY`, one key on each line, found by scanning the
    overloads for a parameter of the struct's type; and the page of a
    field), `page_const.go` (7.5), `page_topic.go` (7.6: the topic with
    `CONTENTS`, each line the key of the section and the title, the title
    indented by 2 for each level below 2; and the page of a section, from its
    heading to the next one of the same or a higher level).
  - The type of a constant and of a field is printed as section 6.5 says of a
    signature. `SEE ALSO` everywhere as T7 made it; a topic's starts with its
    `related`, a builtin type's with its `see`.
  - Tests (`page_kinds_test.go`, `page_kinds_fixture_test.go`, golden files
    `testdata/page_*.txt`): one thing of each kind, plain at width 80; the
    package `global`; a type with a `typename` and `TAKEN BY` over two
    packages, long enough to wrap; a builtin type whose doc has headings of
    level 2; a topic with headings of levels 2 and 3 and `related`; one of its
    sections that holds a deeper heading. And `page_repo_test.go`: every thing
    of the repository's model is rendered plain at width 80 and at 40, no
    `Prose` line is wider than the width, and no page is empty.
  - Tech lead: build every kind on `pageSkeleton` and on the other helpers
    of T7 that "Status and handoff" lists, and keep its conventions: every
    package-level name starts with `page`, in the tests too; a declaration and
    a label are bold and nothing else that the page adds has a style; every
    line is made with `newLine`. The golden files of T7 are
    `testdata/page_func_*`: name the new ones after their kind.
  - Tech lead: the one existing file to edit is `page.go`, for the dispatch
    of `Page`. If a helper of T5 or of T7 needs a change to serve a kind, make
    it and say so in the report: no other task is in the package now.
  - Tech lead: what sections 7.2 to 7.6 leave open, settled for this task:
    - The declaration of a type, a struct, a constant and a field names the
      thing by its shortest key (`Thing.Key()`, D6), which is its id but for a
      thing of `global`: `type Iterator`, `PrintTableOptions.padding Int`, and
      `Field of PrintTableOptions.` Under `FIELDS` a field is its name alone,
      and its type.
    - `type(v) is "..."` is a line of its own at 4, not `Prose`, right after
      the declaration: before `DEPRECATED:` and the summary.
    - `TAKEN BY`: one row for each package, its key (`builtins` for `global`)
      padded to the longest plus 3, then the names of its functions with `, `
      between them, wrapped under themselves.
    - `FIELDS`: `name Type` at 4, then at 8 what the page of the field has
      between its declaration and `Field of`; a blank line between two fields.
      `USED BY`: the shortest keys at 4, in the order of the model.
    - The page of a field: `Field of KEY.` is a paragraph at 4 after the doc,
      before `SEE ALSO`.
    - The page of a section does not print its heading again, which its
      declaration has: the body starts after the heading. A section with
      nothing under its heading is its declaration alone.
    - `SEE ALSO` of a topic leaves out the topic's own sections, whose keys
      `CONTENTS` has.
  - Tech lead: a link in the doc of a field that `FIELDS` prints is a link of
    the struct's page: its target is under the `SEE ALSO` of the struct. The
    fixture has such a link, with a text of its own.
  - Tech lead, after the review of the task: a heading can be in an item of a
    list, and it is a section all the same: `internal/doc/docfile.go` puts the
    headings of list items in `headings`. The body of a section is what
    follows its heading in the sequence of blocks that holds it (the doc, or
    the item), up to the next heading of the same or a higher level in that
    sequence, or to its end.

- [x] **T10 The command.** Sections 1, 7.7, 8.3, 8.4 and 10, and the tests
  "the command" of section 11; D5, D8; R1, R6, R7.
  - `cmd/bag3l/doc.go`: the two flags, registered with the system flags as
    `debugger_flags.go` does (`doc-get`, `doc-search`; values `KEY` and
    `TERM` in their descriptions), their validation, and the command:

    ```go
    // docConfig is the input of runDoc.
    type docConfig struct {
        Get      string // The key of --doc-get, when IsGet.
        Search   string // The term of --doc-search, otherwise.
        IsGet    bool
        Load     func() (*model.Docs, error) // docdata.Load, or a test's.
        Stdout   io.Writer
        Stderr   io.Writer
        Terminal bool // Standard output is a terminal.
        Width    int  // Its width, when Terminal.
        NoColor  bool // NO_COLOR is set and not empty.
    }

    // runDoc runs --doc-get or --doc-search, and returns the exit status.
    func runDoc(cfg docConfig) int
    ```

  - `main.go`: after the flags are parsed and `-h` is handled, and before the
    debugger's validation: when either flag is set, validate and
    `os.Exit(runDoc(...))`. A usage error goes through `fatal`, which exits 2
    (`Error: --doc-get cannot be used with --doc-search`): the two flags
    together, a program or any argument left over, or any other system flag
    that is set (`sysFlags.GetFlags()` gives them; name the first one in the
    error). Add the two lines of section 10 to `USAGE` in `printSysUsage`.
  - `runDoc`: `Load`; on `ErrNoDocs`, its message alone on standard error
    and status 2 (any other error of `Load`: `Error: ...` and 2). Prose wraps
    at the width of the terminal held between 40 and 80, and at 80 when
    standard output is not a terminal; the list of a search takes the
    terminal's own width. The lines are written with `render.WriteANSI` at a
    terminal (with color unless `NoColor`) and with `render.WritePlain`
    otherwise.
    - `--doc-get`: `Resolve`, `Page`, status 0. When the key resolves to
      nothing: `no documentation for "KEY"` on standard error, then on a line
      of its own `did you mean: a, b, c?` with the shortest keys of the first
      three matches of `Search(KEY)` below `lookup.TierText`, or else of
      `Suggest(KEY)`, or no second line; status 1.
    - `--doc-search`: `Search`, `SearchList`, status 0. With no match: `no
      documentation matches "TERM"`, the line of `Suggest` when it has
      something, status 1.
  - The terminal: `term.IsTerminal` and `term.GetSize` on standard output
    (`golang.org/x/term`, as `line_session.go` uses it), and `NO_COLOR` as
    `internal/debugger/tui/theme.go` reads it (do not import the `tui`
    package for it).
  - Files: `cmd/bag3l/doc.go`, `cmd/bag3l/doc_test.go`, `cmd/bag3l/main.go`.
  - Tests, through `runDoc` with a small model that the test builds and
    writers that it reads, and through the validation: a key that is found
    (status 0, the page on standard output, nothing on standard error, no
    escape sequence when not a terminal); styled at a terminal, and with
    `NoColor` (attributes and no color); a key that is not found, with
    matches (status 1, the two lines) and with only a misspelling; a search
    with results, one with none; `Load` returning `ErrNoDocs` (status 2, the
    message of section 1); each usage error. Run the dependency test of T4
    again: it now guards real imports.
  - Tech lead: add to `TestDependencies` (`deps_test.go`), for the run with
    `-tags bag3ldocs` and for the one without, that the list has
    `github.com/dcaiafa/bag3l/internal/doc/docdata`: the test then shows that
    it looked at a build that carries the loader. `deps_test.go` is a file of
    this task for that one change.
  - Tech lead: `SearchList` returns no line for no match, `Page` none for the
    zero `Thing`, and `Suggest` nothing when every word of the term is a word
    of some key: each of those is the "no documentation" path, never an empty
    page with status 0.
  - Tech lead: the output goes through one buffered writer. When it cannot be
    written (an error of `WritePlain`, of `WriteANSI` or of the flush), the
    command prints `Error: ...` on standard error and returns 2, as for an
    error of `Load`. A terminal whose size cannot be read is 80 columns wide.
  - Tech lead: T9 runs beside this task and replaces the pages of every kind
    but a function. The tests ask for the page of a function, and require
    some of its lines, not its whole text.

- [x] **T11 The documents.** No code.
  - `CLAUDE.md`: under "Common commands", `make build` and `make install`
    (the binary with the documentation; a plain `go build` has none),
    `bag3l --doc-get KEY` and `bag3l --doc-search TERM`, and that `docgen -o
    FILE.gz` writes what the binary embeds. Under "Architecture", after the
    paragraph on `internal/doc`: the packages of section 9 in one short
    paragraph (`model`, `docdata`, `lookup`, `render`, and `cmd/bag3l/doc.go`),
    the rule that none of them and nothing in `cmd/bag3l` imports
    `internal/doc` or `internal/stub/parser2`, with the test that checks it,
    and how the golden files of `internal/doc/render` are rewritten. Point to
    `specs/doc_cli.md`.
  - `specs/docs.md`: D6 and the first sentence of section 7.2 say that the Go
    types of the model are in `internal/doc/model`; nothing else changes.
  - `README.md` has no install instructions: leave it.
  - Files: `CLAUDE.md`, `specs/docs.md`.

## Status and handoff

The tech lead keeps this section: for each merged task, what it decided that
later tasks need (above all the exported API of `lookup` and of `render`
where it differs from the shapes above, and the layout choices of T5 and T7
that T8 and T9 must follow), and at the end of each phase the result of
`make test`.

**Where the plan stands.** The plan is done: T1 to T11 are merged on
`doc-cli`, `make test` is green at `fe2515c`, and the six checks of
"Acceptance of the plan" pass there (see "Acceptance: done" below). No
worktree or task branch is left. Every component was reviewed by a fresh agent
after it was merged (`lookup`, the decoder, `docdata`, `render`, the search,
the pages, the list and the command), and what the reviews found is fixed or
listed below. Two questions are open for the user, at the end of this section,
with what else the reviews saw that is for the user to judge.

### Phase 1: done

T1 is merged (`6cb676b`). `make test` is green, both passes. The JSON that
`docgen` writes is the same as at `543393d`, byte for byte.

- **T1.** `internal/doc/model` (package `model`) holds the types under the
  names they had, the constants `BlockPara`, `BlockHeading`, `BlockCode`,
  `BlockList`, `BlockTable`, `InlineText`, `InlineCode`, `InlineEm`,
  `InlineStrong`, `InlineRef`, `InlineURL` (strings), the entity kinds
  (`model.KindFunc`, ... which are strings too), and `PlainText(inlines
  []*Inline) string` in `plain_text.go`. It imports `encoding/json`, `fmt` and
  `strings`. `doc.Examples(d *model.Docs) []Example` replaces the method.
  - For T2: the tests of `MarshalJSON` (`TestModelJSON`, `TestBlockJSON`,
    `TestInlineJSON`, `TestJSONEmptyKeys`, `TestJSONValueAndPointer`,
    `TestJSONUnknownType`) stayed in `internal/doc/markdown_test.go`, because
    they build their values with the Markdown parser. Leave them there; the
    tests of `UnmarshalJSON` build their values in Go, as
    `internal/doc/model/plain_text_test.go` does.

### Phase 2: done

- **T2** is merged (`d60eb03`). `(*model.Block).UnmarshalJSON` and
  `(*model.Inline).UnmarshalJSON` are in `internal/doc/model/unmarshal.go`;
  `model.Param.DefaultDoc []*model.Inline` (`default_doc`) follows `Default`.
  `docgen` now writes 32 `default` and 2 `default_doc` (the two `convert` of
  `io.to_crlf`), and no parameter has both.
  - A decoded model has no nil list where the JSON has `[]`, a zero `Pos`
    everywhere, and nil pointers only where foreign JSON has `null`.
  - An unknown `t` is the error `unknown block type "x"` or `unknown inline
    type "x"`.
  - The text of a `@default` is parsed as inlines, so its markup is checked
    like that of a `@param`, and each overload has its own copy of the
    inlines.
  - Decoding the repository's model takes about 8 ms (the design measured
    6 ms before the methods).
- **T3** is merged (`60bd264`, and `1e9ffcf` for the links of `default_doc` in
  its repository test). `internal/doc/lookup` has the API of the shape:
  `New(d *model.Docs) *Index`, `(*Index).Resolve(key) (Thing, bool)`,
  `(*Index).Thing(id) (Thing, bool)`, `(*Index).Things() []Thing`, and on
  `Thing` (a small comparable value): `Kind()`, `ID()`, `Key()`, `Package()`,
  `Entity()`, `Topic()`, `Heading()`. What the shape did not say:
  - `Kind` starts at 1 (`KindPackage`), so the zero `Thing` has no kind; it is
    what the lookups return with `false`.
  - `Thing.Topic()` is the topic of a topic and of a section; `Heading()` is
    not nil only for a section, whose id is `topic:NAME#ANCHOR`.
  - `Things()` returns a copy at each call. Inside the package (T6) use the
    unexported `x.things []Thing` and `x.byID map[string]int`, which `New`
    fills, and `x.resolveExact(key)`: steps 1 to 4 of section 5 as written,
    without the fallback on case, which is what tier 0 of section 8.2 needs.
  - The fallback on case: the name (before `#`) must find exactly one thing
    with case ignored, and only then is the anchor looked for among its
    headings, case ignored. It also runs when only the anchor has the wrong
    case (`errors#Faults`).
  - The key of the package `global` is `global`; `builtins` resolves to it.
  - An entity whose `Kind` is not one of the model's six is not a thing.
  - The tests of the package are `package lookup_test`; `index_test.go`
    declares `testDocs`, `heldID`, `heldIDs`, `blockRefs` and `inlineRefs`,
    so T6 names its own helpers otherwise.
  - On the repository's model: 264 things (23 packages, 235 entities, 1
    topic, 5 sections).
- **Independent review** of `lookup` (T3), of the decoder and of the
  `default_doc` change (T2), by a fresh agent at `1e9ffcf`: no bug. It compared
  `Resolve` with the resolver of `internal/doc` on 20,000 random models, and
  encoded, decoded and encoded 30,000 random trees of blocks. What it found,
  for the later tasks:
  - For `render` (T5, T7, T9): the type of a signature, of a constant or of a
    field can be the id of no thing, because a builtin value type is an entity
    only when it has a page in `docs/types`, which the build does not require.
    `Index.Thing` returns false for it; print the id as it is.
  - A `null` where the JSON should have an object decodes to a nil pointer,
    and `lookup.New` panics on a nil package. `MarshalJSON` never writes one,
    and the binary only decodes the file that `make build` made with
    `Encode`, so nothing checks for it.
  - Three comments were corrected (`6411154`); no code changed.
- `make test` at the end of phase 2: green, both passes.

### Phase 3: done

- **T4** is merged (`1513f04`). `internal/doc/docdata` has `ErrNoDocs`,
  `Load() (*model.Docs, error)`, `Decode(gz []byte) (*model.Docs, error)` and
  `Encode(d *model.Docs) ([]byte, error)`, as section 4.2 gives them.
  - `Load` returns `ErrNoDocs` itself (compare with `errors.Is`), and the same
    model at every call, which its callers must not change.
  - The errors of `Decode` start with `docdata: `, and that of another schema
    is `docdata: the documentation has schema 7, and this binary reads schema
    1`.
  - `make build` writes a `docs.json.gz` of 92,485 bytes, the same at every
    run, and `git status --short` prints nothing after it.
  - For T10: `cmd/bag3l/deps_test.go` (`TestDependencies`, `package
    main_test`) runs `go list -e -deps` with and without `-tags bag3ldocs`.
    Until `cmd/bag3l` imports `docdata` the tagged run lists the same
    packages; T10 adds to it that the list has
    `github.com/dcaiafa/bag3l/internal/doc/docdata`, so that the test shows
    that it looked at the build that carries the documentation.
- **T6** is merged (`d3dfa00`). `lookup` has the API of the shape: `Match`
  with `Thing()` and `Tier()`, `TierText` (6), `(*Index).Search(term)
  []Match` (nil with no match) and `(*Index).Suggest(term) []Thing` (three at
  most, nil with none). What the design left open:
  - Words are in lower case, cut at every character that is not a letter or
    a digit. Tier 0: the term as written resolves by `resolveExact`, or its
    words are those of a keyword of a topic. Tiers 1 and 2: the words of the
    term are those of the name, or of one keyword or one title, all and in
    order. From tier 3 each word counts at the first field that has it (the
    key by prefix: 3; a keyword or a title by prefix: 4; the summary by whole
    word: 5; the body: 6), and the tier is the last one of its words.
  - The key that the search reads is the id (`global.print`, `topic:errors`),
    so `global` finds every builtin at tier 3 and `topic` every topic. The
    titles of an entity are the headings of its doc.
  - The body is the doc without its code blocks, the notes, the docs of the
    parameters with their `default_doc`, of the returns and of the errors;
    not `deprecated`.
  - `Suggest`, as the review left it (`b2acde2`; section 8.4 of the design
    says the same now): a word of the term that is a word of some key was
    typed right, and is not looked for. A thing is suggested when a word of
    its name is one edit from a misspelled word of the term, or two for a
    word of five letters or more (the word of the term decides). The closest
    has the most misspelled words close to its name, then the most words
    typed right in its key, then the fewest edits, then the order of tiers 0
    to 5. So `error.NotFuond` gives `error.NotFound`, `file.reed` gives
    `file.read_all, file.OpenOptions.read, read`, `str.to_uper` gives
    `str.to_upper`, and a term whose words are all typed right gives nothing.
  - On the repository's model: `upper` gives `str.to_upper` (3) and
    `str.to_title` (6), as section 1 shows; `read file` gives 23 things, the
    first five those of section 8.3; `utf-8` gives `buf.read_rune` (2, a
    keyword), then `Str` (5).
- **T5** is merged (`b8705f2`). `internal/doc/render` has the API of the
  shape: `Style` (`Bold`, `Italic`, `Underline`, `Dim`, `Code`), `Span`,
  `Line`, `Config{Index, Width}`, `New`, `(*Renderer).Blocks(blocks, indent)
  ([]Line, []string)`, `(*Renderer).Inlines(inlines, first, indent) ([]Line,
  []string)`, `WritePlain(w, lines) error`, `WriteANSI(w, lines, color bool)
  error`. T7, T8 and T9 build on these, and on what follows.
  - A `Config` with a nil `Index` has an empty one, and a `Width` of 0 is 80.
    A `Renderer` does not change after `New`.
  - `Blocks` returns no blank line at either end, and one between two blocks:
    the caller puts the blank lines around what it returns.
  - `Inlines`: the first line holds the text only, with no indent; the caller
    puts its label before it with `prefixLine` and gives the width of the
    label, its indent included, as `first`. The other lines start with
    `indent` spaces. No text, no line.
  - The targets that both return are canonical ids: of every `ref` that has a
    text of its own, and of every `ref` to a topic or a section. A `ref` whose
    id the index does not have shows the id and is no target.
  - `Line.Prose` is true for a line of wrapped text. It is false for a line
    that holds one word wider than the room, for the lines of a table that
    cannot fit the width, and for headings, code, `Output:` and blank lines.
    So "no `Prose` line is wider than the width" holds at any width.
  - Layout: a heading of level 2 is upper case at column 0, bold, and one of
    level 3 or below bold at the indent; code at the indent plus 4
    (`codeIndent`), then a blank line, `Output:` at the indent, a blank line
    and the output; the markers of a list are padded so that the texts of its
    items start at one column, and a nested list is at that column; two
    spaces between the columns of a table. A table that is too wide is laid
    out with its widest column wrapped, and again with its widest columns
    narrowed together, and the shorter of the two is taken (`e54ec59`). A
    table whose head cells are empty has no head line and no rule, and a row
    of empty cells is left out.
  - A link in a heading of level 2 is always a target, since the label is in
    upper case. An inline code that is only spaces is white space. A blank
    line is the zero `Line`, never `Prose`.
  - Unexported helpers for the other files of the package, each with a doc
    comment: `cells(text) int` (display width), `lineCells(Line) int`,
    `spaces(n) string`, `padTo(text, w) string` (pads on the right, never
    cuts), `newSpan(text, style) Span`, `newLine(prose bool, spans ...Span)
    Line` (make every line with it: it drops empty spans, joins neighbors of
    one style and trims the spaces at the end; a blank line is `Line{}`),
    `prefixLine(l Line, spans ...Span) Line`, `splitWords([]Span) []word`,
    `wrap(words, first, indent, width) []Line`, `displayName(lookup.Thing)
    (name string, isKey bool)`, and `(r *Renderer).newPass() *pass`, the
    state of one call, with `Blocks(blocks, indent) []Line`,
    `Inlines(inlines, first, indent) []Line`, `Targets() []string`,
    `addTarget(id)`, `addLinkTargets(inlines)` and `flatten(inlines, style,
    out) []Span`. A page that renders several pieces
    of prose and wants the targets of all of them, in order and each once,
    uses one `pass` for all.
  - Test helpers of `package render_test`: the flag `-update` and
    `requireGolden(t, name, got string)` (the file `testdata/NAME`) in
    `golden_test.go`, with `plainText(t, lines) string` and `ansiText(t,
    lines, color) string`; in `fixture_test.go` the builders `textInline`,
    `codeInline`, `emInline`, `strongInline`, `refInline(id, text...)`,
    `urlInline(href, text...)`, `paraBlock`, `textBlock(s)`,
    `headingBlock(level, title)`, `codeBlock(lang, text)`, `outputBlock(text,
    output)`, `itemBlocks`, `bulletList`, `numberedList(start, items...)`,
    `cellInlines`, `plainCells`, `tableBlock(head, rows...)`, and
    `fixtureDocs`, `fixtureIndex`, `newTestRenderer(width)`, `fixtureProse`,
    `requireNoEscape(t, text)`; `cellsOfLine(t, line) int` in
    `render_test.go`. The golden files are `testdata/prose.txt`, `prose.ansi`
    and `prose_40.txt`.
- **Independent reviews**, by two fresh agents at `b8705f2`, of `render` (T5)
  and of the search with `docdata` (T6, T4). They ran the code against
  oracles of their own (50,000 random sets of inlines, 40,000 lists, 40,000
  tables; every word of the repository's model through `Search`) and found no
  bug in the wrapping, the lists, the targets, the writers, `Search`, `Encode`
  or the build tags. What they found is fixed:
  - `render` (`e54ec59`): the table without a head, the links of a label, the
    code of spaces and the narrowing of wide tables, as the notes of T5 say.
  - `Suggest` (`b2acde2`): it took a word typed right for the closest
    misspelling. See the note of T6.
  - `docdata` (`71eaff1`): `Decode` gives the error of the schema, with both
    numbers, also for a file of another schema that does not decode. The
    round trip test requires a model that has no error and is not empty, and
    `load_docs_test.go` (tag `bag3ldocs`) tests `Load` with the file.
  - The design records what changed: sections 6.3 and 8.4 (`93c4041`).
  - Left as they are: a tab in a code block is written as it is; the edit
    distance does not count a letter added between two swapped ones
    (`lfxet` is not close to `left`); `Decode` does not check for a `null`
    where an object should be.
  - For T7: `Inlines` takes no base style. For the text of `DEPRECATED:`,
    which is bold, render the inlines inside a `strong` made for the purpose
    (`&model.Inline{T: model.InlineStrong, C: deprecated}`): the bold then
    goes through the wrapped lines, and the model is not changed.
  - Not a defect of the code, for the user: five code spans of the sources
    end in a space (`` `` e`echo hi` `` `` is padded on one side only), in
    `docs/types/Reader.md:46`, `docs/types/Regex.md:16`,
    `lib/exec/exec.stubgen:4` and `:101`, and `lib/global/global.stubgen:1457`,
    so four pages print a space before the comma that follows the code.
- `make test` at the end of phase 3: green, both passes.

### Phase 4: done

- **T8** is merged (`6146b55`). `render` has `ListConfig{Terminal bool; Width
  int}` and `(*Renderer).SearchList(matches []lookup.Match, cfg ListConfig)
  []Line`, as the shape. For T10:
  - `Width` counts only when `Terminal` is true, and is the terminal's own
    width (0 is 80). At a terminal a line is at most `Width`-1 cells wide: the
    last column stays free, as in the example of section 8.3, which now says
    so. Piped, nothing is cut and nothing is left out.
  - The column of keys is as wide as the longest key that is shown, plus 2.
    `… and N more` is the last line, plain, and N counts the things of both
    groups that are not shown. `MENTIONED IN` is left out when the 20 things
    hold no match of the text. A thing with no summary is its kind and its
    key. A kind and a key are never cut, so on a very narrow terminal a line
    can pass the width.
  - With no match, `SearchList` returns no line: T10 prints the message of
    section 8.4 instead.
- **T7** is merged (`219266d`). `render` has `(*Renderer).Page(t lookup.Thing)
  []Line`; the zero `Thing` has no line. A function has the page of section
  7.1. Every other kind has the skeleton for now: its id as the declaration,
  then `DEPRECATED:`, the summary and the doc (a topic: its doc), and `SEE
  ALSO`; a section is its id alone. T9 replaces the last line of `Page`, the
  fallthrough after its `switch`. What T9 builds on, all unexported, each with
  a doc comment; each takes the one `pass` of the page, `p`:
  - `pageSkeleton(p, t, declaration, head, sections func() [][]Line) []Line`:
    the declaration, the head, the sections of the kind and `SEE ALSO`, one
    blank line apart. `sections` runs after the head and before `SEE ALSO`,
    which keeps the targets in the order of the page.
  - `pageHeadOf(t) pageHead` (`Deprecated`, `Summary`, `Doc`, `See`) and
    `pageBody(p, head)`: `DEPRECATED:`, the summary and the doc, at 4.
  - `pageDeclaration(texts ...string)`: bold lines at column 0, not `Prose`.
    `pageSection(label, lines)`: the bold label at column 0 and the lines, or
    nothing when there are no lines. `pageJoin(parts ...[]Line)`.
  - `pageRows(p, []pageRow{Name, Text}, indent, gap)`: names padded to the
    longest plus `gap`, the text wrapped under itself. The constants
    `pageIndent` (4), `pageOverloadIndent` (8), `pageParamGap` (3) and
    `pageKeyGap` (2). `pageText(s)` and `pagePara(inlines...)` make inlines
    and blocks without touching the model.
  - `pageType(p, ownPackageID, ref)`: the type of a signature by section 6.5,
    for a constant and a field too (`ownPackageID` is `e.Package`);
    `pageSignature(p, f, o)`; `pageProgramName(id)`.
  - `pageSeeAlso(p, t, see)`: the `see`, then `p.Targets()`, each once, never
    `t`; an id that the index does not have is skipped.
  - Layout that the design left open: `DEPRECATED:` and its text are one bold
    paragraph at 4, before the summary. Under `OVERLOADS` a signature is plain
    at 4, and under it, at 8 and a blank line apart: the note, the rows of its
    own parameters, and `Returns: ` with its own return doc. Two docs are the
    same when the doc and the `default_doc` encode to the same JSON.
    `PARAMETERS` is in the order in which the names first appear.
  - The test helpers of T7 are in `page_fixture_test.go` and `page_test.go`,
    all named `page...`; its golden files are `testdata/page_func_*.txt` and
    `page_func_overloads.ansi`. `page_func_simple.txt` is the example of
    section 1, byte for byte.
- **Independent review** of the pages (T7) and of the list (T8), by a fresh
  agent at `219266d`: no bug. It compared 20,000 random functions with an
  oracle written from the steps of section 7.1, rendered the 264 things of the
  repository's model at widths 80 and 40, and checked 19,000 cut rows of
  random lists. What it found:
  - Fixed (`00faf3c`): `pageRows` put the text beside the longest name
    whatever its length, so at a width of 40 a key of 35 cells left the text a
    word on each line, past the width. Where the names leave the text less
    than 20 cells (`pageMinText`), every row is now its name on a line and its
    text under it, 4 further in. `CONTENTS` and `SEE ALSO` of T9 get this from
    `pageRows`.
  - For T9, what the helpers of T7 do not do yet (T9 may change them, and says
    so in its report):
    - `pageRows` sizes its column of names at each call, and section 7.2 wants
      one column across `CONSTANTS`, `TYPES` and `FUNCTIONS`: pad the names
      first (`padTo`), or give `pageRows` the width.
    - The text of a `pageRow` cannot start with spaces (`newLine` and the
      wrapping drop them), so the 2 columns for each level of a title under
      `CONTENTS` (section 7.6) need another way.
    - `pageSkeleton` has no place between the declaration and the doc, where
      `type(v) is "..."` (section 7.3) and `CONTENTS` (7.6) go, and it always
      adds `SEE ALSO`, which the page of a section does not have.
    - `pageSeeAlso` leaves out the thing itself, by its id. A topic that links
      to one of its own sections would list it; none does today.
  - For T10: prose wraps at the width that `render.New` is given, so on a
    terminal of 80 columns a line of a page can fill the last column, which
    the list of a search keeps free. The design says to wrap at the width of
    the terminal (section 6.1), and T10 does that. Decided before phase 5: a
    page follows the design as written, and does not keep the last column
    free.
  - Not defects of the code, for the user: the page of `encoding/json.encode`
    says "it also writes <, > and & as <, > and &", because the escapes are
    missing from `lib/encoding/json/json.stubgen:150`; and the `@default` of
    `io.to_crlf` (`lib/io/io.stubgen:195`) has no period, so its row ends
    "Default: true on Windows, false elsewhere".
- `make test` at the end of phase 4: green, both passes.

### Phase 5: done

- **T11** is merged (`0f34682`). `CLAUDE.md` has, under "Common commands",
  `docgen -o FILE.gz`, `make build` and `make install`, and the two flags; and
  under "Architecture", after the paragraph on `internal/doc`, the packages of
  section 9, the import rule with `TestDependencies`, and how the golden files
  of `internal/doc/render` are rewritten. `specs/docs.md` names
  `internal/doc/model` in D6 and in the first sentence of section 7.2.
  - Left as it is, since the task changes nothing else of `specs/docs.md`: its
    section 9 still describes phase 1 as "`internal/doc` (model, schema,
    subset parser, checks)".
- **T10** is merged (`819e536`); `make test` is green after it, both passes.
  `cmd/bag3l/doc.go` has `docFlags` (`addDocFlags(sysFlags)`, `Requested()`,
  `Validate(sysFlags, args) error`, and `Config() docConfig`, which reads the
  terminal and `NO_COLOR` of the process), `docConfig` as the shape, and
  `runDoc(cfg) int`. `main` calls them after the error of the parse and before
  the debugger's validation.
  - The usage errors, each after `Error: ` and with status 2, checked in this
    order: `--doc-get cannot be used with --doc-search`; `-c cannot be used
    with --doc-get` for another system flag that is set (the first of
    `GetFlags()`, which is in the order of the names); `--doc-search takes one
    value: unexpected argument "file"` for an argument left over (the first).
  - A key or a term that is empty is not a usage error: it finds nothing, and
    the status is 1. The key and the term are printed with `%q`.
  - Nothing to print (`Page` or `SearchList` returns no line) is the "no
    documentation" path, with status 1. An output that cannot be written, and
    an error of `Load` other than `ErrNoDocs`, are `Error: ...` and status 2;
    no test covers those two.
  - `doc_test.go` is of `package main`, unlike the other tests of the
    directory: `runDoc` and `docConfig` are not exported.
  - `TestDependencies` requires `internal/doc/docdata` in both runs.
  - Not of this task: `Flags.Parse` does not take a value that starts with
    `-` as an argument of its own, so `--doc-search -1` is an error of the
    parse and `--doc-search=-1` works.
- **T9** is merged (`f9e70c0`); `make test` is green after it, both passes.
  `Page` has a page for every kind: `pagePackage` (`page_package.go`),
  `pageTypeKind` (`page_type.go`, a type and a builtin value type),
  `pageStruct` and `pageField` (`page_struct.go`), `pageConst`
  (`page_const.go`), `pageTopic` and `pageTopicSection` (`page_topic.go`). A
  kind that the switch of `Page` does not have still gets the skeleton with
  its id. The page of a function and the golden files of T7 did not change.
  - What changed in the helpers of T7: a `pageRow` has a `TextIndent` (the
    titles of `CONTENTS`); `pageRows` calls `pageRowsAligned(p, rows, indent,
    gap, names)`, whose column of names has a width that
    `pageNamesWidth(sections...)` gives, so that the three sections of a
    package share one; `pageBody(p, head, indent)` takes the indent, for the
    fields under `FIELDS`; `pageSkeleton` adds no `SEE ALSO` to the page of a
    section, and what a kind puts between the declaration and the doc (the
    line `type(v) is`, `CONTENTS`) is part of its `declaration` argument,
    joined with `pageJoin`; `pageSeeAlso` leaves out the own sections of a
    topic. `pageMemberGap` is 3.
  - What the design left open, beside the "Tech lead:" notes of the task:
    `TAKEN BY` has the packages in the order in which `taken_by` first names
    them; the members of a package are sorted by name, byte by byte; an id
    that the index does not have (a member, a field, a function of
    `taken_by`, a heading) is left out; `USED BY` has a function once,
    whichever parameter of whichever overload has the struct's type; the
    `see` of a field is not on the page of its struct, only the targets of
    the links of its doc are; the body of a section is found by the anchor of
    its heading, among the blocks of the topic and of the items of its lists
    (`pageBlocksUnder`).
  - The golden files are `testdata/page_package.txt`,
    `page_package_global.txt`, `page_type.txt`, `page_type_builtin.txt`,
    `page_struct.txt`, `page_field.txt`, `page_const.txt`, `page_topic.txt`
    and `page_section.txt`, of the fixture `pageKindsDocs`
    (`page_kinds_fixture_test.go`). `TestPageRepository`
    (`page_repo_test.go`) renders the 264 things of the repository at 80 and
    at 40.
  - The code spans of the sources that end in a space show on two of the new
    pages (`Regex`, `exec`), as two spaces after the code.
- **Independent review** of the command (T10), by a fresh agent at `ae3aeaf`:
  no defect of behavior. It ran the binary of `make build` and one of a plain
  `go build`: 196 command lines for the usage errors of section 10, 1,321
  pages and 400 lists on terminals of 18 widths, 6,400 odd keys and terms,
  `NO_COLOR`, an output that cannot be written, and R6 over 25,684 rows of
  lists and 9,705 keys of `did you mean`. What it found was in the tests: of
  36 small changes to `doc.go` and `main.go`, 19 passed them.
  - Fixed (`b8df1ed`): `doc_main_test.go` runs the binary that `TestMain`
    builds, which has no documentation, for the usage errors, `ErrNoDocs` and
    the usage (`TestDocExitStatus`, `TestDocUsage`); `doc_test.go` tests
    `Config()`, the width of a page and of a list through `runDoc`, the
    fallback of section 7.7 on `Suggest` for a key that only a text mentions,
    and the two error paths (`Load`, the output). The 31 changes that the
    junior then tried each fail a test.
  - Left as they are, and for the user where it says so:
    - Only the terminal of the process (`term.IsTerminal`, `term.GetSize` in
      `Config`) has no test: it was checked by hand, on a pty.
    - A flag given twice takes its last value (`--doc-get a --doc-get b`
      prints `b`), as every flag of `bag3l` does.
    - `bag3l --doc-search e | true` ends by `SIGPIPE`, with no message, as a
      filter does; `> /dev/full` is `Error: ...` and status 2.
    - `--doc-get KEY -h` prints the usage, with status 1: `-h` comes first.
    - For the user: on Windows, at a console, `WriteANSI` writes the escape
      sequences as they are, while the usage of `bag3l` goes through
      `fatih/color`, which translates them for a console that does not take
      them. Nobody ran it on Windows.
    - For the user: tier 5 is any word of a summary, so `--doc-get the`
      prints `did you mean: Any, Writer, co?`. Section 7.7 says tiers 0 to 5.
- **Independent review** of the pages of the other kinds (T9), by a fresh
  agent at `da5a351`. It compared 2,021,589 pages of 6,000 random models, at
  17 widths, with an oracle written from sections 7.2 to 7.6, ran the binary
  on the 264 things of the repository at ptys of five widths, and checked R6
  on every key and name that those pages print. The page of a function did not
  change. What it found:
  - Fixed (`fe2515c`): the page of a section whose heading is in an item of a
    list was its declaration alone, since the heading was looked for among the
    top-level blocks of the topic. The last "Tech lead:" note of T9 says what
    the body is, and section 7.6 of the design says it too now. No topic of
    the repository has such a heading.
  - Fixed (`fe2515c`): of 46 small changes to the code, 21 passed the tests.
    The fixture has a deprecated package (`encoding/xml`) and the topic
    `installing`, with headings in list items and one of level 4; the new
    golden files are `page_*_deprecated.txt` (a package, a type, a struct, a
    constant, a field), `page_topic_installing.txt`,
    `page_section_with_list.txt`, `page_section_in_item.txt`, and the styled
    `page_field.ansi` and `page_topic.ansi`. The 23 changes that the junior
    then tried each fail a test.
  - Left as they are:
    - A declaration is never wrapped, a title included: on a terminal of 40
      columns, `Errors, try and catch › Creating and throwing errors` (52
      cells) passes the width. It is the only declaration of the repository,
      but for signatures, that is wider than 40 cells.
    - `TAKEN BY` has `builtins` where `global` sorts, between `float` and
      `int` on the page of `Str`: the order is that of the model.
    - A heading of level 2 in an item of a list is printed as a label, in
      upper case at column 0, outside the list (`blocks.go`, of T5).
    - Nothing tests an id of `members`, `fields` or `taken_by` that is a
      thing and not an entity (a package, say): the code leaves it out.
  - For the user, see "For the user to judge" below: the links of a section
    (an open question), the names under `builtins`, the code of a field under
    `FIELDS`, and the `@see` of five packages.
- `make test` at the end of phase 5, at `fe2515c`: green, both passes (59
  packages with tests in each pass, no `FAIL`).

### Acceptance: done

The six checks of "Acceptance of the plan", at `fe2515c`:

1. `make test`: exit 0, both passes.
2. `make build`: exit 0; it writes `./bag3l` (20.9 MB) and
   `internal/doc/docdata/docs.json.gz` (92,485 bytes), and `git status
   --short` prints nothing after it.
3. `./bag3l --doc-search upper` and `./bag3l --doc-get str.to_upper` print the
   text of section 1 of the design, byte for byte, with status 0. Piped, no
   output has an escape sequence; at a pty the declaration and the labels are
   bold, the kinds of a list dim, and inline code cyan unless `NO_COLOR` is
   set and not empty. Status 0 and the page of its kind for `str` (`import
   "str"`), `builtins` (`builtins (no import needed)`), `time.Time`, `Str`,
   `str.LinesOptions`, `str.LinesOptions.max_line_size`, `time.HOUR`,
   `errors`, `errors#faults`, `encoding/json.encode` (`json.encode(v Any, opts
   EncodeOptions = nil) Str`) and `time.time` (the page of `time.Time`).
   `--doc-get nosuchthing`: `no documentation for "nosuchthing"`, status 1.
   `--doc-search uper`: `no documentation matches "uper"` and `did you mean:
   str.to_upper?`, status 1.
4. A binary of a plain `go build`, with `--doc-get print`: the message of
   `ErrNoDocs` alone on standard error, status 2. It still runs programs.
5. `go list -deps -tags bag3ldocs ./cmd/bag3l`: 259 packages, with
   `internal/doc/model`, `docdata`, `lookup` and `render`, and neither
   `internal/doc` nor `internal/stub/parser2` (258 without the tag).
6. `git diff 543393d -- go.mod go.sum` prints nothing.

### Open questions for the user

Neither blocks anything: the code follows the letter of one of the two
readings, and says which.

**1. The parameters that a note overrides (section 7.1).** Section 7.1 of the
design says two things about a parameter whose doc a note
overrides, and they cannot both hold for `str.replace` as it is documented
(`lib/str/str.stubgen`: the note of the third overload has its own `@param
rep`):

- Step 4: such a parameter "is left to `OVERLOADS`". The page then has no
  `rep` under `PARAMETERS`, and lists all three overloads under `OVERLOADS`,
  the first two with the same doc of `rep`.
- The example of the same section lists `rep` under `PARAMETERS`, with the doc
  that the first two overloads share, and only the third overload under
  `OVERLOADS`.

T7 follows step 4, as written. The other reading can be had from the model,
which does not say which doc is the function's and which a note's: the doc
that the most overloads have (the first one, when they tie) goes under
`PARAMETERS`, and only the overloads that differ from it list their own. It is
a change of `pageSplitDocs` in `internal/doc/render/page_func.go` and of the
golden file `page_func_overloads.txt`. The tech lead did not settle it: the
plan says to ask.

Two more cases follow the letter of steps 4 and 5 and read oddly; no function
of the repository has either today. A `@return` that one note alone gives is
printed under `RETURNS`, as if it held for every overload (step 5: "every
overload that has one"), while a `@param` that one note alone gives stays
under its overload. And a parameter whose doc is the same everywhere, with a
prose default in some overloads only, leaves `PARAMETERS`: every overload that
has it is then repeated under `OVERLOADS`, though no note overrides anything.
The answer to the question above settles these as well.

**2. The links of a section (sections 6.4 and 7.6).** Section 6.4 says that
the target of every link that is not shown as its key is added to `SEE ALSO`,
"where its key is". Section 7.6 says that the page of a section has no `SEE
ALSO`. For a section whose text has a link with a text of its own, or a link
to a topic or to a section, both cannot hold: T9 follows 7.6, so the page of
that section shows the text of the link and no key for it (the page of the
whole topic has the key, under its `SEE ALSO`). No section of the repository
has such a link today: the 12 links of `docs/topics/errors.md` are all shown
as their keys. The other reading gives the page of a section a `SEE ALSO` with
the targets of its own links, and without the `related` of the topic. It is a
change of `pageSkeleton` (`internal/doc/render/page.go`), which leaves `SEE
ALSO` out for a section, and of `TestPageKindsSectionHasNoSeeAlso`.

### For the user to judge

What the tasks and the reviews of phase 5 saw that is not a defect of the
code, or that the design decides as it is:

- **Decided, not open:** a page wraps at the width of the terminal (section
  6.1), so on a terminal of 80 columns or less its prose can fill the last
  column, which the list of a search keeps free.
- **The names under `builtins` (R6).** A name under a package is completed to
  a key by the package (`str` and `trim` make `str.trim`), but `builtins.env`
  is no key: a builtin's name is its key by itself. All 54 resolve alone
  today. A builtin with the name of a package or of a builtin value type
  would be listed under `builtins` by a name that resolves to the other
  thing, its own key being `global.NAME`, and nothing on the page says so.
- **The code of a field under `FIELDS`** is at column 12, 4 further in than
  on the page of the field. One line of the repository passes 80 columns for
  it: 81 cells on the page of `PrintTableOptions` (field `alignright`).
- **Windows.** At a console, `--doc-get` writes its escape sequences as they
  are; the usage of `bag3l` goes through `fatih/color`, which translates
  them for a console that does not take them. Nobody ran it on Windows.
- **`did you mean` for a common word.** Tier 5 is any word of a summary, so
  `--doc-get the` adds `did you mean: Any, Writer, co?` (section 7.7: tiers 0
  to 5).
- **The documentation sources**, which no task changes:
  - the `@see` of five packages names members of the package itself
    (`encoding/csv`, `encoding/json`, `error`, `list`, `time`), so their page
    lists those twice, under `FUNCTIONS` or `TYPES` and under `SEE ALSO`;
  - `str.trim_suffix` calls its second parameter `prefix`
    (`lib/str/str.stubgen:335`), and its summary follows: "Returns s without
    the suffix that prefix gives";
  - the ones of the earlier phases: five code spans that end in a space (two
    spaces after the code on the pages of `Regex` and `exec`, among others),
    the escapes missing at `lib/encoding/json/json.stubgen:150`, and the
    period missing at `lib/io/io.stubgen:195`.
- `specs/docs.md` section 9 still describes its phase 1 as "`internal/doc`
  (model, schema, subset parser, checks)"; T11 changes only D6 and section
  7.2 of that file.
