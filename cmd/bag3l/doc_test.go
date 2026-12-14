package main

import (
	"bytes"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/dcaiafa/bag3l/internal/doc/docdata"
	"github.com/dcaiafa/bag3l/internal/doc/lookup"
	"github.com/dcaiafa/bag3l/internal/doc/model"
	"github.com/dcaiafa/bag3l/internal/doc/render"
	"github.com/stretchr/testify/require"
)

// These tests are of the command of --doc-get and --doc-search (specs/doc_cli.md section 11, "The
// command"). They are of package main, unlike the others of this directory, which run the binary:
// runDoc takes the documentation, the streams and the terminal in its input, so it needs neither
// the binary nor a build with the tag bag3ldocs, and the flags are checked on their own. main,
// which checks the flags and ends with the status of runDoc, is run by doc_main_test.go. What no
// test checks is the terminal of the process, which docFlags.Config reads: that is checked by hand.

// docTestFunc returns the function str.name, of one overload that takes a Str and returns one,
// with the summary and the doc.
func docTestFunc(name, summary string, doc ...*model.Block) *model.Entity {
	return &model.Entity{
		ID:         "str." + name,
		Kind:       model.KindFunc,
		Package:    "str",
		Name:       name,
		Documented: true,
		Summary:    summary,
		Doc:        doc,
		Overloads: []*model.Overload{{
			Signature: name + "(s Str) Str",
			Params:    []*model.Param{{Name: "s", Type: &model.TypeRef{Type: "Str"}}},
			Returns:   []*model.TypeRef{{Type: "Str"}},
		}},
	}
}

// docTestPara returns a paragraph of the inlines.
func docTestPara(inlines ...*model.Inline) *model.Block {
	return &model.Block{T: model.BlockPara, C: inlines}
}

// docTestText returns the inline of the text s.
func docTestText(s string) *model.Inline { return &model.Inline{T: model.InlineText, S: s} }

// docTestCode returns the inline of the code s, which a terminal shows in a color.
func docTestCode(s string) *model.Inline { return &model.Inline{T: model.InlineCode, S: s} }

// docTestEm returns the inline of the emphasis of the text s, which a terminal shows in italic.
func docTestEm(s string) *model.Inline {
	return &model.Inline{T: model.InlineEm, C: []*model.Inline{docTestText(s)}}
}

// docTestDocs returns the documentation that the tests read, in which:
//
//   - str.to_upper has a doc with a code and an emphasis, which a terminal styles;
//   - str.to_title mentions upper in its doc only, so a search for upper lists it apart;
//   - str.trim, str.trim_left, str.trim_right and str.trim_prefix are four things that the key
//     trim finds, and only the first three are suggested for it;
//   - str.wrap has a summary of more than 80 cells and a paragraph in its doc that wraps
//     differently at 40, 60 and 80 columns, so that the width of the terminal shows in its page and
//     in the list that has it; its doc says trims, which no key has as a word, so a search for
//     trims finds it in the text only, and the key trims is a misspelling of trim.
func docTestDocs() *model.Docs {
	return &model.Docs{
		Schema:   model.Schema,
		Packages: []*model.Package{{ID: "str", Documented: true, Summary: "Works with strings."}},
		Entities: []*model.Entity{
			docTestFunc("to_upper", "Returns s with every letter mapped to its upper case.",
				docTestPara(
					docTestText("Maps every letter of "), docTestCode("s"), docTestText(" to its "),
					docTestEm("upper"), docTestText(" case."))),
			docTestFunc("to_title", "Returns s with every letter mapped to its title case.",
				docTestPara(docTestText("Maps the first letter of each word to upper case, and the others to lower case."))),
			docTestFunc("trim", "Returns s without the white space at both ends."),
			docTestFunc("trim_left", "Returns s without the white space at its start."),
			docTestFunc("trim_right", "Returns s without the white space at its end."),
			docTestFunc("trim_prefix", "Returns s without a prefix."),
			docTestFunc("wrap", "Returns s with each of its lines wrapped at the width of the terminal, "+
				"and a word that is too long left whole on its own line.",
				docTestPara(docTestText("A line breaks after the last space that fits. The function trims "+
					"the white space that a break leaves at the end of the line above it, and keeps the "+
					"indentation of the line that it breaks, so that a list or a quotation stays one."))),
		},
	}
}

// docTestRun runs the command that cfg describes on docTestDocs, unless cfg has a Load of its own,
// and returns its exit status and what it wrote to the standard output and to the standard error.
func docTestRun(cfg docConfig) (status int, stdout, stderr string) {
	var out, errOut bytes.Buffer
	if cfg.Load == nil {
		cfg.Load = func() (*model.Docs, error) { return docTestDocs(), nil }
	}
	cfg.Stdout = &out
	cfg.Stderr = &errOut
	status = runDoc(cfg)
	return status, out.String(), errOut.String()
}

// docTestPlain returns the lines as plain text, which is what render.WritePlain writes.
func docTestPlain(t *testing.T, lines []render.Line) string {
	t.Helper()
	var b strings.Builder
	require.NoError(t, render.WritePlain(&b, lines))
	return b.String()
}

// docTestPage returns the page of the thing that key names in docTestDocs, as render makes it for
// prose that wraps at width, and as plain text: what --doc-get KEY writes at a terminal, once the
// escape sequences are taken off, when the command wraps at that width.
func docTestPage(t *testing.T, key string, width int) string {
	t.Helper()
	index := lookup.New(docTestDocs())
	thing, ok := index.Resolve(key)
	require.True(t, ok, "docTestDocs has nothing with the key %q", key)
	return docTestPlain(t, render.New(render.Config{Index: index, Width: width}).Page(thing))
}

// docTestList returns the list of the search for term in docTestDocs, as render lays it out for
// cfg, and as plain text: what --doc-search TERM writes, once the escape sequences of a terminal
// are taken off, when the command asks for that layout.
func docTestList(t *testing.T, term string, cfg render.ListConfig) string {
	t.Helper()
	index := lookup.New(docTestDocs())
	return docTestPlain(t, render.New(render.Config{Index: index}).SearchList(index.Search(term), cfg))
}

// docTestFailingWriter is a writer that fails every write with Err, as a standard output does that
// cannot be written to.
type docTestFailingWriter struct {
	Err error
}

// Write writes nothing, and returns the error of w.
func (w docTestFailingWriter) Write([]byte) (int, error) {
	return 0, w.Err
}

// A key that is found has its page on the standard output, and nothing on the standard error. The
// page is plain text when the output is not a terminal, though the page has styled spans.
func TestDocGetPrintsThePage(t *testing.T) {
	status, stdout, stderr := docTestRun(docConfig{IsGet: true, Get: "str.to_upper"})

	require.Equal(t, 0, status)
	require.Empty(t, stderr)
	require.NotContains(t, stdout, "\x1b")
	lines := strings.Split(stdout, "\n")
	require.Equal(t, "str.to_upper(s Str) Str", lines[0])
	require.Contains(t, lines, "    Returns s with every letter mapped to its upper case.")
	require.Contains(t, lines, "    Maps every letter of s to its upper case.")
}

// At a terminal the page has its styles, and with NO_COLOR it keeps the attributes and not the
// color: the code is cyan, and the declaration is bold and the emphasis italic either way.
func TestDocGetAtATerminal(t *testing.T) {
	tests := []struct {
		name    string
		noColor bool
	}{
		{"color", false},
		{"no color", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			status, stdout, stderr := docTestRun(docConfig{
				IsGet: true, Get: "str.to_upper", Terminal: true, Width: 100, NoColor: tt.noColor,
			})

			require.Equal(t, 0, status)
			require.Empty(t, stderr)
			require.Contains(t, stdout, "\x1b[1mstr.to_upper(s Str) Str\x1b[0m")
			require.Contains(t, stdout, "\x1b[3mupper\x1b[0m")
			if tt.noColor {
				require.NotContains(t, stdout, "\x1b[36m")
			} else {
				require.Contains(t, stdout, "\x1b[36ms\x1b[0m")
			}
		})
	}
}

// Prose wraps at the width of the terminal, held between 40 and 80 columns, and at 80 when the
// output is not a terminal, whatever width it is given (section 6.1 of the design). The page that
// the command writes, once the escape sequences of the terminal are taken off, is the page that
// render makes at the width that the prose wraps at.
func TestDocGetPageWidth(t *testing.T) {
	const key = "str.wrap"
	// Pages that are the same at two of these widths would pass for a command that mixed them up.
	require.NotEqual(t, docTestPage(t, key, 40), docTestPage(t, key, 60))
	require.NotEqual(t, docTestPage(t, key, 60), docTestPage(t, key, 80))
	require.NotEqual(t, docTestPage(t, key, 40), docTestPage(t, key, 80))

	tests := []struct {
		name     string
		terminal bool
		width    int // Of the terminal; the command has it even when the output is not one.
		wrapAt   int // What the prose of the page wraps at.
	}{
		{"narrower than 40", true, 30, 40},
		{"between 40 and 80", true, 60, 60},
		{"wider than 80", true, 200, 80},
		{"not a terminal", false, 30, 80},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// The width of the terminal as it is must not give the same page, or a command that
			// wrapped at it would pass.
			if tt.width != tt.wrapAt {
				require.NotEqual(t, docTestPage(t, key, tt.width), docTestPage(t, key, tt.wrapAt))
			}

			status, stdout, stderr := docTestRun(docConfig{
				IsGet: true, Get: key, Terminal: tt.terminal, Width: tt.width,
			})

			require.Equal(t, 0, status)
			require.Empty(t, stderr)
			require.Equal(t, docTestPage(t, key, tt.wrapAt), ansi.Strip(stdout))
		})
	}
}

// A key that names nothing is status 1 with nothing on the standard output, and a message on the
// standard error that suggests what is close, on a line of its own, when anything is: the first
// three things that the key finds, but not those that only mention it (upper is in the doc of
// str.to_title, and is not suggested); or else the spellings that are one edit away, for a key that
// is found in the text only as for one that is found nowhere (trims is in the doc of str.wrap); or
// nothing.
func TestDocGetNothingToPrint(t *testing.T) {
	tests := []struct {
		name   string
		key    string
		stderr string
	}{
		{"matches", "trim",
			"no documentation for \"trim\"\n" +
				"did you mean: str.trim, str.trim_left, str.trim_right?\n"},
		{"matches that are not in the text only", "upper",
			"no documentation for \"upper\"\n" +
				"did you mean: str.to_upper?\n"},
		{"a misspelling", "uper",
			"no documentation for \"uper\"\n" +
				"did you mean: str.to_upper?\n"},
		{"a misspelling that is found in a text", "trims",
			"no documentation for \"trims\"\n" +
				"did you mean: str.trim, str.trim_left, str.trim_right?\n"},
		{"nothing close", "zzz",
			"no documentation for \"zzz\"\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			status, stdout, stderr := docTestRun(docConfig{IsGet: true, Get: tt.key})

			require.Equal(t, 1, status)
			require.Empty(t, stdout)
			require.Equal(t, tt.stderr, stderr)
		})
	}
}

// A search that finds something lists it on the standard output: the things that match by their
// key, name, keywords or summary, and then those that only mention the term in their text, under
// MENTIONED IN (the list of section 1 of the design).
func TestDocSearchLists(t *testing.T) {
	status, stdout, stderr := docTestRun(docConfig{Search: "upper"})

	require.Equal(t, 0, status)
	require.Empty(t, stderr)
	require.Equal(t, ""+
		"func     str.to_upper  Returns s with every letter mapped to its upper case.\n"+
		"\n"+
		"MENTIONED IN\n"+
		"func     str.to_title  Returns s with every letter mapped to its title case.\n", stdout)
}

// The list of a search is laid out for the width of the terminal as it is, and not for the width
// that prose wraps at (section 8.3 of the design): at a terminal the summaries are cut so that the
// last column stays free, and when the output is not a terminal they are whole, whatever width the
// command is given. The list that the command writes, once the escape sequences of the terminal
// are taken off, is the list that render lays out for that.
func TestDocSearchListWidth(t *testing.T) {
	const term = "str"
	atTerminal := func(width int) string {
		return docTestList(t, term, render.ListConfig{Terminal: true, Width: width})
	}
	whole := docTestList(t, term, render.ListConfig{})
	// The summary of str.wrap is longer than 80 cells, so the lists differ at each of these widths:
	// lists that were the same at two of them would pass for a command that mixed them up.
	require.NotEqual(t, atTerminal(30), atTerminal(80))
	require.NotEqual(t, atTerminal(80), atTerminal(200))
	require.NotEqual(t, atTerminal(30), atTerminal(200))
	require.NotEqual(t, atTerminal(30), whole)

	tests := []struct {
		name     string
		terminal bool
		width    int // Of the terminal; the command has it even when the output is not one.
		want     string
	}{
		{"narrow terminal", true, 30, atTerminal(30)},
		{"wide terminal", true, 200, atTerminal(200)},
		{"not a terminal", false, 30, whole},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			status, stdout, stderr := docTestRun(docConfig{
				Search: term, Terminal: tt.terminal, Width: tt.width,
			})

			require.Equal(t, 0, status)
			require.Empty(t, stderr)
			require.Equal(t, tt.want, ansi.Strip(stdout))
			if !tt.terminal {
				require.NotContains(t, stdout, "\x1b")
			}
		})
	}
}

// A search that finds nothing is status 1 with nothing on the standard output, and the message of
// section 8.4 on the standard error, with the line of what is close when anything is.
func TestDocSearchNothingMatches(t *testing.T) {
	tests := []struct {
		name   string
		term   string
		stderr string
	}{
		{"a misspelling", "uper",
			"no documentation matches \"uper\"\n" +
				"did you mean: str.to_upper?\n"},
		{"nothing close", "zzz",
			"no documentation matches \"zzz\"\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			status, stdout, stderr := docTestRun(docConfig{Search: tt.term})

			require.Equal(t, 1, status)
			require.Empty(t, stdout)
			require.Equal(t, tt.stderr, stderr)
		})
	}
}

// A binary built without documentation says so, and nothing else, on the standard error, and the
// status is 2 (section 1 of the design, R5).
func TestDocNoDocs(t *testing.T) {
	status, stdout, stderr := docTestRun(docConfig{
		IsGet: true,
		Get:   "print",
		Load:  func() (*model.Docs, error) { return nil, docdata.ErrNoDocs },
	})

	require.Equal(t, 2, status)
	require.Empty(t, stdout)
	require.Equal(t, "bag3l was built without documentation; build it with \"make build\"\n", stderr)
}

// A documentation that cannot be loaded, for any other reason than that the binary has none, is an
// "Error: ..." line on the standard error, and status 2, with nothing on the standard output
// (section 10 of the design).
func TestDocLoadFails(t *testing.T) {
	status, stdout, stderr := docTestRun(docConfig{
		IsGet: true,
		Get:   "print",
		Load:  func() (*model.Docs, error) { return nil, errors.New("docs.json.gz: unexpected EOF") },
	})

	require.Equal(t, 2, status)
	require.Empty(t, stdout)
	require.Equal(t, "Error: docs.json.gz: unexpected EOF\n", stderr)
}

// An output that cannot be written, the page of --doc-get or the list of --doc-search, is an
// "Error: ..." line on the standard error, and status 2: never status 0, which says that it was
// printed.
func TestDocOutputCannotBeWritten(t *testing.T) {
	tests := []struct {
		name string
		cfg  docConfig
	}{
		{"a page", docConfig{IsGet: true, Get: "str.to_upper"}},
		{"a list", docConfig{Search: "upper"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stderr bytes.Buffer
			cfg := tt.cfg
			cfg.Load = func() (*model.Docs, error) { return docTestDocs(), nil }
			cfg.Stdout = docTestFailingWriter{Err: errors.New("broken pipe")}
			cfg.Stderr = &stderr

			status := runDoc(cfg)

			require.Equal(t, 2, status)
			require.Equal(t, "Error: broken pipe\n", stderr.String())
		})
	}
}

// docTestFlags returns the system flags as main registers them, parsed from args, with the flags
// of the documentation among them, and the arguments that the parse left over.
func docTestFlags(t *testing.T, args ...string) (*docFlags, *Flags, []string) {
	t.Helper()
	sysFlags := NewFlags()
	sysFlags.AddFlag(&Flag{Name: "c", Desc: "Specify command to execute", Value: new(string)})
	sysFlags.AddFlag(&Flag{Name: "p", Desc: "Create CPU profile", Value: new(string)})
	addDebugFlags(sysFlags)
	addDebuggerFlags(sysFlags)
	flags := addDocFlags(sysFlags)

	rest, err := sysFlags.Parse(args)
	require.NoError(t, err)
	return flags, sysFlags, rest
}

// The command takes one of the two flags and nothing else: not the other one, not another system
// flag (the first of them is named), and not a program or any argument (the first is named).
func TestDocFlagsAreChecked(t *testing.T) {
	tests := []struct {
		name string
		args []string
		err  string // "" when the command line is right.
	}{
		{"get", []string{"--doc-get", "print"}, ""},
		{"search", []string{"--doc-search", "read file"}, ""},
		{"both", []string{"--doc-get", "print", "--doc-search", "x"},
			"--doc-get cannot be used with --doc-search"},
		{"code", []string{"--doc-get", "print", "-c", "print(1)"},
			"-c cannot be used with --doc-get"},
		{"the flags of a debuggee", []string{"--doc-search", "x", "--debug-listen=0"},
			"--debug-listen cannot be used with --doc-search"},
		{"the first of two flags", []string{"--doc-get", "print", "-p", "cpu.prof", "--debug"},
			"--debug cannot be used with --doc-get"},
		{"a program", []string{"--doc-get", "print", "prog.b3"},
			`--doc-get takes one value: unexpected argument "prog.b3"`},
		{"a term that is not quoted", []string{"--doc-search", "read", "file", "all"},
			`--doc-search takes one value: unexpected argument "file"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			flags, sysFlags, rest := docTestFlags(t, tt.args...)

			require.True(t, flags.Requested())
			err := flags.Validate(sysFlags, rest)
			if tt.err == "" {
				require.NoError(t, err)
				return
			}
			require.EqualError(t, err, tt.err)
		})
	}
}

// Config gives runDoc the mode and the value of the flag that was given: the key of --doc-get, or
// the term of --doc-search, which may have several words. The other one stays empty.
func TestDocConfigTakesTheFlag(t *testing.T) {
	flags, _, _ := docTestFlags(t, "--doc-get", "print")
	cfg := flags.Config()

	require.True(t, cfg.IsGet)
	require.Equal(t, "print", cfg.Get)
	require.Empty(t, cfg.Search)

	flags, _, _ = docTestFlags(t, "--doc-search", "read file")
	cfg = flags.Config()

	require.False(t, cfg.IsGet)
	require.Equal(t, "read file", cfg.Search)
	require.Empty(t, cfg.Get)
}

// NO_COLOR takes the colors away when it is set and not empty, as it does in the debugger (section
// 6.2 of the design), and not when it is unset or empty. Terminal and Width are not checked: they
// are those of wherever the test runs.
func TestDocConfigNoColor(t *testing.T) {
	tests := []struct {
		name  string
		unset bool
		value string
		want  bool
	}{
		{"unset", true, "", false},
		{"empty", false, "", false},
		{"set", false, "1", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Setenv puts the variable back as it was when the test ends, set or not.
			t.Setenv("NO_COLOR", tt.value)
			if tt.unset {
				require.NoError(t, os.Unsetenv("NO_COLOR"))
			}
			flags, _, _ := docTestFlags(t, "--doc-get", "print")

			require.Equal(t, tt.want, flags.Config().NoColor)
		})
	}
}
