# The documentation viewer (`bag3l --docs`): plan

This is the plan to implement `specs/docs-tui.md`, called "the design" below.
"Design 7.3" is section 7.3 of that document. It is written for a
`go-tech-lead` that gives each task to a `go-dev-junior`.

## Goal

`bag3l --docs [KEY]` opens a full-screen viewer of the user documentation, with
links to follow by key and by mouse, back and forward, a search in the page, a
search of all the documentation, an outline and copying. `--doc-get` gets
highlighted examples at a terminal, and is otherwise unchanged.

## Context

| Package | What it is today |
| --- | --- |
| `internal/doc/model` | The Go types of the documentation. |
| `internal/doc/lookup` | `Index`: `Resolve(key)`, `Thing(id)`, `Things()`, `Search(term)`, `Suggest(term)`. |
| `internal/doc/render` | Lays out a page (`Renderer.Page`) or the list of a search (`SearchList`) as `[]Line` of `Span{Text, Style}`. |
| `internal/doc/docdata` | The embedded documentation: `Load`, `ErrNoDocs`. |
| `cmd/bag3l/doc.go` | `--doc-get` and `--doc-search`. |
| `internal/debugger/tui` | The debugger's TUI, on Bubble Tea v2. The viewer shares three small things with it. |

Not part of this plan: the landing page that is a general index, links in
examples, a sidebar, and everything else under "Later" in design 12.

## How to run this

- **Branch.** The integration branch is `doc-tui`. Commit this file before
  starting, since the tree has to be clean. Never push.
- **Before wave 1, take a baseline** of what `--doc-get` writes. The script is
  in "The baseline script" at the end of this file. From the main checkout:

  ```
  make build
  go run ./internal/doc/docgen -o SCRATCH/docs.json
  python3 SCRATCH/docdump.py ./bag3l SCRATCH/docs.json SCRATCH/before.txt
  ```

  It runs 297 commands in about 2 seconds, piped and at a pseudo-terminal.
- **After T3, and after T4, build again and compare: the dump is identical**, byte
  for byte. **Merge T4 before T5**, so that this comparison is not mixed with the
  colors of T5. After T5, only lines after `--- terminal` that are part of an
  example may differ, and only in escape sequences. Look at the diff.
- **Tests.** A junior runs the tests of the packages that it touches while it
  works, and `make test` once at the end. The lead runs `go build ./...`,
  `go vet ./...` and `make test` after each merge. `make test` includes a second
  pass with `-tags bag3ldebug`. The output is noisy by design: judge it by its
  `FAIL` and `ok` lines.
- **Linux only.** The pseudo-terminal test of T18 does not run on macOS. See
  that task for how it is checked.
- **Deleting.** Remove a worktree with `git worktree remove`. Do not use `rm`
  with a variable or a glob in the path, and leave the files of the scratch
  directory where they are.
- **Status.** The lead sets a task's Status to `[x] merged in <commit>`, and
  writes what later tasks have to know under "Findings".

### Rules for every task

Give these to each junior, with its task.

1. Invoke the `go-language` skill first. In particular: no `if x := f(); cond`,
   unexported types have capitalized names for what their users may call, and
   types with invariants have a constructor and unexported fields.
2. Work only in the files listed under "Files". If another file has to change,
   stop and say so. A new test file beside a listed file is always allowed.
3. No new module in `go.mod`. Everything needed is there.
4. Comments are full sentences that say why. Doc comments describe behavior, and
   name the design section where there is one. No comment numbers its steps.
5. Tests ship with the code, and use the names that a type offers to its users,
   not its lowercase fields. Tests of unexported types of
   `internal/doc/viewer` are in `package viewer`.
6. Widths are display cells (`ansi.StringWidth`), never bytes or runes.
7. Run `gofmt -w` on every file that you change.
8. Where the task and the code disagree, or the task leaves a choice open that a
   user would notice, stop and ask. Do not choose.

## Design

The design document has the behavior. This section fixes the names that several
tasks share. A task that defines a name repeats it with the details.

### `render`

`Span.Link`, `Link`, `Line.Continued`, `Line.Heading`, `Line.Anchor`,
`Line.Code` and `CodeBlock` are as design 8 writes them. In addition:

```go
func (r *Renderer) Home() []Line                                              // T8
func (r *Renderer) ThingList(things []lookup.Thing, cfg ListConfig) []Line    // T4
func Summary(t lookup.Thing) string                                           // T4
```

### `internal/doc/viewer`

```go
type cellPos struct{ Line, Col int }          // Col in cells.
type cellRange struct{ Line, From, To int }   // Cells [From, To) of a line.
type page       // page.go: lines, links, headings, text. Does not change.
type window     // window.go: the cursor and the scroll over a page.
type history    // history.go: the entries.
type query      // find.go: what a search in the page looks for.
type found      // find.go: the matches of a query in a page.
type theme      // theme.go: the looks.
type rowList    // list.go: rows, a selection and a scroll, for the overlays.
type layer      // layer.go: an interface: what has the input in place of the page.
type Viewer     // viewer.go: the tea.Model.
```

A page is named by the canonical id of its thing. **The id of the home page is
`""`**, everywhere in the package.

The screen is `w` by `h`. Row 0 is the header, row `h-1` the status line, and
the window has rows 1 to `h-2`. An overlay is drawn over the window from row 1,
column 0, and is `min(w, 80)` cells wide.

## Assumptions

What the design leaves open and this plan decides. The user may overrule any of
them; the tasks are written with them.

1. `ParseKey` and `TypedKeys`, which make key presses for tests, move from the
   debugger's `tuitest` to a new `internal/tuikit/tuikittest`, since both TUIs
   need them. Design 9.2 does not list them.
2. In a prompt or an overlay `Ctrl-c` closes it, as in the debugger's prompts.
   On the page it quits.
3. The left scroll of a line that is too wide is always the least that shows the
   cursor.
4. `Ctrl-v` does nothing in a prompt: the text input would run a program to read
   the clipboard, and D8 says that the viewer starts none. The paste of the
   terminal works.
5. With the cursor on no match, the status line says `/regex  7 matches`, and
   the count at the right is `-/7`.
6. A search in the page that has no match stays active after Enter, with a
   message, so that `n` can find it in the next page.
7. `Y` on the home page says `no key here`.
8. A path in the header names a package by its key, but `global` is `builtins`.

If an assumption about a library is wrong (an API is missing or behaves in
another way than a task says), the junior stops and the lead decides. If it
changes what the user sees, the lead asks the user.

## Execution plan

| Wave | Tasks | What it leaves |
| --- | --- | --- |
| 1 | T1, T2, T3 | The shared pieces, and prose links in `render`. |
| 2 | T4, T5, T6, T7 | `render` knows every link and highlights; the page model and the keys. |
| 3 | T8, T9, T10, T11 | The home page, drawing, the cursor, history and matches. |
| 4 | T12, T13 | The header, the status line, and the parts of an overlay. |
| 5 | T14 | A viewer that works in tests: pages, links, history. |
| 6 | T15, T16, T17, T18 | Mouse, help, both searches, and the command. |
| 7 | T19, T20, T21 | Outline and copying, the check over the real documentation, the docs. |
| 8 | T22 | Golden frames. |

Tasks of one wave share no file. A wave starts when the one before it is merged
and green.

## Tasks

### Wave 1

#### T1 — Give the parser the classes of its tokens

- **Status:** `[x] merged in 2084cb1`
- **Depends on:** nothing
- **Files:** `internal/parser/class.go` (new), `internal/parser/class_test.go`
  (new), `internal/debugger/tui/source_file.go`
- **Design refs:** 7.6, 8 (the last part)

**Context.** The debugger's Source pane colors tokens with a switch over the
token types, `sourceFile.paintOf` in `source_file.go`. `render` is about to need
the same switch, and there has to be one list of keywords.

**Implement.**

```go
// Class says how a token is highlighted.
type Class int

const (
	ClassNone Class = iota // A name, punctuation, a line break.
	ClassKeyword
	ClassString  // A string of any kind, or a part of one: regex, f-string, exec literal.
	ClassNumber
	ClassComment // The shebang line. Comments are not tokens (see Tokens).
)

func ClassOf(typ int) Class
```

Move the cases of `paintOf` to `ClassOf` as they are. `paintOf` becomes a switch
over `parser.ClassOf(typ)` that returns the paint of the theme.

**Constraints.** The debugger looks exactly the same: none of its golden files
changes.

**Done when.** A table test has at least one token of each class, `ID`, and
`NEWLINE`. A second test lexes a short program with `Tokens` and checks the
classes of its tokens. `go test ./internal/parser ./internal/debugger/tui/...`
passes.

#### T2 — Move what the two TUIs share to `internal/tuikit`

- **Status:** `[x] merged in e814e4b`
- **Depends on:** nothing
- **Files:** `internal/tuikit/{doc,paint,key,fit}.go` (new),
  `internal/tuikit/tuikittest/keys.go` (new), tests of both (new),
  `internal/debugger/tui/theme.go`, `internal/debugger/tui/key_parser.go`,
  `internal/debugger/tui/compose.go`, `internal/debugger/tui/tuitest/keys.go`
- **Design refs:** 9.2

**Context.** The viewer needs four small things that are in the debugger's
packages, which it must not import.

**Implement.**

- `tuikit.Paint` with its methods and `tuikit.NewPaint`, from `theme.go`;
  `tuikit.KeyName`, from `key_parser.go`; `tuikit.FitLine`, from `fitLine` in
  `compose.go`. Move the code and the comments unchanged, apart from words that
  only make sense in the debugger.
- `internal/debugger/tui` keeps its names: `type Paint = tuikit.Paint`, and
  `NewPaint`, `KeyName` and `fitLine` as functions of one line that call
  `tuikit`. No other file of that package changes.
- `tuikittest.ParseKey(name string) tea.KeyPressMsg` and
  `tuikittest.TypedKeys(text string) []tea.KeyPressMsg`, from
  `tuitest/keys.go`, which keeps both names as functions of one line. The panic
  message says `tuikittest`.

**Constraints.** `tuikit` imports nothing of this repository. `tuikittest`
imports nothing of it either. Do not move `KeyMap`, `KeyParser`, `Theme` or
`Scroller`.

**Done when.** `tuikit` has tests of `Paint` (an empty paint returns its text, a
bold one ends with a reset), `FitLine` (cut, pad, a wide character at the edge,
a line break) and `KeyName` (`g`, `G`, `ctrl+d`, `shift+tab`, `alt+left`,
`space`, each made with `tuikittest.ParseKey`). All the debugger's tests pass
with no golden file changed.

#### T3 — Record links, headings and examples in the lines of `render`

- **Status:** `[x] merged in 2fdf0a3`
- **Depends on:** nothing
- **Files:** `internal/doc/render/{render,write,wrap,inlines,blocks,page}.go`,
  `internal/doc/render/structure_test.go` (new)
- **Design refs:** 8, 5.1

**Context.** `render` makes `[]Line`, each of `Span{Text, Style}`. The viewer has
to know which text is a link, which lines wrapping made, which are headings and
which are of an example. This task does the prose. T4 does the links that pages
make themselves.

**Implement.**

- The types `Link` and `CodeBlock`, `Span.Link`, and `Line.Continued`, `Heading`,
  `Anchor` and `Code`, as the code block of design 8 has them, comments included.
- `newLinkSpan(text string, style Style, link *Link) Span` beside `newSpan`.
- `newLine` joins neighbors only when both their `Style` and their `Link` pointer
  are equal.
- `prefixLine` and `replaceIndent` return a line that keeps `Continued`,
  `Heading`, `Anchor` and `Code` of the line that they are given.
- `func (p *pass) linkTo(id string) *Link` returns a new `Link` with the
  `ID()` of the thing that the index has for id, and nil when it has none.
- `flatten` takes the link that its inlines are in and gives it to every span.
  `ref` makes one with `linkTo` and `url` makes one with `URL: in.Href`: one
  `Link` for each inline, so all the spans of a link share the pointer. A `ref`
  whose id the index does not have has no `Link`, and keeps its underline. The
  ` (href)` that follows the text of a url is part of the link.
- `splitWords` keeps the `Link` of its pieces. `word.Sep` becomes a `Span`, a
  space with the style and the link that the pieces of the gap have in common.
  The link is nil when they do not all have the same pointer.
- `wrap` sets `Continued` on every line but the first. `tableLayout.Lines` makes
  its lines anew, so no line of a table is `Continued`: keep it so.
- `heading` sets `Heading` to the level of the block and `Anchor` to its anchor.
  `pageDeclaration` sets `Heading` 1 on each of its lines. `pageSection` sets
  `Heading` 2 on its label. The signatures under `OVERLOADS` are not headings.
- `code` makes one `*CodeBlock` with `b.Text`, and another with `*b.Output`. Every
  line of the text, its blank lines included, has the first, and every line of
  the output has the second. The line `Output:` and the blank lines around it
  have none.
- `WriteANSI` writes neighbors of equal `Style` as one run, with one sequence and
  one reset. Compare the `Style`, not the parameters that `sgr` returns: spans
  of different styles were two runs before, and stay so.

**Constraints.** What `WritePlain` and `WriteANSI` write does not change by a
byte. No golden file changes. Do not add links to signatures, rows or lists.

**Done when.** `structure_test.go` (`package render_test`) checks, with the
builders of `fixture_test.go`: a link of several words that wraps has one pointer
on both lines, and on the spaces between its words but not on the space after
it; two links to one thing side by side have two pointers; a link with code in
it has one pointer over two styles; a `ref` to an unknown id has none; a url has
its address; `Continued` in a paragraph, in an item of a list, and not in a
table; the headings of a page and of a doc, with anchors; an example that starts
an item of a list keeps its `Code`; the blank line inside an example has it; two
bold spans with different links are written as one run. All existing tests of the
package pass unedited.

### Wave 2

#### T4 — Make links of what the pages and lists name

- **Status:** `[x] merged in 8d98f77`
- **Depends on:** T3
- **Files:** `internal/doc/render/page.go`, `page_signature.go`, `page_func.go`,
  `page_const.go`, `page_struct.go`, `page_type.go`, `page_package.go`,
  `page_topic.go`, `page_see_also.go`, `list.go`, `page_kinds_test.go`,
  `page_links_test.go` (new), `list_test.go`
- **Design refs:** 5.1, 8

**Context.** T3 gave spans a `Link`. The page of a thing also names things that
are not links of its prose: the types of a signature, the keys of a list. These
get a `Link`, with their style unchanged, so no underline, and they are not added
to the targets of `SEE ALSO`.

**Implement.**

- `pageType`, `pageTypeSuffix`, `pageSigParam` and `pageSignature` take a
  `style Style` and return `[]Span`. `pageSigReturns` returns `[][]Span`. The name
  of a type is a link when the index has it (`p.linkTo`). The `?` after it and the
  `...` before it are not part of the link.
- `pageDeclaration(lines ...[]Span) []Line`. Its callers pass
  `[]Span{newSpan(text, Bold)}`, and the types with `Bold`. A line with no text
  is still left out.
- `pageRow` gets `Link *Link`, the link of its name, and `Pieces []Span`, which
  is laid out in place of `Text` when it is not nil. The padding after a name
  and the indent before it are not part of the link. Both `pageRowsAligned` and
  `pageStackedRows` do this.
- The links, by section: `SEE ALSO`, `CONTENTS`, and the members of a package
  link the name of each row. `ERRORS` links the type (`p.linkTo(e.Type)`).
  `USED BY` links each key. `FIELDS` links the name of the field to its page and
  the type to its own. `TAKEN BY` links the package and each function, with the
  `, ` between functions not linked: this is what `Pieces` is for. `Field of
  KEY.` links KEY and not the period.
- `ListConfig.All bool`: with `Terminal`, the list does not stop at 20 things,
  and has no `… and N more` line. The summaries are still cut. Without
  `Terminal` it changes nothing.
- The key of a row of `SearchList` is a link, its padding is not.
- `func (*Renderer) ThingList(things []lookup.Thing, cfg ListConfig) []Line`: a row
  for each thing, as `SearchList` lays them out, with no label and no limit.
- Export `listSummary` as `Summary`.

**Constraints.** No golden file changes, and what is written does not change by a
byte. `TestPageKindsDeclarations` requires the declaration to be one span. It now
requires the joined text of the spans to be the same, and every span to be
`Bold`. No other assertion of an existing test is loosened.

**Done when.** `page_links_test.go` checks the links of a page of each kind of
thing on the fixtures of the package, as pairs of text and id: every row of the
table of design 5.1, a nullable type, a variadic parameter, an unknown type that
is plain, and a narrow width (40) where the rows are stacked. It checks that
`SEE ALSO` lists nothing new. `list_test.go` covers `All`, `ThingList` and the
link of a key.

#### T5 — Highlight `b3` examples in `render`

- **Status:** `[x] merged in 8c3a37e`
- **Depends on:** T1, T3
- **Files:** `internal/doc/render/render.go`, `write.go`, `blocks.go`,
  `highlight.go` (new), `highlight_test.go` (new), `render_test.go`, the `.ansi`
  files of `internal/doc/render/testdata`
- **Design refs:** 7.6, 8, D4

**Context.** `code` in `blocks.go` lays out a code block as plain text. The
language's lexer (`parser.Tokens`, with `parser.ClassOf` of T1) says what each
part is.

**Implement.**

- `Style` becomes `uint16`, with `Keyword`, `String`, `Number` and `Comment`
  after `Code`.
- `sgr`: a `Keyword` is bold and magenta (`1;35`), a `String` green (`32`), a
  `Number` cyan (`36`), a `Comment` dim and italic (`2;3`). The attributes come
  first, in the order of today, then the color. With no color, the attributes
  stay: a keyword is bold, a comment dim and italic, the others plain.
- `highlight(text string) (rows [][]Span, ok bool)`: the spans of each row of
  text, which is split at `"\n"`. It is false when the text does not lex. The
  spans of a row, joined, are the row. A token that spans rows (a raw string) is
  cut at the line breaks. What no token covers is white space, or a comment: the
  blanks before a comment are plain, and the comment is `Comment`.
- `codeLines` uses it when the block's `Lang` is `b3`, for the text and never for
  the output. It replaces `"\r\n"` with `"\n"` before. The trimming of blank rows
  and of the white space at the end of a row gives the same text as today. The
  indent of the page stays a plain span.
- The package comment of `render` lists what the package imports: add
  `internal/parser`, with the reason of design 8.

**Constraints.** `.txt` golden files do not change. An `.ansi` one changes only in
the lines of a `b3` example. Rewrite them with `go test ./internal/doc/render
-update`, and read the diff.

**Done when.** Tests cover: each class, a comment after code and one alone on its
line, a raw string over three rows, a text that does not lex (plain, whole), a
`sh` block (plain), the output (plain), trailing white space, and the new rows of
`TestWriteANSI`, with and without color.
`go list -deps ./internal/doc/render` does not have
`github.com/dcaiafa/bag3l/internal/doc` or `.../internal/stub/parser2`.

#### T6 — The page model of the viewer

- **Status:** `[x] merged in 0c466c7`
- **Depends on:** T3
- **Files:** `internal/doc/viewer/doc.go`, `cells.go`, `page.go`, and their tests
  (all new)
- **Design refs:** 5.2, 7.2, 7.3, 9.1

**Context.** The viewer shows the `[]render.Line` of a page. This task turns them
into something that can be asked where the links are, what a cell is, and where a
piece of text is. It draws nothing.

**Implement.** `doc.go` has the package comment. `cells.go`:

```go
type cellPos struct{ Line, Col int }
func (a cellPos) Before(b cellPos) bool
type cellRange struct{ Line, From, To int }

// glyph is a character as it is drawn.
type glyph struct {
	Text       string // A tab is four spaces.
	Col, Width int
	Start      int // The byte of the text of the line where it starts.
	Span       int // The index in Line.Spans.
}
func glyphs(l render.Line) []glyph
```

Cut the text with `ansi.FirstGraphemeCluster(text, ansi.GraphemeWidth)`. A cluster
of width 0 is added to the glyph before it. `page.go`:

```go
func newPage(id string, width int, lines []render.Line) *page
func (p *page) ID() string
func (p *page) Width() int                    // The width that it was laid out for.
func (p *page) Len() int
func (p *page) Line(i int) render.Line
func (p *page) LineWidth(i int) int
func (p *page) Indent(i int) int              // The column of the first cell that is not blank; 0 for a line with no text.
func (p *page) Snap(pos cellPos) cellPos      // The nearest position that is the start of a glyph; column 0 of an empty line.
func (p *page) Links() []pageLink             // In the order of the page: {Link *render.Link; Start cellPos}.
func (p *page) LinkAt(pos cellPos) int        // An index of Links, or -1.
func (p *page) CurrentLink(pos cellPos) int   // Design 5.2: LinkAt, or the link that starts the line when pos is in the blank before it.
func (p *page) Headings() []pageHeading       // {Line, Level int; Text, Anchor string}.
func (p *page) AnchorLine(anchor string) (int, bool)
func (p *page) CodeAt(line int) *render.CodeBlock
func (p *page) Text() string
func (p *page) Pos(offset int) cellPos        // The cell of a byte of Text.
func (p *page) Cells(start, end int) []cellRange // The cells of Text[start:end], one range for each line.
func (p *page) Place(pos cellPos) place
func (p *page) Find(pl place) cellPos
```

- Two links are one when their `*render.Link` is the same pointer.
- `Text` joins the lines with `"\n"`. When the next line is `Continued`, the
  joint is one space instead, and the spaces that start that line are left out.
  The cell of a joint is the one after the last of its line, and `Cells` leaves
  joints out. A tab is one byte of `Text` and four cells.
- A `place` finds a position again in the same page at another width:

  ```go
  type place struct {
  	Heading int // The index in Headings of the last one at or above the line; -1: none.
  	Chars   int // How many characters that are not blank are between the start of that heading's line and the position.
  	Up      int // For a line with no text: how many lines it is above the next line with text. Otherwise 0.
  	Col     int // The column, when the position is in the blank at the start of its line, or on a line with no text; -1 otherwise.
  }
  ```

  `Find` looks for the character number `Chars` (from 0) after the heading. The
  position is that of the character, or, when `Col` is not negative, the line
  `Up` lines above it at column `min(Col, Indent)`. When there is no such
  character, it is the last one of the page. A line that has only `-` and spaces
  is the rule of a table, as wide as its columns: it counts as a line with no
  text.

**Constraints.** Imports of this repository: `render` only. The page does not
change after `newPage`, and does not change the lines. Methods that take a
line outside the page return the zero value, and do not panic.

**Done when.** Tests build lines by hand, and also with `render.New(...).Page`
over a small model. They cover every method: a wide character, a combining
accent, a tab; a link over two lines, found from both; two adjacent links; the
current link from column 0 and not from the blank inside a line; text over a
wrap; `Cells` over a wrap (two ranges); and for each position of a page of prose,
lists and examples, `Find(Place(pos)) == pos` when pos is on a character or at
column 0. A page laid out at 80 and at 40 has the same character at
`Find(Place(pos))`.

#### T7 — The keys and the text input

- **Status:** `[x] merged in 5523af3`
- **Depends on:** T2
- **Files:** `internal/doc/viewer/keys.go`, `input.go`, and their tests (new)
- **Design refs:** 6.1, 6.4, 7.3, 7.4

**Context.** The bindings are data, from which both the dispatch and the help are
made. The two searches need a line to type in. T6 creates the package comment of
the same new package, so do not write one.

**Implement.** `keys.go`:

```go
type action int
type binding struct {
	Keys   []string // As tuikit.KeyName spells them.
	Action action
	Help   string
}
var bindings = []binding{ ... }
func actionOf(key string) (action, bool)
func keyLabel(key string) string // "ctrl+d" is "Ctrl-d", "down" is "↓", "alt+left" is "Alt-←".
```

One binding for each action, in this order:

| Action | Keys | Help |
| --- | --- | --- |
| `actDown` | `j` `down` | Line down |
| `actUp` | `k` `up` | Line up |
| `actLeft` | `h` `left` | Cell left |
| `actRight` | `l` `right` | Cell right |
| `actLineStart` | `0` | Start of the line |
| `actLineEnd` | `$` | End of the line |
| `actHalfDown` | `ctrl+d` | Half a page down |
| `actHalfUp` | `ctrl+u` | Half a page up |
| `actPageDown` | `space` `pgdown` `ctrl+f` | Page down |
| `actPageUp` | `pgup` `ctrl+b` | Page up |
| `actTop` | `g` `home` | Top |
| `actBottom` | `G` `end` | Bottom |
| `actCenter` | `z` | Put the line of the cursor in the middle |
| `actNextLink` | `tab` | Next link |
| `actPrevLink` | `shift+tab` | Previous link |
| `actFollow` | `enter` | Follow the current link |
| `actBack` | `backspace` `H` `ctrl+o` `alt+left` | Back |
| `actForward` | `L` `alt+right` | Forward |
| `actParent` | `u` | Up: the parent in the header |
| `actHome` | `i` | The home page |
| `actOutline` | `o` | The outline of the page |
| `actFind` | `/` | Search in the page |
| `actNextMatch` | `n` | Next match |
| `actPrevMatch` | `N` | Previous match |
| `actEndFind` | `esc` | End the search in the page |
| `actSearch` | `s` | Search all the documentation |
| `actCopyExample` | `y` | Copy the example under the cursor |
| `actCopyKey` | `Y` | Copy the key of the page |
| `actHelp` | `?` `f1` | Help |
| `actRedraw` | `ctrl+l` | Redraw |
| `actSuspend` | `ctrl+z` | Suspend |
| `actQuit` | `q` `ctrl+c` | Quit |

The other labels of `keyLabel`: `↑` `←` `→`, `Space`, `PgDn`, `PgUp`, `Home`,
`End`, `Tab`, `Shift-Tab`, `Enter`, `Backspace`, `Esc`, `F1`. A key of one
character is itself.

`input.go`, a line of text to edit, on `bubbles/v2/textinput`. `promptLine` in
`internal/debugger/tui/prompt.go` shows how to set one up with no prompt and no
cursor of its own; do not import it.

```go
func newLineInput() *lineInput
func (l *lineInput) Value() string
func (l *lineInput) SetValue(text string)   // The cursor goes to the end.
func (l *lineInput) SetWidth(w int)         // Cells, the one of the cursor included.
func (l *lineInput) Key(msg tea.KeyPressMsg)
func (l *lineInput) Paste(text string)      // Line breaks become spaces.
func (l *lineInput) Draw() string
func (l *lineInput) CursorX() int           // The cell of the cursor in Draw.
```

**Constraints.** The commands that the text input returns are dropped, and its
`Paste` key is unbound: with it the text input starts a program.

**Done when.** Tests check that no key is bound twice, that every action from
`actDown` to `actQuit` has one binding with a help text, that
`tuikit.KeyName(tuikittest.ParseKey(k)) == k` for every key, that every key has a
label, and the input: typing, Backspace, Left, a paste with a line break, `ctrl+v`
changing nothing, and `CursorX` with a wide character and with a text wider than
the input.

### Wave 3

#### T8 — The home page, and the documentation of the changes to `render`

- **Status:** `[x] merged in 6a6084f`
- **Depends on:** T4, T5
- **Files:** `internal/doc/render/home.go` (new), `home_test.go` (new),
  `internal/doc/render/testdata/home*.txt` (new), `specs/doc_cli.md`
- **Design refs:** 4.3, 12

**Implement.** `func (r *Renderer) Home() []Line`:

- `Bag3l documentation`, bold, `Heading` 1.
- The topics, in one section for each value of `Topic.Section` that has any, in
  the order `language`, `library`, `programs`, `tools`, with the label in upper
  case. A topic with another section comes under `OTHER`, last. In a section
  they are by `Order`, then `Title`. The row is the key and the title.
- `TYPES`: the things of `lookup.KindBuiltinType`, by key, ignoring case.
- `PACKAGES`: the packages by key, with `global` first, named `builtins`.
- A row is a `pageRow` whose name is a link. Each section is laid out with
  `pageRows(p, rows, pageIndent, pageKeyGap)`, and the parts are joined with
  `pageJoin`.

In `specs/doc_cli.md`: section 6.2 says that examples are highlighted at a
terminal, with the looks of design 7.6; section 12 marks the highlighting as
done, and says that the viewer is designed in `specs/docs-tui.md`; section 13.2
gets the SGR parameters; in section 14, question 2 says that `Renderer.Home`
exists and that `--doc-get` does not print it. Keep the style of the document:
plain English, 80 columns.

**Done when.** A golden file at 80 and one at 40, on a model with topics in two
sections, `global`, and a package with a long id. Tests of the order, the
headings and the links. An empty model gives the title alone.

#### T9 — The looks, and drawing a line

- **Status:** `[x] merged in 81670d2`
- **Depends on:** T2, T5, T6
- **Files:** `internal/doc/viewer/theme.go`, `draw.go`, and their tests (new)
- **Design refs:** 5.2, 5.4, 7.6, 9.1

**Implement.**

```go
// look is what a cell is; its paint has the looks of all of it.
type look struct {
	Style                render.Style
	Link, Match, Current bool
}
func newTheme(colors bool) *theme
func (t *theme) Paint(l look) tuikit.Paint // Made once for each look, and kept.

type lineOptions struct {
	Left, Width int           // The cells [Left, Left+Width) are drawn.
	Current     *render.Link  // The current link, or nil.
	Matches     []cellRange   // Those of this line; Line is not looked at.
	Selected    bool          // The whole row is in reverse video, to its end.
}
func (t *theme) DrawLine(l render.Line, o lineOptions) string // Exactly Width cells.
```

A look is merged in this order, each over the one before:

1. The style: `Bold`, `Italic`, `Dim` as attributes; `Code` cyan; `Keyword`
   magenta and bold; `String` green; `Number` cyan; `Comment` dim and italic.
   **`Underline` is ignored**: a link is drawn by its `Link`.
2. `Link`: underlined, bright blue.
3. `Match`: bold, underlined, yellow.
4. `Current`: reverse video.

With `colors` false there is no color, and the attributes stay. Use the 16 ANSI
colors of lipgloss (`lipgloss.BrightBlue`, ...), as `themeRoles` in
`internal/debugger/tui/theme.go` does.

`DrawLine` gets its cells from `glyphs`, joins neighbors of one look in one run,
and pads with spaces. A wide character that an edge cuts is drawn as spaces. A
run of a link with a `URL` is between `ansi.SetHyperlink(url)` and
`ansi.ResetHyperlink()`.

**Constraints.** A `Paint` ends with a full reset, so one is never put in
another. `theme` is the only place of the package with a color.

**Done when.** Tests check the text of a drawn line with `ansi.Strip`, that its
width is exact in every case (short, long, scrolled, wide characters at both
edges), and the sequences of: a plain link, a bold link that is current, a match
that covers half a link, a link in code, a selected row, a url, and each with no
colors.

#### T10 — The window: the cursor and the scroll

- **Status:** `[x] merged in 595022c`
- **Depends on:** T6
- **Files:** `internal/doc/viewer/window.go`, `window_test.go` (new)
- **Design refs:** 4, 4.2, 6.1

**Implement.**

```go
func newWindow(p *page, w, h int) *window
func (n *window) Page() *page
func (n *window) Cursor() cellPos
func (n *window) Top() int
func (n *window) Left() int
func (n *window) Height() int
func (n *window) SetSize(w, h int)
func (n *window) MoveTo(pos cellPos)           // Scrolls the least that shows it.
func (n *window) JumpTo(pos cellPos)           // The same when it is in view; otherwise its line goes to the middle.
func (n *window) ShowAtTop(line int)           // The cursor at column 0 of line, and line the first of the window.
func (n *window) Restore(pos cellPos, top int)
func (n *window) Down(lines int)               // Negative: up.
func (n *window) Right(cells int)              // Negative: left.
func (n *window) LineStart()
func (n *window) LineEnd()
func (n *window) HalfPage(dir int)             // 1 down, -1 up.
func (n *window) FullPage(dir int)
func (n *window) ToTop()
func (n *window) ToBottom()
func (n *window) Center()
func (n *window) Scroll(lines int)             // The wheel.
func (n *window) Place() string                // "Top", "42%", "Bot" or "All".
```

- Invariants, after every method: the cursor is on a glyph of the page
  (`page.Snap`), its line is in the window, and `0 <= Top <= max(0, Len-h)`.
- `Down` keeps the wanted column: the one of the last move that was not vertical.
  A shorter line puts the cursor at its end, and a longer one after it puts it
  back. After `LineEnd` the wanted column is the end of every line. `Right`
  goes by characters, and stops at both ends of the line.
- `HalfPage` moves the window and the cursor by `max(h/2, 1)` lines, `FullPage`
  by `h`. Each of the two stops at its end, so at the last page the cursor
  still goes to the last line.
- `ToTop` and `ToBottom` put the cursor at column 0 of the first and the last
  line.
- `Scroll` moves the window, and the cursor only when its line leaves: to the
  nearest line in view, with the wanted column.
- `Left` is `max(0, col + width of the glyph - w)`: the least that shows the
  cursor. It is not kept.
- `Place`: `All` when the page is not longer than the window, `Top` and `Bot` at
  the ends, and otherwise `Top*100/(Len-h)` and `%`.

**Done when.** Tests of each method and rule, on pages of lines made by hand, and
one that runs a fixed random sequence of 2,000 calls on pages of 0, 1, 5 and 100
lines, and checks the invariants after each. A page of no lines does not panic.

#### T11 — The history, and the matches of a search in the page

- **Status:** `[x] merged in 1dcfbc7`
- **Depends on:** T6
- **Files:** `internal/doc/viewer/history.go`, `find.go`, and their tests (new)
- **Design refs:** 7.1, 7.2, 7.3, 7.4 (the last paragraph)

**Implement.** `history.go`:

```go
// entry is a page and the place in it.
type entry struct {
	ID     string
	Width  int     // The width that the page had: Cursor and Top are right at it.
	Cursor cellPos
	Top    int
	Place  place   // For another width.
}
func newHistory(first entry) *history
func (h *history) Current() entry
func (h *history) Update(e entry)          // Replaces the current one.
func (h *history) Push(e entry)            // Drops the ones after the current.
func (h *history) Back() (entry, bool)     // Moves, and returns the entry that it reaches.
func (h *history) Forward() (entry, bool)
func (h *history) CanBack() bool
func (h *history) CanForward() bool
```

`find.go`:

```go
// query is what a search in the page looks for. The zero query is no search.
type query struct { ... }
func textQuery(text string) query   // The text as it is.
func wordsQuery(term string) query  // Any of the words of term, whole.
func (q query) IsZero() bool
func (q query) Text() string        // As it was typed.

func newFound(p *page, q query) *found
func (f *found) Len() int
func (f *found) Start(i int) cellPos
func (f *found) At(pos cellPos) int                                 // The match that pos is in, or -1.
func (f *found) From(pos cellPos) int                               // The first at or after pos, or else the first; -1: there is none.
func (f *found) Step(pos cellPos, dir int) (i int, wrapped bool)    // The next after pos, or the previous before it; -1: there is none.
func (f *found) Cells(line int) []cellRange
```

- `textQuery` compiles `regexp.QuoteMeta(text)`, with `(?i)` in front when text
  has no capital (`text == strings.ToLower(text)`), and looks in `page.Text()`.
  An empty text is the zero query, and so is a term with no word.
- `wordsQuery` cuts the term, and the text of the page, at every character that
  is not a letter or a digit, in lower case, as `splitWords` in
  `internal/doc/lookup/search_text.go` does. A match is a whole word of the page
  that is one of the words. So `read` matches in `read_all`, and not in
  `reader`.
- `Step` compares the start of a match with pos.

**Done when.** Tests: the history (push after back drops, both ends, update), and
on a page with a wrapped paragraph: a match over two lines has cells on both, a
capital, a special character (`f(x)`), `From` and `Step` with their wraps, no
match, the zero query, and the words.

### Wave 4

#### T12 — The header and the status line

- **Status:** `[x] merged in 59b553d`
- **Depends on:** T4, T9
- **Files:** `internal/doc/viewer/chrome.go`, `chrome_test.go` (new)
- **Design refs:** 4.1, 4.2

**Implement.**

```go
type crumb struct{ Label, ID string }
func crumbsOf(index *lookup.Index, id string) []crumb // From the home page, "Docs", to id.
func parentOf(index *lookup.Index, id string) string  // The ID of the last crumb but one; "" for the home page too.

type zoneKind int // zoneBack, zoneForward, zonePage, zoneHelp.
type zone struct {
	From, To int // Cells [From, To) of the header.
	Kind     zoneKind
	ID       string // For zonePage.
}
type headerInfo struct {
	Crumbs              []crumb
	CanBack, CanForward bool
}
func (t *theme) DrawHeader(h headerInfo, w int) (string, []zone)

type statusInfo struct {
	Left  string // What the caller chose, by the order of design 4.2.
	Count string // "2/7", or "".
	Place string
}
func (t *theme) DrawStatus(s statusInfo, w int) string
func linkText(index *lookup.Index, l *render.Link) string // "→ Regex  Represents a …", or "→ https://…".
```

- The header is `" ‹ ›  "`, the crumbs with ` › ` between, and `? help` at the
  right edge. The arrows are bold when they work and dim when not, and have a zone
  either way. The crumbs but the last have the look of a link, and a zone. The
  separators are dim. The rest is plain.
- The parents are those of the table of design 4.1. The struct of a field is its
  id without `"." + Name`. A label is the key of the thing, and `builtins` for
  the package `global`. A parent that the index does not have is left out.
- Crumbs that do not fit, with a cell before `? help`, are dropped from the left
  after `Docs`, and `…` takes their place. If `Docs › … › last` does not fit, the
  last label is cut with `…`. If there is no room for `? help` beside `Docs`, it
  is left out.
- The status line has `Left` at the left, cut with `…` to leave two cells before
  the right part, which is `Count`, two spaces and `Place`, and ends at the
  right edge. Both functions return exactly w cells, for any w from 1.

**Done when.** Tests at 80, 40 and 20 cells: the header of the home page, a
package, `builtins`, a function of it, a field, a topic, and a path that is too
long; each zone covers the text that it is for; the status line with a long
`Left`; `linkText` for an entity, a topic, a thing with no summary and a url.

#### T13 — The parts of an overlay

- **Status:** `[x] merged in 9bfe607`
- **Depends on:** T9
- **Files:** `internal/doc/viewer/list.go`, `layer.go`, and their tests (new)
- **Design refs:** 6.3, 7.4, 7.5

**Implement.** `list.go`:

```go
type listRow struct {
	Line       render.Line
	Selectable bool
}
func newRowList(t *theme) *rowList
func (l *rowList) SetRows(rows []listRow) // Selects the first that can be, and goes to the top.
func (l *rowList) SetSize(w, h int)       // Keeps the selection in view.
func (l *rowList) Selected() int          // -1: none.
func (l *rowList) Select(i int)           // Nothing, when row i cannot be selected.
func (l *rowList) Move(n int)             // By n rows that can be selected, stopping at the ends.
func (l *rowList) Page(dir int)
func (l *rowList) Scroll(n int)           // Moves the view and not the selection.
func (l *rowList) RowAt(y int) int        // The row that is drawn at y, or -1.
func (l *rowList) Draw() []string         // Exactly h rows of w cells.
func (t *theme) DrawBox(title string, rows []string, w int) []string
```

- When no row can be selected, `Move` and `Page` scroll.
- Moving to the first row that can be selected also shows the rows above it.
- A line that is wider than w is cut with `…`. The selected row is drawn with
  `lineOptions.Selected`.
- `DrawBox` puts a frame around rows of `w-4` cells: `┌ Search ───┐`, `│ row │`,
  `└───┘`. The frame is dim and the title bold.

`layer.go`:

```go
// layer is what has the input in place of the page: an overlay, or the prompt of the search in the page.
type layer interface {
	Resize(w, h int)                                         // The room for its rows, the frame included.
	Key(name string, msg tea.KeyPressMsg) (open bool)        // False: it is done, and is closed.
	Paste(text string)
	Click(x, y int) (open bool)                              // A cell of its rows.
	Wheel(rows int)
	Cancel()                                                 // Something else closes it: what Esc does.
	View() layerView
}
type layerView struct {
	Rows   []string    // Drawn from the row under the header; none for the prompt.
	Status string      // The left of the status line.
	Cursor layerCursor
}
// layerCursor is where the cursor of the terminal is. The zero one is hidden.
type layerCursor struct {
	Shown    bool
	InStatus bool // X is a cell of the status line; otherwise X and Y are of Rows.
	X, Y     int
}
```

A layer acts on the viewer through functions that it is made with, so that none
of them knows the `Viewer`.

**Done when.** Tests of the list: rows that cannot be selected are skipped both
ways, the ends, paging, scrolling away from the selection and coming back with a
move, a click position, a resize, an empty list, a list with nothing to select.
The box at 80 and at 20 cells has rows of exactly that width.

### Wave 5

#### T14 — The viewer: pages, links, history

- **Status:** `[x] merged in 3fe0fd7`
- **Depends on:** T7, T8, T10, T11, T12, T13
- **Files:** `internal/doc/viewer/viewer.go`, `mouse.go`, `help.go`,
  `find_prompt.go`, `search.go`, `outline.go`, `copy.go`, `harness_test.go`,
  `fixture_test.go`, `viewer_test.go` (all new)
- **Design refs:** 1, 4, 5.2 to 5.4, 6.1, 7.1, 7.2, 7.7, 9.1

**Context.** This task joins the pieces of the package into a `tea.Model`. The
tasks of wave 6 and T19 fill in one file each, and do not edit `viewer.go`, so
the methods below have to be there with these names.

**Implement.** `viewer.go` has `Config`, `New` and `Viewer`, as design 9.1. The
screen is 80 by 24 until the first `tea.WindowSizeMsg`.

- **Opening.** `New` resolves `cfg.Key` with `Index.Resolve`. An empty one is the
  home page. One that names nothing opens the home page, and calls
  `openSearch(cfg.Key)`.
- **Layout.** `render.New(render.Config{Index, Width})` with a width of
  `min(max(w, 40), 80)`, and `Home()` or `Page(thing)`. A section of a topic
  opens the page of the topic (its `Topic().ID`), at the line of its anchor.
- **The frame.** Header, window, status line, and the rows of the layer over the
  window from its first row. `tea.View` has `AltScreen`, `MouseMode:
  tea.MouseModeCellMotion`, and `Cursor`: that of the page, that of the layer when
  there is one, or none. Under 20 columns or 5 rows the frame is `too small` in
  the middle, with no cursor, and only `actQuit` works.
- **Input.** `tea.KeyPressMsg`: the message on the status line is dropped, then
  `ctrl+l` (`tea.ClearScreen`) and `ctrl+z` (`tea.Suspend`) work everywhere, then
  the layer has the key if there is one, and otherwise `actionOf`.
  `tea.PasteMsg` goes to the layer. A `tea.MouseClickMsg` drops the message, and
  with a layer is given to it when it is on its rows (left button), and otherwise
  calls `Cancel` and closes it. `tea.MouseWheelMsg` with a layer is `Wheel(±3)`.
  With no layer both go to `v.mouse(msg)`.
- **The status line.** The first of: the layer's `Status`, the message, the
  current link (`linkText`), the search in the page. With a search active, that is
  `/regex  2 of 7`, or `/regex  7 matches`, or `/regex  no match`, and when it is
  not at the left the count at the right is `2/7`, or `-/7`.

The methods that the other files use:

```go
func (v *Viewer) open(id string)                  // A new entry (design 7.1).
func (v *Viewer) jump(line int)                   // A new entry in this page, with line at the top.
func (v *Viewer) followLink(l *render.Link) tea.Cmd
func (v *Viewer) goBack()
func (v *Viewer) goForward()
func (v *Viewer) say(message string)
func (v *Viewer) copyText(text, message string) tea.Cmd // tea.SetClipboard, and the message.
func (v *Viewer) setQuery(q query)                // The matches of this page; the cursor does not move.
func (v *Viewer) stepMatch(dir int)               // n and N, with the messages.
func (v *Viewer) setLayer(l layer)                // Resizes it to min(w, 80) and h-2.
```

- `open` of the page that is open goes to its top and adds nothing; with a
  section it adds an entry. The query is kept, and its matches are found in the
  new page.
- Back and forward restore `Cursor` and `Top` when the width is the one of the
  entry. Otherwise the cursor is at `page.Find(Place)`, and at the same row of the
  window as before (`Cursor.Line - Top`). A resize that changes the width of the
  page does the same.
- `actNextLink` goes to the link after the current one, or after the cursor when
  there is none, with `JumpTo`, and goes around. `actPrevLink` is the opposite.
- Following a url is `copyText(url, "copied "+url)`.
- The messages, exactly: `no link here`, `no links in this page`, `nothing to go
  back to`, `nothing to go forward to`, `no search: type / to start one`,
  `no match: foo`, `search hit the bottom, continuing at the top`, `search hit the
  top, continuing at the bottom`. The last two are the debugger's.
- `actParent` on the home page, and `actHome` there, go to its top.

The files that later tasks fill in, each with a method that says `not implemented
yet`: `mouse.go` `mouse(msg tea.Msg) tea.Cmd` (which does nothing); `help.go`
`openHelp()`; `find_prompt.go` `openFind()`; `search.go` `openSearch(term
string)` and `type searchMemory struct{}`, the type of the field `v.search`;
`outline.go` `openOutline()`; `copy.go` `copyExample() tea.Cmd` and `copyKey()
tea.Cmd`. `viewer.go` calls all of them.

`harness_test.go`, used by all the later tests of the package:

```go
func newHarness(t *testing.T, cfg Config, w, h int) *harness // Sends the size.
func (h *harness) Press(keys ...string)     // tuikittest.ParseKey names.
func (h *harness) Type(text string)
func (h *harness) Click(x, y int)           // The left button.
func (h *harness) Wheel(up bool)
func (h *harness) Resize(w, h int)
func (h *harness) Frame() string            // View, without sequences: h rows of w cells.
func (h *harness) Raw() string              // View, with them.
func (h *harness) Cursor() (x, y int, ok bool)
func (h *harness) Clipboard() []string
func (h *harness) Quit() bool
func (h *harness) FindText(text string) (x, y int) // The first cell of text in Frame; fails the test when it is not there.
```

It runs the command that `Update` returns, and knows `tea.QuitMsg` and the
message of `tea.SetClipboard`, whose type is not exported:
`internal/debugger/tui/tuitest/harness.go` shows how to recognize it. It ignores
the messages of `tea.ClearScreen` and `tea.Suspend`, and any other one fails the
test. After every step it checks that the frame has h rows of w cells.

`fixture_test.go` has `fixtureDocs() *model.Docs`, a small model for all the tests:
the packages `global`, `str` and `encoding/json`; the builtin types `Str`, `Int`
and `Regex`; `str.replace` with two overloads, an example with an output, and a
`ref` in its doc whose text wraps at both 80 and 50 columns; `str.LinesOptions`
with a field; `print`; and a topic `guide` of at least 60 lines with five
sections at levels 2 and 3, a table, a url, a link to one of its own sections,
and a word (`zebra`) that nothing else in the model has. The other tasks may use
all of it and must not change it.

**Constraints.** No goroutine, no timer, no cache of pages. Imports: `lookup`,
`render`, `model`, `tuikit`, and never `internal/doc`.

**Done when.** `viewer_test.go` covers: the key of a page, a section, an empty
key; every key of the page that moves; Enter on a link in the prose from both of
its lines, on a type in a signature, and at column 0 of a row of a package; the
current link in the status line; Tab around the ends; back to the exact place,
forward, and forward dropped by a new page; a link to a section of the open page;
`u` from a field to the home page; a resize from 100 to 50 columns and back that
keeps the cursor on the same character and the same row, in the open page and in
the history; the url copied; the query kept over a link (through `setQuery`); too
small, and back; `q`.

### Wave 6

#### T15 — The mouse on the page, and the help

- **Status:** `[x] merged in 64bf365`
- **Depends on:** T14
- **Files:** `internal/doc/viewer/mouse.go`, `help.go`, `mouse_test.go` (new),
  `help_test.go` (new)
- **Design refs:** 6.3, 6.4, 7

**Implement.** `mouse(msg)`, with no layer open:

- A left click on a cell of a link follows it (`page.LinkAt`, not
  `CurrentLink`). On other text it puts the cursor on that cell, with the scroll
  to the side counted, and past the end of a line at its last character. Under
  the last line it does nothing.
- In the header it does what the zone under it says: back, forward, open the
  page, help. On the status line it does nothing.
- The wheel is `window.Scroll(±3)`. `tea.MouseBackward` and `tea.MouseForward`
  are back and forward, anywhere.

`openHelp()` opens a layer titled `Help`, made from `bindings`: a row for each,
with the labels of its keys, separated by a space, in a column, and its help. When
the room inside the frame is less than 60 cells, a binding takes two rows, the
keys and then the help 4 further in. Then a blank row, `MOUSE` in bold, and these
two sentences, wrapped: `Click a link to follow it, and the header to go back,
forward or up.` and `Hold Shift (Option in iTerm2) to select text.` It is as high
as its rows, up to the room. The keys that scroll: `j` `k` `↓` `↑` `space`
`pgdown` `pgup`, by row and by page. `esc`, `q`, `?`, `f1` and `ctrl+c` close it. A click
on it does nothing. Its status is `↑↓ scroll   Esc close`.

**Done when.** Tests with the harness: a click on each half of a link that wraps,
on text, past the end of a line, on each zone of the header, on a line that is
scrolled to the side; the wheel takes the cursor along; both buttons; the help
shows every binding (scrolling to the end), at 80 and at 40 columns, and each of
its keys; a click outside closes it, and is not also a click on the page.

#### T16 — The search in the page

- **Status:** `[x] merged in 689833c`
- **Depends on:** T14
- **Files:** `internal/doc/viewer/find_prompt.go`, `find_prompt_test.go` (new)
- **Design refs:** 4.2, 7.3

**Implement.** `openFind()` opens a layer with no rows. Its status is `/` and the
`lineInput`, with the cursor in the status line.

- It keeps the query, the cursor and the top that there were when it opened.
- After each change of the text: `setQuery(textQuery(text))`, and the cursor
  jumps to `found.From(the cursor at the start)`. With no match, or an empty
  text, the cursor and the top are those of the start.
- `enter` closes it and keeps the query. With no match it says `no match: foo`.
  With an empty text the search ends. `esc`, `ctrl+c` and `Cancel` put back the
  query, the cursor and the top. Backspace in an empty text is `esc`.
- A click and the wheel do nothing in it (`Click` returns true); it has no rows,
  so the viewer closes it on any click.

**Done when.** Tests with the harness: typing moves the cursor and highlights
(look at `Raw`); a phrase over two lines, highlighted on both; a capital; `esc`
after a search that moved far, and with an earlier search active; `enter`, then
`n` and `N` around both ends with their messages; two matches in one line are two
steps; an empty text ends a search; the search goes on in the next page after a
link, and the cursor there does not move by itself; `esc` on the page ends it; the
count at the right when a link has the left.

#### T17 — The search of all the documentation

- **Status:** `[x] merged in 6564ccf`
- **Depends on:** T14
- **Files:** `internal/doc/viewer/search.go`, `search_test.go` (new)
- **Design refs:** 1 (the second picture), 7.4, D6

**Implement.** `openSearch(term string)` opens a layer titled `Search`, as high as
the room. With a term it searches for it. With `""`, which is what the key `s`
gives, it has the term, the results and the selection that it had when it was
last closed. `searchMemory` keeps them.

- The first row is `> `, the `lineInput`, and at the right the number of things
  found (nothing while the term is blank). Then a blank row, and a `rowList`.
- The rows are `SearchList(index.Search(term), ListConfig{Terminal: true, All:
  true, Width: inner + 1})`, where inner is the width inside the frame. A row with
  a link can be selected, and opens the `ID` of the link. The others cannot.
- A term that is blank: one row, `Type a name, a keyword of the language, or
  words of the text.` No match: `no documentation matches "uper"`, and when
  `index.Suggest(term)` gives anything, a blank row, `DID YOU MEAN` in bold, and
  its `ThingList`.
- `up` `down` `ctrl+p` `ctrl+n` `pgup` `pgdown` move the selection. `enter` opens
  the selected thing and closes. `esc` and `ctrl+c` close. Every other key goes
  to the input, and a change of the term searches again. A click on a row that can
  be selected opens it.
- When it opens with a term, that term is **fresh**: it is drawn in reverse
  video, and the first character typed, or a paste, replaces it. `left`, `right`
  and `backspace` make it ordinary and then edit it. Moving the selection leaves
  it fresh.
- Opening a thing that is under `MENTIONED IN` (its match has the tier
  `lookup.TierText`): after `v.open(id)`, `v.setQuery(wordsQuery(term))`, and the
  cursor jumps to the first match from where it is.
- The status is `↑↓ select   Enter open   Esc close`. The cursor is in the input.

**Constraints.** `searchMemory` lives in the `Viewer`, and not in a global. A
resize keeps the term and the selection.

**Done when.** Tests with the harness: typing finds, and `enter` opens; the
selection skips the label; `s`, `down`, `enter` opens the second result of the
last search; a fresh term replaced, and edited; a misspelling, and one of its
suggestions opened; `zebra` opens `guide` with the cursor on the word and the
search active; `esc` leaves the page as it was; back after opening a result
returns to the page before the search; a click on a row, on the label, and
outside; `New` with a key that names nothing; a resize to 40 columns and back.

#### T18 — The flag `--docs`

- **Status:** `[x] merged in 0b7ecdf`
- **Depends on:** T14
- **Files:** `cmd/bag3l/docs.go` (new), `doc.go`, `main.go`, `doc_test.go`,
  `docs_test.go` (new), `doc_main_test.go`, `docs_child_linux_test.go` (new),
  `docs_linux_test.go` (new), `pty_linux_test.go`
- **Design refs:** 9.3, 10, 11 ("The command"), V20

**Implement.**

- `docFlags` gets `docs`, a flag named `docs` whose `Value` is `new(bool)`, with
  the description `Browse the documentation in a full-screen viewer, from KEY if
  one is given`. `Requested` includes it.
- `Validate`: `--docs` with any other flag is `--doc-get cannot be used with
  --docs`, with the name of the other flag. Its first argument is the key, and a
  second is `--docs takes one key: unexpected argument "file"`. The errors of the
  other two flags do not change.
- `main.go`: the usage has `bag3l --docs [KEY]` before the lines of the other two,
  and `main` calls `runDocs` for it.
- `docs.go`:

  ```go
  type docsConfig struct {
  	Key      string
  	Load     func() (*model.Docs, error)
  	Terminal bool // The standard input and output are both terminals.
  	NoColor  bool
  	Stderr   io.Writer
  }
  func runDocs(cfg docsConfig) int
  ```

  It checks `Terminal` first: `Error: --docs needs a terminal; use --doc-get or
  --doc-search`, status 2. Then it loads: `ErrNoDocs` and other errors as in
  `runDoc`. Then it runs `tea.NewProgram(viewer.New(...), tea.WithContext(ctx),
  tea.WithoutSignalHandler())`, with `tea.WithColorProfile(colorprofile.Ascii)`
  when `NoColor`, as `runTUI` in `tui_session.go` does.
- Signals: a context with a cause and `cancelOnTermination`, as
  `runDebugCommand` in `debug_cmd.go` has. A SIGINT from outside cancels it too,
  with `terminated{syscall.SIGINT}`; do this in `docs.go`, and do not change
  `cancelOnTermination`, which the debugger needs as it is. When the cause of the
  context is a `terminated`, the status is 128 plus the signal and nothing is
  printed. Any other error of the program is `Error: ...` and 2.

**The test at a terminal** (Linux). The binary that the tests build has no
documentation, so the test binary runs itself as the command:

- `docs_child_linux_test.go`, in `package main`, has an `init` that, when the
  environment has `BAG3L_DOCS_CHILD=1`, calls `os.Exit(runDocs(...))` with
  `docTestDocs` (in `doc_test.go`) as `Load`. It has to be an `init`: `TestMain`
  would build the command first, and `os.Exit(0)` inside a test panics.
- `pty_linux_test.go`: split `startAtATerminal` so that a new function,
  `startCmdAtATerminal(t, cmd *exec.Cmd) *atATerminal`, has all of it but the
  making of the command. It also takes the size of the terminal, set with
  `TIOCSWINSZ` to 24 rows and 80 columns before the start: a new pseudo-terminal
  is 0 by 0, and the viewer would say `too small`. `startAtATerminal` does not
  set a size, as today.
- `docs_linux_test.go`, in `package main_test`: start `os.Args[0]` with the
  variable, wait for `Bag3l documentation`, and type `q`: status 0. Again, with
  SIGTERM: status 143. Again, with SIGINT: status 130. Each time the mode of the
  terminal is the one from before, and the output has the sequences that leave
  the alternate screen (`\x1b[?1049l`) and the mouse mode (`\x1b[?1002l`).

**Constraints.** `TestDependencies` passes unedited.

**Done when.** `docs_test.go` covers `Validate` and `runDocs` with no terminal, no
documentation and a failing `Load`. `doc_main_test.go` has the usage line, the
usage errors, and `--docs` with no terminal. On macOS, `GOOS=linux go vet
./cmd/bag3l` passes, and the report says whether the Linux tests ran. To run them
with Docker, from the worktree:

```
docker run --rm -v "$PWD":/src -w /src golang:1.27 go test ./cmd/bag3l -run 'AtATerminal|TestDocs'
```

Tech lead: if no Docker daemon is running, do not start one. Say in the final
report that these tests have not run, and that CI, which is on Linux, will run
them on the first push. Check by hand at a terminal after the merge: `make
build`, then `./bag3l --docs`, `q`, and the same with `kill` from another
terminal. If you have no terminal to do it at, say so.

### Wave 7

#### T19 — The outline, and copying

- **Status:** `[x] merged in 9527ad1`
- **Depends on:** T15, T16, T17
- **Files:** `internal/doc/viewer/outline.go`, `copy.go`, `outline_test.go` (new),
  `copy_test.go` (new)
- **Design refs:** 6.2, 7.5

**Implement.**

- `openOutline()` opens a layer titled `Outline`, as high as its rows, up to the
  room. It has a row for each heading of the page, with its text, two cells
  further in for each level after the first. Neighbors of level 1, which are the
  signatures of one function, are one row, the first. The row that is selected is
  that of the last heading at or above the cursor. The keys are those that move in
  the search (`j` and `k` too), `enter` or a click jumps (`v.jump(line)`), and
  `esc`, `q`, `o` and `ctrl+c` close. The status is that of the search.
- `copyExample()` copies `page.CodeAt(line of the cursor).Text`, with `copied 142
  bytes` (`1 byte`), or says `no example here`.
- `copyKey()` copies the key of the thing of the page, with `copied str.replace`.
  On the home page it says `no key here`.

**Done when.** Tests with the harness: the outline of `guide` with the levels, the
one selected in the middle of the page, a jump and back; that of `str.replace`
has its signature once; a click. `y` in the program, on a blank line in it, in
the output, on `Output:`, and in the prose; `Y` on a function, on a topic, and at
home.

#### T20 — Check the viewer over the repository's documentation

- **Status:** `[x] merged in 3c51de1`
- **Depends on:** T15, T16, T17
- **Files:** `internal/doc/viewer/repository_test.go` (new),
  `internal/doc/render/page_repo_test.go`
- **Design refs:** 11 ("The repository's documentation")

**Implement.** `repository_test.go`, in `package viewer`, builds the model once
with `doc.Build("../../..")`, as `page_repo_test.go` does. A test may import
`internal/doc`; the package may not. No golden files, and nothing that depends on
which things exist or how many.

- At widths 80 and 40: every thing opens (`New` with its id), and its page has a
  frame that is not empty. For a section, the cursor is on the heading with its
  anchor.
- Every link of every page has an address, or an `ID` that the index has.
- From the home page, following links only, every thing is reached. Use the
  pages (`page.Links`), not the keys. A section is reached by a link to it.
- For every page, on the first cell of each line: `Find(Place(pos))` is pos at
  the same width.

In `page_repo_test.go`: every `b3` block of the model lexes (`parser.Tokens`), at
any depth, in the docs of packages, entities, overloads and topics.

**Constraints.** If one fails because of the documentation or of code that is
already merged, report it, and do not change either.

**Done when.** The tests pass, and take less than 3 seconds together.

#### T21 — Write it down

- **Status:** `[x] merged in e3d692d`
- **Depends on:** T18
- **Files:** `specs/docs-tui.md`, `specs/docs.md`, `specs/doc_cli.md`, `CLAUDE.md`,
  `README.md`
- **Design refs:** 12

**Implement.**

- `specs/docs-tui.md`: the sentence that nothing is implemented goes. A new
  section after 13, "Details that the implementation settled", has the
  assumptions of this plan and the entries under "Findings" that change or
  complete the design. Design 9.1 has the file names of today, and 9.2
  `tuikittest`.
- `specs/docs.md`, section 2.4: the row of the TUI browser says that it is
  `bag3l --docs`, designed in `specs/docs-tui.md`, with no tree.
- `specs/doc_cli.md`: section 12 says that the viewer exists.
- `CLAUDE.md`: `bag3l --docs [KEY]` beside `--doc-get`, with the need for a binary
  with documentation; `internal/doc/viewer` and `internal/tuikit` in the
  architecture; that the golden frames of the viewer are rewritten with `go test
  ./internal/doc/viewer -update`; and `viewer` in the sentence about what never
  imports `internal/doc`.
- `README.md`: `--docs`, only if it mentions `--doc-get`.

**Constraints.** Plain English, 80 columns, in the style of each file. Read the
code for what you say about it.

**Done when.** `grep -rn "implemented yet" specs/docs-tui.md` finds nothing, and
every name that the texts mention exists in the code.

### Wave 8

#### T22 — Golden frames

- **Status:** `[x] merged in 65ab2b6`
- **Depends on:** T19
- **Files:** `internal/doc/viewer/frames_test.go` (new),
  `internal/doc/viewer/testdata/` (new)
- **Design refs:** 11 ("Frames")

**Implement.** A golden file for each frame, `testdata/<name>.golden`, compared by
a helper with an `-update` flag, as `golden_test.go` of `internal/doc/render`
does. The model is `fixtureDocs`. Each frame is `harness.Frame()`, and under it a
line `cursor: x,y` or `cursor: hidden`.

- At 80x24, 120x40 and 40x12: `str.replace` with the cursor on a type; the
  package `str`; `guide` at one of its sections; the home page; the search with
  results and `MENTIONED IN`; the outline; the help.
- At 80x24: the search with suggestions; the prompt of the search in the page,
  with a match; `str.replace` as `Raw()`, with colors, and with `Colors: false`,
  where no sequence sets a color.

**Done when.** The files are committed, and the junior has read each one and
compared it with the pictures of design 1 and 4. Anything that looks wrong is
reported with the frame, and not fixed in this task.

## Acceptance

By the lead, after T22:

1. `make test` is green, and `go vet ./...` and `GOOS=linux go vet ./...` pass.
2. The dump of the baseline script differs from `before.txt` only in the escape
   sequences of examples. This shows it, since no text may have changed:

   ```
   python3 -c 'import re,sys; a,b=[re.sub(rb"\x1b\[[0-9;]*m",b"",open(f,"rb").read()) for f in sys.argv[1:]]; print("same text" if a==b else "DIFFERENT")' SCRATCH/before.txt SCRATCH/after.txt
   ```

3. A fresh agent that wrote none of it reads `internal/doc/viewer` against the
   design, section by section, and lists what is missing or different. Fix what it
   finds, or write it under "Findings" with the reason.
4. The final report names what was not checked: the Linux tests and the look at a
   real terminal, if they were not.

## The baseline script

Write it to the scratch directory as `docdump.py`. It is not committed on its own.

```python
import json, os, pty, subprocess, sys
from concurrent.futures import ThreadPoolExecutor

# docdump.py BAG3L DOCS_JSON OUT: what --doc-get writes for every thing, piped and at a terminal.
bag3l, docs, out = sys.argv[1:]
d = json.load(open(docs))
ids = [x["id"] for k in ("packages", "entities", "topics") for x in d[k]]
ids += [t["id"] + "#" + h["anchor"] for t in d["topics"] for h in t["headings"]]
env = {k: v for k, v in os.environ.items() if k != "NO_COLOR"}


def at_terminal(args):
    master, slave = pty.openpty()
    p = subprocess.Popen(args, stdin=slave, stdout=slave, stderr=slave, env=env)
    os.close(slave)
    data = b""
    while True:
        try:
            chunk = os.read(master, 65536)
        except OSError:
            break
        if not chunk:
            break
        data += chunk
    p.wait()
    os.close(master)
    return data


def dump(run):
    args = [bag3l] + run
    piped = subprocess.run(args, capture_output=True).stdout
    return b"=== " + " ".join(run).encode() + b"\n" + piped + b"--- terminal\n" + at_terminal(args)


runs = [["--doc-get", i] for i in ids]
runs += [["--doc-search", t] for t in ("read file", "for", "uper", "time")]
with ThreadPoolExecutor(6) as pool, open(out, "wb") as f:
    f.writelines(pool.map(dump, runs))
```

## Findings

The lead adds, for each merged task: the commit, what differs from the task and
why, and what a later task has to know.

### T1 (2084cb1)

As written. `parser.Class`, its five constants and `parser.ClassOf(typ int)` are
in `internal/parser/class.go`, and the Source pane of the debugger uses them. No
golden file changed. `EXEC_WS` and `FORMAT` have no class, as before.

### T2 (e814e4b)

As written. `internal/tuikit` has `Paint` (with `NewPaint`, `Apply`, `Open`,
`Close`), `KeyName` and `FitLine`; `internal/tuikit/tuikittest` has `ParseKey` and
`TypedKeys`. The debugger keeps its names: an alias for `Paint` and one-line
functions for the others. No golden file changed.

### T3 (2fdf0a3)

As written, but the type that design 8 called `Code` is `CodeBlock`: the package
has a constant `Code` already, the style of inline code. The field is `Line.Code`.
The design and this plan are changed to match (a72363a).

- `withSpans(l, spans...)` gives a line other spans, in normal form, and keeps
  what else the line says. `prefixLine` and `replaceIndent` use it.
- A blank line of an example has its `Code`, so it is not the zero `Line`. Look
  at `len(line.Spans)` to see whether a line is blank.
- `flatten(inlines, style, link, out)`: a page passes a nil link.
- The baseline comparison after the merge: identical, byte for byte. The junior
  also compared the 293 pages at 120, 80, 60 and 40 columns, plain and ANSI with
  and without color: identical.

### T4 (8d98f77)

As written, with three small helpers (`pageRowText`, `pageJoinSpans` and
`pageFieldOwner`) and a fix of the comment of `padTo`.

- A link that a page makes itself has no style; a link of the prose has
  `Underline`. Both have a `Link`.
- The rows of `SearchList` and `ThingList` have `Link{ID: thing.ID()}` on the key
  only. The label `MENTIONED IN` and the blank line have no link.
- `ThingList` has no limit, so `ListConfig.All` changes nothing in it.
- The baseline comparison after the merge: identical, byte for byte. The junior
  also compared every page and some lists at 80, 60, 40 and 24 columns.

### T5 (8c3a37e)

As written, with a fuzz test (`FuzzHighlightKeepsTheText`) that checks that a
`b3` block has the text that a `text` block has.

- `codeLines(block, indent, b3 bool)` highlights when `b3` is true.
- An f-string or an exec literal with no end lexes, so it is highlighted as far
  as it goes. A string with no end does not, and its block is plain.
- The braces of a hole of an f-string, and a format in it (`%05d`), are plain:
  their tokens have no class. The tokens in the hole are highlighted as anywhere.
- The baseline comparison: piped, nothing changed. At a terminal 1,928 lines did,
  all of examples, and only in their escape sequences.
- **The "same text" check of "Acceptance" needs one more step on macOS.** The
  pseudo-terminal sometimes makes `\r\r\n` of a line break, where a write fills
  its buffer, and the longer output moves those places. Replace `\r\r\n` with
  `\r\n` in both files first. With the translation of line breaks off
  (`ONLCR`), no page has a `\r`.

### T6 (0c466c7)

As written. The questions about one line are answered by a small type,
`pageLine`, in `cells.go`.

- A tab is told apart before the clusters of no width: `ansi` gives it width 0.
  A cluster of no width that starts a line goes in front of the next glyph.
- `Snap` clamps the line as well as the column. It gives the last glyph for a
  column past the end, and the zero position on an empty page.
- Outside the page, `Line`, `LineWidth`, `Indent` and `CodeAt` give zero values,
  and `LinkAt` and `CurrentLink` give -1. `AnchorLine("")` is false.
- `len(Text())` is a valid offset of `Pos`: the cell after the last.
- `Links` and `Headings` return the page's own slices, not to be changed.
- **Changed:** a line of dashes is the rule of a table only when it is not of an
  example and wrapping did not make it. The outputs of the examples of
  `str.repeat` and `str.lines` have such lines, and their number of dashes does
  not depend on the width.
- `Find(Place(pos))` gives the start of the rule of a table for any position on
  it. History restores the cursor itself at the same width, so it matters after
  a change of width only.
- For tests: `renderedPage(t, id, width)` lays out a thing of a small model,
  whose topic `topic:table` has two links to `str`, one in a cell and one in `SEE
  ALSO`.

### T7 (5523af3)

As written in `keys.go`. `actionOf` returns the zero action with `false`, and the
actions start at 1.

- **Changed:** `lineInput` uses the text input of bubbles to edit only, with no
  width, and scrolls and draws the line itself. With a width of its own the text
  input drew more cells than its width: after narrowing it, after wide
  characters typed in front of a line, and at a width of 1.
- `SetWidth(w)` counts the cell of the cursor. `Draw` gives exactly w cells with
  no style, and "" until a width is set. `CursorX() < w`.
- A character wider than the line is drawn as a blank.
- The text input moves by characters of the text (runes), so `←` inside an
  accented letter made of two may not move the cursor that is drawn.
- **`ansi.Truncate` can return more cells than it is given** (x/ansi 0.12.0): it
  counts `1️⃣` as one cell and `ansi.StringWidth` as two. Cut text with
  `ansi.FirstGraphemeCluster(text, ansi.GraphemeWidth)`, as `glyphs` does.
- `ansi.StringWidth` can count one cell less than was drawn when a rare format
  character (U+0600) is right before the padding.

### T11 (1dcfbc7)

As written, with `query.Indexes(text)`, the bytes of the matches in a text.

- A match starts at the first cell that it has, and what has no cell is no match.
  It matters for a text that starts with a space: the space that stands for a wrap
  is past the end of its line, where the cursor cannot be, and `n` would not get
  past a match there.
- `From` and `Step` compare the start of a match with the position. A cursor
  inside a match is after it. `At` looks at all the cells of a match.
- With one match, `Step` from it gives the same match, with `wrapped` true.
- A text that is not valid UTF-8 gives a query that matches nothing, and is not
  the zero query.

### T10 (595022c)

As written.

- `h` is the height of the window, which is that of the screen less 2. A size
  smaller than 1 is 1.
- `SetSize` and `Center` keep the wanted column. `Right(0)` and `Down(0)` change
  nothing.
- `Restore` with a `top` that does not show the cursor scrolls the least that
  does.
- With a window narrower than the glyph under the cursor, `Left` is past the start
  of the glyph. The screen has at least 20 columns, so it cannot be seen.
- Design 9.1 has `window` in `view.go`, with the drawing. It is in `window.go`, and
  the drawing in `draw.go` (T9). T21 corrects the table.

### T8 (6a6084f)

As written.

- The golden files are `home.txt` and `home_40.txt`.
- The orders are total: topics by order, title and id; types by key with case
  ignored, and then as they are; packages byte by byte.
- `specs/doc_cli.md` section 9 also said that `render` imports `model` only. It now
  names `lookup` and `internal/parser`.

### T9 (81670d2)

As written. `lineOptions.LookOf` gives the look of a glyph, and `drawRuns` joins
the cells that are alike.

- A selected row has `Current` in the look of every cell, the padding included, so
  `look` has no field for it.
- The attributes add up: a match in a comment is bold, underlined, dim and italic.
- A link to the web that wraps, or that a match divides, is several hyperlinks to
  the same address.
- `theme` keeps its paints in a map, and is not safe for concurrent use.
- Lip Gloss writes the underline twice (`4;94;4`). The tests have these bytes, so
  a new version of it can change them with nothing to see.

### T12 (59b553d)

As written.

- Every zone covers its text and no more: an arrow is one cell. What is left out of
  a path, the `…` and the last crumb have none.
- Crumbs are dropped one at a time. The last label is cut only when there is
  nothing more to drop, and keeps one character before its `…`.
- What the task left open for a narrow header: when the path does not fit beside `?
  help` even with its last label cut, `? help` is left out and the path has the
  whole width. At 20 columns only the home page has it.
- The status line is plain text. When its right part does not fit, `Left` is left out
  and the row is cut at its end.
- `linkText` names the package `global` by its key, `global`, which `--docs` takes.
  Only the path and the lists of the pages call it `builtins`.
- `chromeCut(text, room)` cuts a text with `…`, and `chromeWidth` counts its cells
  as `glyphs` does, for the files that come after.

### T13 (9bfe607)

As written.

- The size of a list can be 0, as it is for the search on a screen of 5 rows: `Draw`
  has no rows, and everything else works.
- `Page(dir)` selects the farthest row that is at most a height away, or the next one
  when all are farther. The view scrolls the least that shows it.
- `Move(n)` brings the selection back in view even when it does not change.
- `SetRows` keeps a copy of the slice.
- `listCutLine(line, w)` cuts a line of spans with `…`. A wide character that does not
  fit leaves its cell free after the `…`.
- `DrawBox` is nil for fewer than 4 cells.
- `layer.go` says what the viewer does with each method: `Key` gets every key but
  `ctrl+l` and `ctrl+z`, and `Cancel` is not called after `Key` or `Click` returned
  false.
- For T16: `lineInput.Draw` pads to its width, so an input as wide as the screen
  would always make `DrawStatus` cut the prompt. It has to be narrower by what is at
  the right.

### T14 (3fe0fd7)

- The drawing is in `frame.go` (`View`, `header`, `drawWindow`, `drawStatus`,
  `screenCursor`, `tooSmall`, `layerWidth`, `layerRows`), and the rest in `viewer.go`.
  Methods of `Viewer` that later tasks use: `open(id)`, `jump(line)`, `followLink`,
  `here() entry`, `restore(e)` (neither changes the history), `goBack`, `goForward`,
  `say`, `copyText`, `setQuery`, `stepMatch`, `jumpToMatch(from) bool`, `setLayer`,
  `currentLink`, `header() (string, []zone)`.
- Opened at a section (`--docs errors#faults`), `New` can lay the page out only for a
  screen of 80 by 24. So the heading goes to the top of the window again at the first
  size that is not too small (the field `opening`).
- While the screen is too small (under 20 columns or 5 rows) only the keys that quit do
  anything, also with an overlay open, and the message of the status line stays. The
  text is cut under 9 columns.
- An overlay closes when its `Key` or `Click` returns false, unless the call opened
  another one. A click of the left button outside its rows is `Cancel`, and nothing
  more. Other buttons do nothing. On a screen of more than 80 columns the page goes on
  beside the overlay.
- The rows of a layer must be `min(w, 80)` cells wide: the frame does not fill them.
- The harness (`harness_test.go`) has also `Send`, `Paste`, `Row`, `Status`, `Viewer` and
  `TB`, and checks the size of the frame after each step. It fails on a command that
  returns a message that it does not know, `tea.Batch` included.
- The comment of `fixtureDocs` (`fixture_test.go`) lists the things, the anchors and the
  words that tests can count on.

### T16 (689833c)

As written. `findPrompt` is a layer that is made with three functions: `search`, `keep`
and `revert`.

- Each change of the text goes back to the place of the start first, so what is shown
  does not depend on what was typed on the way. The place is an `entry` (`here`,
  `restore`), so `Esc` is right also after a resize.
- The input is 17 cells narrower than the layer (`findPromptReserve`): the count and the
  place at their widest, and the gap before them.
- Until something is typed, the matches of the earlier search and their count are shown.
  A key that only moves in the text does not search again.
- Known, and left: `restore` sets the wanted column to that of the cursor. So after
  `$`, `/` and `Esc`, `j` keeps the column and not the end of the line. Back and forward
  do the same.
- Known, and left: only the key that is named `backspace` closes an empty prompt. In a
  terminal whose Backspace key sends `ctrl+h`, that key edits the text and does nothing
  in an empty one.

### T15 (64bf365)

As written.

- **A help text can be cut.** With one row for each binding from 60 cells inside the
  frame, as the task says, the text of `z` needs 67: it ends in `…` on a screen of 64 to
  70 columns. At 40 columns two texts are cut, those of `z` and `y`. To show them whole,
  a long text would wrap, and a binding would take two rows whenever one is not enough.
  It is a small change of `help.go`, for the user to decide.
- Only a click on the link itself follows it. The blank before the link of a row puts
  the cursor there, though that link is then the current one.
- A click on a link does not move the cursor first, so Back finds it where it was.
- The back and forward buttons do nothing while an overlay is open.
- The help keeps the number of its first row in view when the screen changes its size.
- `newHelpLayer(theme)` is the simplest overlay: a `rowList` with nothing to select.

### T17 (6564ccf)

As written. `searchLayer` gets `open(id, words)` and `keep(searchMemory)`, so it does not
know the `Viewer`.

- `searchMemory` has the term and the id of the selected thing. The results are found
  again from the term, since the documentation does not change.
- The scroll of the list is not kept, only the selection: opened again, a selection that
  is past the first screenful is in the last row in view. A resize brings the list back
  to it too.
- The number is `0` when nothing matches, and is left out for a term that is only spaces.
- At 40 columns a long key in the list leaves a few cells for the summaries (`Ret…`): the
  rows of `SearchList` share the column of the keys.
- `searchLinkID(line)` gives the id of the thing of a row. `chromeLine(text)` makes a line
  of plain text.
- A room of three rows (a screen of 5) has the line of the term and no list: `down` and
  `enter` still work.

### T18 (0b7ecdf)

As written, with one addition.

- **Added: SIGQUIT.** V20 says that the terminal is given back however the viewer ends.
  Go ends a process at SIGQUIT without telling Bubble Tea, which would leave the terminal
  in raw mode. So `docsRunProgram` takes it as `runTUI` does: it kills the program, which
  gives the terminal back, and sends the signal again. The status is then 2, with Go's
  dump of the goroutines.
- `docLoad(load, stderr)` in `doc.go` is what `runDoc` and `runDocs` share.
- A flag after the key is a second argument, since the flags of `bag3l` end at the first
  one: `--docs str --debug` is `--docs takes one key: unexpected argument "--debug"`.
- `startCmdAtATerminal` takes the size of the terminal as its third argument, and
  `atATerminal.before` is the mode from before the start.
- **The Linux tests have not run**: this is a Mac, and no Docker daemon was running. They
  compile (`GOOS=linux go vet ./cmd/bag3l`). The junior ran a copy of them that was ported
  to macOS, five times, and they passed. CI will run them on the first push.
- Checked on macOS with the built `./bag3l` at a pseudo-terminal of 24 by 80, looking at
  the status, the mode of the terminal and the sequences that leave the alternate screen
  and the mouse mode: `q` 0, `Ctrl-c` 0, SIGTERM 143, SIGINT 130, SIGHUP 129, SIGQUIT 2.
- Checked again after the merge, with all of wave 6, by a script that reads the output as
  a terminal does: the same statuses, `Ctrl-z` and `fg`, clicks and the wheel, both
  searches, a change of size there and back, `NO_COLOR`, a KEY that names nothing, a
  section, and the output piped. Nobody has looked at it in a terminal application.

### T19 (9527ad1)

As written.

- The layer asks for the headings each time (`headings func() []pageHeading`), and a row
  has the index of its heading. A change of width while the outline is open lays the page
  out again, which moves the lines of the headings but not their order.
- The status line is the constant of the search, `searchStatus`.
- Opened in a room that is lower than the outline, it shows the selected row with the
  least scroll, so that row can be the last in view.
- The junior checked over every page of the repository, at every width from 40 to 80, that
  the first line is a heading, that the levels, the texts and the order of the headings are
  the same at every width, and that neighbors of level 1 are neighbor lines.
- What is copied is the text of the documentation as it is: it has no line break at its
  end.

### T20 (3c51de1)

As written. All the tests pass: they found nothing wrong with the documentation or the
code.

- A thing "opens" when its id resolves to it and the window shows its page from the right
  line. That the frame is not empty would not do: a key that does not resolve opens the
  home page.
- The pages are opened on a screen of 12 rows, lower than the 24 that `New` assumes, so
  that a section near the end of a page is seen to go to the top again. Today none is near
  enough: `errors#faults` is 42 lines from the end.
- The test of the examples visits 355 `b3` blocks, as many as the JSON has.
- The five tests take 0.7 seconds together.

### T21 (e3d692d)

As written. The new section is 14, with 14.1 the screen, 14.2 keys and mouse, 14.3 the
searches, 14.4 the outline and copying, 14.5 pages and 14.6 the code. The lead added 14.4,
since T19 was merged at the same time.

- **Two requirements said more than the design does, and were reworded.** V18 (the keys of
  the debugger mean the same) holds for the keys that move, search, copy and help. By the
  table of 6.1, `Tab`, `Ctrl-c`, `s`, `o`, `i` and `Space` mean something else. V19 (nothing
  by a color alone) does not hold for strings, numbers and inline code, by 7.6: with no
  color they are plain.
- Other sentences of the design that were not true of the code are corrected: 4.2 (an
  overlay has the left of the status line too), 5.2 (a match on a link is yellow), 6.3 (a
  click on a row of the help does nothing), 7.4 (`--doc-search` stops at 20 at a terminal
  only), 7.7 (the times), 8 (a heading can be of level 3 or more), 9.1 (the files), 9.2,
  9.3 and 10 (the signals, and documentation that does not load) and 11.
- `specs/doc_cli.md` 13.5 and 13.6 had a sentence each that `--docs` made untrue.
- Only the debugger calls `tuikit.FitLine`: the viewer cuts its lines by glyph. The comment
  of `tuikit` says so.
- `README.md` does not mention `--doc-get`, so it is as it was.

### T22 (65ab2b6)

As written: 26 files. The junior and the lead read each one, and found no cell that is
wrong. `outline` opens from `guide#patterns`, so that its selection is not the first row.

- The files are plain text but for the two of `str.replace` with escape sequences. The look
  of the selected row of an overlay is checked by the tests of the overlays, and that of a
  match by those of `draw.go`.
- `git diff --check` reports the spaces at the ends of the lines, which are meant.
- **Seen in the frames, as the plan and the design have it, and left for the user to judge:**
  - Under an overlay the status line still has the place in the page at the right. Below a
    help that has more rows than the screen, `Top` reads as the place in the help, and the
    box looks complete. Only `↑↓ scroll` says that there is more. The place in the overlay
    would say more there.
  - At 40 columns a signature is cut at the edge with no mark that it goes on (section 4: it
    scrolls sideways with the cursor).

### Acceptance (ccad0b5)

Done on macOS, after T22.

1. `make test` is green in both of its passes, and `go vet ./...` and `GOOS=linux go vet
   ./...` pass.
2. The dump of the final binary has the same text as `before.txt`, once `\r\r\n` is folded
   (see T5). No piped line differs. At a terminal 1,928 lines do, every one a line of a `b3`
   example. It is the dump of after T5, byte for byte.
3. An agent that wrote none of it read the viewer against the design as it was before there
   was code (`ce7297b`), and tried it at a pseudo-terminal. No feature was missing. It then
   read the fixes, and compared two viewers with the same input, one of which went to other
   sizes and back 80,460 times: no difference on a page.
   - **Fixed:** the place of the reader went up the page with many changes of width, since
     each took it anew from the cursor. Now it stays until the reader moves (design 7.2; the
     fields `restored` and `restoredAt` of `Viewer`). The help scrolls with all the keys that
     move over the lines of a page. There are frames of a topic from its top. `page.Pos` and
     `window.Height`, which only tests called, are gone.
   - **Written down:** what the design did not say, or said wrongly, in its sections 5.3, 6.4,
     7.2, 7.3, 8 and 14.2, and in section 9 of `specs/doc_cli.md`. V18 and V19 have the
     words that were settled again, with their exceptions.
   - **Left, for the user to decide**, in section 14.7 of the design: a match on a type of a
     signature is not seen without colors; a result of the search that is the open page adds
     nothing to the history; the place at the right of the status line under an overlay; the
     texts of the help that are cut. Each needs a choice that a reader sees, or changes what
     was settled.
     **Decided since, and done:** without colors a match is italic too; such a result adds an
     entry; an overlay shows its own place, without the count of the search in the page; the
     texts of the help wrap. Section 14.7 no longer lists them.
   - **Left, too rare to matter:** a term that starts with a combining character makes its row
     of the search one cell too wide or too narrow. A change of size takes the list of an
     overlay back to its selection, and the help to its top when all of it was in view.
4. **Not checked:** the tests of `docs_linux_test.go` have not run, since there is no Docker
   daemon here. They compile, `GOOS=linux go vet` passes, and a copy that was made to build
   on macOS passed. CI runs them on the first push. The viewer was used at a pseudo-terminal,
   through a small emulator, and not in a terminal application or in tmux: how the colors,
   the hyperlinks, the clipboard and the selection with Shift look there is not checked. No
   panic was provoked.
