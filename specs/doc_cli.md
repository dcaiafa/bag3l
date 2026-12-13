# Documentation on the command line

This document specifies how the `bag3l` binary carries the user documentation
and shows it at the console: `bag3l --doc-get KEY` prints the documentation of
one thing, like `go doc`, and `bag3l --doc-search TERM` lists what matches a
term. It builds on `specs/docs.md`, which defines the sources, the checks of
`docgen` and the JSON; this is the "Serving" phase of its section 9, for the
command line. The TUI browser, the website and the debugger's `doc NAME` come
later and reuse the parts of section 9 here.

## 1. The user's view

```
$ bag3l --doc-search upper
func     str.to_upper  Returns s with every letter mapped to its upper case.

MENTIONED IN
func     str.to_title  Returns s with every letter mapped to its title case.

$ bag3l --doc-get str.to_upper
str.to_upper(s Str) Str

    Returns s with every letter mapped to its upper case.

        import "str"

        print(str.to_upper("héllo"))

    Output:

        HÉLLO

SEE ALSO
    str.to_lower  Returns s with every letter mapped to its lower case.
    str.to_title  Returns s with every letter mapped to its title case.
```

`make build` builds a `bag3l` with the documentation. A plain `go build` or
`go install` builds one without it, which says so when asked for a doc:

```
$ bag3l --doc-get print
bag3l was built without documentation; build it with "make build"
```

## 2. Requirements

| # | Requirement |
| --- | --- |
| R1 | The binary carries the documentation: `--doc-get` and `--doc-search` read no file. |
| R2 | The documentation adds little to the binary: it is embedded compressed. |
| R3 | The binary carries the built documentation, never its sources: no Markdown, no `.stubgen`, and none of the code that parses them (`internal/doc`, `internal/stub/parser2`). |
| R4 | Nothing generated is committed: a documentation edit changes no generated file in the repository, and two branches that edit documentation do not conflict on one. |
| R5 | `go build` and `go install` keep working, without documentation. |
| R6 | Every key that `--doc-get` or `--doc-search` prints can be given to `--doc-get` as it is. A name listed under its package (the members of a package, `TAKEN BY`) is not a key: the package it is under completes it. |
| R7 | The output reads well at a terminal and stays plain text when piped. |

## 3. Decisions

| # | Decision |
| --- | --- |
| D1 | The embedded documentation is the JSON of `specs/docs.md` section 7, compact and gzipped, as one file: `internal/doc/docdata/docs.json.gz`. |
| D2 | The file is not committed. `make build` (and `make install`) generate it with `docgen` and build with the tag `bag3ldocs`, which embeds it; without the tag the binary has no documentation (section 4). |
| D3 | The Go types of the model move from `internal/doc` to a package of their own, `internal/doc/model`, which decodes as well as encodes. The binary imports the model, never `internal/doc` (R3). |
| D4 | `--doc-get` takes any id that a doc link takes, resolved the same way (section 5). |
| D5 | `--doc-search` always lists, also when one thing matches, and `--doc-get` always shows: each does one thing, the same way every time. |
| D6 | Keys are printed in their shortest form that resolves back to the same thing (`print`, `errors`), so that R6 holds and the output stays short. |
| D7 | A default that `@default` gives is prose (`specs/docs.md` section 4.3), stored as `default_doc`: a signature shows `= …` for it, and the parameter's doc shows the prose. |
| D8 | No pager, as with `go doc`: `bag3l --doc-get errors \| less` pages. |

Alternatives considered:

- **Commit the generated documentation.** `go install` would then carry it,
  but every documentation edit would change a generated file (against
  `specs/docs.md` S4), a test would have to check that it is not stale, and
  two branches that document different builtins would conflict on it: on a
  compressed file, whose conflicts git cannot merge, whatever its layout.
- **One file per key, plus an index.** It avoids most conflicts in a committed
  layout, with care (an index of text lines, no field that depends on other
  keys, file names escaped for case-insensitive file systems), but compressing
  each file alone doubles the size (188 KB against 93 KB today) unless a
  frozen preset dictionary is committed too. Once nothing is committed, it
  only saves the decoding of the rest, a few milliseconds.
- **Embed the sources and build the model at run time.** It needs nothing
  generated at all, but it puts the source formats and their parsers in the
  binary (against R3), uncompressed, since `go:embed` cannot compress.
- **zstd or xz.** 76 KB against gzip's 93 KB, for a dependency that the
  standard library's gzip does without.
- **gob.** Smaller before compression and not after, tied to the layout of the
  Go structs, and unreadable for a person debugging the file.

Measured on the documentation of December 2026 (23 packages, 235 entities, one
topic): the JSON is 503 KB compact and 93 KB gzipped, against a binary of
19 MB; decompressing takes 2 ms and decoding 6 ms. The documentation complete
(phase 3 of `specs/docs.md`) should stay under 200 KB gzipped.

## 4. Building with the documentation

### 4.1 `docgen`

`docgen -o FILE` writes the JSON compact and gzipped when FILE ends in `.gz`
(and indented otherwise, as now). The gzip header has no name and no time, so
the same sources give the same bytes. `docgen` exits non-zero on an error, so
a doc comment with a mistake stops `make build`; `go build` still works in the
middle of an edit.

### 4.2 `internal/doc/docdata`

The package holds the embedded file and its loader:

```go
//go:build bag3ldocs

package docdata

import _ "embed"

//go:embed docs.json.gz
var compressed []byte
```

```go
//go:build !bag3ldocs

package docdata

var compressed []byte // Built without documentation.
```

```go
// ErrNoDocs is the error of Load when the binary was built without the tag
// bag3ldocs.
var ErrNoDocs = errors.New(`bag3l was built without documentation; build it with "make build"`)

// Load decodes the embedded documentation, once.
func Load() (*model.Docs, error)

// Decode decodes the gzipped JSON that docgen writes.
func Decode(gz []byte) (*model.Docs, error)

// Encode is the inverse of Decode: the compact JSON of d, gzipped. The same
// d gives the same bytes.
func Encode(d *model.Docs) ([]byte, error)
```

`Decode` rejects a `schema` other than `model.Schema`. `Encode` is what
`docgen` writes a `.gz` file with, so that one package owns the format of the
file, and the round-trip test (section 11) needs no `docgen`.

A tag, rather than an embedded directory with a committed placeholder, keeps a
plain `go build` from embedding a stale `docs.json.gz` that an earlier `make
build` left behind.

### 4.3 Make

```make
.PHONY: build install

build:
	go run ./internal/doc/docgen -o internal/doc/docdata/docs.json.gz
	go build -tags bag3ldocs -o bag3l ./cmd/bag3l

install:
	go run ./internal/doc/docgen -o internal/doc/docdata/docs.json.gz
	go install -tags bag3ldocs ./cmd/bag3l
```

Both regenerate every time: `docgen` takes well under a second. A new
`.gitignore` lists `internal/doc/docdata/docs.json.gz` and `/bag3l`. A release,
when there are releases, is built with `make build`, and the README's install
instructions, when it has some, say `make install`.

### 4.4 The model

`internal/doc/model` holds what `internal/doc/model.go` holds today, plus:

- `UnmarshalJSON` for `Block` and `Inline`, which today only marshal: the
  tagged unions of `specs/docs.md` section 7.3. A `t` that the section does
  not have is an error, and an ordered list with no `start` starts at 1.
- `DefaultDoc []*Inline` in `Param` (`default_doc`, D7). `Default` keeps only
  a derived default, in Bag3l syntax. The prose of a `@default` is parsed as
  inlines, like that of a `@param`, and its links are resolved.
- The values of `t` as exported constants (`model.BlockPara`,
  `model.InlineRef`, ...), which `render` needs, and `PlainText`, which the
  search needs (section 8.5) and `internal/doc` has today.

`schema` stays 1: `specs/docs.md` section 7.2 describes `default_doc` already,
and nothing reads the JSON yet. The `Pos` of a `Block` and of an `Inline`
stays out of the JSON, so a decoded model has none.

`internal/doc` builds a `model.Docs`. `Examples`, a method of `Docs` today,
becomes a function of `internal/doc`, since a package cannot add a method to
the type of another. `docgen` and the tests are unchanged otherwise.

## 5. Keys

A key names one entity, package or topic, or one section of a topic. It is
resolved like a doc link (`specs/docs.md` section 7.1), in this order:

1. As it is: `str.to_upper`, `str`, `Str`, `topic:errors`,
   `str.LinesOptions.max_line_size`.
2. As a member of `global`: `print` is `global.print`.
3. As a topic: `errors` is `topic:errors`.
4. `builtins` is the package `global`.

A topic, and only a topic, takes an anchor: `errors#faults` or
`topic:errors#faults`.

When none of these finds the key, the four steps are tried again with case
ignored, the anchor included, and when all of them together find exactly one
thing, that one is taken: `time.time` is `time.Time`, and `Print` is `print`.
When they find two (`STR` is `str` and `Str`; `MAP` is `Map` and `map`), the
key resolves to nothing. Where case alone tells two things apart, the key as
written finds one of them before case is ignored.

The **shortest key** of a thing is the first of these that resolves back to
it: its id without `global.` or `topic:`, then its id. Every key that the
command prints is the shortest (D6).

## 6. Rendering

These rules hold for every kind; section 7 says what each kind prints.

### 6.1 Layout

- The output goes to standard output.
- A declaration (signature, `package`, `type`, title) starts at column 0; the
  doc under it is indented by 4 columns, and its code blocks by 8.
- A section label (`PARAMETERS`, `ERRORS`, ...) is upper case at column 0, its
  content indented by 4, like the labels of `bag3l`'s usage (`USAGE`,
  `FLAGS`). A section with nothing in it is left out.
- Prose wraps at the width of the terminal, at most 80 columns and at least
  40, and at 80 when the output is not a terminal. Widths count display cells,
  not bytes. Signatures and code never wrap.

### 6.2 Style

At a terminal, declarations and headings are bold, inline code has a color,
`em` is italic, `strong` is bold, a link is underlined, and a kind in a list
is dim. `NO_COLOR`, when it is set and not empty, takes the color away and
leaves the rest, as in the debugger. When the output is not a terminal there
is no style at all. The markup is never printed: inline code is without
backticks, emphasis without asterisks.

### 6.3 Blocks

| Block | Printed as |
| --- | --- |
| `p` | Wrapped. A blank line separates two blocks. |
| `h` of level 2 (topics, builtin types) | Upper case at column 0, like a section label. |
| `h` of level 3 and below | As written, at the indent of the doc, bold. Doc comments have only these, so they never mix with the labels. |
| `code` `b3` | The code, indented. When it has an `output`: a line `Output:`, then the output, indented, as Go prints its examples. |
| `code` `sh`, `text` | The code, indented, with no label. |
| `list` | `- `, or the number and `.` (from `start`); a wrapped line hangs under the text of its item; a nested list starts where the text of its item does, which is 2 more under a bullet. |
| `table` | Columns aligned, a line of `-` under the head; when the table is wider than the width, its widest column wraps, or its widest columns together when that makes the table shorter. |

### 6.4 Inlines

- `code`, `em`, `strong`: their text, styled (section 6.2).
- `ref`: its text, or, when it has none, the display name of its target: the
  shortest key of an entity (`print`, `str.to_lower`), the title of a topic,
  `Title › Heading` for a section. A title is not a key, and neither is the
  text that a link gives itself, so the target of every link that is not
  shown as its key is added to `SEE ALSO`, where its key is.
- `url`: its text, then ` (href)` when the two differ.

### 6.5 Signatures

A signature is printed from the `params` and `returns` of its overload, not
from the `signature` string of the JSON, which has no defaults:

- A function of a package is printed with the name that a program gives the
  package, the last element of its id (`str.replace(...)`, and
  `json.encode(...)` for `encoding/json.encode`), so the line pastes into a
  program; a builtin without one (`print(args ...Any)`). The line is a
  declaration, not a key.
- A type of the function's own package is unqualified (`File` in
  `file.read_all`); any other is its shortest key: qualified for a type of
  another package (`time.Duration`), bare for a builtin value type (`Str`)
  and for a type of `global` (`Iterator`).
- `?` and `...` as in the specs: `Iter?`, `args ...Any`.
- A derived default as `n Int = -1`, a prose one as `convert Bool = …` (D7).

The type of a constant and of a field is printed by the same rule
(`const time.HOUR Duration`).

Keywords and source locations are never printed.

## 7. `--doc-get`

Every kind prints its declaration, then `DEPRECATED:` and its text, bold, when
the thing is deprecated, then its doc, then its sections. A thing that has no
doc yet (`documented` is false) prints its declaration and the sections that
are derived, and has an empty summary wherever it is listed. A declaration
that names its thing (`type`, `struct`, `const`, a field) names it by its
shortest key (D6): `type Iterator` for `global.Iterator`.

### 7.1 Function

```
str.replace(s Str, old Str, rep Str, n Int = -1) Str
str.replace(s Str, old Regex, rep Str) Str
str.replace(s Str, old Regex, rep Callable) Str

    Returns s with the occurrences of old replaced by rep.

    When old is a Str it is searched for as it is, and n limits how many
    occurrences are replaced, counting from the start of s. A negative n,
    the default, replaces all of them.

        import "str"

        var text = "one fish, two fish"
        print(str.replace(text, "fish", "cat"))
        print(str.replace(text, "fish", "cat", 1))

    Output:

        one cat, two cat
        one cat, two fish

    When old is a Regex it matches a pattern, …

PARAMETERS
    s     the text to search.
    old   what to replace: a Str, which is searched for as it is, or a
          Regex, which matches a pattern.
    rep   what to put in place of each occurrence: a Str, or a callable
          when old is a Regex.
    n     …

OVERLOADS
    str.replace(s Str, old Regex, rep Callable) Str

        The callable is called once for each match, from the start of s,
        with the text of the whole match as its only argument, …
```

In order:

1. The signatures, one line per overload, in source order.
2. `DEPRECATED:` and its text, bold, when the function is deprecated.
3. The summary, then the body.
4. `PARAMETERS`: each name once, with its doc, and then `Default: ` and the
   `default_doc` when there is one. A parameter that has neither is not
   listed. A parameter whose doc (or default) is not the same in every
   overload that has it, because a note overrides it, is left to `OVERLOADS`.
5. `RETURNS`: the `return` of the overloads, when every overload that has one
   has the same; otherwise each is left to `OVERLOADS`.
6. `ERRORS`: each error type, then when it is raised:

   ```
   ERRORS
       error.NotFound  name is the name of a file that does not exist.
       error.IO        the file cannot be read for any other reason: it is
                       a directory, say, or the read fails.
   ```

7. `OVERLOADS`: each overload that has a note, or a parameter or return doc
   that step 4 or 5 left to it: its signature, then, indented, its note and
   those docs. `range(end Int)`, with none, is not repeated there.
8. `SEE ALSO`: the `see` of the entity, then the targets of the links of
   section 6.4, in the order of the doc and then of the notes; each once, as
   its shortest key, then its summary (an entity or a package) or its title
   (a topic or section). The thing itself is not listed.

The short reference sections come before the overloads, whose notes can be
long and have examples.

### 7.2 Package

```
import "str"

    Works with strings: case, search, replacement, splitting and trimming.

    …

TYPES
    LinesOptions   Holds the options of str.lines.

FUNCTIONS
    contains       Reports whether …
    replace        Returns s with the occurrences of old replaced by rep.
    …
```

The declaration is the import that a program writes; for `global` it is
`builtins (no import needed)`. The members follow the doc, by kind
(`CONSTANTS`, `TYPES` for types and structs, `FUNCTIONS`) and by name within
each: unqualified, then the summary, which wraps under itself rather than
being cut. A function with several overloads is one line. `SEE ALSO` as in
section 7.1.

### 7.3 Type, and builtin value type

```
type time.Time

    type(v) is "time"

    Holds a point in time, with nanosecond precision.

    …

TAKEN BY
    time   format, in, local, to_map, unix, unix_nano, utc
```

The line `type(v) is "..."` is the `typename`, when there is one; it follows
the declaration, before `DEPRECATED:`. `TAKEN BY` groups the functions of
`taken_by` by package, each under its key (`encoding/json`; `builtins` for
`global`) and in the order of the model, with their names wrapped after it:
`Str` is taken by 70 functions, which one line each would bury. A builtin
value type (`--doc-get Str`) is the same, under `type Str`; its level-2
headings are labels (section 6.3).

### 7.4 Struct and field

```
struct str.LinesOptions

    Holds the options of str.lines.

FIELDS
    max_line_size Int
        Limits the length of a line, in bytes.

        …

USED BY
    str.lines
```

`USED BY` lists the functions that have a parameter of the struct's type,
found in the overloads when printing. A link in the doc of a field is a link
of the struct's page, so its target is under the struct's `SEE ALSO`; the
`see` of a field is on the field's own page only. A field (`--doc-get
str.LinesOptions.max_line_size`) prints its name and type as the declaration,
`str.LinesOptions.max_line_size Int`, then its doc, then `Field of
str.LinesOptions.`

### 7.5 Constant

```
const time.HOUR Duration

    Is the duration of one hour, 60 minutes.

    …

SEE ALSO
    time.MINUTE    Is the duration of one minute, 60 seconds.
    time.Duration  Represents a length of time, with nanosecond precision.
```

The value is not printed: `docgen` does not know it (`specs/docs.md` section
4.4).

### 7.6 Topic, and section

```
Errors, try and catch

CONTENTS
    errors#error-types                   Error types
    errors#creating-and-throwing-errors  Creating and throwing errors
    errors#catching-errors               Catching errors
    errors#library-errors                Library errors
    errors#faults                        Faults

    An error type is a value that error.new creates…

ERROR TYPES

    …
```

The declaration is the title. The summary is not printed: it is for listings,
and the body has its own introduction. `CONTENTS` gives each heading, in the
order of the topic, with the key of its section, which `--doc-get` takes as it
is (R6); the title of a heading of level 3 or below is indented by 2 for each
level. `SEE ALSO` is the topic's `related`, then the targets of the links of
section 6.4, but for the topic's own sections, whose keys `CONTENTS` has.

A section (`--doc-get errors#faults`) prints `Errors, try and catch › Faults`,
then the body from its heading to the next heading of the same or a higher
level, without `CONTENTS` or `SEE ALSO`. The heading itself is not printed
again: the declaration has it. A heading in an item of a list is a section
too, and its body is what follows it in that item.

### 7.7 A key that resolves to nothing

`--doc-get` prints `no documentation for "KEY"` to standard error and exits 1.
When `--doc-search` would find something for KEY (tiers 0 to 5 of section
8.2), it adds the first three, on a line of their own: `--doc-get trim` adds
`did you mean: str.trim, str.trim_left, str.trim_right?`. Otherwise it adds
the names of section 8.4, if there are any.

## 8. `--doc-search`

### 8.1 What is searched

The term is split into words at every character that is not a letter or a
digit (`utf-8` is `utf` and `8`, `read_all` is `read` and `all`); case is
ignored, except where section 8.2 says. A thing matches when every word of the
term matches it, and a term that has no word matches nothing.

The things are the packages, the entities (fields included), the topics and
their sections. Each has these fields, from the strongest to the weakest:

| Field | Of an entity or package | Of a topic | Of a section |
| --- | --- | --- | --- |
| key | its id | its id | its anchor |
| name | its `name`; the last element of a package's id | its id without `topic:` | its anchor |
| keywords and titles | `keywords`, the headings of its doc | `keywords`, title, headings | its heading |
| summary | `summary` | `summary` | none |
| body | the text of `doc`, of the notes, and of the docs of the parameters, returns and errors | the text of `doc` | none |

The text of a doc is its prose, lists and tables as plain text, without code
blocks: an example would make `print` match nearly everything. A section has
no text of its own; its text counts for its topic, which would otherwise have
every one of its sections match what its title matches.

### 8.2 Ranking

A thing's tier is the first one at which all the words of the term have
matched:

| Tier | Matches when | Example |
| --- | --- | --- |
| 0 | The term, as written, is a key that resolves to the thing by steps 1 to 4 of section 5, or it is a keyword of a topic (each is claimed by one topic, `specs/docs.md` section 5.2). | `print` finds `print`; `try`, `errors` |
| 1 | The term is the thing's name. | `json` finds `encoding/json` |
| 2 | The term is one of its keywords or titles. | `length` finds `len`, `count`, `buf.len`, `file.stat` |
| 3 | Each word starts a word of the key. | `upper` finds `str.to_upper`; `read file`, `file.read_all` |
| 4 | Each word starts a word of the key, a keyword or a title. | `read file` finds `Reader`, `file.open` |
| 5 | Each word is a word of the summary, or as in tier 4. | `utf-8` finds `Str` |
| 6 | Each word is a word of the body, or as in tier 5. | `upper` finds `str.to_title` |

Keys, keywords and titles match by prefix (`len` finds `length`); the summary
and the body by whole words, or `in` would find `into` and `int` in every
other sentence.

Within tiers 0 to 5 the shorter key comes first, then the alphabetical order:
`len` before `buf.len`. Within tier 6, the thing in whose text the words occur
most often comes first, and two that tie are in the order of the other tiers.

### 8.3 Output

```
$ bag3l --doc-search "read file"
func     file.read_all          Returns the whole content of a file, as a Str.
field    file.OpenOptions.read  Allows reading from the file.
type     Reader                 Represents a source of bytes that is read in o…
func     file.open              Opens an existing file for reading, or a file …
func     path/filepath.ls       Returns an iterator over the files and directo…

MENTIONED IN
type     Str                    Holds text as an immutable sequence of bytes, …
func     read                   Reads from a reader and returns what it read a…
…
… and 2 more
```

One line for each thing: its kind, its shortest key, its summary, in aligned
columns. The kinds are `package`, `func`, `const`, `type` (a builtin value
type too), `struct`, `field`, `topic` and `section`. A topic shows its title
instead of its summary, a section `Title › Heading`. The things of tier 6
follow the label `MENTIONED IN`: their match is in the text only, and often by
chance.

At a terminal the summaries are cut with `…` one column short of its width,
so that the last column stays free, the list stops at 20 things, followed by
`… and N more`, and section 6.2 styles it. Piped, the
summaries are whole and the list is complete, for `grep` and `head`.

### 8.4 No match

`--doc-search` prints `no documentation matches "TERM"` to standard error and
exits 1. It adds `did you mean: ...?`, on a line of its own, with the things
(as shortest keys) that have a word of their name one edit from a word of the
term, or two for a word of five letters or more: `uper` gives `did you mean:
str.to_upper?`. An edit is a letter added, removed or replaced, or two
neighbors swapped. A word of the term that is a word of some key was typed
right: nothing is suggested for being close to it, so `error.NotFuond` gives
`error.NotFound` and not `errors`. The three closest are given: the things
whose name is close to more of the misspelled words, then those whose key has
more of the words typed right (`file.reed` gives `file.read_all` before
`read`), then those with fewer edits, in the order of tiers 0 to 5 among
equals. When there is none, the line is left out. Sections are not suggested.

### 8.5 Cost

The plain text of every doc, which the search needs, is computed once, at the
first search: `--doc-get` of a key that resolves needs none of it. A search
scans every thing once: some 300 today, well under a millisecond.

## 9. Code

| Package | Holds |
| --- | --- |
| `internal/doc/model` | The model: the Go types of the JSON, which encode and decode (section 4.4). |
| `internal/doc/docdata` | The embedded file and `Load` (section 4.2). |
| `internal/doc/lookup` | Resolving keys (section 5), the shortest key of a thing, and the search (section 8). It works on a `model.Docs`. |
| `internal/doc/render` | Turns a thing into lines of styled spans (section 6 and 7), and a search into its list. Writing the spans as ANSI or as plain text is the last step, so the TUI can draw the same lines with lipgloss. |
| `cmd/bag3l` (`doc.go`) | The flags, and the error messages and exit statuses of section 10. |

`cmd/bag3l` imports `docdata`, `lookup` and `render`, which import `model`
only. None of them imports `internal/doc` or `internal/stub/parser2`.

## 10. Flags

`--doc-get KEY` and `--doc-search TERM` are flags of `bag3l` itself, listed in
its usage:

```
bag3l --doc-get KEY
bag3l --doc-search TERM
```

Each takes one value: a term of several words is quoted. Either one cannot be
given with the other, with a program, or with any other flag of `bag3l` (`-c`,
`-p`, the flags of the debugger and of a debuggee): that is a usage error.

| Exit status | When |
| --- | --- |
| 0 | `--doc-get` printed a doc; `--doc-search` found something. |
| 1 | Nothing has that key, or nothing matches the term (sections 7.7 and 8.4). |
| 2 | A usage error, the binary has no documentation (`ErrNoDocs`), or the output cannot be written. |

## 11. Tests

All of them run in `make test`, which needs neither `make build` nor the tag:

- **Round trip.** A test of `internal/doc` builds the repository's model,
  writes it as `docgen` does, decodes it with `docdata.Decode`, encodes what
  it decoded, and compares the bytes: the two models differ by the `Pos` that
  the JSON leaves out, and by nothing that it holds.
- **Dependencies.** A test of `cmd/bag3l` runs `go list -e -deps` on it, also
  with `-tags bag3ldocs`, and fails if `internal/doc` or
  `internal/stub/parser2` is among them (R3). The `-e` is for the tag: without
  it `go list` fails where `make build` has not written `docs.json.gz`, which
  the tag embeds.
- **Rendering.** `internal/doc/render` renders a small model of its own (one
  thing of each kind, every block and inline, overloads with notes, prose and
  derived defaults), plain at width 80 and styled, against golden files
  (rewritten with `-update`). It also renders every thing of the repository's
  model, plain, and checks only that no prose line is wider than the width:
  the repository's documentation changes too often for golden files.
- **Keys and search.** `internal/doc/lookup` checks the resolution of section
  5, the shortest keys, and each tier and order of section 8.2, on a model of
  its own.
- **The command.** `cmd/bag3l` runs the flags with a model it gives in place
  of the embedded one: a key found, a key not found (exit 1, suggestions),
  the flags together (exit 2), and a binary without documentation (exit 2).

## 12. Phases

1. **The model.** `internal/doc/model`, with `UnmarshalJSON` and `default_doc`
   (section 4.4), and `docgen`'s gzipped output; the round-trip test.
2. **Embedding.** `docdata`, the `Makefile` targets, `.gitignore`, `ErrNoDocs`;
   the dependency test.
3. **`--doc-get`.** `lookup`'s keys, `render`, the flag.
4. **`--doc-search`.** The search and its list, the suggestions of sections
   7.7 and 8.4.
5. **Later.** Highlighting `b3` examples with the lexer of `internal/parser`;
   the debugger's `doc NAME` and the TUI browser on `lookup` and `render`.

## 13. Open questions

None.
