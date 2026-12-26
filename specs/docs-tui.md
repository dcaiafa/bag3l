# The documentation viewer

This document specifies `bag3l --docs`, a full-screen viewer of the user
documentation at the terminal: pages whose links can be followed with the keys
or the mouse, back and forward, a search in the page, a search of all the
documentation, and highlighted examples.

It is the TUI browser of `specs/docs.md` (section 2.4) and of `specs/doc_cli.md`
(section 12, phase 5). It shows the pages that `--doc-get` prints, laid out by
the same code, from the same embedded file.

Section 13 has the questions that were settled in review, and section 14 the
details that the implementation settled.

## 1. The user's view

`bag3l --docs` opens the home page. `bag3l --docs str.replace` opens one page:

```
 ‹ ›  Docs › str › str.replace                                           ? help
str.replace(s Str, old Str, rep Str, n Int = -1) Str
str.replace(s Str, old Regex, rep Str) Str
str.replace(s Str, old Regex, rep Callable) Str

    Returns s with the occurrences of old replaced by rep.

    When old is a Str it is searched for as it is, and n limits how many
    occurrences are replaced, counting from the start of s. A negative n, the
    default, replaces all of them.

        import "str"

        var text = "one fish, two fish"
        print(str.replace(text, "fish", "cat"))
        print(str.replace(text, "fish", "cat", 1))

    Output:

        one cat, two cat
        one cat, two fish

→ Regex  Represents a compiled regular expression that matches text.        Top
```

The types of the signatures are links. The cursor is on `Regex`, so the last
line says where the link goes, and Enter, or a click, goes there. Backspace
comes back to the same line. `s` searches all the documentation:

```
 ‹ ›  Docs › str › str.replace                                           ? help
┌ Search ──────────────────────────────────────────────────────────────────────┐
│ > read file                                                               24 │
│                                                                              │
│ func     file.read_all          Returns the whole content of a file, as a S… │
│ field    file.OpenOptions.read  Allows reading from the file.                │
│ type     Reader                 Represents a source of bytes that is read i… │
│ func     file.open              Opens an existing file for reading, or a fi… │
│ func     path/filepath.ls       Returns an iterator over the files and dire… │
│                                                                              │
│ MENTIONED IN                                                                 │
│ topic    overview               Language overview                            │
│ type     Writer                 Represents a destination of bytes that a pr… │
└──────────────────────────────────────────────────────────────────────────────┘
↑↓ select   Enter open   Esc close                                           Top
```

## 2. Requirements

Those marked * were asked for. The others are what this design adds.

### 2.1 Reading

| # | Requirement |
| --- | --- |
| V1 * | `bag3l --docs` opens the viewer. |
| V2 | `bag3l --docs KEY` opens it at a thing, with the keys of `--doc-get`. A KEY that names nothing opens the search for it, not an error. |
| V3 | A home page lists what there is to read: the topics, the builtin value types and the packages. Neither `--doc-get` nor `--doc-search` has such a list (`specs/doc_cli.md` section 14, question 2). |
| V4 * | The `b3` examples are highlighted, in the colors that the debugger gives source code. |
| V5 | A page has the text and the layout of `--doc-get`: what is learned in one holds in the other. |
| V6 | A page wraps to the terminal. Resizing the terminal keeps the reader's place. |
| V7 | The headings of the page can be listed, and jumped to. |

### 2.2 Moving between pages

| # | Requirement |
| --- | --- |
| V8 * | A link is followed by a click, or by putting the cursor on it and pressing a key. |
| V9 | Everything that names a thing is a link: in the prose, in a signature (its types), and in every list (`SEE ALSO`, `CONTENTS`, `TAKEN BY`, the members of a package, ...). |
| V10 | Which text is a link, which link the key would follow and where it goes are visible before following it. |
| V11 * | Back and forward, as in a browser. Each comes back to the exact place in the page, not to its top. |
| V12 | From any page there is a way up: from a function to its package, and from there to the home page. |

### 2.3 Searching

| # | Requirement |
| --- | --- |
| V13 * | A string search in the page: matches highlighted, next and previous. It finds a phrase that wraps over two lines. |
| V14 * | A search of all the documentation, with the matches and the order of `--doc-search`, as the user types. |
| V15 | Going back to a search shows its results again, so that the second result is as easy to open as the first. |

### 2.4 The terminal

| # | Requirement |
| --- | --- |
| V16 | Every action has a key: the mouse is never needed. |
| V17 | An example can be copied: each is a whole program that runs as it is (`specs/docs.md` section 6). |
| V18 | The keys that the debugger's TUI has too mean the same here, unless section 6.1 gives them another meaning, as it does to `Tab`, `Space`, `Ctrl-c` and `s`. A help overlay lists them all. |
| V19 | `NO_COLOR` is honored, and nothing is shown by a color alone. The exceptions are strings and numbers (section 7.6) and inline code, which are plain without it, and a match on a type of a signature (section 14.7). |
| V20 | The terminal is given back as it was, however the viewer ends. |
| V21 | The rule that the binary carries the built documentation, never its sources, still holds (`specs/doc_cli.md` R3). |

### 2.5 Not goals

- Remapping keys, or a configuration file. The debugger's is its own.
- Bookmarks, or a history that outlives the process.
- Running an example from the viewer.
- Documentation of the user's own modules, which has no extractor yet
  (`specs/docs.md` S5).
- Selecting text with the mouse. The terminal does it, with a modifier
  (section 6.3).

## 3. Decisions

| # | Decision |
| --- | --- |
| D1 | One page fills the screen, between a header and a status line. There is no sidebar: the home page, the way up, the outline and the search do its work. |
| D2 | There is a text cursor, as in vim's `:help`, and not only a highlighted link: "cursor + key" works on any link in view with the arrows, and Tab goes from link to link. |
| D3 | The pages are the lines of `internal/doc/render`, which learns where the links, the headings and the examples are (section 8). The viewer lays out no prose of its own. |
| D4 | The highlighting is in `render` too, so `--doc-get` at a terminal gets it as well (phase 5 of `specs/doc_cli.md`). Piped output does not change. |
| D5 | A link to a section of a topic opens the whole topic, at that heading. `--doc-get errors#faults` prints the section alone; in a viewer the rest of the page is worth having. |
| D6 | The search of all the documentation is an overlay that remembers its term and its selection, and is not a page of the history. |
| D7 | The keys are single keys: no chords and no counts. `g` is the top, so `gg` works too. |
| D8 | The viewer starts no program. A link to the web is copied, and is a hyperlink for the terminals that open them (section 5.4). |
| D9 | The viewer is a package of its own, `internal/doc/viewer`. It shares two small things with the debugger's TUI, moved to a leaf package, and not its application (section 9.2). |

Alternatives considered:

- **A sidebar with the tree of packages and topics.** It costs a second focus,
  a way to hide it, and 25 to 30 columns, so that at 80 columns, the width that
  the pages are laid out for, it cannot be shown beside one. There are 24
  packages, 13 builtin value types and 2 topics today, which fit a home page.
  If the topics grow to dozens it can be added beside the page, where the
  terminal is wide, with nothing here undone.
- **No cursor, only a selected link that Tab moves (lynx, info).** Simpler, and
  slow on a page with many links: the page of `str` has a link in every row.
  The cursor also says which example `y` copies and where a search starts.
- **The search results as a page of the history.** Back would then return to
  them, but each search leaves a page to go back through. D6 gives V15 without
  that.
- **Building on the debugger's `App` and `Scroller`.** The first is made of a
  debugging session, ten panes and a console. The second has a cursor that is a
  row, a search that finds rows, and needs the first. A viewer needs a cell and
  occurrences.
- **A pager (`less -R`) over `--doc-get`.** It has the string search and
  nothing else.

## 4. The screen

The first row is the header, the last is the status line, and the page has the
rest. The page is at the left edge, laid out at the width of the terminal, at
most 80 columns and at least 40 (`specs/doc_cli.md` section 6.1); a wider
terminal leaves the right side empty, since longer lines read worse.

What is wider than the window scrolls sideways, with the cursor. It is rare:
seven pages have a line of more than 80 cells, a signature or code, of 85 at
most. Below 40 columns the prose does it too.

Under 20 columns or 5 rows, the screen says `too small` and only quitting works.

### 4.1 The header

```
 ‹ ›  Docs › str › str.LinesOptions › str.LinesOptions.max_line_size     ? help
```

- `‹` and `›` are back and forward, dim when there is nowhere to go.
- The path is from the home page to this one, each part a link but the last:

  | Page | Its parent |
  | --- | --- |
  | field | its struct |
  | function, constant, type, struct | its package |
  | package, topic, builtin value type | the home page |

- A path that does not fit loses parts from the left, after `Docs › … ›`.

### 4.2 The status line

At the left, the first of these that there is:

1. The prompt of the search in the page, or the keys of an overlay, while it is
   open.
2. A message (`no match: foo`, `copied 142 bytes`), until the next key or
   click.
3. The current link: `→`, the key of its target and its summary, or its address.
4. The search in the page: `/regex  2 of 7`.

At the right, the place in the page: `Top`, `42%`, `Bot`, or `All`. While a
search is active and something else has the left, the count (`2/7`) is there too.

### 4.3 The home page

```
Bag3l documentation

LANGUAGE
    overview  Language overview
    errors    Errors, try and catch

TYPES
    Any       Stands for a value of any type in the signature of a function.
    Bool      …

PACKAGES
    builtins         Provides the builtins, which a program uses without …
    accum            Works with accumulators: values added one at a time, …
    …
```

The topics come first, under a label for each `section` of the front matter
that has any (`LANGUAGE`, `LIBRARY`, `PROGRAMS`, `TOOLS`), by `order` and then
by title. Then come the builtin value types and the packages, by name, with
`builtins` first. The rows are those of every other list (`pageRows`): a key,
which is a link, and the title or the summary, which wraps.

`render` makes it (`Renderer.Home`), from the model alone. `--doc-get` does not
print it; that would be a small addition, and would close question 2 of
`specs/doc_cli.md`.

This list is what the viewer needs to have somewhere to start. A landing page
that works as a general index of the documentation is a task of its own, with
its own design (section 12, "Later"). It takes the place of this list, and
nothing else in the viewer depends on what the home page has in it.

## 5. Links

### 5.1 What is a link

| Where | The link |
| --- | --- |
| Prose | Every `ref`, and every `url`. |
| Signatures, under `OVERLOADS` too; the declaration of a constant or a field | Each type that is a thing. |
| `SEE ALSO`, `CONTENTS`, `USED BY`, the members of a package, the home page | The key or the name that starts the row. |
| `TAKEN BY` | The package, and each function. |
| `ERRORS` | The error type. |
| `FIELDS` | The name of the field, and its type. |
| The page of a field | The struct, in `Field of KEY.` |

A type or an id that the model does not have is plain text, as it is in
`--doc-get`.

### 5.2 How a link looks

Every link, wherever it is, is underlined and bright blue. One look is one rule
to learn. A match of the search in the page is bold, underlined and yellow, on
a link too. With `NO_COLOR` the underline stays, and nothing else in a page is
underlined but the matches, which are bold as well.

The **current link**, the one that Enter follows, is in reverse video, on all
its lines when it wraps. It is:

- the link under the cursor; or
- when the cursor is in the blank at the start of a line, the link that the line
  starts with.

The second rule is for the lists. `j` and `k` go down the rows of a package
with the cursor at column 0, and each row's link is current in turn. It does
not reach for a link in the middle of a line, so a page that opens on a
signature has none selected by accident.

### 5.3 Following

Enter follows the current link, and says `no link here` when there is none. A
click on a link follows it, whatever the cursor is on. The target opens at its
top, with the cursor at the first cell; a section opens its topic with the
heading at the top of the window, or as near to it as the end of the page
allows. A link to a section of the page that is open moves in it, and goes in
the history like any other.

### 5.4 Links to the web

Following one copies its address to the clipboard, with the message `copied
https://…`. The viewer does not open a browser (D8): over ssh there is none, and
starting a program is more than a reader of documentation asks for. The address
is also written as a hyperlink (OSC 8), which many terminals open themselves on
a click with a modifier. There are two such links in the documentation today.

## 6. Keys and mouse

### 6.1 The page

| Key | Action |
| --- | --- |
| `j` `k`, `↓` `↑` | Line down, up. The column is kept, as in vim. |
| `h` `l`, `←` `→` | Cell left, right. |
| `0` `$` | Start, end of the line. |
| `Ctrl-d` `Ctrl-u` | Half a page down, up. |
| `Space` `PgDn` `Ctrl-f`, `PgUp` `Ctrl-b` | Page down, up. |
| `g` `Home`, `G` `End` | Top, bottom. |
| `z` | Put the line of the cursor in the middle. |
| `Tab` `Shift-Tab` | Next, previous link. Goes around at the end. |
| `Enter` | Follow the current link. |
| `Backspace` `H` `Ctrl-o` `Alt-←` | Back. |
| `L` `Alt-→` | Forward. |
| `u` | Up: the parent in the header. |
| `i` | The home page. |
| `o` | The outline of the page. |
| `/` | Search in the page. |
| `n` `N` | Next, previous match. |
| `Esc` | End the search in the page. |
| `s` | Search all the documentation. |
| `y` | Copy the example under the cursor. |
| `Y` | Copy the key of the page. |
| `?` `F1` | Help. |
| `Ctrl-l` | Redraw. |
| `Ctrl-z` | Suspend. |
| `q` `Ctrl-c` | Quit, with no question: there is nothing to lose. |

The cursor is always in the window. The keys that move it scroll the page when
it would leave, and what scrolls the page (the wheel) takes it along when its
line leaves, as in the debugger.

Three choices need a reason:

- `Ctrl-i`, vim's partner of `Ctrl-o`, is not bound: in most terminals it is the
  same key as Tab. `H` and `L` are the pair to teach.
- `Alt-←` is an alias only. Some terminals send something else for it.
- `n` is always the next match. With no search it says so; it does nothing else.

### 6.2 Copying

`y` in an example copies its program, and in the part under `Output:` it copies
the output: the text of the documentation, without the indent of the page. In
any other place it says `no example here`. It goes through OSC 52
(`tea.SetClipboard`), as the debugger's `y` does, with its limits: the message
says how many bytes were sent, since nothing confirms that they arrived, and
tmux needs `set-clipboard on`.

### 6.3 Mouse

| Event | Action |
| --- | --- |
| Left click on a link | Follow it. |
| Left click on other text | Put the cursor there. |
| Left click in the header | Back, forward, a part of the path, help. |
| Wheel | Scroll by three lines. |
| The back and forward buttons | Back, forward, where the terminal reports them. |

In the outline and in the search of the documentation a click on a row chooses
it. In every overlay the wheel scrolls it, and a click outside closes it.

A program that takes the mouse takes the selection of text from the terminal,
which most give back while Shift is held (Option in iTerm2). The help says so.

### 6.4 Help

`?` shows the table of section 6.1 over the page, made from the key bindings, so
that it cannot differ from them. It scrolls with the keys that move over the
lines of a page. `Esc`, `q` and `?` close it.

## 7. Behavior

### 7.1 History

The history is a list of places with a position in it, as in a browser. An
**entry** is a page and the place in it: the line and the column of the cursor,
and the first line of the window.

- Following a link, opening a search result, a jump of the outline, `u` and `i`
  write the current place in the current entry, drop the entries after it, and
  add one.
- Back and forward write the current place, move, and restore the place of the
  entry that they reach.
- At either end they say `nothing to go back to`, `nothing to go forward to`.
- Moving, scrolling and the search in the page add nothing.
- Opening the page that is open, with no section, goes to its top and adds
  nothing.

### 7.2 Resizing

A page is laid out again only when its width changes, which happens below 80
columns only. The place is then found again by the text: the nearest heading
above the cursor, and the number of characters that are not blank from it to the
cursor. That is the same at every width, but for the lines of a table, whose
cells wrap, where it can be a line off. The cursor stays at the same height in
the window. An entry of the history keeps its place in this form too, so that a
page left at one width is restored at another.

The place is the reader's: until they move, it stays the one that they were at
before the first change, whatever the sizes since. A place taken anew at each
width would drift, because the start of a line at one width is in the middle of
a line at another. So an edge that is dragged and put back ends where it began,
also for an entry that was restored at another width in between.

### 7.3 Search in the page

`/` opens a prompt on the status line.

- The text is looked for as it is, not as a regular expression, with case
  ignored unless it has a capital: the rule of the debugger's `/`.
- As the user types, the cursor goes to the first match at or after where it
  was when the prompt opened, and all the matches are highlighted. `Esc` puts
  the cursor and the earlier search back; `Enter` keeps the match. An empty text
  ends the search.
- `n` and `N` go to the next match after the cursor and the previous one before
  it, and around the ends with a message. A match is an occurrence, not a line.
- It looks in the whole text of the page, code and labels included, with a line
  break that wrapping made read as one space. So `replaced by rep` is found when
  `by` ends a line (V13), and the two parts of the match are highlighted. In a
  table a phrase that wraps inside its cell is not found, since a line of a
  table has a part of each cell (section 8).
- The search outlives the page: after following a link the text is highlighted
  there too, and `n` finds it. The cursor does not move by itself. `Esc` ends
  it.

A heading of level 2 is printed in upper case, so a search with capitals
(`Faults`) does not find it, and one without does.

### 7.4 Search of the documentation

`s` opens the overlay of section 1: a line to type in, the number of things
found, and the list of `--doc-search`, with its two groups. Here the list is
complete and scrolls, where the command stops at 20 at a terminal.

- It is `lookup.Search`, on every key. A search was measured at 0.1 ms or less,
  and the first one at 4 ms, so there is no delay to design for.
- `↑` `↓` (`Ctrl-p` `Ctrl-n`), `PgUp` and `PgDn` move the selection, which skips
  the label and the blank line. The first thing is selected at the start and
  after each change of the term. The other keys edit the term.
- `Enter` or a click opens the thing. `Esc` closes the overlay, and the page is
  as it was.
- Opened again, it has the last term, results and selection (V15): `s`, `↓`,
  `Enter` opens the next result. The term is as if selected: the first character
  typed replaces it, and `←`, `→` or Backspace edits it.
- When nothing matches it says `no documentation matches "uper"`, and lists what
  `lookup.Suggest` gives under `DID YOU MEAN`, to select like the others.
- With no term it says what can be typed: a name, a keyword of the language, or
  words of the text.

A thing under `MENTIONED IN` matched in its text only, which can be far down the
page. Opening one makes the words of the term the search in the page (whole
words, any of them, case ignored) and puts the cursor on the first, so the
reader lands on what was found. The status line shows the term as it was typed.

### 7.5 Outline

`o` lists the declaration, the labels and the headings of the page, further in
by level, with the one that the cursor is under selected. `Enter` or a click
jumps to it. It serves topics (`overview` has 14 sections in 631 lines), and
also the long pages of types and functions, which have no `CONTENTS`.

### 7.6 Highlighting

A `b3` example is highlighted from the tokens of the language's own lexer
(`parser.Tokens`), as the debugger's Source pane is: keywords, strings of every
kind, numbers and comments. Names and punctuation are plain.

All 355 examples of today lex, and `TestDocExamples` compiles them, so this
cannot rot unseen. If one does not lex it is shown plain. `sh`, `text` and the
output of an example are plain.

| Token | Look (that of the debugger) |
| --- | --- |
| keyword | magenta, bold |
| string | green |
| number | cyan |
| comment | dim, italic |

### 7.7 Cost

Everything is in memory and quick, so the viewer has no goroutine, no loading
state and no cache of pages. Laying out the longest page (`overview`, 631 lines)
takes about 2 ms, and most take 0.1 ms or less; decoding the documentation at
the start takes 8 ms. A page is laid out when it is shown, and a frame draws
only the lines in view.

## 8. What `render` gains

`render` makes `[]Line`, each a list of `Span{Text, Style}`. A viewer needs to
know what the text is, not only how it looks:

```go
// Span is a run of text in one Style, of one link.
type Span struct {
	Text  string
	Style Style
	Link  *Link // nil: not a link.
}

// Link is one link of a page. The spans of a link that wraps, or that has
// several styles, share the pointer, so two links to one target that are side
// by side are still two.
type Link struct {
	ID  string // The canonical id of the target, which Index.Thing takes; "" for URL.
	URL string // An address of the web.
}

type Line struct {
	Spans []Span
	Prose bool

	// Continued is true when wrapping made the line: its text goes on from that of
	// the line above, with a space between.
	Continued bool

	// Heading is the level of the heading that the line is, 1 for a declaration and
	// 2 for a label, and 0 when it is none. A heading of a doc below a label has
	// its own level, 3 or more. Anchor is that of a heading of the doc.
	Heading int
	Anchor  string

	// Code is the example that the line is of, or its output; nil for other lines.
	Code *CodeBlock
}

// CodeBlock is the text of a code block, as the documentation has it. The lines
// of one block share the pointer. (Code is the Style of inline code.)
type CodeBlock struct{ Text string }
```

and four styles, `Keyword`, `String`, `Number` and `Comment`, for which `Style`
becomes a `uint16`; `Renderer.Home`; and `ListConfig.All`, which lists every
match while the summaries are still cut to the width. The key of a row of
`SearchList` is a link, which is how the overlay knows what a row opens.
`Renderer.ThingList` has such rows for things that no search found, which are
the suggestions, and `Summary` is the text that a row and the status line show
of a thing.

Rules for the implementation:

- **The output of `--doc-get` and `--doc-search` stays the same**, byte for
  byte, but for the colors of examples at a terminal. The golden files check it:
  only the `.ansi` ones that have a `b3` block may change.
- Hence a link that a page makes itself (a type of a signature, a key of a list)
  has a `Link` and no `Underline`, and is not a target for `SEE ALSO`. Only the
  links of the prose are, as today. The viewer draws a link by its `Link`.
- Hence also `WriteANSI` writes neighbors of one style as one run: a bold
  signature is now several spans, where it was one.
- `newLine` joins neighbors of one style only when they have the same `Link`.
  `prefixLine` and `replaceIndent` keep the new fields of the line that they
  change.
- The space between two words of one link is part of it (`word.Sep`), so that a
  click there works and the underline is not broken.
- In a table no line is `Continued`: its lines are of several cells.

Two smaller pieces go with it:

- `parser.ClassOf(typ int) Class` says which of the four kinds, or none, a token
  is. `sourceFile.paintOf` in the debugger's TUI calls it too, so that the
  language has one list of its keywords for highlighting.
- `render` imports `internal/parser`, which `bag3l` has in any case. R3 forbids
  the code that parses the *documentation's* sources, and `TestDependencies`
  keeps checking that.

## 9. Code

### 9.1 `internal/doc/viewer`

```go
// Config is the input of New.
type Config struct {
	Docs   *model.Docs
	Key    string // What to open: "" is the home page.
	Colors bool
}

// New returns the viewer, a tea.Model.
func New(cfg Config) *Viewer
```

| File | Holds |
| --- | --- |
| `viewer.go` | `Config` and `Viewer`: the messages, what has the input, what a key does, the pages and the moves in the history. |
| `frame.go`, `draw.go` | The frame: the header, the window, the status line and the cursor; the cells of one line, with their looks. |
| `keys.go`, `mouse.go` | The bindings, as data: keys, action, help; the mouse on the page. |
| `page.go`, `cells.go` | `page`: the lines of a thing, its links, headings, places and text for the search; the glyphs and cells of a line. |
| `window.go` | `window`: the cursor and the scroll over a page. |
| `history.go` | The entries, with a position among them. |
| `find.go`, `find_prompt.go` | The search in the page: the query and its matches; the prompt. |
| `layer.go`, `list.go` | `layer`: what has the input in place of the page; the list with a selection, and the frame of an overlay. |
| `search.go` | The search of all the documentation. |
| `input.go` | `lineInput`: the line that the two searches are typed in. |
| `help.go` | The help. |
| `outline.go` | The outline of the page. |
| `copy.go` | Copying an example, or the key of the page. |
| `chrome.go`, `theme.go` | The header and the status line; the looks. |

It imports `lookup`, `render`, `model` and `tuikit`, never `internal/doc`.
`TestDependencies` covers it, since `cmd/bag3l` imports it.

A cell can be a link, a match and in the current link at once, and a `Paint`
cannot hold another. So `draw.go` cuts a line into runs of cells that are alike,
and `theme.go` merges the looks of each (token or style, then link, then match,
then current) into one `Paint`, which it keeps by the combination.

A tab in an example is drawn as four spaces (`cells.go`). There is none today,
and `render` writes a tab as it is, which would misplace the cursor. The text is
the repository's own, so it needs no other cleaning.

### 9.2 `internal/tuikit`

A leaf package with what the debugger's TUI and the viewer share: `Paint`,
`NewPaint` and `KeyName`. It has `FitLine` too, which only the debugger calls.
`internal/debugger/tui` keeps its own names for them: its `Paint` is an alias,
and its functions call those of `tuikit`. The package has neither the `KeyMap`,
whose bindings are by pane, nor the `Scroller`.

`internal/tuikit/tuikittest` is its test support: `ParseKey` and `TypedKeys`,
which make the key presses that a test sends. The tests of the viewer use it,
and so does `tui/tuitest` of the debugger, which gives the two under its own
names.

### 9.3 `cmd/bag3l`

The flag is declared and checked in `doc.go`, with the other two of the
documentation. `docs.go` has `runDocs`, which checks that there is a terminal,
loads the documentation and runs the viewer with `tea.NewProgram`. The alternate
screen and the mouse are fields of the view that the viewer returns. As in the
debugger, with `NO_COLOR` the color profile is `colorprofile.Ascii`, and
`Config.Colors` is false.

`docs.go` takes the signals itself, and Bubble Tea none
(`tea.WithoutSignalHandler`). SIGTERM and SIGHUP end the program through its
context (`cancelOnTermination`), and so does a SIGINT from outside, so that the
terminal is restored first. On SIGQUIT it kills the program, which gives the
terminal back, and sends the signal again.

## 10. The flag

`--docs` is a flag of `bag3l` with no value, and what follows it is the key:

```
bag3l --docs [KEY]
```

- KEY is resolved as `--doc-get` does (`specs/doc_cli.md` section 5). One that
  names nothing opens the home page with the search for KEY over it: `bag3l
  --docs for` lists the topic that has the keyword `for`. It says `did you mean`
  as the search does. An empty KEY is the home page.
- A second argument is an error, `--docs takes one key: unexpected argument
  "file"`, and so is any other flag of `bag3l`, `--doc-get` and `--doc-search`
  included, with the messages of `docFlags.Validate`. The flags end at the key,
  so a flag after it is a second argument.
- The standard input and output have to be terminals. If not: `--docs needs a
  terminal; use --doc-get or --doc-search`.

| Exit status | When |
| --- | --- |
| 0 | The user quit. |
| 2 | A usage error, no terminal, no documentation in the binary (`ErrNoDocs`) or none that loads, or the viewer failed. |
| 128 + n | Signal n ended it (SIGINT from outside, SIGTERM, SIGHUP). |

Nothing is printed when a signal of the last row ends it. SIGQUIT is not in the
table: the terminal is given back, and then the signal does what it does to any
Go program, which ends with the dump of its goroutines. Bubble Tea restores the
terminal after a panic.

## 11. Tests

The viewer does nothing in the background, so its tests send messages to
`Update` and read `View`, with no program, no terminal and no waiting.

- **`render`.** The golden files check that what `--doc-get` and `--doc-search`
  print is the same, but for the colors of examples in the `.ansi` ones. Tests
  cover the links of each kind of page (section 5.1), a link that wraps shares
  its pointer, the headings, `Continued`, the text of `Code`, and the home page.
- **Behavior**, on a small model: following with the key and with a click on each
  half of a link that wraps; the current link (section 5.2); the history,
  forward dropped by a new page, and the place restored exactly; a resize from
  100 to 50 columns and back; a match over two lines; `Esc` in each prompt and
  overlay; the search opened again; a `MENTIONED IN` result; `y`.
- **Frames.** Golden files at 80x24, 120x40 and 40x12: a function, a package, a
  topic, the home page, each overlay, and one with `NO_COLOR`.
- **The repository's documentation**, with no golden files, since it changes:
  every thing opens at widths 80 and 40; every link of every page leads to a
  page or has an address; from the home page every thing is reached by links;
  every `b3` block lexes.
- **Keys.** No key is bound twice, and the help has every action.
- **The command.** The usage errors, no terminal, and no documentation. One test
  runs the viewer at a pseudo-terminal, on Linux as the debugger's do, and checks
  that the terminal is restored after `q`, after `Ctrl-c` and after each of the
  signals of section 10. The binary that the tests build has no documentation,
  so this test runs itself again as the command, with a small model in place of
  the embedded file, which the command takes in its input as `runDoc` does.

## 12. Phases

Phases 1 to 4 are implemented, with the tests of section 11.

1. **Groundwork.** The changes of `render` (section 8), `parser.ClassOf`, and
   `tuikit`. `--doc-get` highlights examples. The first and the last are
   independent and can be done side by side.
2. **The viewer.** The flag, the pages, the cursor, links by key and by mouse,
   the history, the header and the status line, the home page, the help.
3. **The searches.** In the page, and of the documentation.
4. **The rest.** The outline and copying.

**Later:**

- **The landing page.** A general index of the documentation, in place of the
  list of section 4.3. It is a separate task: what it has, and whether it is
  written, generated or both, is for its own design.
- **Links in examples.** `str.replace` or `print` in an example could lead to its
  page. The tokens are there, and so are the imports, but a name can be a
  variable of the example (`list`, `count`), and only the compiler's scopes tell.
  Taking `pkg.name` of an imported package only would be right nearly always.
- **The debugger.** Its `doc NAME` could show this viewer over its panes.
- **A sidebar** (section 3).

## 13. Settled questions

Settled in review, in December 2026:

1. **No sidebar** (D1). A landing page that works as a general index is wanted,
   as a separate task (section 12, "Later").
2. **`--doc-get` highlights examples at a terminal too** (D4).
3. **Every link is underlined**, those that start a row of a list included
   (section 5.2).
4. **Links to the web are copied, not opened** (D8).

## 14. Details that the implementation settled

What the sections above leave open, as the code has it. Each is a choice, not
an accident: changing one changes this section too.

### 14.1 The screen

- `New` lays a page out before the terminal has said its size, for 80 by 24.
  So a page that is opened at a section goes to its heading again at the first
  size that is not too small.
- While the screen is too small, the page, the history, an open prompt or
  overlay and the message are kept as they are. Only `q` and `Ctrl-c` do
  anything, over an overlay too, and the page is not laid out again until there
  is room. Under 9 columns `too small` is cut.
- A header that does not fit first loses parts of the path after `Docs`, from
  the left, for which one `…` stands, and then the end of the last part, of
  which a character stays. `? help` is the last to go: it is left out only when
  the path does not fit beside it even so, and the path then has the whole
  width. What still does not fit is cut at the end of the row.
- The status line keeps its right part: the left is cut with `…`, and left out
  when the count and the place alone do not fit.
- A path calls the package `global` `builtins`. The status line of a link to it
  says `global`, its key, which `--docs` takes.
- At the left of the status line a search whose match the cursor is not on says
  `/regex  1 match` or `/regex  7 matches`, and one with none `/regex  no
  match`. At the right the count is then `-/7`.
- A message is dropped by the next key or click. The wheel, a paste and a
  change of size leave it.
- What scrolls sideways is the whole window, not the one wide line: by the
  least that shows the whole glyph under the cursor, so that it is back at
  column 0 as soon as the cursor allows. The header and the status line stay.
- On a screen of more than 80 columns an overlay is 80 wide, and the page goes
  on beside it. The search of the documentation is as high as the window however
  little it finds, so that it does not jump as one types; the help and the
  outline are as high as their rows, up to the window.

### 14.2 Keys and mouse

- `Ctrl-c` in a prompt or an overlay closes it, as `Esc` does. The help is
  closed by `F1` too. `Ctrl-l` and `Ctrl-z` work there as on the page.
- `Ctrl-v` does nothing in a prompt: the text input would start a program to
  read the clipboard (D8). The paste of the terminal works, with its line
  breaks and tabs made spaces. On the page a paste does nothing.
- `Backspace` in the empty prompt of the search in the page closes it. A
  terminal that sends `Ctrl-h` for that key edits the text with it, and closes
  nothing.
- A place that is restored, by Back, Forward, another width or `Esc` in the
  prompt of the search in the page, keeps the column of the cursor: after `$`,
  `j` then no longer stays at the ends of the lines. `Esc` with nothing typed
  changes nothing.
- The keys that move by pages move by the whole height of the window, with no
  line kept from the page before, as `less` does. The debugger's TUI keeps two.
- A click on a link follows it and does not move the cursor first, so that Back
  finds it where it was. Only the link itself is followed: a click in the blank
  before the link of a row puts the cursor there, though the link is then the
  current one.
- A click past the end of a line puts the cursor on its last character. One
  under the last line of the page, or on the status line, does nothing.
- While a prompt or an overlay is open, a click of the left button outside its
  rows is `Esc` and nothing more: it follows no link, of the page or of the
  header. The prompt has no rows, so any click closes it.
- The middle and right buttons do nothing, and neither do those for back and
  forward while a prompt or an overlay is open.
- The wheel scrolls up and down only, and does nothing while the prompt of the
  search in the page is open.

### 14.3 The searches

In the page:

- Each change of the text searches from the window and the cursor as they were
  when the prompt opened, so that what is shown does not depend on what was
  typed on the way. Until something is typed, the earlier search stays. With no
  match at or after the cursor, it goes to the first of the page.
- A search with no match stays active after `Enter`, with the message `no
  match: foo`, so that `n` can find it in the next page.
- A match starts at the first cell that it has, and what has no cell, such as
  the space that stands for a wrap, is no match: the cursor cannot be there, and
  `n` would not get past it.
- `n` and `N` compare the start of a match with the cursor, so a cursor inside
  a match is after it. With one match, `n` on it stays and says that the search
  went around.

Of the documentation:

- A term that the overlay opens with, the last one or the KEY of `--docs`, is as
  if selected, and is in reverse video. What is typed or pasted replaces it. A
  key that types nothing (`←`, `→`, `Backspace`) edits it, and it is then as any
  other. The keys that move the selection leave it as it is.
- The number at the right of the term is of all that was found. It is `0` when
  nothing matches, and left out for a term that is empty or only spaces, which
  is not searched for.
- What is kept when the overlay closes is the term and the selected thing, from
  which the list is made again. Its scroll is not kept: a selection that was
  past the first screenful comes back in the last row in view.
- `Enter` with nothing to select leaves the overlay open.
- Opening a thing that did not match in its text only, a suggestion included,
  leaves the search in the page as it was.

### 14.4 The outline and copying

- The signatures of a function that has several are one row of the outline, that
  of the first.
- The row that is selected at first is that of the last heading at or above the
  line of the cursor. A change of size keeps the selected row.
- A jump from the outline always makes an entry in the history, also when it is
  to the heading that the cursor is under: Back returns to the line that was
  being read.
- `j` and `k`, the arrows, `Ctrl-n` and `Ctrl-p`, and `PgUp` and `PgDn` move the
  selection. `o` and `q` close the outline, as `Esc` does.
- `y` on the line `Output:` says `no example here`: it is in neither of the two
  texts. The blank lines inside a program or an output are of it.
- `Y` copies the key of the thing that the page is of: at a section, that of its
  topic, and on the page of the builtins, `global`. The home page has no key,
  and says `no key here`.

### 14.5 Pages

- A line of dashes is the rule of a table, which a place does not count, only
  when it is not of an example and wrapping did not make it. The output of an
  example can have such a line, which is the same at every width.
- A place on the rule of a table is found again as the start of the rule. This
  shows after a change of width only, since at the same width the cursor is
  restored as it was.
- A section that is near the end of its topic has its heading as high in the
  window as the end of the page allows.
- In an f-string the braces of a hole and a format (`%05d`) are not
  highlighted; the tokens in the hole are, as anywhere. A `b3` block with a
  string that has no end does not lex, and is plain as a whole. An f-string or
  an exec literal with no end does lex.

### 14.6 The code

- `lineInput` uses the text input of bubbles to edit only, with no width, and
  scrolls and draws the line itself: with a width of its own the text input can
  draw more cells than that, after the width changes and after an edit among
  wide characters. The text input moves by runes, so `←` inside an accented
  letter made of two may not move the cursor that is drawn.
- `ansi.Truncate` can return more cells than it is given (x/ansi 0.12.0 counts
  `1️⃣` as one, and `ansi.StringWidth` as two), so the viewer cuts text by
  grapheme cluster (`glyphs`).
- The attributes of the looks of a cell add up, and the last color wins: a
  match in a comment is bold, underlined, dim and italic. `theme` keeps its
  paints in a map, and is not safe for concurrent use.
- A link to the web that wraps, or that a match divides, is several hyperlinks
  to one address.
- The rows that a layer gives have to be `min(w, 80)` cells wide, since the
  frame does not fill them.

### 14.7 Known limits

What a reader can come across, and what would change it:

- **Without colors, a match on a type of a signature looks like the link that
  it is on.** A signature is bold and its types are underlined, which is all
  that a match has without colors (section 5.2). The cursor still goes to the
  match, and the status line counts it. One more attribute there, such as
  italic, would show it.
- **A result of the search of the documentation that is the page that is open
  adds nothing to the history** (section 7.1), also when it is under `MENTIONED
  IN` and the cursor goes far in the page to the word. Back does not return to
  what was being read. An entry in that case would.
- **With an overlay open, the right of the status line is the place in the
  page**, not in the overlay. Under a help that has more rows than the screen,
  `Top` can be taken for the place in the help.
- **A text of the help that is wider than its row is cut** with `…`, as that of
  `z` is on a screen of 64 to 70 columns, and on one under 48. More rows would
  show it.
- **`Tab`, `n` and `N` scroll sideways by the least that shows the cursor**, so
  that of a link or a match at the right edge only the first cell may be in
  view. The status line has the name of the link. At 80 columns one link of the
  documentation is cut like that, and at 40 about one in thirty.
- **On a screen of 5 or 6 rows the search of the documentation has no room for
  results.** `Enter` opens the first one all the same.
