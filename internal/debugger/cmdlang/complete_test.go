package cmdlang_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/dcaiafa/bag3l/internal/debugger/cmdlang"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// at splits a test input at its "|", which marks the cursor.
func at(marked string) (line string, cursor int) {
	cursor = strings.Index(marked, "|")
	if cursor < 0 {
		panic("no cursor in " + marked)
	}
	return marked[:cursor] + marked[cursor+1:], cursor
}

// recorder is an ArgCompleter that remembers what it was asked.
type recorder struct {
	reqs []cmdlang.ArgRequest
	out  []string
}

func (r *recorder) CompleteArg(req cmdlang.ArgRequest) []string {
	r.reqs = append(r.reqs, req)
	return r.out
}

func allCommandNames() []string {
	var names []string
	for _, spec := range cmdlang.Commands() {
		names = append(names, spec.Name)
	}
	slices.Sort(names)
	return names
}

func TestCompleteCommandNames(t *testing.T) {
	all := allCommandNames()
	tests := []struct {
		in         string
		want       []string
		from, to   int
		wantNothng bool
	}{
		{in: "|", want: all, from: 0, to: 0},
		{in: "co|", want: []string{"continue", "coroutine", "coroutines"}, from: 0, to: 2},
		{in: "con|", want: []string{"continue"}, from: 0, to: 3},
		{in: "continue|", want: []string{"continue"}, from: 0, to: 8},
		{in: "next|", want: []string{"next", "nexti", "nexts"}, from: 0, to: 4},
		{in: "x|", wantNothng: true, from: 1, to: 1},
		{in: "  co|", want: []string{"continue", "coroutine", "coroutines"}, from: 2, to: 4},
		{in: "-co|", want: []string{"continue", "coroutine", "coroutines"}, from: 1, to: 3},
		{in: "- co|", want: []string{"continue", "coroutine", "coroutines"}, from: 2, to: 4},
		{in: "-|", want: all, from: 1, to: 1},

		// A short form typed in full completes to its command, as well as to
		// the names it is a prefix of.
		{in: "bt|", want: []string{"backtrace"}, from: 0, to: 2},
		{in: "bl|", want: []string{"breakpoints"}, from: 0, to: 2},
		{in: "ni|", want: []string{"nexti"}, from: 0, to: 2},
		{in: "fin|", want: []string{"finish"}, from: 0, to: 3},
		{in: "b|", want: []string{"backtrace", "break", "breakpoints"}, from: 0, to: 1},
		{in: "dis|", want: []string{"disable", "disassemble", "display"}, from: 0, to: 3},

		// After a ";" a new command starts.
		{in: "break count; co|", want: []string{"continue", "coroutine", "coroutines"}, from: 13, to: 15},
		{in: "break count;|", want: all, from: 12, to: 12},
		{in: "break count; |", want: all, from: 13, to: 13},
		{in: "next;co|", want: []string{"continue", "coroutine", "coroutines"}, from: 5, to: 7},
		{in: `print "a;b"; co|`, want: []string{"continue", "coroutine", "coroutines"}, from: 13, to: 15},
		{in: "print f(1; co|", want: nil, from: 0, to: 0, wantNothng: true},

		// The whole word under the cursor is replaced.
		{in: "co|ntinue", want: []string{"continue", "coroutine", "coroutines"}, from: 0, to: 8},
		{in: "con|tinue", want: []string{"continue"}, from: 0, to: 8},
		{in: "next; co|n; step", want: []string{"continue", "coroutine", "coroutines"}, from: 6, to: 9},
		{in: "co|;next", want: []string{"continue", "coroutine", "coroutines"}, from: 0, to: 2},

		// Not in a comment.
		{in: "next # co|", wantNothng: true},
		{in: "# co|", wantNothng: true},
		{in: "next; # co|", wantNothng: true},

		// Not in the verbatim text of stdin, nor after a word that is no command.
		{in: "stdin co|", wantNothng: true},
		{in: "5 co|", wantNothng: true},
		{in: "frob co|", wantNothng: true},
	}
	for _, tc := range tests {
		t.Run(tc.in, func(t *testing.T) {
			line, cursor := at(tc.in)
			got, from, to := cmdlang.Complete(line, cursor, nil)
			if tc.wantNothng {
				assert.Empty(t, got)
				assert.Equal(t, cursor, from)
				assert.Equal(t, cursor, to)
				return
			}
			assert.Equal(t, tc.want, got)
			assert.Equal(t, tc.from, from, "replaceFrom")
			assert.Equal(t, tc.to, to, "replaceTo")
		})
	}
}

func TestCompleteCommandNamesAfterHelp(t *testing.T) {
	all := allCommandNames()
	tests := []struct {
		in       string
		want     []string
		from, to int
	}{
		{"help |", all, 5, 5},
		{"help b|", []string{"backtrace", "break", "breakpoints"}, 5, 6},
		{"help bt|", []string{"backtrace"}, 5, 7},
		{"help n|", []string{"next", "nexti", "nexts"}, 5, 6},
		{"  help   di|", []string{"disable", "disassemble", "display"}, 9, 11},
		{"next; help co|", []string{"continue", "coroutine", "coroutines"}, 11, 13},
		{"h b|", []string{"backtrace", "break", "breakpoints"}, 2, 3},
		{"-help b|", []string{"backtrace", "break", "breakpoints"}, 6, 7},
	}
	for _, tc := range tests {
		t.Run(tc.in, func(t *testing.T) {
			line, cursor := at(tc.in)
			got, from, to := cmdlang.Complete(line, cursor, nil)
			assert.Equal(t, tc.want, got)
			assert.Equal(t, tc.from, from, "replaceFrom")
			assert.Equal(t, tc.to, to, "replaceTo")
		})
	}

	// help takes one argument only.
	line, cursor := at("help break |")
	got, _, _ := cmdlang.Complete(line, cursor, nil)
	assert.Empty(t, got)
}

// TestCompleteFixedSets checks the sets of words that are completed without
// the hook: the hook is not even asked, and may be nil.
func TestCompleteFixedSets(t *testing.T) {
	tests := []struct {
		in       string
		want     []string
		from, to int
	}{
		{"info |", []string{"functions", "packages", "sources"}, 5, 5},
		{"info f|", []string{"functions"}, 5, 6},
		{"info s|", []string{"sources"}, 5, 6},
		{"info packages|", []string{"packages"}, 5, 13},
		{"i p|", []string{"packages"}, 2, 3},
		{"mode |", []string{"il", "source"}, 5, 5},
		{"mode i|", []string{"il"}, 5, 6},
		{"mode s|", []string{"source"}, 5, 6},
		{"catch |", []string{"off", "on", "runtime", "throw", "uncaught"}, 6, 6},
		{"catch r|", []string{"runtime"}, 6, 7},
		{"catch o|", []string{"off", "on"}, 6, 7},
		{"catch runtime |", []string{"off", "on"}, 14, 14},
		{"catch throw o|", []string{"off", "on"}, 12, 13},
		{"catch uncaught of|", []string{"off"}, 15, 17},
		{"signal |", []string{"SIGINT", "SIGTERM"}, 7, 7},
		{"signal SIGI|", []string{"SIGINT"}, 7, 11},
		{"signal SIGT|", []string{"SIGTERM"}, 7, 11},

		// Flags.
		{"print -|", []string{"--", "-d", "-r", "-x"}, 6, 7},
		{"print -x -|", []string{"--", "-d", "-r", "-x"}, 9, 10},
		{"print --|", []string{"--"}, 6, 8},
		{"print -d 2 -r -|", []string{"--", "-d", "-r", "-x"}, 14, 15},
		{"bt -|", []string{"-a"}, 3, 4},
		{"backtrace 3 -|", []string{"-a"}, 12, 13},
	}
	for _, tc := range tests {
		t.Run(tc.in, func(t *testing.T) {
			line, cursor := at(tc.in)

			rec := &recorder{out: []string{"never", "used"}}
			got, from, to := cmdlang.Complete(line, cursor, rec)
			assert.Equal(t, tc.want, got)
			assert.Equal(t, tc.from, from, "replaceFrom")
			assert.Equal(t, tc.to, to, "replaceTo")
			assert.Empty(t, rec.reqs, "the hook must not be asked")

			// A nil hook changes nothing.
			got, from, to = cmdlang.Complete(line, cursor, nil)
			assert.Equal(t, tc.want, got)
			assert.Equal(t, tc.from, from)
			assert.Equal(t, tc.to, to)
		})
	}
}

func TestCompleteNothingToComplete(t *testing.T) {
	for _, in := range []string{
		"info functions |",
		"info zzz|",
		"mode zzz|",
		"catch on |",
		"catch runtime on |",
		"catch zzz|",
		"signal zzz|",
		"print -d |",
		"print -d 2|",
		"next |",
		"step 3|",
		"frame |",
		"up |",
		"bt |",
		"bt 3 |",
		"stdin |",
		"continue |",
		"locals |",
		"break foo |",
		"help break |",
	} {
		line, cursor := at(in)
		rec := &recorder{out: []string{"never"}}
		got, from, to := cmdlang.Complete(line, cursor, rec)
		assert.Empty(t, got, in)
		assert.Equal(t, cursor, from, in)
		assert.Equal(t, cursor, to, in)
		assert.Empty(t, rec.reqs, "%s: the hook must not be asked", in)
	}
}

// TestCompleteAsksTheHook checks that the hook is asked for every other kind
// of argument, with the command, the kind and the text of the argument.
func TestCompleteAsksTheHook(t *testing.T) {
	tests := []struct {
		in       string
		command  string
		kind     cmdlang.ArgKind
		text     string
		prefix   string
		from, to int
	}{
		// Locations.
		{"break |", "break", cmdlang.ArgLocation, "", "", 6, 6},
		{"break co|", "break", cmdlang.ArgLocation, "co", "co", 6, 8},
		{"b co|", "break", cmdlang.ArgLocation, "co", "co", 2, 4},
		{"-break co|", "break", cmdlang.ArgLocation, "co", "co", 7, 9},
		{"clear wc.b3:1|", "clear", cmdlang.ArgLocation, "wc.b3:1", "wc.b3:1", 6, 13},
		{"list |", "list", cmdlang.ArgLocation, "", "", 5, 5},
		{"l str.|", "list", cmdlang.ArgLocation, "str.", "str.", 2, 6},
		{"disassemble str.sp|", "disassemble", cmdlang.ArgLocation, "str.sp", "str.sp", 12, 18},
		{"dis |", "disassemble", cmdlang.ArgLocation, "", "", 4, 4},
		{"next; break co|", "break", cmdlang.ArgLocation, "co", "co", 12, 14},
		{"break co|; next", "break", cmdlang.ArgLocation, "co", "co", 6, 8},
		{"break *cou|", "break", cmdlang.ArgLocation, "*cou", "*cou", 6, 10},

		// Expressions: the text is the whole expression, the prefix is the
		// identifier the candidates replace.
		{"print foo.ba|", "print", cmdlang.ArgExpr, "foo.ba", "ba", 10, 12},
		{"print |", "print", cmdlang.ArgExpr, "", "", 6, 6},
		{"p x|", "print", cmdlang.ArgExpr, "x", "x", 2, 3},
		{"print -x foo|", "print", cmdlang.ArgExpr, "foo", "foo", 9, 12},
		{"print -d 2 -r fo|", "print", cmdlang.ArgExpr, "fo", "fo", 14, 16},
		{"print -- -x|", "print", cmdlang.ArgExpr, "-x", "x", 10, 11},
		{"print f(a, b|", "print", cmdlang.ArgExpr, "f(a, b", "b", 11, 12},
		{"print $r|", "print", cmdlang.ArgExpr, "$r", "$r", 6, 8},
		{"print xs[|", "print", cmdlang.ArgExpr, "xs[", "", 9, 9},
		{"print a + b|", "print", cmdlang.ArgExpr, "a + b", "b", 10, 11},
		{"whatis p|", "whatis", cmdlang.ArgExpr, "p", "p", 7, 8},
		{"display |", "display", cmdlang.ArgExpr, "", "", 8, 8},
		{"watch xs[|", "watch", cmdlang.ArgExpr, "xs[", "", 9, 9},
		{"set x|", "set", cmdlang.ArgExpr, "x", "x", 4, 5},
		{"set cfg.re|", "set", cmdlang.ArgExpr, "cfg.re", "re", 8, 10},
		{"set x = fo|", "set", cmdlang.ArgExpr, "fo", "fo", 8, 10},
		{"set x = |", "set", cmdlang.ArgExpr, "", "", 8, 8},
		{"set a[i == 1] = n + fo|", "set", cmdlang.ArgExpr, "n + fo", "fo", 20, 22},
		{"set a[i == 1]|", "set", cmdlang.ArgExpr, "a[i == 1]", "", 13, 13},
		{"print fo|o + 1", "print", cmdlang.ArgExpr, "fo", "fo", 6, 9},
		{"next; print x|", "print", cmdlang.ArgExpr, "x", "x", 12, 13},

		// Ids, names, files.
		{"delete |", "delete", cmdlang.ArgBreakpointID, "", "", 7, 7},
		{"delete 1 |", "delete", cmdlang.ArgBreakpointID, "", "", 9, 9},
		{"d 1 2|", "delete", cmdlang.ArgBreakpointID, "2", "2", 4, 5},
		{"enable 2 3|", "enable", cmdlang.ArgBreakpointID, "3", "3", 9, 10},
		{"disable |", "disable", cmdlang.ArgBreakpointID, "", "", 8, 8},
		{"coroutine |", "coroutine", cmdlang.ArgCoroutineID, "", "", 10, 10},
		{"co 1|", "coroutine", cmdlang.ArgCoroutineID, "1", "1", 3, 4},
		{"undisplay |", "undisplay", cmdlang.ArgDisplayID, "", "", 10, 10},
		{"globals |", "globals", cmdlang.ArgPackage, "", "", 8, 8},
		{"globals pa|", "globals", cmdlang.ArgPackage, "pa", "pa", 8, 10},
		{"source |", "source", cmdlang.ArgFile, "", "", 7, 7},
		{"source my fi|", "source", cmdlang.ArgFile, "my fi", "my fi", 7, 12},
		{"layout |", "layout", cmdlang.ArgLayout, "", "", 7, 7},
		{"layout il|", "layout", cmdlang.ArgLayout, "il", "il", 7, 9},
		{"focus |", "focus", cmdlang.ArgPane, "", "", 6, 6},
		{"focus IL|", "focus", cmdlang.ArgPane, "IL", "IL", 6, 8},
		{"focus IL St|", "focus", cmdlang.ArgPane, "IL St", "IL St", 6, 11},
	}
	for _, tc := range tests {
		t.Run(tc.in, func(t *testing.T) {
			line, cursor := at(tc.in)
			rec := &recorder{out: []string{"beta", "alpha", "", "beta", "gamma"}}
			got, from, to := cmdlang.Complete(line, cursor, rec)

			require.Len(t, rec.reqs, 1)
			assert.Equal(t, cmdlang.ArgRequest{
				Command: tc.command,
				Kind:    tc.kind,
				Text:    tc.text,
				Prefix:  tc.prefix,
			}, rec.reqs[0])

			// Sorted, without duplicates and without empty candidates.
			assert.Equal(t, []string{"alpha", "beta", "gamma"}, got)
			assert.Equal(t, tc.from, from, "replaceFrom")
			assert.Equal(t, tc.to, to, "replaceTo")

			// A hook with nothing to say leaves nothing.
			empty := &recorder{}
			got, from, to = cmdlang.Complete(line, cursor, empty)
			assert.Empty(t, got)
			assert.Equal(t, cursor, from)
			assert.Equal(t, cursor, to)
		})
	}
}

func TestCompleteWithoutHook(t *testing.T) {
	for _, in := range []string{"break co|", "print fo|", "delete |", "source |", "focus |"} {
		line, cursor := at(in)
		got, from, to := cmdlang.Complete(line, cursor, nil)
		assert.Empty(t, got, in)
		assert.Equal(t, cursor, from, in)
		assert.Equal(t, cursor, to, in)
	}
}

func TestCompleteHookFunc(t *testing.T) {
	var asked cmdlang.ArgRequest
	hook := cmdlang.ArgCompleterFunc(func(req cmdlang.ArgRequest) []string {
		asked = req
		return []string{"count", "counter"}
	})
	line, cursor := at("break cou|")
	got, from, to := cmdlang.Complete(line, cursor, hook)
	assert.Equal(t, []string{"count", "counter"}, got)
	assert.Equal(t, 6, from)
	assert.Equal(t, 9, to)
	assert.Equal(t, "break", asked.Command)
	assert.Equal(t, cmdlang.ArgLocation, asked.Kind)
}

func TestCompleteCursorIsClamped(t *testing.T) {
	got, from, to := cmdlang.Complete("co", 100, nil)
	assert.Equal(t, []string{"continue", "coroutine", "coroutines"}, got)
	assert.Equal(t, 0, from)
	assert.Equal(t, 2, to)

	// A cursor before the start completes the empty prefix: every command
	// replaces the word.
	got, from, to = cmdlang.Complete("co", -5, nil)
	assert.Equal(t, allCommandNames(), got)
	assert.Equal(t, 0, from)
	assert.Equal(t, 2, to)

	got, _, _ = cmdlang.Complete("", 0, nil)
	assert.Equal(t, allCommandNames(), got)
}

func TestArgKindStrings(t *testing.T) {
	for kind, want := range map[cmdlang.ArgKind]string{
		cmdlang.ArgNone:         "none",
		cmdlang.ArgKeyword:      "keyword",
		cmdlang.ArgCommand:      "command",
		cmdlang.ArgFlag:         "flag",
		cmdlang.ArgLocation:     "location",
		cmdlang.ArgExpr:         "expression",
		cmdlang.ArgFile:         "file",
		cmdlang.ArgBreakpointID: "breakpoint id",
		cmdlang.ArgCoroutineID:  "coroutine id",
		cmdlang.ArgDisplayID:    "display number",
		cmdlang.ArgPackage:      "package",
		cmdlang.ArgLayout:       "layout",
		cmdlang.ArgPane:         "pane",
		cmdlang.ArgKind(99):     "ArgKind(99)",
	} {
		assert.Equal(t, want, kind.String())
	}
}

// TestCompleteInvariants walks every cursor position of many inputs and
// checks what holds for all of them.
func TestCompleteInvariants(t *testing.T) {
	var inputs []string
	for _, tc := range parseCases {
		inputs = append(inputs, tc.line)
	}
	for _, tc := range errorCases {
		inputs = append(inputs, tc.line)
	}
	inputs = append(inputs,
		"break count; continue; print path; bt",
		`print f"x{y["a;}"]}z"; next # c`,
		"é; ü \"é",
		"-; - ; --",
		"set a[ = f(\"",
	)

	rec := &recorder{out: []string{"zeta", "alpha", "alpha"}}
	for _, input := range inputs {
		for cursor := -1; cursor <= len(input)+1; cursor++ {
			got, from, to := cmdlang.Complete(input, cursor, rec)
			clamped := max(0, min(cursor, len(input)))
			if len(got) == 0 {
				require.Equal(t, clamped, from, "%q at %d", input, cursor)
				require.Equal(t, clamped, to, "%q at %d", input, cursor)
				continue
			}
			require.LessOrEqual(t, 0, from, "%q at %d", input, cursor)
			require.LessOrEqual(t, from, clamped, "%q at %d", input, cursor)
			require.LessOrEqual(t, clamped, to, "%q at %d", input, cursor)
			require.LessOrEqual(t, to, len(input), "%q at %d", input, cursor)
			require.True(t, slices.IsSorted(got), "%q at %d: %v", input, cursor, got)
			require.Equal(t, slices.Compact(slices.Clone(got)), got, "%q at %d", input, cursor)
			require.NotContains(t, got, "", "%q at %d", input, cursor)
		}
	}
}
