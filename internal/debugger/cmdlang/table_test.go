package cmdlang_test

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/dcaiafa/bag3l/internal/debugger/cmdlang"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// spec15Commands lists the commands of spec 15 by subsection, in the order of
// its tables. A command that is in the spec and not in the table, or the
// other way around, fails TestTableMatchesSpec.
var spec15Commands = []struct {
	category cmdlang.Category
	names    []string
}{
	{cmdlang.CategoryExecution, []string{
		"continue", "next", "step", "finish", "nexts", "steps", "nexti", "stepi",
		"pause", "restart", "reconnect", "signal", "kill", "detach", "quit"}},
	{cmdlang.CategoryBreakpoints, []string{
		"break", "watch", "catch", "breakpoints", "delete", "enable", "disable", "clear"}},
	{cmdlang.CategoryStack, []string{
		"backtrace", "frame", "up", "down", "coroutines", "coroutine"}},
	{cmdlang.CategoryData, []string{
		"print", "set", "whatis", "display", "undisplay", "locals", "args", "captures",
		"globals", "stack", "regs"}},
	{cmdlang.CategoryCode, []string{"list", "disassemble", "info", "status"}},
	{cmdlang.CategoryClient, []string{
		"mode", "source", "stdin", "layout", "focus", "help"}},
}

func TestTableMatchesSpec(t *testing.T) {
	byCategory := map[cmdlang.Category][]string{}
	var order []cmdlang.Category
	for _, spec := range cmdlang.Commands() {
		if len(byCategory[spec.Category]) == 0 {
			order = append(order, spec.Category)
		}
		byCategory[spec.Category] = append(byCategory[spec.Category], spec.Name)
	}

	// Grouped by category in the order of Categories, and in the order of the
	// spec within each.
	assert.Equal(t, cmdlang.Categories(), order)
	for _, want := range spec15Commands {
		assert.Equal(t, want.names, byCategory[want.category], want.category.String())
	}
	assert.Len(t, byCategory, len(spec15Commands))
}

func TestCategoryNames(t *testing.T) {
	var names []string
	for _, c := range cmdlang.Categories() {
		names = append(names, c.String())
	}
	assert.Equal(t, []string{
		"Execution", "Breakpoints", "Stack and coroutines", "Data", "Code", "Client",
	}, names)
}

// TestEveryCommandHasHelp fails if a command of the table lacks a usage, a
// summary, a long help or an example.
func TestEveryCommandHasHelp(t *testing.T) {
	for _, spec := range cmdlang.Commands() {
		t.Run(spec.Name, func(t *testing.T) {
			assert.NotEmpty(t, spec.Usage, "usage")
			assert.NotEmpty(t, spec.Summary, "summary")
			assert.NotEmpty(t, spec.Help, "long help")
			assert.NotEmpty(t, spec.Examples, "examples")

			// The usage line starts with the command, and nothing is multi-line
			// that should not be.
			assert.True(t, spec.Usage == spec.Name || strings.HasPrefix(spec.Usage, spec.Name+" "),
				"usage %q does not start with the name", spec.Usage)
			assert.NotContains(t, spec.Usage, "\n")
			assert.NotContains(t, spec.Summary, "\n")
			assert.False(t, strings.HasSuffix(spec.Help, "\n"), "help ends with a newline")
			assert.Equal(t, spec.Name, strings.ToLower(spec.Name))
			assert.NotEqual(t, cmdlang.Category(0), spec.Category)

			// Help is meant for a terminal.
			for _, line := range strings.Split(spec.Help, "\n") {
				assert.LessOrEqual(t, len([]rune(line)), 72, "help line too long: %q", line)
				assert.Equal(t, strings.TrimRight(line, " "), line, "trailing blanks in %q", line)
			}
		})
	}
}

// TestExamplesParse checks that every example of the table is a command
// that parses, and is the command it documents.
func TestExamplesParse(t *testing.T) {
	for _, spec := range cmdlang.Commands() {
		for _, example := range spec.Examples {
			cmd, err := cmdlang.ParseLine(example)
			if assert.NoError(t, err, "%s: example %q", spec.Name, example) {
				assert.Equal(t, spec.Name, cmd.Name, "example %q", example)
			}
		}
	}
}

func TestCommandFlags(t *testing.T) {
	launchOnly, attachOnly, tuiOnly, repeatable := map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, spec := range cmdlang.Commands() {
		if spec.LaunchOnly {
			launchOnly[spec.Name] = true
		}
		if spec.AttachOnly {
			attachOnly[spec.Name] = true
		}
		if spec.TUIOnly {
			tuiOnly[spec.Name] = true
		}
		if spec.Repeatable {
			repeatable[spec.Name] = true
		}
	}
	assert.Equal(t, map[string]bool{"restart": true, "signal": true, "stdin": true}, launchOnly)
	assert.Equal(t, map[string]bool{"reconnect": true}, attachOnly)
	assert.Equal(t, map[string]bool{"layout": true, "focus": true}, tuiOnly)
	assert.Equal(t, map[string]bool{
		"next": true, "step": true, "nexts": true, "steps": true,
		"nexti": true, "stepi": true, "finish": true, "list": true,
	}, repeatable)
}

func TestShortFormsAreUnique(t *testing.T) {
	names := map[string]bool{}
	for _, spec := range cmdlang.Commands() {
		names[spec.Name] = true
	}
	seen := map[string]string{}
	for _, spec := range cmdlang.Commands() {
		for _, short := range spec.Short {
			assert.False(t, names[short], "short form %q is a command name", short)
			other, dup := seen[short]
			assert.False(t, dup, "short form %q is claimed by %s and %s", short, other, spec.Name)
			seen[short] = spec.Name
		}
	}
}

func TestCommandsReturnsCopies(t *testing.T) {
	specs := cmdlang.Commands()
	var brk int
	for i := range specs {
		if specs[i].Name == "break" {
			brk = i
		}
	}
	specs[brk].Short[0] = "zzz"
	specs[brk].Examples[0] = "zzz"
	specs[brk].Name = "zzz"
	specs[brk].Usage = "zzz"

	again := cmdlang.Commands()
	assert.Equal(t, "break", again[brk].Name)
	assert.Equal(t, []string{"b"}, again[brk].Short)
	assert.Equal(t, "break", again[brk].Examples[0])
	assert.Equal(t, "break [LOC]", again[brk].Usage)

	spec, ok := cmdlang.Lookup("break")
	require.True(t, ok)
	spec.Short[0] = "zzz"
	spec, _ = cmdlang.Lookup("break")
	assert.Equal(t, []string{"b"}, spec.Short)

	spec, err := cmdlang.Resolve("b")
	require.NoError(t, err)
	spec.Examples[0] = "zzz"
	spec, _ = cmdlang.Resolve("b")
	assert.Equal(t, "break", spec.Examples[0])
}

// assertSameSpec compares the data a CommandSpec exposes. The spec itself
// cannot be compared with Equal: it also holds the parse function.
func assertSameSpec(t *testing.T, want, got cmdlang.CommandSpec) {
	t.Helper()
	assert.Equal(t, want.Name, got.Name)
	assert.Equal(t, want.Short, got.Short)
	assert.Equal(t, want.Category, got.Category)
	assert.Equal(t, want.Usage, got.Usage)
	assert.Equal(t, want.Summary, got.Summary)
	assert.Equal(t, want.Help, got.Help)
	assert.Equal(t, want.Examples, got.Examples)
	assert.Equal(t, want.LaunchOnly, got.LaunchOnly)
	assert.Equal(t, want.TUIOnly, got.TUIOnly)
	assert.Equal(t, want.Repeatable, got.Repeatable)
}

func TestLookup(t *testing.T) {
	for _, spec := range cmdlang.Commands() {
		got, ok := cmdlang.Lookup(spec.Name)
		require.True(t, ok, spec.Name)
		assertSameSpec(t, spec, got)
	}

	// Lookup is exact: it does not abbreviate.
	for _, word := range []string{"b", "bt", "brea", "Break", "", "frob"} {
		_, ok := cmdlang.Lookup(word)
		assert.False(t, ok, word)
	}
}

func TestEnumStrings(t *testing.T) {
	assert.Equal(t, "all", cmdlang.FilterAll.String())
	assert.Equal(t, "runtime", cmdlang.FilterRuntime.String())
	assert.Equal(t, "uncaught", cmdlang.FilterUncaught.String())
	assert.Equal(t, "throw", cmdlang.FilterThrow.String())
	assert.Equal(t, "show", cmdlang.CatchShow.String())
	assert.Equal(t, "on", cmdlang.CatchOn.String())
	assert.Equal(t, "off", cmdlang.CatchOff.String())
	assert.Equal(t, "sources", cmdlang.InfoSources.String())
	assert.Equal(t, "functions", cmdlang.InfoFunctions.String())
	assert.Equal(t, "packages", cmdlang.InfoPackages.String())
	assert.Equal(t, "source", cmdlang.ModeSource.String())
	assert.Equal(t, "il", cmdlang.ModeIL.String())
	assert.Equal(t, "ErrorFilter(9)", cmdlang.ErrorFilter(9).String())
	assert.Equal(t, "CatchAction(9)", cmdlang.CatchAction(9).String())
	assert.Equal(t, "InfoKind(0)", cmdlang.InfoKind(0).String())
	assert.Equal(t, "Mode(0)", cmdlang.Mode(0).String())
	assert.Equal(t, "Category(0)", cmdlang.Category(0).String())
}

// TestPackageImports enforces the isolation of the package: only the
// standard library, and not the network. It reads the imports of the
// package's own files, so a new dependency fails the test the day it is
// added rather than the day a binary grows.
func TestPackageImports(t *testing.T) {
	files, err := filepath.Glob("*.go")
	require.NoError(t, err)
	require.NotEmpty(t, files)

	fset := token.NewFileSet()
	checked := 0
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		src, err := os.ReadFile(file)
		require.NoError(t, err)
		f, err := parser.ParseFile(fset, file, src, parser.ImportsOnly)
		require.NoError(t, err, file)
		checked++

		for _, imp := range f.Imports {
			path, err := strconv.Unquote(imp.Path.Value)
			require.NoError(t, err)

			first, _, _ := strings.Cut(path, "/")
			assert.NotContains(t, first, ".", "%s imports %q, which is not in the standard library", file, path)
			assert.NotEqual(t, "net", first, "%s imports %q: the package must not use the network", file, path)
			assert.NotEqual(t, "internal", first, "%s imports %q", file, path)
		}
	}
	assert.Positive(t, checked)
}

// TestConcurrentUse backs the claim of the package documentation that its
// functions are safe for concurrent use. Run with -race it fails if any of
// them writes shared state.
func TestConcurrentUse(t *testing.T) {
	hook := cmdlang.ArgCompleterFunc(func(req cmdlang.ArgRequest) []string {
		return []string{req.Prefix + "x"}
	})

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 50; j++ {
				for _, tc := range parseCases {
					_, err := cmdlang.ParseLine(tc.line)
					assert.NoError(t, err)
					cmdlang.Complete(tc.line, len(tc.line), hook)
				}
				cmdlang.ParseScript("break count; continue; print path; bt")
				_, err := cmdlang.ParseLocation("wc.b3:12:7")
				assert.NoError(t, err)
				specs := cmdlang.Commands()
				specs[0].Short = nil
				cmdlang.HelpText()
				_, err = cmdlang.HelpFor("bt")
				assert.NoError(t, err)
				_, err = cmdlang.Resolve("co")
				assert.NoError(t, err)
			}
		}()
	}
	wg.Wait()
}
