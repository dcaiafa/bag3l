# Documentation

This document specifies how Bag3l's user documentation is written and checked:
doc comments in `.stubgen` specs, doc files under `docs/` for topics and the
builtin value types, and `docgen`, the tool that collects them, checks them and
writes one structured JSON file.

The JSON is an intermediate product. How the documentation is served is the
subject of other designs: `specs/doc_cli.md` for the command line
(`bag3l --doc-get`, `--doc-search`), which embeds the JSON in the binary;
`specs/docs-tui.md` for the full-screen viewer (`bag3l --docs`); a website
later. This one fixes only what an author writes, what `docgen` checks, and
what the JSON holds, with an eye on what those front ends need (section 2.4).

`docs/` holds the user documentation and nothing else. The internal design
documents, this one included, are in `specs/`.

## 1. The author's view

A builtin is documented where it is declared, in `lib/str/str.stubgen`:

```
// Works with strings: case, search, splitting and trimming.
//
// Strings are immutable sequences of bytes, usually UTF-8. Indexes and
// lengths count bytes, not characters; see [Str].
package "str"

// Returns s with every letter mapped to its upper case.
//
// ```b3
// import "str"
//
// print(str.to_upper("héllo"))
// ```
// ```output
// HÉLLO
// ```
//
// @see str.to_lower, str.to_title
func to_upper(s Str) Str
```

A theme that belongs to no single symbol is a topic, `docs/topics/errors.md`:

```
---
id: errors
title: Errors, try and catch
section: language
summary: How a program raises errors, catches them by type, and what faults are.
keywords: [try, catch, throw, fault]
related: [Type, error, error.new]
---

An **error type** is a [Type] that stands for a kind of error...
```

`go run ./internal/doc/docgen -o docs.json` checks everything and writes the
JSON; `go test ./internal/doc` runs the same checks and the examples.

## 2. Requirements

### 2.1 Content

| # | Requirement |
| --- | --- |
| C1 | Every symbol that a program can name can be documented: each package, function (and each of its overloads), constant, type (and each overload of its constructor), and option struct with its fields. The builtins of `$global` are documented as "builtins", without a package prefix. The intrinsics of `lib/intrinsic` are not documented: a program cannot name them. |
| C2 | The types of the language, which no package declares (`Nil`, `Bool`, `Int`, `Float`, `Str`, `List`, `Map`, `Regex`, `Func`, `Type`, `Iter`, `Iterable`, `Reader`, `Writer`, `Callable`), can be documented, and so can `Any`, which signatures use and is no type. |
| C3 | Topics: documents about a theme rather than a symbol, such as errors and `try`/`catch`, iterators and pipelines, readers, writers and streams, accumulators, coroutines, exec literals, program parameters and flags (`!info`, `!param`, `!flag`), modules and imports. The language itself (statements, operators, literals, keywords) is written as topics. |
| C4 | Each documented thing has a one-sentence summary, for wherever things are listed (a package's members, search results, completion), and a body. |
| C5 | A function's documentation can say, beyond prose: what each parameter is, what it returns, which catchable error types it raises and when, examples, and related symbols. Each overload can carry its own note. |
| C6 | Examples are runnable programs with their expected output, and `make test` runs them: an example that stops working fails the build. |
| C7 | Documentation can link to any symbol, topic, or heading of a topic, and every link is checked. |
| C8 | What the specs already say is derived, never written twice: signatures, overloads, parameter types, nullability, variadics, defaults, struct fields. |

This design does not write the documentation. Phase 1 (section 9) documents a
sample, enough to exercise every part of the system; the rest comes later.

### 2.2 Sources

| # | Requirement |
| --- | --- |
| S1 | The documentation of a builtin lives next to its declaration, in the `.stubgen` spec, so adding or changing a builtin and its documentation is one edit in one file. |
| S2 | Topics and the builtin value types are Markdown files under `docs/`, which read well as plain files and on GitHub. |
| S3 | One Markdown dialect for all of it: a small subset (section 6) that a terminal, a TUI and a web page can all render. |
| S4 | Doc comments change nothing in the generated `<pkg>.stubgen.go`: documentation edits do not churn generated code. |
| S5 | The model does not assume that every symbol comes from a `.stubgen` spec. A later extractor for the doc comments of Bag3l modules (`.b3` files) produces the same model. |

### 2.3 Tool

| # | Requirement |
| --- | --- |
| T1 | One tool (`docgen`) collects all sources, builds the model, checks it and writes the JSON. |
| T2 | It reads only sources: the `.stubgen` specs and the files of `docs/`. It neither imports nor runs `lib`. |
| T3 | It reports every problem with a file and line, and distinguishes errors (fail) from warnings (style; printed on request). |
| T4 | Its checks and the examples run in `make test`. |

### 2.4 Output, and what shapes it

| # | Requirement |
| --- | --- |
| O1 | One JSON file with a versioned schema, enough for any front end without the sources. It is written on request and not committed. |
| O2 | Prose is stored pre-parsed (a tree of blocks and inlines, section 7.3), so no front end needs a Markdown parser and all of them render the same thing. Links are stored resolved. |
| O3 | Every entity has a stable id (section 7.1), its kind, its package, its summary, its keywords (aliases a reader may search for: "length" and "size" for `len`) and structured signatures. |
| O4 | Every entity carries its source location (`lib/str/str.stubgen:12`). |

The front ends, some still to come, and what each needs from the format:

| Consumer | Needs |
| --- | --- |
| `bag3l --doc-get KEY`, `--doc-search TERM` (`go doc` style; `specs/doc_cli.md`) | Ids, kinds, summaries; keywords, so a search for `for` finds the topic about `for`; text rendering of blocks. |
| TUI browser: `bag3l --docs` (`specs/docs-tui.md`) | Resolved links to follow; headings, for the outline of a page; search as you type; the sections of the topics, and the packages and builtin types, for its home page. It has no tree. |
| Website | Ids that map to URLs, headings with anchors, source locations. |
| Debugger | Summaries for its completion; `doc NAME` in its command language. |
| Editor support (hover, signature help) | Per-overload signatures and per-parameter docs. |
| Usage faults of builtins | The signatures of a function, to print when it is called wrongly. |

## 3. Decisions

| # | Decision |
| --- | --- |
| D1 | Symbol docs are `//` comments in `.stubgen` specs, attached to the declaration they precede (section 4). |
| D2 | A package is documented only by the doc comment of its `package` declaration. A longer explanation is a topic that the package links to. |
| D3 | Topics are `docs/topics/<id>.md` and the builtin value types `docs/types/<Name>.md`, Markdown with YAML front matter (section 5). |
| D4 | All prose is one Markdown subset (section 6), with links written `[id]` or `[text][id]`. A bracketed name that resolves to nothing is an error. |
| D5 | Facts that prose cannot carry are tags at the end of a doc comment (`@param`, `@return`, `@error`, `@see`, `@keywords`, `@default`, `@deprecated`). Everything else is prose. |
| D6 | `docgen` is an in-tree Go program, `internal/doc/docgen`. Package `internal/doc` holds the Markdown subset parser and the checks, and builds the model; the Go types of the model, which are the JSON schema, are in `internal/doc/model`. `docgen` is a thin `main` over `internal/doc`. |
| D7 | A missing doc is a warning, not an error: most builtins have none yet. Undocumented symbols are still in the JSON, with their derived facts and `"documented": false`. |
| D8 | A returned `Map` with a known shape (`file.stat`, `time.to_map`) is described in prose for now. Letting a stubgen `struct` be a return type, which would document the shape and check it, is later work. |
| D9 | A summary is a sentence that starts with a verb and omits the name, which every listing shows already: "Returns s with ...", not "to_upper returns ...". This holds for packages too: "Works with strings ...". |
| D10 | Topics are in `docs/topics/` and the builtin value types in `docs/types/`, the file name being the id: the kind is visible in the tree. |
| D11 | Entities carry no `@since` until there are releases that users pin. |
| D12 | Once the language topics are written (phase 3), a check requires every keyword of the language to be claimed by exactly one topic, so that a search for any keyword lands somewhere. Until then only a keyword claimed twice is an error. |

Alternatives considered:

- **stubgen writes the docs into `<pkg>.stubgen.go`, beside `Exports`.** The
  docs would travel with the registration, but topics and cross-package links
  still need a central pass, and every doc edit would churn generated code
  (against S4).
- **Docs in Go comments on the implementation (`to_upper0`).** These are for the
  implementer, and there is one per overload; the user's documentation belongs
  to the declaration a program sees.
- **Checking the documented set against what `lib.RegisterAll` registers.** The
  specs are where every builtin is declared, so reading them is enough, and the
  tool stays free of the runtime (T2).

## 4. Doc comments in `.stubgen`

### 4.1 Comments in the stubgen language

Today a `.stubgen` file has no comments: `#` and `//` are lexical errors. The
lexer gains `//` line comments (not `#`, which stays an error outside a
string). The generator ignores them (S4). The parser keeps each run of comment
lines with its position, and attaches it:

- A run of comment lines that ends on the line just before a declaration (no
  blank line between) is that declaration's doc comment.
- The doc comment of `package` is the package's doc.
- A doc comment on a struct field documents the field.
- Any other comment is a plain comment: allowed and ignored. A note for
  maintainers is separated from the doc below it by a blank line.

A comment that follows a token on its own line (`func f() // note`) is a
trailing comment: plain, never a doc comment.

A doc comment documents one declaration. Before a struct written on one line
(`struct S { a Int }`), it is the doc of the struct, not also of its first
field, though both start on the next line.

The doc text is the comment lines with the leading `// ` (or `//`) removed.
Its first paragraph is the **summary**: one sentence, ending in a period (D9).
The rest, up to the tags, is the body.

### 4.2 Functions and overloads

The overloads of a function are one entity with several signatures. In source
order:

- The first overload that has a doc comment gives the **function doc**: the
  summary, the body and the tags.
- A doc comment on a later overload is that overload's **note**, shown under
  its signature. It may carry `@param`, `@return` and `@default` tags, which
  override the function's for that overload.

This rule leaves the order of declarations alone: reordering them to put the
main form first would renumber the implementations (`name0`, `name1`). For
`avg`, whose first overload is the accumulator form:

```
func avg(acc Accum) Accum

// Returns the arithmetic mean of the numbers of iter, or of the arguments.
//
// An empty iter yields nil. Ints and Floats can be mixed; the result is a
// Float.
//
// @param iter the numbers; nil is an empty sequence.
// @keywords average, mean
func avg(iter Iter?) Any
func avg(n Int, rest ...Any) Any
func avg(n Float, rest ...Any) Any
```

The accumulator overload `avg(acc Accum)`, with no note, is still listed with
the others. A pattern shared by many functions (the accumulator forms of `avg`,
`count`, `sum`, ...) is explained once in a topic that their docs link to.

A **constructor** is a `func` of a spec that has the name of a type that the
spec exports, or, in `global`, of a constant whose type is `Type`: calling the
type calls it. It is no entity of its own. Its overloads are those of the type
(`buf.Buffer`) or of the page of the type (`Int`), so a type and its constructor
have one key. A constructor has no doc apart from the type's: every doc comment
on it is the note of its overload. Such a note can have `@param`, `@return`,
`@default` and `@error` tags; the keywords and the see-alsos go in the doc
comment of the type, or in its page. A link to the type is `[Int]` or
`[buf.Buffer]` (`[global.Int]` does not resolve), and an example in a note is one
of the type.

The constants of `global` whose type is `Type` are the types of the language.
They are documented by their pages of `docs/types`, so they take no doc comment
and are not entities either.

### 4.3 Tags

Tags follow the prose, one per line; a tag's text continues on the following
lines indented by at least two spaces. A tag's text is in the same Markdown
subset as the body.

The tags start at the first line that begins with `@` and is not inside a
fenced code block (an example may have such a line). Blank lines may separate
them, and prose after the first tag is an error. A tag starts right after the
`// `: a line that begins with a tag after white space is an error, wherever it
is outside a fenced code block. In the prose (a comment written with two spaces
after `//`) it is not prose, and among the lines that continue a tag (a tag
indented under another one) it is not part of that tag's text. `@see`,
`@keywords` and `@error` may be given several times; any other tag given twice
(for one parameter, in the case of `@param` and `@default`) is an error.

| Tag | Applies to | Meaning |
| --- | --- | --- |
| `@param NAME TEXT` | function, overload | Documents parameter NAME. On the function doc it applies to every overload that has a parameter of that name; on a note, to that overload only. NAME must exist. |
| `@return TEXT` | function, overload | What it returns, when the type alone (`Any`, `Map`, `...Any`) does not say. |
| `@error TYPE TEXT` | function, constructor overload | It raises catchable errors of TYPE (`error.IO`, `error.NotFound`, ...) when TEXT. TYPE must be a constant of the `error` package whose type is `Type`. Faults are not listed: a fault is a mistake of the caller. |
| `@default NAME TEXT` | function, overload | Says in prose what the default of parameter NAME is, when it cannot be derived (section 4.4): `true on Windows, false elsewhere`. It is prose, not Bag3l syntax, since such a default is often one that no expression of a signature could say. On the function doc it applies to every overload whose parameter NAME has such a default; on a note, to that overload only. A `@default` for a parameter whose default is derived, or that has none, is an error. |
| `@see ID, ID...` | any | Related entities or topics. |
| `@keywords WORD, WORD...` | any | Search aliases. |
| `@deprecated TEXT` | any | Kept for compatibility; TEXT says what to use instead. |

"Any" includes a package: its doc comment can carry `@see`, `@keywords` and
`@deprecated`, and no other tag.

### 4.4 Derived facts

From the specs alone:

| Fact | How |
| --- | --- |
| Signatures, parameter names, types, `?`, `...`, return shapes | The stubgen AST. |
| A parameter's default | The Go expression of the spec, when it is a literal that reads the same in Bag3l (`-1`, `""`, `nil`, `false`, a quoted string). Any other expression (`` `#goruntime.GOOS == "windows"` `` in `io.to_crlf`) needs `@default`; its absence is an error. A default of `nil` is derived also for a parameter that is not nullable (`opts EncodeOptions = "nil"`, `r Reader = "nil"`): it then says that the argument can be omitted, not that a program can pass `nil`, which such a parameter rejects. A front end tells the two apart by `nullable`. |
| A type's owner | Its Go type. `type Accum *".../lib/accum".Accum` in `global.stubgen` refers to `accum.Accum`, which `lib/accum` declares as its own (`type Accum *Accum`); the type is documented once, there, and a doc comment on a declaration that only refers to it is an error. A Go type outside `lib` (`vm.Iterator`) belongs to the package that declares it; when several do, to the one that is not `global`, and more than one left is an error. |
| Functions that take a type | Every overload whose first parameter is of that type; listed under the type. Constructors are not listed. |

What only the runtime knows is not derived, since `docgen` does not run `lib`
(T2): the value of a constant (`time.HOUR`), the parent of an error type
(`error.NotFound` descends from `error.IO`), what the values of a type can do
(whether each is a `Reader`, a `Writer` or a `Callable`, and the operators that it
supports). These are said in prose where they matter.

## 5. Doc files

### 5.1 Layout of `docs/`

| What | Where |
| --- | --- |
| Topics | `docs/topics/<id>.md` |
| Builtin value types | `docs/types/<Name>.md` |

Nothing else goes under `docs/`, and `docgen` rejects a Markdown file there
that is in neither directory. A page of `docs/types` is for a type of C2, or for
`Any`. Each constant of `global` whose type is `Type` needs its page, and a test
checks that those constants and the pages but `Any.md` are the same set.

### 5.2 Front matter

A topic:

```
---
id: errors                      # required; [a-z0-9-]+; the file name without .md
title: Errors, try and catch    # required
summary: How a program ...      # required; one sentence
section: language               # required: language | library | programs | tools
order: 30                       # position within its section (default: by title)
keywords: [try, catch, throw]   # search aliases
related: [Type, error.new]      # see also
---
```

A type: `name` (the file name without `.md`), `summary`, `keywords`, `related`.

A value is text, kept as it is written, also when YAML would read it as a
number or a boolean. What YAML would read as something else, and lose, is an
error that says to quote it: a value with a tag (a word that starts with `!`,
such as `!info`), a null, an empty value. `order` is an integer written in
decimal, `keywords` and `related` are lists, and a key that is unknown or given
twice is an error. The `summary` is prose of the subset, and ends in a period.

A page whose front matter gives no id (it has a mistake, or lacks the key) is
reported, and takes the name of its file, so that the links to it still
resolve.

A keyword of the language (`for`, `try`, `defer`, ...) listed in a topic's
`keywords` makes that topic the one a search for the keyword lands on; two
topics may not claim the same keyword. D12 says when every keyword must be
claimed.

### 5.3 Headings

Headings of a topic get anchors from their text (`## Faults` is `faults`), and
links can target them: `[topic:errors#faults]`. Two headings of a topic with
one anchor, and a heading with none (its title has no letter or digit), are
errors. A topic's body starts at level 2: the title is level 1. Doc comments
may use level 3 and below only, so they nest under the entity's name wherever
it is shown.

## 6. The Markdown subset

Allowed:

- Paragraphs; single line breaks are not significant.
- Headings (section 5.3 says which levels where).
- Bullet (`-`, `*`) and numbered (`1.`) lists, nested. A numbered list keeps
  the number it starts at.
- Fenced code blocks with a language: `b3` (Bag3l, highlighted and checked),
  `output` (the expected output of the `b3` block just before it), `sh`,
  `text`. Any other language is an error, so that a mistyped `b3` cannot leave
  an example unchecked. A `b3` block is a whole program: it imports what it
  uses, so it runs as it is copied. A fragment that does not compile (one with
  `...`) is `text`. Indented code blocks are not allowed: with fences the
  language is always known.
- Inline code, emphasis, strong.
- Links: `[id]` and `[text][id]` to entities and topics; `[text](https://...)` to
  the web. Relative file links are not allowed: they would break outside the
  repository. A bare URL in the text is not a link: it is shown as written.
- Tables (GitHub syntax), for small reference tables. A `|` that is part of a
  cell is written `\|`, also inside code, and a row with more cells than the
  header is an error.

Not allowed: HTML, images, footnotes, setext headings. `docgen` rejects them,
so no front end meets a construct it cannot render. A bracket meant literally
is escaped (`\[`) or, if it is code, written in backticks. Every other bracket
is a link, and one whose target does not look like an id (`[see below]`) is an
error.

What the subset does not name and `docgen` does not reject (a block quote, a
horizontal rule, a `+` bullet, a `~~~` fence) is not recognized: it is ordinary
text.

The parser is part of `internal/doc` and covers only this subset; there is no
Markdown dependency.

## 7. The JSON

### 7.1 Ids

| Kind | Id | Shown as |
| --- | --- | --- |
| package | `str`, `encoding/json`, `global` | `str`, `encoding/json`, "builtins" |
| function | `str.to_upper`, `global.print` | `str.to_upper`, `print` |
| constant | `time.HOUR`, `error.IO` | same |
| type | `time.Time`, `file.File` | same |
| option struct | `file.OpenOptions` | same |
| field | `file.OpenOptions.read` | same |
| builtin value type | `Str`, `List`, `Type` | same |
| topic | `topic:errors`, `topic:errors#faults` | its title |

A package's id is its path under `lib/` (`encoding/json`): the spec's
`package "json"` gives only the last element.

In links, `global.` may be omitted (`[print]`), and so may `topic:` when no
entity has that id (`[errors]`); `docgen` writes the canonical form to the JSON.
Ids are case-sensitive, and an id is of one thing: two packages or two
entities with one id are an error. A name is tried as an id as it is first,
then as a member of `global`, then as a topic: `[list]` is the package `list`,
and a builtin of that name would be `[global.list]`. Only a topic takes a
`#anchor`, with or without `topic:`.

### 7.2 Shape

Abridged; the Go types of `internal/doc/model` define it, and `schema` changes
with any incompatible change.

```json
{
  "schema": 1,
  "packages": [
    {
      "id": "str",
      "documented": true,
      "summary": "Works with strings: case, search, splitting and trimming.",
      "doc": [ /* blocks */ ],
      "members": ["str.to_upper", "str.to_lower", "..."],
      "source": {"file": "lib/str/str.stubgen", "line": 4}
    }
  ],
  "entities": [
    {
      "id": "str.to_upper",
      "kind": "func",
      "package": "str",
      "name": "to_upper",
      "documented": true,
      "summary": "Returns s with every letter mapped to its upper case.",
      "doc": [ /* blocks */ ],
      "overloads": [
        {
          "signature": "to_upper(s Str) Str",
          "params": [
            {"name": "s", "type": {"type": "Str", "nullable": false},
             "variadic": false, "doc": [ /* inlines */ ]}
          ],
          "returns": [{"type": "Str", "nullable": false}],
          "variadic_return": false,
          "source": {"file": "lib/str/str.stubgen", "line": 18}
        }
      ],
      "see": ["str.to_lower", "str.to_title"],
      "source": {"file": "lib/str/str.stubgen", "line": 18}
    },
    {
      "id": "file.File",
      "kind": "type",
      "package": "file",
      "taken_by": ["file.stat", "file.seek", "file.name", "..."]
    }
  ],
  "topics": [
    {
      "id": "topic:errors",
      "title": "Errors, try and catch",
      "section": "language",
      "order": 30,
      "summary": "How a program raises errors, catches them by type, and what faults are.",
      "keywords": ["try", "catch", "throw", "fault"],
      "related": ["Type", "error", "error.new"],
      "headings": [{"anchor": "faults", "level": 2, "title": "Faults"}],
      "doc": [ /* blocks */ ],
      "source": {"file": "docs/topics/errors.md", "line": 1}
    }
  ]
}
```

A parameter's default is one of two fields, never both. `default` is a derived
default (section 4.4), in Bag3l syntax (`"-1"`, `"nil"`), which a front end can
show in a signature (`n Int = -1`). `default_doc` is the prose of a `@default`,
as inlines, which a signature cannot hold: a front end shows `= …` there and
the prose with the parameter's doc.

Types in signatures are ids, so a front end can link each one. Examples are
not a field of their own: they are the `b3` code blocks of `doc`, left where
the prose puts them.

`summary` is plain text: the summary paragraph with its markup dropped. `doc`
is the body, without the summary. A link in a summary is therefore not kept,
and nothing checks that it resolves. The `members` of a package are its
entities except the fields, which their struct lists in `fields`.

An optional field that is empty is omitted: `overloads`, `errors`, `type`,
`taken_by`, `fields`, `see`, `keywords` and `deprecated` of an
entity (the last three of a package and `keywords` of a topic too), `return`
and `note` of an overload, `default`, `default_doc` and `doc` of a parameter. Every other
list is always written, as `[]` when it has no element and never as `null`.

### 7.3 Blocks and inlines

```
block  = {"t": "p",     "c": [inline]}
       | {"t": "h",     "level": N, "anchor": "...", "c": [inline]}
       | {"t": "code",  "lang": "b3", "text": "...", "output": "..."?}
       | {"t": "list",  "ordered": bool, "start": N?, "items": [[block]]}
       | {"t": "table", "head": [[inline]], "rows": [[[inline]]]}
inline = {"t": "text",  "s": "..."}
       | {"t": "code",  "s": "..."}
       | {"t": "em" | "strong", "c": [inline]}
       | {"t": "ref",   "id": "str.to_lower", "c": [inline]}   // a resolved link to an entity or topic
       | {"t": "url",   "href": "https://...", "c": [inline]}
```

Every key shown without a `?` is always written, as `""`, `false`, `0` or `[]`
when it is empty.

An `output` block is folded into the `code` block before it. A `ref` with an
empty `c` is shown as the target's display name. The `start` of an ordered
list is the number of its first item, when that is not 1.

## 8. `docgen`

### 8.1 Pipeline

1. **Discover.** The packages are the directories under `lib/` that hold a
   `.stubgen`, except `lib/intrinsic`. The doc files are the Markdown files
   under `docs/`.
2. **Parse** each spec with `internal/stub/parser2`, which now keeps doc
   comments, and each doc file: the front matter with `gopkg.in/yaml.v3`
   (already a dependency), the body with the subset parser of section 6.
3. **Build** the model, merging overloads and attaching tags.
4. **Derive** the facts of section 4.4.
5. **Resolve** links, `@see`, `@error` types and `related`.
6. **Check** (section 8.2).
7. **Write** the JSON, sorted and indented, to the file of `-o` (standard
   output by default).

`docgen` exits non-zero on an error. `-lint` also prints the warnings; `-check`
stops before writing. The diagnostics are sorted by file and line. The model
is built as far as the sources allow, so that one mistake is reported once: a
doc file with a mistake in its front matter is still a page that links resolve
to. A spec that does not parse declares nothing, though, and the links to what
it would declare are errors too.

### 8.2 Checks

Errors:

- A doc comment with no summary, and a summary (of a doc comment, a topic or a
  type page) that does not end in a period.
- A `@param` that names no parameter; an `@error` type that is not a constant of
  the `error` package whose type is `Type`; an unknown or misplaced tag: one that its entity cannot
  have, that does not start its line, or that is given twice where one is
  allowed; prose after the tags.
- A default that cannot be derived and has no `@default`, and a `@default` for a
  parameter that needs none.
- A link, `@see` or `related` that resolves to nothing.
- A construct outside the Markdown subset (section 6: also a code block with no
  language or an unknown one, a bracket that is not a link, a table row with
  more cells than its header, lists nested more than 100 deep); a heading at a
  level not allowed there.
- A doc file with no front matter, with a key that is unknown, missing or
  repeated, or with a value that is not what its key takes (section 5.2); a
  heading of a topic with no anchor, or with the anchor of another.
- Two topics with one id; a topic whose id is not its file name; two topics
  claiming one keyword; a Markdown file under `docs/` outside `topics/` and
  `types/`; a page of `docs/types` that is not for a builtin value type.
- A constant of `global` whose type is `Type` that has a doc comment, or no page
  in `docs/types`.
- Two packages or two entities with one id; a type that a signature names and
  nothing declares; a doc comment on a `type` declaration that only refers to
  another package's type; a Go type outside `lib` that two packages other than
  `global` declare.
- A `b3` example that does not compile, or whose output differs from its
  `output` block (section 8.3).

Warnings (`-lint`), reported only when there is no error: a model with an
error is not complete, and what it lacks would be told a second time.

- A symbol with no doc.
- A function with two or more parameters and no `@param` for some of them.
- A summary longer than 100 characters.
- A function with no example.
- A topic that nothing links to.

### 8.3 Tests

`go test ./internal/doc` builds the model from the repository in memory:

- `TestDocsCheck`: no errors.
- `TestEveryBuiltinHasAnExample`: every function, constant and type has an
  example that names it, the types being those that `lib.RegisterAll`
  registers. With `TestDocExamples`, it finds a builtin that is declared and not
  registered.
- `TestTypePagesMatchTheTypesOfTheLanguage`: the pages of `docs/types`, without
  `Any.md`, are those of the constants of type `Type` of `global`.
- `TestDocExamples`: compiles every `b3` example and runs, through
  `internal/btesting`, each one that has an `output` block, comparing its
  output. An example without an `output` block (one that writes files, say) is
  only compiled.

Tests of the parser, the tags and each check use their own small fixtures, not
the repository.

## 9. Phases

1. **The system, on a sample.** `//` comments in the stubgen lexer and parser,
   attached to declarations (`go generate ./lib/...` must leave every
   `.stubgen.go` unchanged); `internal/doc` (model, schema, subset parser,
   checks); `docgen`; the tests. Then a sample that exercises every part:
   - the package doc of `str`, and `str.to_upper` (an example with output),
     `str.replace` (overloads, a note, a derived default) and `str.lines` (an
     option struct with documented fields);
   - `range` (a builtin with three overloads);
   - `file.read_all` (`@error error.NotFound`, `@error error.IO`);
   - `io.to_crlf`, whose default (`` `#goruntime.GOOS == "windows"` ``) cannot
     be derived and needs `@default`;
   - the type `time.Time`;
   - the topic `docs/topics/errors.md`, with headings and links to the symbols
     above;
   - the builtin type `docs/types/Str.md`.
2. **Serving.** How the documentation reaches readers. `specs/doc_cli.md`
   designs the command line (`bag3l --doc-get` and `--doc-search`) and how the
   binary embeds the JSON, and `specs/docs-tui.md` the full-screen viewer of
   `bag3l --docs`; the website comes later.
3. **Content.** Documenting the rest of `lib/`, the builtin types and the
   topics of C3. `@error` tags could then replace the hand-kept table of
   `specs/errors.md` section 6.8.
4. **Later.** A stubgen `struct` as a return type (D8); doc comments in `.b3`
   modules; the program's own docs (`!info`, `!param`, `!flag`).

## 10. Open questions

None. The questions of the first drafts are settled as D9 to D12.
