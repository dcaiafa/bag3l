package cmdlang_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/dcaiafa/bag3l/internal/debugger/cmdlang"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// specShortForms are the short forms of spec 15, which must win even when
// they are also a prefix of other commands.
var specShortForms = map[string]string{
	"c":   "continue",
	"n":   "next",
	"s":   "step",
	"b":   "break",
	"d":   "delete",
	"f":   "frame",
	"l":   "list",
	"p":   "print",
	"r":   "restart",
	"q":   "quit",
	"bt":  "backtrace",
	"bl":  "breakpoints",
	"ni":  "nexti",
	"si":  "stepi",
	"fin": "finish",
	"cos": "coroutines",
	"co":  "coroutine",
	"dis": "disassemble",
}

func TestSpecShortFormsWin(t *testing.T) {
	for short, want := range specShortForms {
		spec, err := cmdlang.Resolve(short)
		require.NoError(t, err, short)
		assert.Equal(t, want, spec.Name, short)

		// A line that starts with it selects the command too. Whether the rest
		// of the line is valid is another matter: print needs an expression.
		_, err = cmdlang.ParseLine(short + " #")
		var ambiguous *cmdlang.AmbiguousCommandError
		assert.False(t, errors.As(err, &ambiguous), short)
		assert.NotErrorIs(t, err, cmdlang.ErrUnknownCommand, short)
	}

	// The table lists exactly these short forms, and no others.
	got := map[string]string{}
	for _, spec := range cmdlang.Commands() {
		for _, short := range spec.Short {
			got[short] = spec.Name
		}
	}
	assert.Equal(t, specShortForms, got)

	// They are the interesting case because most are prefixes of several names.
	prefixOfSeveral := 0
	for short := range specShortForms {
		n := 0
		for _, spec := range cmdlang.Commands() {
			if strings.HasPrefix(spec.Name, short) {
				n++
			}
		}
		if n > 1 {
			prefixOfSeveral++
		}
	}
	assert.GreaterOrEqual(t, prefixOfSeveral, 8)
}

func TestResolve(t *testing.T) {
	t.Run("exact names", func(t *testing.T) {
		for _, spec := range cmdlang.Commands() {
			got, err := cmdlang.Resolve(spec.Name)
			require.NoError(t, err, spec.Name)
			assert.Equal(t, spec.Name, got.Name)
		}
	})

	t.Run("exact names win over longer names", func(t *testing.T) {
		for _, name := range []string{"step", "next", "break", "coroutine", "disable"} {
			got, err := cmdlang.Resolve(name)
			require.NoError(t, err, name)
			assert.Equal(t, name, got.Name)
		}
	})

	t.Run("unambiguous prefixes", func(t *testing.T) {
		for prefix, want := range map[string]string{
			"cont": "continue", "con": "continue", "fi": "finish", "fo": "focus",
			"fr": "frame", "la": "layout", "lo": "locals", "li": "list",
			"pa": "pause", "pr": "print", "ba": "backtrace", "back": "backtrace",
			"se": "set", "sig": "signal", "sou": "source", "std": "stdin",
			"stat": "status", "stac": "stack", "disab": "disable",
			"disas": "disassemble", "disp": "display", "un": "undisplay",
			"wa": "watch", "wh": "whatis", "reg": "regs", "res": "restart", "rec": "reconnect",
			"cap": "captures", "cat": "catch", "cl": "clear", "m": "mode",
			"i": "info", "h": "help", "k": "kill", "g": "globals", "a": "args",
			"e": "enable", "en": "enable", "det": "detach", "del": "delete",
			"breakp": "breakpoints",
		} {
			got, err := cmdlang.Resolve(prefix)
			require.NoError(t, err, prefix)
			assert.Equal(t, want, got.Name, prefix)
		}
	})

	t.Run("ambiguous prefixes list sorted candidates", func(t *testing.T) {
		for prefix, want := range map[string][]string{
			"ne":    {"next", "nexti", "nexts"},
			"st":    {"stack", "status", "stdin", "step", "stepi", "steps"},
			"ste":   {"step", "stepi", "steps"},
			"sta":   {"stack", "status"},
			"de":    {"delete", "detach"},
			"di":    {"disable", "disassemble", "display"},
			"disa":  {"disable", "disassemble"},
			"cor":   {"coroutine", "coroutines"},
			"corou": {"coroutine", "coroutines"},
			"ca":    {"captures", "catch"},
			"br":    {"break", "breakpoints"},
			"bre":   {"break", "breakpoints"},
			"u":     {"undisplay", "up"},
			"w":     {"watch", "whatis"},
			"re":    {"reconnect", "regs", "restart"},
			"nex":   {"next", "nexti", "nexts"},
		} {
			spec, err := cmdlang.Resolve(prefix)
			require.Error(t, err, prefix)
			assert.Equal(t, "", spec.Name)

			var ambiguous *cmdlang.AmbiguousCommandError
			require.ErrorAs(t, err, &ambiguous, prefix)
			assert.ErrorIs(t, err, cmdlang.ErrAmbiguousCommand)
			assert.NotErrorIs(t, err, cmdlang.ErrUnknownCommand)
			assert.Equal(t, prefix, ambiguous.Name)
			assert.Equal(t, want, ambiguous.Candidates, prefix)
			assert.True(t, slices.IsSorted(ambiguous.Candidates), prefix)
			assert.Contains(t, err.Error(), strings.Join(want, ", "))
		}
	})

	t.Run("unknown commands", func(t *testing.T) {
		for _, word := range []string{"frob", "x", "Continue", "NEXT", "nextt", "continues", "", "5"} {
			_, err := cmdlang.Resolve(word)
			require.Error(t, err, word)
			var unknown *cmdlang.UnknownCommandError
			require.ErrorAs(t, err, &unknown, word)
			assert.ErrorIs(t, err, cmdlang.ErrUnknownCommand)
			assert.NotErrorIs(t, err, cmdlang.ErrAmbiguousCommand)
			assert.Equal(t, word, unknown.Name)
		}
	})

	t.Run("the two errors are distinguishable through a parse", func(t *testing.T) {
		_, err := cmdlang.ParseLine("ne 3")
		assert.ErrorIs(t, err, cmdlang.ErrAmbiguousCommand)
		assert.False(t, errors.Is(err, cmdlang.ErrUnknownCommand))
		var ambiguous *cmdlang.AmbiguousCommandError
		require.ErrorAs(t, err, &ambiguous)
		assert.Equal(t, []string{"next", "nexti", "nexts"}, ambiguous.Candidates)

		_, err = cmdlang.ParseLine("frob 3")
		assert.ErrorIs(t, err, cmdlang.ErrUnknownCommand)
		assert.False(t, errors.Is(err, cmdlang.ErrAmbiguousCommand))
		var unknown *cmdlang.UnknownCommandError
		require.ErrorAs(t, err, &unknown)
		assert.Equal(t, "frob", unknown.Name)

		// An error in help's argument is of the same two types.
		_, err = cmdlang.ParseLine("help frob")
		assert.ErrorIs(t, err, cmdlang.ErrUnknownCommand)
		_, err = cmdlang.ParseLine("help ne")
		assert.ErrorIs(t, err, cmdlang.ErrAmbiguousCommand)
	})
}

// TestResolveEveryPrefix checks, for every prefix of every command name,
// that the resolution follows the rules: exact name, then listed short form,
// then the only name with that prefix, else ambiguous.
func TestResolveEveryPrefix(t *testing.T) {
	var names []string
	for _, spec := range cmdlang.Commands() {
		names = append(names, spec.Name)
	}
	slices.Sort(names)

	seen := map[string]bool{}
	for _, name := range names {
		for n := 1; n <= len(name); n++ {
			prefix := name[:n]
			if seen[prefix] {
				continue
			}
			seen[prefix] = true

			var matches []string
			for _, other := range names {
				if strings.HasPrefix(other, prefix) {
					matches = append(matches, other)
				}
			}

			spec, err := cmdlang.Resolve(prefix)
			switch {
			case slices.Contains(names, prefix):
				require.NoError(t, err, prefix)
				assert.Equal(t, prefix, spec.Name, prefix)
			case specShortForms[prefix] != "":
				require.NoError(t, err, prefix)
				assert.Equal(t, specShortForms[prefix], spec.Name, prefix)
			case len(matches) == 1:
				require.NoError(t, err, prefix)
				assert.Equal(t, matches[0], spec.Name, prefix)
			default:
				var ambiguous *cmdlang.AmbiguousCommandError
				require.ErrorAs(t, err, &ambiguous, prefix)
				assert.Equal(t, matches, ambiguous.Candidates, prefix)
			}
		}
	}
}
