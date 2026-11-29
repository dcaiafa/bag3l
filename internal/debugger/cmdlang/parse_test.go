package cmdlang_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/dcaiafa/bag3l/internal/debugger/cmdlang"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func count(n int) cmdlang.CountArgs {
	return cmdlang.CountArgs{Count: n}
}

func loc(l cmdlang.Location) *cmdlang.Location {
	return &l
}

func printArgs(expr string) cmdlang.PrintArgs {
	return cmdlang.PrintArgs{Expr: expr, Depth: -1}
}

// parseCases holds, for every command of spec 15, lines that exercise each
// of its short forms, each optional argument present and absent, and each
// flag. TestParseCasesCoverTable fails if a command or a short form of the
// table is missing from it.
var parseCases = []struct {
	line string
	name string
	args cmdlang.Args
}{
	// Execution.
	{"continue", "continue", cmdlang.NoArgs{}},
	{"c", "continue", cmdlang.NoArgs{}},
	{"cont", "continue", cmdlang.NoArgs{}},
	{"next", "next", count(1)},
	{"next 3", "next", count(3)},
	{"n", "next", count(1)},
	{"n 2", "next", count(2)},
	{"step", "step", count(1)},
	{"step 4", "step", count(4)},
	{"s", "step", count(1)},
	{"s 5", "step", count(5)},
	{"finish", "finish", cmdlang.NoArgs{}},
	{"fin", "finish", cmdlang.NoArgs{}},
	{"nexts", "nexts", count(1)},
	{"nexts 3", "nexts", count(3)},
	{"steps", "steps", count(1)},
	{"steps 3", "steps", count(3)},
	{"nexti", "nexti", count(1)},
	{"nexti 2", "nexti", count(2)},
	{"ni", "nexti", count(1)},
	{"ni 3", "nexti", count(3)},
	{"stepi", "stepi", count(1)},
	{"stepi 2", "stepi", count(2)},
	{"si", "stepi", count(1)},
	{"si 3", "stepi", count(3)},
	{"pause", "pause", cmdlang.NoArgs{}},
	{"restart", "restart", cmdlang.NoArgs{}},
	{"r", "restart", cmdlang.NoArgs{}},
	{"reconnect", "reconnect", cmdlang.NoArgs{}},
	{"signal SIGINT", "signal", cmdlang.SignalArgs{Signal: "SIGINT"}},
	{"signal int", "signal", cmdlang.SignalArgs{Signal: "SIGINT"}},
	{"signal TERM", "signal", cmdlang.SignalArgs{Signal: "SIGTERM"}},
	{"signal sigterm", "signal", cmdlang.SignalArgs{Signal: "SIGTERM"}},
	{"signal Usr1", "signal", cmdlang.SignalArgs{Signal: "SIGUSR1"}},
	{"kill", "kill", cmdlang.NoArgs{}},
	{"detach", "detach", cmdlang.NoArgs{}},
	{"quit", "quit", cmdlang.NoArgs{}},
	{"q", "quit", cmdlang.NoArgs{}},

	// Breakpoints.
	{"break", "break", cmdlang.BreakArgs{}},
	{"b", "break", cmdlang.BreakArgs{}},
	{"break 12", "break", cmdlang.BreakArgs{Loc: loc(cmdlang.Location{
		Kind: cmdlang.LocLine, Raw: "12", Line: 12})}},
	{"b 5", "break", cmdlang.BreakArgs{Loc: loc(cmdlang.Location{
		Kind: cmdlang.LocLine, Raw: "5", Line: 5})}},
	{"break +3", "break", cmdlang.BreakArgs{Loc: loc(cmdlang.Location{
		Kind: cmdlang.LocOffset, Raw: "+3", Offset: 3})}},
	{"break -2", "break", cmdlang.BreakArgs{Loc: loc(cmdlang.Location{
		Kind: cmdlang.LocOffset, Raw: "-2", Offset: -2})}},
	{"break wc.b3:12", "break", cmdlang.BreakArgs{Loc: loc(cmdlang.Location{
		Kind: cmdlang.LocFileLine, Raw: "wc.b3:12", File: "wc.b3", Line: 12})}},
	{"break wc.b3:12:7", "break", cmdlang.BreakArgs{Loc: loc(cmdlang.Location{
		Kind: cmdlang.LocFileLine, Raw: "wc.b3:12:7", File: "wc.b3", Line: 12, Col: 7})}},
	{"break count", "break", cmdlang.BreakArgs{Loc: loc(cmdlang.Location{
		Kind: cmdlang.LocFunc, Raw: "count", Func: "count"})}},
	{"break str.split", "break", cmdlang.BreakArgs{Loc: loc(cmdlang.Location{
		Kind: cmdlang.LocFunc, Raw: "str.split", Func: "str.split"})}},
	{"break *0x10", "break", cmdlang.BreakArgs{Loc: loc(cmdlang.Location{
		Kind: cmdlang.LocAddr, Raw: "*0x10", Addr: 0x10})}},
	{"b *count+4", "break", cmdlang.BreakArgs{Loc: loc(cmdlang.Location{
		Kind: cmdlang.LocAddr, Raw: "*count+4", AddrFunc: "count", AddrIP: 4})}},
	{"watch n", "watch", cmdlang.WatchArgs{LValue: "n"}},
	{"watch xs[2]", "watch", cmdlang.WatchArgs{LValue: "xs[2]"}},
	{`watch m["a b"]`, "watch", cmdlang.WatchArgs{LValue: `m["a b"]`}},
	{"watch cfg.retries", "watch", cmdlang.WatchArgs{LValue: "cfg.retries"}},
	{"catch", "catch", cmdlang.CatchArgs{}},
	{"catch runtime", "catch", cmdlang.CatchArgs{Filter: cmdlang.FilterRuntime}},
	{"catch uncaught on", "catch", cmdlang.CatchArgs{
		Filter: cmdlang.FilterUncaught, Action: cmdlang.CatchOn}},
	{"catch throw off", "catch", cmdlang.CatchArgs{
		Filter: cmdlang.FilterThrow, Action: cmdlang.CatchOff}},
	{"catch on", "catch", cmdlang.CatchArgs{Action: cmdlang.CatchOn}},
	{"catch off", "catch", cmdlang.CatchArgs{Action: cmdlang.CatchOff}},
	{"catch t on", "catch", cmdlang.CatchArgs{
		Filter: cmdlang.FilterThrow, Action: cmdlang.CatchOn}},
	{"catch u of", "catch", cmdlang.CatchArgs{
		Filter: cmdlang.FilterUncaught, Action: cmdlang.CatchOff}},
	{"breakpoints", "breakpoints", cmdlang.NoArgs{}},
	{"bl", "breakpoints", cmdlang.NoArgs{}},
	{"delete", "delete", cmdlang.DeleteArgs{}},
	{"d", "delete", cmdlang.DeleteArgs{}},
	{"delete 2", "delete", cmdlang.DeleteArgs{IDs: []int{2}}},
	{"delete 1 3", "delete", cmdlang.DeleteArgs{IDs: []int{1, 3}}},
	{"d 5", "delete", cmdlang.DeleteArgs{IDs: []int{5}}},
	{"enable 2", "enable", cmdlang.ToggleArgs{IDs: []int{2}}},
	{"enable 1 2 3", "enable", cmdlang.ToggleArgs{IDs: []int{1, 2, 3}}},
	{"disable 4", "disable", cmdlang.ToggleArgs{IDs: []int{4}}},
	{"disable 4  5", "disable", cmdlang.ToggleArgs{IDs: []int{4, 5}}},
	{"clear wc.b3:12", "clear", cmdlang.ClearArgs{Loc: cmdlang.Location{
		Kind: cmdlang.LocFileLine, Raw: "wc.b3:12", File: "wc.b3", Line: 12}}},
	{"clear count", "clear", cmdlang.ClearArgs{Loc: cmdlang.Location{
		Kind: cmdlang.LocFunc, Raw: "count", Func: "count"}}},

	// Stack and coroutines.
	{"backtrace", "backtrace", cmdlang.BacktraceArgs{}},
	{"bt", "backtrace", cmdlang.BacktraceArgs{}},
	{"bt 5", "backtrace", cmdlang.BacktraceArgs{Limit: 5}},
	{"bt -a", "backtrace", cmdlang.BacktraceArgs{All: true}},
	{"bt -a 3", "backtrace", cmdlang.BacktraceArgs{All: true, Limit: 3}},
	{"bt 3 -a", "backtrace", cmdlang.BacktraceArgs{All: true, Limit: 3}},
	{"backtrace -a", "backtrace", cmdlang.BacktraceArgs{All: true}},
	{"frame", "frame", cmdlang.FrameArgs{}},
	{"frame 0", "frame", cmdlang.FrameArgs{Select: true, Index: 0}},
	{"f 2", "frame", cmdlang.FrameArgs{Select: true, Index: 2}},
	{"up", "up", count(1)},
	{"up 2", "up", count(2)},
	{"down", "down", count(1)},
	{"down 3", "down", count(3)},
	{"coroutines", "coroutines", cmdlang.NoArgs{}},
	{"cos", "coroutines", cmdlang.NoArgs{}},
	{"coroutine", "coroutine", cmdlang.CoroutineArgs{}},
	{"coroutine 3", "coroutine", cmdlang.CoroutineArgs{ID: 3}},
	{"co 4", "coroutine", cmdlang.CoroutineArgs{ID: 4}},

	// Data.
	{"print x", "print", printArgs("x")},
	{"p x", "print", printArgs("x")},
	{"p(x)", "print", printArgs("(x)")},
	{"print -x x", "print", cmdlang.PrintArgs{Expr: "x", Depth: -1, Hex: true}},
	{"print -r s", "print", cmdlang.PrintArgs{Expr: "s", Depth: -1, Raw: true}},
	{"print -d 3 x", "print", cmdlang.PrintArgs{Expr: "x", Depth: 3}},
	{"print -d 0 x", "print", cmdlang.PrintArgs{Expr: "x", Depth: 0}},
	{"print -x -r -d 2 x", "print", cmdlang.PrintArgs{
		Expr: "x", Depth: 2, Hex: true, Raw: true}},
	{"print -- -x", "print", printArgs("-x")},
	{"print -x -- -r", "print", cmdlang.PrintArgs{Expr: "-r", Depth: -1, Hex: true}},
	{"print -- -d 2", "print", printArgs("-d 2")},
	{"print -1", "print", printArgs("-1")},
	{"print -xs", "print", printArgs("-xs")},
	{"print a - b", "print", printArgs("a - b")},
	{"print f(1, 2)", "print", printArgs("f(1, 2)")},
	{"print $ret[0]", "print", printArgs("$ret[0]")},
	{"set x = 1", "set", cmdlang.SetArgs{LValue: "x", Expr: "1"}},
	{"set x=1", "set", cmdlang.SetArgs{LValue: "x", Expr: "1"}},
	{"set cfg.retries[0] = n + 1", "set", cmdlang.SetArgs{
		LValue: "cfg.retries[0]", Expr: "n + 1"}},
	{"set a[i == 1] = 2", "set", cmdlang.SetArgs{LValue: "a[i == 1]", Expr: "2"}},
	{`set m["a=b"] = 1`, "set", cmdlang.SetArgs{LValue: `m["a=b"]`, Expr: "1"}},
	{"set f(x == 1).y = 2", "set", cmdlang.SetArgs{LValue: "f(x == 1).y", Expr: "2"}},
	{"set x = y == z", "set", cmdlang.SetArgs{LValue: "x", Expr: "y == z"}},
	{"set x = a <= b", "set", cmdlang.SetArgs{LValue: "x", Expr: "a <= b"}},
	{"set x = a >= b", "set", cmdlang.SetArgs{LValue: "x", Expr: "a >= b"}},
	{"set x = a != b", "set", cmdlang.SetArgs{LValue: "x", Expr: "a != b"}},
	{`set s = "a=b"`, "set", cmdlang.SetArgs{LValue: "s", Expr: `"a=b"`}},
	{"whatis path", "whatis", cmdlang.ExprArgs{Expr: "path"}},
	{"whatis xs[0]", "whatis", cmdlang.ExprArgs{Expr: "xs[0]"}},
	{"display n", "display", cmdlang.ExprArgs{Expr: "n"}},
	{"display len(totals)", "display", cmdlang.ExprArgs{Expr: "len(totals)"}},
	{"undisplay", "undisplay", cmdlang.UndisplayArgs{}},
	{"undisplay 2", "undisplay", cmdlang.UndisplayArgs{ID: 2}},
	{"locals", "locals", cmdlang.NoArgs{}},
	{"args", "args", cmdlang.NoArgs{}},
	{"captures", "captures", cmdlang.NoArgs{}},
	{"globals", "globals", cmdlang.GlobalsArgs{}},
	{"globals str", "globals", cmdlang.GlobalsArgs{Package: "str"}},
	{"globals path/filepath", "globals", cmdlang.GlobalsArgs{Package: "path/filepath"}},
	{"stack", "stack", cmdlang.NoArgs{}},
	{"regs", "regs", cmdlang.NoArgs{}},

	// Code.
	{"list", "list", cmdlang.ListArgs{}},
	{"l", "list", cmdlang.ListArgs{}},
	{"list 40", "list", cmdlang.ListArgs{Loc: loc(cmdlang.Location{
		Kind: cmdlang.LocLine, Raw: "40", Line: 40})}},
	{"list +10", "list", cmdlang.ListArgs{Loc: loc(cmdlang.Location{
		Kind: cmdlang.LocOffset, Raw: "+10", Offset: 10})}},
	{"list -10", "list", cmdlang.ListArgs{Loc: loc(cmdlang.Location{
		Kind: cmdlang.LocOffset, Raw: "-10", Offset: -10})}},
	{"list wc.b3:12", "list", cmdlang.ListArgs{Loc: loc(cmdlang.Location{
		Kind: cmdlang.LocFileLine, Raw: "wc.b3:12", File: "wc.b3", Line: 12})}},
	{"list count", "list", cmdlang.ListArgs{Loc: loc(cmdlang.Location{
		Kind: cmdlang.LocFunc, Raw: "count", Func: "count"})}},
	{"disassemble", "disassemble", cmdlang.DisassembleArgs{}},
	{"dis", "disassemble", cmdlang.DisassembleArgs{}},
	{"dis count", "disassemble", cmdlang.DisassembleArgs{Loc: loc(cmdlang.Location{
		Kind: cmdlang.LocFunc, Raw: "count", Func: "count"})}},
	{"disassemble str.split", "disassemble", cmdlang.DisassembleArgs{Loc: loc(cmdlang.Location{
		Kind: cmdlang.LocFunc, Raw: "str.split", Func: "str.split"})}},
	{"dis wc.b3:12", "disassemble", cmdlang.DisassembleArgs{Loc: loc(cmdlang.Location{
		Kind: cmdlang.LocFileLine, Raw: "wc.b3:12", File: "wc.b3", Line: 12})}},
	{"dis *0x10", "disassemble", cmdlang.DisassembleArgs{Loc: loc(cmdlang.Location{
		Kind: cmdlang.LocAddr, Raw: "*0x10", Addr: 0x10})}},
	{"info sources", "info", cmdlang.InfoArgs{Kind: cmdlang.InfoSources}},
	{"info s", "info", cmdlang.InfoArgs{Kind: cmdlang.InfoSources}},
	{"info functions", "info", cmdlang.InfoArgs{Kind: cmdlang.InfoFunctions}},
	{"info functions ^str", "info", cmdlang.InfoArgs{
		Kind: cmdlang.InfoFunctions, Pattern: "^str"}},
	{"info func split$", "info", cmdlang.InfoArgs{
		Kind: cmdlang.InfoFunctions, Pattern: "split$"}},
	{"info f a b", "info", cmdlang.InfoArgs{Kind: cmdlang.InfoFunctions, Pattern: "a b"}},
	{"info packages", "info", cmdlang.InfoArgs{Kind: cmdlang.InfoPackages}},
	{"info p", "info", cmdlang.InfoArgs{Kind: cmdlang.InfoPackages}},
	{"status", "status", cmdlang.NoArgs{}},

	// Client.
	{"mode il", "mode", cmdlang.ModeArgs{Mode: cmdlang.ModeIL}},
	{"mode i", "mode", cmdlang.ModeArgs{Mode: cmdlang.ModeIL}},
	{"mode source", "mode", cmdlang.ModeArgs{Mode: cmdlang.ModeSource}},
	{"mode s", "mode", cmdlang.ModeArgs{Mode: cmdlang.ModeSource}},
	{"source init.cmds", "source", cmdlang.SourceArgs{File: "init.cmds"}},
	{"source my dir/init.cmds", "source", cmdlang.SourceArgs{File: "my dir/init.cmds"}},
	{"stdin hello world", "stdin", cmdlang.StdinArgs{Text: "hello world"}},
	{"stdin", "stdin", cmdlang.StdinArgs{}},
	{"stdin  x", "stdin", cmdlang.StdinArgs{Text: " x"}},
	{"stdin x ", "stdin", cmdlang.StdinArgs{Text: "x "}},
	{"stdin a;b # c", "stdin", cmdlang.StdinArgs{Text: "a;b # c"}},
	{"layout il", "layout", cmdlang.LayoutArgs{Name: "il"}},
	{"focus source", "focus", cmdlang.FocusArgs{Pane: "source"}},
	{"focus IL Stack", "focus", cmdlang.FocusArgs{Pane: "IL Stack"}},
	{"help", "help", cmdlang.HelpArgs{}},
	{"help break", "help", cmdlang.HelpArgs{Command: "break"}},
	{"help bt", "help", cmdlang.HelpArgs{Command: "backtrace"}},
	{"help n", "help", cmdlang.HelpArgs{Command: "next"}},
}

func TestParseCommands(t *testing.T) {
	for _, tc := range parseCases {
		t.Run(tc.line, func(t *testing.T) {
			cmd, err := cmdlang.ParseLine(tc.line)
			require.NoError(t, err)
			require.NotNil(t, cmd)
			assert.Equal(t, tc.name, cmd.Name)
			assert.False(t, cmd.IgnoreFailure)
			assert.Equal(t, tc.args, cmd.Args)
			assert.Equal(t, tc.line, cmd.Raw)
		})
	}
}

// TestParseCasesCoverTable fails when a command of the table has no case in
// parseCases, or a short form is never used by one.
func TestParseCasesCoverTable(t *testing.T) {
	names := map[string]bool{}
	words := map[string]bool{}
	for _, tc := range parseCases {
		names[tc.name] = true
		word, _, _ := strings.Cut(tc.line, " ")
		words[word] = true
	}
	for _, spec := range cmdlang.Commands() {
		assert.True(t, names[spec.Name], "no parse case for command %q", spec.Name)
		assert.True(t, words[spec.Name] || len(spec.Short) > 0,
			"no parse case spells %q", spec.Name)
		for _, short := range spec.Short {
			assert.True(t, words[short], "no parse case uses short form %q", short)
		}
	}
}

var errorCases = []struct {
	line string
	want string // a substring of the message
}{
	{"next 0", "count must be at least 1"},
	{"next -1", `invalid count "-1"`},
	{"next +1", `invalid count "+1"`},
	{"next x", `invalid count "x"`},
	{"next 1 2", `unexpected argument "2"`},
	{"next 99999999999999999999", "too large"},
	{"up 0", "count must be at least 1"},
	{"continue now", `unexpected argument "now"`},
	{"regs 1", `unexpected argument "1"`},
	{"delete 0", "breakpoint id must be at least 1"},
	{"delete a", `invalid breakpoint id "a"`},
	{"delete 1,2", `invalid breakpoint id "1,2"; separate ids with blanks`},
	{"enable", "missing breakpoint id"},
	{"disable", "missing breakpoint id"},
	{"clear", "missing location"},
	{"set", `expected "LVALUE = EXPR"`},
	{"set x", `expected "LVALUE = EXPR"`},
	{"set x == 1", `expected "LVALUE = EXPR"`},
	{"set = 1", `missing lvalue before "="`},
	{"set x =", `missing expression after "="`},
	{"set x += 1", `compound assignment "+=" is not supported`},
	{"set x /= 2", `compound assignment "/=" is not supported`},
	{"print", "missing expression"},
	{"print -x", "missing expression"},
	{"print -d", "-d needs a depth"},
	{"print -d x 1", `invalid depth "x"`},
	{"print -d -1 x", `invalid depth "-1"`},
	{"whatis", "missing expression"},
	{"display", "missing expression"},
	{"watch", "missing expression"},
	{"coroutine 0", "coroutine id must be at least 1"},
	{"coroutine x", `invalid coroutine id "x"`},
	{"undisplay 0", "display number must be at least 1"},
	{"frame x", `invalid frame number "x"`},
	{"frame -1", `invalid frame number "-1"`},
	{"bt -x", `unknown flag "-x"`},
	{"bt -3", `unknown flag "-3"`},
	{"bt 0", "frame count must be at least 1"},
	{"bt 1 2", `unexpected argument "2"`},
	{"info", "missing subcommand"},
	{"info x", `unknown subcommand "x": expected functions, packages or sources`},
	{"info sources x", `unexpected argument "x"`},
	{"info packages x", `unexpected argument "x"`},
	{"mode", "missing mode: expected il or source"},
	{"mode x", `unknown mode "x": expected il or source`},
	{"mode source il", `unexpected argument "il"`},
	{"catch x", `unknown error filter "x": expected off, on, runtime, throw or uncaught`},
	{"catch o", `ambiguous error filter "o": off, on`},
	{"catch on throw", `unexpected argument "throw"`},
	{"catch throw on now", `unexpected argument "now"`},
	{"catch throw x", `unknown state "x": expected off or on`},
	{"signal", "missing signal name"},
	{"signal 2", `invalid signal "2"`},
	{"signal sig", `invalid signal "sig"`},
	{"signal INT TERM", `unexpected argument "TERM"`},
	{"help a b", `unexpected argument "b"`},
	{"globals a b", `unexpected argument "b"`},
	{"layout", "missing layout name"},
	{"layout a b", `unexpected argument "b"`},
	{"focus", "missing pane name"},
	{"source", "missing file name"},
	{"break foo bar", `invalid location "foo bar"`},
	{"break :3", `invalid location ":3": missing file name`},
	{"break a:b", `invalid location "a:b": expected FILE:N or FILE:N:C`},
	{"break a:", `invalid location "a:"`},
	{"break a:0", "line number must be at least 1"},
	{"break a:1:0", "column must be at least 1"},
	{"break 0", "line number must be at least 1"},
	{"break +x", `invalid relative line "+x"`},
	{"break +", `invalid relative line "+"`},
	{"break *", `missing address after "*"`},
	{"break *0x", "no hex digits"},
	{"break *xyz", `invalid address "*xyz"`},
	{"break *0x10000000000000000", "does not fit in 64 bits"},
	{"break *count+x", `invalid instruction offset "x"`},
	{"break *0x10+4", `invalid address "*0x10+4"`},
	{"break 0x10", "an address is written *0x10"},
	{"list 1 2", `invalid location "1 2"`},
	{"print \"abc", "unterminated string literal at column 7"},
	{"print (1", `unclosed "(" at column 7`},
	{"print 1)", `unexpected ")" at column 8`},
	{"print (]", `unexpected "]" at column 8`},
	{"print f\"{x\"", "unterminated string literal"},
	{"watch xs[0", `unclosed "[" at column 9`},
	{"set a[ = 1", `unclosed "[" at column 6`},
}

func TestParseErrors(t *testing.T) {
	for _, tc := range errorCases {
		t.Run(tc.line, func(t *testing.T) {
			cmd, err := cmdlang.ParseLine(tc.line)
			require.Error(t, err)
			assert.Nil(t, cmd)
			assert.Contains(t, err.Error(), tc.want)

			var perr *cmdlang.ParseError
			require.ErrorAs(t, err, &perr)
			assert.Equal(t, 1, perr.Line)
			assert.Equal(t, 1, perr.Col)

			var syntax *cmdlang.SyntaxError
			require.ErrorAs(t, err, &syntax)
			name, _, _ := strings.Cut(tc.line, " ")
			spec, rerr := cmdlang.Resolve(name)
			require.NoError(t, rerr)
			assert.Equal(t, spec.Name, syntax.Command)
		})
	}
}

// TestSyntaxErrorShowsUsage checks that an argument error carries the usage
// line, and that a lexical error does not claim to be about usage.
func TestSyntaxErrorShowsUsage(t *testing.T) {
	_, err := cmdlang.ParseLine("next x")
	require.Error(t, err)
	assert.Equal(t, `next: invalid count "x" (usage: next [N])`, err.Error())

	_, err = cmdlang.ParseLine("print (1")
	require.Error(t, err)
	var syntax *cmdlang.SyntaxError
	require.ErrorAs(t, err, &syntax)
	assert.Equal(t, "print", syntax.Command)
	assert.Equal(t, "", syntax.Usage)
}

func TestParseLineBasics(t *testing.T) {
	t.Run("empty and comment-only lines are no command", func(t *testing.T) {
		for _, line := range []string{"", "   ", "\t", "\n", "# a comment", "   # c", "#"} {
			cmd, err := cmdlang.ParseLine(line)
			assert.NoError(t, err, "%q", line)
			assert.Nil(t, cmd, "%q", line)
		}
	})

	t.Run("blanks and a trailing comment are not part of the command", func(t *testing.T) {
		cmd, err := cmdlang.ParseLine("  next 3   # three steps ")
		require.NoError(t, err)
		assert.Equal(t, "next", cmd.Name)
		assert.Equal(t, "next 3", cmd.Raw)
		assert.Equal(t, count(3), cmd.Args)
	})

	t.Run("one trailing newline is ignored", func(t *testing.T) {
		for _, line := range []string{"next\n", "next\r\n"} {
			cmd, err := cmdlang.ParseLine(line)
			require.NoError(t, err, "%q", line)
			assert.Equal(t, "next", cmd.Name)
		}
	})

	t.Run("another newline is an error", func(t *testing.T) {
		_, err := cmdlang.ParseLine("next\nstep")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "newline")
	})

	t.Run("a semicolon does not split a line", func(t *testing.T) {
		_, err := cmdlang.ParseLine("continue; next")
		require.Error(t, err)
		assert.Contains(t, err.Error(), `unexpected argument ";"`)

		cmd, err := cmdlang.ParseLine("print a; b")
		require.NoError(t, err)
		assert.Equal(t, printArgs("a; b"), cmd.Args)
	})

	t.Run("the error position is the start of the command", func(t *testing.T) {
		_, err := cmdlang.ParseLine("   frob")
		var perr *cmdlang.ParseError
		require.ErrorAs(t, err, &perr)
		assert.Equal(t, 1, perr.Line)
		assert.Equal(t, 4, perr.Col)
	})

	t.Run("a command word may be followed directly by its arguments", func(t *testing.T) {
		cmd, err := cmdlang.ParseLine("b*0x10")
		require.NoError(t, err)
		assert.Equal(t, "break", cmd.Name)

		cmd, err = cmdlang.ParseLine("list+5")
		require.NoError(t, err)
		assert.Equal(t, "list", cmd.Name)
	})

	t.Run("command words are case-sensitive", func(t *testing.T) {
		_, err := cmdlang.ParseLine("Continue")
		assert.ErrorIs(t, err, cmdlang.ErrUnknownCommand)
		_, err = cmdlang.ParseLine("C")
		assert.ErrorIs(t, err, cmdlang.ErrUnknownCommand)
	})

	t.Run("a word that is not a command", func(t *testing.T) {
		for _, line := range []string{"5", "*0x10", `"x"`, "+3", ";", "(x)"} {
			_, err := cmdlang.ParseLine(line)
			assert.ErrorIs(t, err, cmdlang.ErrUnknownCommand, "%q", line)
		}
	})
}

func TestIgnoreFailurePrefix(t *testing.T) {
	t.Run("sets IgnoreFailure", func(t *testing.T) {
		for _, line := range []string{"-next 3", "- next 3", "-  next 3", "-\tnext 3"} {
			cmd, err := cmdlang.ParseLine(line)
			require.NoError(t, err, "%q", line)
			assert.True(t, cmd.IgnoreFailure, "%q", line)
			assert.Equal(t, "next", cmd.Name)
			assert.Equal(t, count(3), cmd.Args)
			assert.Equal(t, line, cmd.Raw)
		}
	})

	t.Run("works with short forms and every kind of command", func(t *testing.T) {
		for _, line := range []string{"-c", "-bt -a", "-print -x n", "-stdin x", "-set a = 1"} {
			cmd, err := cmdlang.ParseLine(line)
			require.NoError(t, err, "%q", line)
			assert.True(t, cmd.IgnoreFailure, "%q", line)
		}
	})

	t.Run("a command without it does not ignore failure", func(t *testing.T) {
		cmd, err := cmdlang.ParseLine("next")
		require.NoError(t, err)
		assert.False(t, cmd.IgnoreFailure)
	})

	t.Run("a relative location is an argument, never a command", func(t *testing.T) {
		cmd, err := cmdlang.ParseLine("-break -3")
		require.NoError(t, err)
		assert.True(t, cmd.IgnoreFailure)
		assert.Equal(t, "break", cmd.Name)
		assert.Equal(t, cmdlang.BreakArgs{Loc: loc(cmdlang.Location{
			Kind: cmdlang.LocOffset, Raw: "-3", Offset: -3})}, cmd.Args)

		cmd, err = cmdlang.ParseLine("break -3")
		require.NoError(t, err)
		assert.False(t, cmd.IgnoreFailure)
	})

	t.Run("-N at the start of a command is not a command", func(t *testing.T) {
		_, err := cmdlang.ParseLine("-3")
		var unknown *cmdlang.UnknownCommandError
		require.ErrorAs(t, err, &unknown)
		assert.Equal(t, "3", unknown.Name)
	})

	t.Run("a prefix alone, or twice, is an error", func(t *testing.T) {
		_, err := cmdlang.ParseLine("-")
		var syntax *cmdlang.SyntaxError
		require.ErrorAs(t, err, &syntax)
		assert.Contains(t, syntax.Msg, "missing command")

		_, err = cmdlang.ParseLine("--next")
		assert.ErrorIs(t, err, cmdlang.ErrUnknownCommand)
	})

	t.Run("the error position is that of the prefix", func(t *testing.T) {
		_, err := cmdlang.ParseLine("  -frob")
		var perr *cmdlang.ParseError
		require.ErrorAs(t, err, &perr)
		assert.Equal(t, 3, perr.Col)
	})
}

func TestParseErrorIsUnwrappable(t *testing.T) {
	_, err := cmdlang.ParseLine("frob")
	require.Error(t, err)
	var perr *cmdlang.ParseError
	require.True(t, errors.As(err, &perr))
	assert.Equal(t, perr.Err.Error(), err.Error())
	assert.NotNil(t, errors.Unwrap(err))
}
