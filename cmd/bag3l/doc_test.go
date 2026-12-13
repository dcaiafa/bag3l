package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/dcaiafa/bag3l/internal/doc/docdata"
	"github.com/dcaiafa/bag3l/internal/doc/model"
	"github.com/stretchr/testify/require"
)

// These tests are of the command of --doc-get and --doc-search (specs/doc_cli.md section 11, "The
// command"). They are of package main, unlike the others of this directory, which run the binary:
// runDoc takes the documentation, the streams and the terminal in its input, so it needs neither
// the binary nor a build with the tag bag3ldocs, and the flags are checked on their own. What no
// test runs is main: the terminal and NO_COLOR of the process, which docFlags.Config reads, and the
// exit, are checked by hand.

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

// docTestPara returns a paragraph of the inlines, and docTestText, docTestCode and docTestEm the
// inlines of a text, a code and an emphasis.
func docTestPara(inlines ...*model.Inline) *model.Block {
	return &model.Block{T: model.BlockPara, C: inlines}
}

func docTestText(s string) *model.Inline { return &model.Inline{T: model.InlineText, S: s} }

func docTestCode(s string) *model.Inline { return &model.Inline{T: model.InlineCode, S: s} }

func docTestEm(s string) *model.Inline {
	return &model.Inline{T: model.InlineEm, C: []*model.Inline{docTestText(s)}}
}

// docTestDocs returns the documentation that the tests read, in which:
//
//   - str.to_upper has a doc with a code and an emphasis, which a terminal styles;
//   - str.to_title mentions upper in its doc only, so a search for upper lists it apart;
//   - str.trim, str.trim_left, str.trim_right and str.trim_prefix are four things that the key
//     trim finds, and only the first three are suggested for it.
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

// A key that names nothing is status 1 with nothing on the standard output, and a message on the
// standard error that suggests what is close, on a line of its own, when anything is: the first
// three things that the key finds, but not those that only mention it (upper is in the doc of
// str.to_title, and is not suggested); or else the spellings that are one edit away; or nothing.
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
