package cmdlang_test

import (
	"strings"
	"testing"

	"github.com/dcaiafa/bag3l/internal/debugger/cmdlang"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// brief reduces a parsed script to "name:raw" strings, or "ERR:raw" for a
// command that failed to parse, which is enough to check how it was split.
func brief(cmds []cmdlang.ScriptCommand) []string {
	var out []string
	for _, c := range cmds {
		if c.Err != nil {
			out = append(out, "ERR:"+c.Raw)
			continue
		}
		out = append(out, c.Command.Name+":"+c.Command.Raw)
	}
	return out
}

// TestSpec17Example is the --exec string of the example of spec 17.
func TestSpec17Example(t *testing.T) {
	cmds := cmdlang.ParseScript("break count; continue; print path; bt")
	require.Len(t, cmds, 4)

	for i, name := range []string{"break", "continue", "print", "backtrace"} {
		require.NoError(t, cmds[i].Err)
		assert.Equal(t, name, cmds[i].Command.Name)
		assert.Equal(t, 1, cmds[i].Line)
	}
	assert.Equal(t, cmdlang.BreakArgs{Loc: loc(cmdlang.Location{
		Kind: cmdlang.LocFunc, Raw: "count", Func: "count"})}, cmds[0].Command.Args)
	assert.Equal(t, cmdlang.NoArgs{}, cmds[1].Command.Args)
	assert.Equal(t, printArgs("path"), cmds[2].Command.Args)
	assert.Equal(t, cmdlang.BacktraceArgs{}, cmds[3].Command.Args)

	// Columns are those of each command in the string.
	assert.Equal(t, []int{1, 14, 24, 36}, []int{cmds[0].Col, cmds[1].Col, cmds[2].Col, cmds[3].Col})
	assert.Equal(t, []string{"break count", "continue", "print path", "bt"},
		[]string{cmds[0].Raw, cmds[1].Raw, cmds[2].Raw, cmds[3].Raw})
}

func TestScriptSplitting(t *testing.T) {
	tests := []struct {
		name   string
		script string
		want   []string
	}{
		{"empty", "", nil},
		{"only blanks and comments", "\n\n# c\n   \n;;\n  # d\n\t\n", nil},
		{"newlines separate", "next\nstep\nfinish", []string{
			"next:next", "step:step", "finish:finish"}},
		{"a final newline is not a command", "next\n", []string{"next:next"}},
		{"semicolons separate", "next;step ; finish ;", []string{
			"next:next", "step:step", "finish:finish"}},
		{"empty commands are skipped", ";;next;;;step;", []string{"next:next", "step:step"}},
		{"both", "next; step\nfinish;pause", []string{
			"next:next", "step:step", "finish:finish", "pause:pause"}},
		{"blanks around commands", "  next \t;\t step  ", []string{"next:next", "step:step"}},
		{"CRLF", "next\r\nstep\r\n", []string{"next:next", "step:step"}},
		{"CR before a semicolon", "next\r; step", []string{"next:next", "step:step"}},

		{"a comment ends the line", "next # step\nfinish", []string{"next:next", "finish:finish"}},
		{"a comment hides semicolons", "next # a; b\nfinish", []string{"next:next", "finish:finish"}},
		{"a comment after a semicolon", "next; # step", []string{"next:next"}},
		{"a comment starts without a blank", "next#step", []string{"next:next"}},
		{"a shebang line is a comment", "#!/usr/bin/env bag3l\nnext", []string{"next:next"}},
		{"a comment ends a plain command", "break wc.b3:1#2", []string{"break:break wc.b3:1"}},

		{"semicolon in a double-quoted string", `print "a;b"; next`, []string{
			`print:print "a;b"`, "next:next"}},
		{"hash in a double-quoted string", `print "a#b"; next`, []string{
			`print:print "a#b"`, "next:next"}},
		{"escaped quote in a string", `print "a\";b"; next`, []string{
			`print:print "a\";b"`, "next:next"}},
		{"escaped backslash before the closing quote", `print "a\\"; next`, []string{
			`print:print "a\\"`, "next:next"}},
		{"raw string", "print `a;b#c`; next", []string{
			"print:print `a;b#c`", "next:next"}},
		{"regex literal", "print r`a;b#c`; next", []string{
			"print:print r`a;b#c`", "next:next"}},
		{"char literal", `print ';'; next`, []string{`print:print ';'`, "next:next"}},
		{"escaped quote char literal", `print '\''; next`, []string{
			`print:print '\''`, "next:next"}},
		{"char literal of a hash", `print '#'`, []string{`print:print '#'`}},
		{"a lone apostrophe is ordinary", `print x'; next`, []string{
			`print:print x'`, "next:next"}},
		{"format string", `print f"a;{x}#b"; next`, []string{
			`print:print f"a;{x}#b"`, "next:next"}},
		{"format string with a string inside the braces", `print f"x{y["a;}"]}z"; next`, []string{
			`print:print f"x{y["a;}"]}z"`, "next:next"}},
		{"nested format strings", `print f"{f"{x;}"};"; next`, []string{
			`print:print f"{f"{x;}"};"`, "next:next"}},
		{"format string escapes", `print f"\{;\}\""; next`, []string{
			`print:print f"\{;\}\""`, "next:next"}},
		{"exec literal", "print e`ls \"a;b\" 'c#d' {x}`; next", []string{
			"print:print e`ls \"a;b\" 'c#d' {x}`", "next:next"}},
		{"exec literal with a nested string in braces", "print e`echo {f(\"a;b\")}`; next", []string{
			"print:print e`echo {f(\"a;b\")}`", "next:next"}},
		{"exec literal backslash is a plain character", "print e`a\\`; next", []string{
			"print:print e`a\\`", "next:next"}},
		{"f and e inside an identifier open nothing", `print elf"a;b"; next`, []string{
			`print:print elf"a;b"`, "next:next"}},
		{"identifier ending in e before a raw string", "print some`a;b`; next", []string{
			"print:print some`a;b`", "next:next"}},

		{"semicolon in parentheses", "print f(1; 2); next", []string{
			"print:print f(1; 2)", "next:next"}},
		{"semicolon in brackets", "print xs[1; 2]; next", []string{
			"print:print xs[1; 2]", "next:next"}},
		{"semicolon in a lambda body", "print func(x) { var y = x; return y }(1); next", []string{
			"print:print func(x) { var y = x; return y }(1)", "next:next"}},
		{"nested brackets", "print f({a: [1; (2; 3)]}); next", []string{
			"print:print f({a: [1; (2; 3)]})", "next:next"}},
		{"closing bracket inside a string", `print f(")"; 1); next`, []string{
			`print:print f(")"; 1)`, "next:next"}},
		{"brackets in other commands do not matter", "break (a; next", []string{
			"ERR:break (a", "next:next"}},

		{"set protects its expression too", `set m["a;b"] = f(1; 2); next`, []string{
			`set:set m["a;b"] = f(1; 2)`, "next:next"}},
		{"watch", `watch xs[";"]; next`, []string{`watch:watch xs[";"]`, "next:next"}},
		{"display and whatis", `display "a;b"; whatis "c#d"`, []string{
			`display:display "a;b"`, `whatis:whatis "c#d"`}},
		{"abbreviated expression command", `p "a;b"; n`, []string{`print:p "a;b"`, "next:n"}},
		{"expression command with the prefix", `-print "a;b"; next`, []string{
			`print:-print "a;b"`, "next:next"}},

		{"stdin takes the rest of the line", "stdin a; b # c\nnext", []string{
			"stdin:stdin a; b # c", "next:next"}},
		{"stdin abbreviated", "std a;b\nnext", []string{"stdin:std a;b", "next:next"}},
		{"stdin after another command", "next; stdin a; next", []string{
			"next:next", "stdin:stdin a; next"}},
		{"stdin keeps trailing blanks", "stdin a  \nnext", []string{"stdin:stdin a  ", "next:next"}},
		{"stdin loses a trailing CR", "stdin a\r\nnext", []string{"stdin:stdin a", "next:next"}},
		{"a prefix of stdin is stdin", "stdi; next", []string{"stdin:stdi; next"}},
		{"a word that is not stdin splits", "stdx a; next", []string{
			"ERR:stdx a", "next:next"}},

		{"unknown commands are items", "frob; next", []string{"ERR:frob", "next:next"}},
		{"-N is not a command", "-3; next", []string{"ERR:-3", "next:next"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, brief(cmdlang.ParseScript(tc.script)))
		})
	}
}

func TestScriptExpressionsAreCarriedAsText(t *testing.T) {
	cmds := cmdlang.ParseScript(strings.Join([]string{
		`print f"x{y["a;}"]}z"; next`,
		`print func(x) { var y = x; return y }(1) # why`,
		`set cfg.a[";"] = f(1; 2) ; step`,
		`watch xs[0] # c`,
	}, "\n"))
	require.Len(t, cmds, 6)

	assert.Equal(t, printArgs(`f"x{y["a;}"]}z"`), cmds[0].Command.Args)
	assert.Equal(t, printArgs("func(x) { var y = x; return y }(1)"), cmds[2].Command.Args)
	assert.Equal(t, cmdlang.SetArgs{LValue: `cfg.a[";"]`, Expr: "f(1; 2)"}, cmds[3].Command.Args)
	assert.Equal(t, cmdlang.WatchArgs{LValue: "xs[0]"}, cmds[5].Command.Args)
}

func TestScriptPositions(t *testing.T) {
	script := strings.Join([]string{
		"# header",                  // 1
		"break count; continue",     // 2
		"  -frob arg",               // 3
		`print "unterminated`,       // 4
		"next",                      // 5
		"print (1",                  // 6
		"step 0",                    // 7
		"-step 0 ; next",            // 8
		`print "é"; next`,           // 9
		"\tnext",                    // 10
		"ne",                        // 11
		"stdin x",                   // 12
		"   ",                       // 13
		"break wc.b3:xx ; finish",   // 14
		"watch a[1; 2 ]; frob 1; q", // 15
	}, "\n")
	cmds := cmdlang.ParseScript(script)

	type pos struct {
		line, col int
		raw       string
		ignore    bool
		bad       bool
	}
	want := []pos{
		{2, 1, "break count", false, false},
		{2, 14, "continue", false, false},
		{3, 3, "-frob arg", true, true},
		{4, 1, `print "unterminated`, false, true},
		{5, 1, "next", false, false},
		{6, 1, "print (1", false, true},
		{7, 1, "step 0", false, true},
		{8, 1, "-step 0", true, true},
		{8, 11, "next", false, false},
		{9, 1, `print "é"`, false, false},
		{9, 13, "next", false, false}, // columns count bytes: é is two
		{10, 2, "next", false, false}, // after a tab
		{11, 1, "ne", false, true},
		{12, 1, "stdin x", false, false},
		{14, 1, "break wc.b3:xx", false, true},
		{14, 18, "finish", false, false},
		{15, 1, "watch a[1; 2 ]", false, false},
		{15, 17, "frob 1", false, true},
		{15, 25, "q", false, false},
	}
	require.Len(t, cmds, len(want))
	for i, w := range want {
		c := cmds[i]
		assert.Equal(t, w.line, c.Line, "command %d (%q)", i, w.raw)
		assert.Equal(t, w.col, c.Col, "command %d (%q)", i, w.raw)
		assert.Equal(t, w.raw, c.Raw, "command %d", i)
		assert.Equal(t, w.ignore, c.IgnoreFailure, "command %d (%q)", i, w.raw)
		if w.bad {
			assert.Nil(t, c.Command, "command %d (%q)", i, w.raw)
			require.Error(t, c.Err, "command %d (%q)", i, w.raw)
			var perr *cmdlang.ParseError
			require.ErrorAs(t, c.Err, &perr, "command %d", i)
			assert.Equal(t, w.line, perr.Line, "command %d", i)
			assert.Equal(t, w.col, perr.Col, "command %d", i)
		} else {
			assert.NoError(t, c.Err, "command %d (%q)", i, w.raw)
			require.NotNil(t, c.Command, "command %d (%q)", i, w.raw)
			assert.Equal(t, w.ignore, c.Command.IgnoreFailure, "command %d", i)
		}
	}
}

func TestScriptErrorCauses(t *testing.T) {
	cmds := cmdlang.ParseScript("frob\nne\nstep 0\nprint (1\n-")
	require.Len(t, cmds, 5)

	assert.ErrorIs(t, cmds[0].Err, cmdlang.ErrUnknownCommand)
	assert.ErrorIs(t, cmds[1].Err, cmdlang.ErrAmbiguousCommand)

	var syntax *cmdlang.SyntaxError
	require.ErrorAs(t, cmds[2].Err, &syntax)
	assert.Equal(t, "step", syntax.Command)
	assert.Contains(t, syntax.Msg, "count must be at least 1")

	require.ErrorAs(t, cmds[3].Err, &syntax)
	assert.Equal(t, "print", syntax.Command)
	assert.Contains(t, syntax.Msg, `unclosed "("`)

	require.ErrorAs(t, cmds[4].Err, &syntax)
	assert.Contains(t, syntax.Msg, "missing command")
	assert.True(t, cmds[4].IgnoreFailure)
}

// TestScriptErrorDoesNotSwallowLines checks that a lexical error is confined
// to its line, and to the rest of the line.
func TestScriptErrorDoesNotSwallowLines(t *testing.T) {
	cmds := cmdlang.ParseScript("print (1\nnext\nprint \"abc\nstep")
	assert.Equal(t, []string{"ERR:print (1", "next:next", `ERR:print "abc`, "step:step"}, brief(cmds))

	// On the same line, the rest of the line belongs to the failed command.
	cmds = cmdlang.ParseScript(`print "a; next`)
	assert.Equal(t, []string{`ERR:print "a; next`}, brief(cmds))

	// A literal cannot span lines, so a raw string left open is an error too.
	cmds = cmdlang.ParseScript("print `a\nnext")
	assert.Equal(t, []string{"ERR:print `a", "next:next"}, brief(cmds))
}

func TestScriptIgnoreFailureOnErrors(t *testing.T) {
	cmds := cmdlang.ParseScript("-frob; frob; -next 0; next 0")
	require.Len(t, cmds, 4)
	assert.True(t, cmds[0].IgnoreFailure)
	assert.False(t, cmds[1].IgnoreFailure)
	assert.True(t, cmds[2].IgnoreFailure)
	assert.False(t, cmds[3].IgnoreFailure)
	for _, c := range cmds {
		assert.Error(t, c.Err)
		assert.Nil(t, c.Command)
	}
}

func TestScriptKeepsCommandsBeforeAnError(t *testing.T) {
	cmds := cmdlang.ParseScript("break count\nfrob\ncontinue")
	require.Len(t, cmds, 3)
	assert.NoError(t, cmds[0].Err)
	assert.Error(t, cmds[1].Err)
	assert.NoError(t, cmds[2].Err)
}

func TestScriptCommandsMatchParseLine(t *testing.T) {
	script := strings.Join(func() []string {
		var lines []string
		for _, tc := range parseCases {
			lines = append(lines, tc.line)
		}
		return lines
	}(), "\n")

	cmds := cmdlang.ParseScript(script)
	require.Len(t, cmds, len(parseCases))
	for i, tc := range parseCases {
		require.NoError(t, cmds[i].Err, tc.line)
		assert.Equal(t, tc.name, cmds[i].Command.Name, tc.line)
		assert.Equal(t, tc.args, cmds[i].Command.Args, tc.line)
		assert.Equal(t, i+1, cmds[i].Line)
	}
}
