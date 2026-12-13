package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/dcaiafa/bag3l/internal/doc/docdata"
	"github.com/dcaiafa/bag3l/internal/doc/lookup"
	"github.com/dcaiafa/bag3l/internal/doc/model"
	"github.com/dcaiafa/bag3l/internal/doc/render"
	"golang.org/x/term"
)

// This file is the documentation on the command line (specs/doc_cli.md sections 1 and 10):
//
//	bag3l --doc-get KEY
//	bag3l --doc-search TERM
//
// --doc-get prints the documentation of the thing that KEY names, and --doc-search lists what
// matches TERM. They are system flags that take the place of running a program: main checks
// them (docFlags.Validate) and ends with the exit status of runDoc. The documentation is the
// model that docdata.Load decodes, which only a binary built with "make build" carries (R1,
// R5), and lookup and render turn it into the lines that runDoc writes. Nothing here imports
// internal/doc, which builds the model, or internal/stub/parser2 (R3): TestDependencies checks
// it.

// The width of the output, in display cells (section 6.1 of specs/doc_cli.md): prose wraps at
// the width of the terminal, held between docMinWidth and docMaxWidth, and at docMaxWidth when
// the output is not a terminal. A terminal whose width is not known is docDefaultWidth wide.
// The list of a search is the exception: it takes the width of the terminal as it is (section
// 8.3).
const (
	docMinWidth     = 40
	docMaxWidth     = 80
	docDefaultWidth = 80
)

// docMaxSuggestions is how many keys the line "did you mean" has (sections 7.7 and 8.4).
const docMaxSuggestions = 3

// docFlags are the flags that ask for documentation instead of running a program.
type docFlags struct {
	get    *Flag
	search *Flag
}

// addDocFlags registers the flags with the system flags, so that the usage lists them.
func addDocFlags(sysFlags *Flags) *docFlags {
	return &docFlags{
		get: sysFlags.AddFlag(&Flag{
			Name:  "doc-get",
			Desc:  "Print the documentation of KEY: a function, type, package or topic, such as str.to_upper",
			Value: new(string),
		}),
		search: sysFlags.AddFlag(&Flag{
			Name:  "doc-search",
			Desc:  "List the documentation that matches TERM (quote a term of several words)",
			Value: new(string),
		}),
	}
}

// Requested reports whether --doc-get or --doc-search was given.
func (d *docFlags) Requested() bool {
	return d.get.Set || d.search.Set
}

// Validate checks the command line of --doc-get or --doc-search (section 10 of
// specs/doc_cli.md): sysFlags are all the system flags, parsed, and args what is left of the
// command line after them. The command takes one value and nothing else, so it is an error to
// give both flags, any other system flag (the first, in the order of GetFlags, is the one that
// the error names), or an argument: a program, or the second word of a term that is not
// quoted. The error names the first one, and says that the flag takes one value. A key that
// is empty is not an error: it names nothing, as any other that does not exist.
func (d *docFlags) Validate(sysFlags *Flags, args []string) error {
	if d.get.Set && d.search.Set {
		return fmt.Errorf("%s cannot be used with %s", d.get.FullName(), d.search.FullName())
	}
	mode := d.get
	if d.search.Set {
		mode = d.search
	}
	for _, f := range sysFlags.GetFlags() {
		if f.Set && f != d.get && f != d.search {
			return fmt.Errorf("%s cannot be used with %s", f.FullName(), mode.FullName())
		}
	}
	if len(args) > 0 {
		return fmt.Errorf("%s takes one value: unexpected argument %q", mode.FullName(), args[0])
	}
	return nil
}

// Config returns the input of runDoc for the flag that was given, to run on the standard
// streams, and after Validate. The output is a terminal when the standard output is one, and
// then it has the width of that terminal (docDefaultWidth when the terminal does not say) and
// the colors that NO_COLOR allows: set and not empty takes them away, as it does in the
// debugger (internal/debugger/tui/theme.go).
func (d *docFlags) Config() docConfig {
	cfg := docConfig{
		Load:    docdata.Load,
		Stdout:  os.Stdout,
		Stderr:  os.Stderr,
		NoColor: os.Getenv("NO_COLOR") != "",
	}
	if d.get.Set {
		cfg.IsGet = true
		cfg.Get = *d.get.Value.(*string)
	} else {
		cfg.Search = *d.search.Value.(*string)
	}

	fd := int(os.Stdout.Fd())
	if term.IsTerminal(fd) {
		cfg.Terminal = true
		width, _, err := term.GetSize(fd)
		if err != nil || width <= 0 {
			width = docDefaultWidth
		}
		cfg.Width = width
	}
	return cfg
}

// docConfig is the input of runDoc. It is not retained.
type docConfig struct {
	// Get is the key of --doc-get, when IsGet, and Search the term of --doc-search
	// otherwise.
	Get    string
	Search string
	IsGet  bool

	// Load returns the documentation: docdata.Load, or what a test gives in its place.
	Load func() (*model.Docs, error)

	// Stdout gets the page or the list, and Stderr the messages.
	Stdout io.Writer
	Stderr io.Writer

	// Terminal is true when the standard output is a terminal, and Width is then its width,
	// in cells (not positive when it is not known). NoColor is true when NO_COLOR is set and
	// not empty. Width and NoColor count only when Terminal is true.
	Terminal bool
	Width    int
	NoColor  bool
}

// runDoc runs --doc-get or --doc-search, and returns the exit status (section 10 of
// specs/doc_cli.md):
//
//   - 0 when it wrote a page or a list. A command that has nothing to write never gets here:
//     what is empty is a failure, and below.
//   - 1 when no thing has the key, or nothing matches the term (sections 7.7 and 8.4).
//     Standard error says so, and on a line of its own what is close, when anything is.
//   - 2 when the binary has no documentation (ErrNoDocs, R5), which is the message alone;
//     when the documentation cannot be loaded; and when the output cannot be written.
//     The last two are an "Error: ..." line.
//
// A usage error is not one of these: main ends the command with it before it calls runDoc.
func runDoc(cfg docConfig) int {
	docs, err := cfg.Load()
	if errors.Is(err, docdata.ErrNoDocs) {
		// Not an error to explain: the message says what to do about it.
		fmt.Fprintln(cfg.Stderr, docdata.ErrNoDocs)
		return 2
	}
	if err != nil {
		fmt.Fprintf(cfg.Stderr, "Error: %v\n", err)
		return 2
	}

	index := lookup.New(docs)
	if cfg.IsGet {
		return docGet(cfg, index)
	}
	return docSearch(cfg, index)
}

// docGet is --doc-get (section 7): the page of the thing that the key names, and for a key
// that names nothing the message of section 7.7.
func docGet(cfg docConfig, index *lookup.Index) int {
	var lines []render.Line
	thing, ok := index.Resolve(cfg.Get)
	if ok {
		r := render.New(render.Config{Index: index, Width: docPageWidth(cfg)})
		lines = r.Page(thing)
	}
	// A page has at least its declaration, so no lines is a key that names nothing: either
	// way there is nothing to print, and that is never status 0.
	if len(lines) == 0 {
		fmt.Fprintf(cfg.Stderr, "no documentation for %q\n", cfg.Get)
		docDidYouMean(cfg.Stderr, docCloseKeys(index, cfg.Get))
		return 1
	}
	return docWrite(cfg, lines)
}

// docSearch is --doc-search (section 8): the list of what matches the term, and for a term
// that matches nothing the message of section 8.4.
func docSearch(cfg docConfig, index *lookup.Index) int {
	r := render.New(render.Config{Index: index, Width: docPageWidth(cfg)})
	lines := r.SearchList(index.Search(cfg.Search), render.ListConfig{
		Terminal: cfg.Terminal,
		// The width of the terminal as it is, not the one that prose wraps at.
		Width: docTerminalWidth(cfg),
	})
	// A list has a line for each match, so no lines is no match: as for a page, nothing to
	// print is never status 0.
	if len(lines) == 0 {
		fmt.Fprintf(cfg.Stderr, "no documentation matches %q\n", cfg.Search)
		docDidYouMean(cfg.Stderr, docKeys(index.Suggest(cfg.Search)))
		return 1
	}
	return docWrite(cfg, lines)
}

// docWrite writes the lines to the standard output, with their styles at a terminal (with no
// color when NO_COLOR says so) and as plain text otherwise (R7), and returns 0. There is no
// pager (D8). The output goes through one buffered writer, and what cannot be written is an
// "Error: ..." line, and status 2.
func docWrite(cfg docConfig, lines []render.Line) int {
	w := bufio.NewWriter(cfg.Stdout)
	var err error
	if cfg.Terminal {
		err = render.WriteANSI(w, lines, !cfg.NoColor)
	} else {
		err = render.WritePlain(w, lines)
	}
	if err == nil {
		err = w.Flush()
	}
	if err != nil {
		fmt.Fprintf(cfg.Stderr, "Error: %v\n", err)
		return 2
	}
	return 0
}

// docTerminalWidth returns the width of the terminal, in cells: docDefaultWidth when it is not
// known.
func docTerminalWidth(cfg docConfig) int {
	if cfg.Width <= 0 {
		return docDefaultWidth
	}
	return cfg.Width
}

// docPageWidth returns the width that prose wraps at (section 6.1 of specs/doc_cli.md): the
// width of the terminal, held between docMinWidth and docMaxWidth, and docMaxWidth when the
// output is not a terminal. A page does not keep the last column free: that is for the list
// of a search.
func docPageWidth(cfg docConfig) int {
	if !cfg.Terminal {
		return docMaxWidth
	}
	return min(max(docTerminalWidth(cfg), docMinWidth), docMaxWidth)
}

// docCloseKeys returns the keys to suggest for a key that names nothing (section 7.7 of
// specs/doc_cli.md): the first three that the search for the key finds, but for the things
// that only mention it in their text, or else what Suggest gives for a misspelling. It is
// empty when nothing is close.
func docCloseKeys(index *lookup.Index, key string) []string {
	var keys []string
	for _, m := range index.Search(key) {
		// The matches are in the order of their tiers, so the rest are in the text only.
		if m.Tier() >= lookup.TierText || len(keys) == docMaxSuggestions {
			break
		}
		keys = append(keys, m.Thing().Key())
	}
	if len(keys) > 0 {
		return keys
	}
	return docKeys(index.Suggest(key))
}

// docKeys returns the shortest key of each of the things, which is the key that --doc-get
// takes as it is (R6).
func docKeys(things []lookup.Thing) []string {
	keys := make([]string, len(things))
	for i, t := range things {
		keys[i] = t.Key()
	}
	return keys
}

// docDidYouMean writes the line that suggests the keys, on a line of its own, as the
// messages of sections 7.7 and 8.4 end. With no keys there is no line.
func docDidYouMean(w io.Writer, keys []string) {
	if len(keys) > 0 {
		fmt.Fprintf(w, "did you mean: %s?\n", strings.Join(keys, ", "))
	}
}
