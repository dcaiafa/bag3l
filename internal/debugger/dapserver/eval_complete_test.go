package dapserver_test

import (
	"math"
	"testing"
	"unicode/utf16"

	"github.com/dcaiafa/bag3l/internal/debugger/dapserver/daptest"
	"github.com/dcaiafa/bag3l/internal/debugger/dapwire"
	"github.com/google/go-dap"
	"github.com/stretchr/testify/require"
)

func completionsRequest(frame int, text string, line, column int) *dap.CompletionsRequest {
	return &dap.CompletionsRequest{
		Request:   dapwire.RequestHeader("completions"),
		Arguments: dap.CompletionsArguments{FrameId: frame, Text: text, Line: line, Column: column},
	}
}

// complete asks for the completions at the end of text, which is the first line, in the
// innermost frame, the way a client that counts from 1 does: the column is one past the
// number of UTF-16 code units that come before the cursor.
func (s *evalStop) complete(t testing.TB, text string) []dap.CompletionItem {
	t.Helper()
	column := len(utf16.Encode([]rune(text))) + 1
	resp := daptest.CallAs[*dap.CompletionsResponse](s.c, completionsRequest(s.frame, text, 0, column))
	return resp.Body.Targets
}

func labelsOf(items []dap.CompletionItem) []string {
	labels := make([]string, len(items))
	for i, item := range items {
		labels[i] = item.Label
	}
	return labels
}

// completionBigProgram has a map with more keys than a response has completions.
const completionBigProgram = `
import "dbg"

func main() {
	var big = {}
	for i in range(1500) {
		big[f"k{i}"] = i
	}
	dbg.tick()
}
`

// completions offers what the text can be completed with at the cursor: the names that
// the frame can use, innermost first, the members of a value left of a dot, and the
// symbols of a package. Each item replaces the word that was typed, in the client's
// column unit, and says what it is.
func TestCompletions(t *testing.T) {
	s := startEval(t, evalProgram, "dbg.tick()")

	// Every name that the frame can use: the locals, then what the file imports, then the
	// package's globals and functions, then the imports of the package scope, then the
	// builtins. The sort text keeps that order.
	all := s.complete(t, "")
	names := labelsOf(all)
	require.Equal(t, []string{"cfg", "f", "x", "xs", "dbg", "error", "g", "bump", "cyc", "helper", "main", "slow"}, names[:12])
	require.Contains(t, names[12:], "str")
	require.Contains(t, names[12:], "print")
	require.Greater(t, len(names), 30)
	for i, item := range all {
		require.Equal(t, 1, item.Start, item.Label)
		require.Zero(t, item.Length, item.Label)
		if i > 0 {
			require.Less(t, all[i-1].SortText, item.SortText, item.Label)
		}
	}
	byLabel := func(label string) dap.CompletionItem {
		for _, item := range all {
			if item.Label == label {
				return item
			}
		}
		t.Fatalf("no completion %q", label)
		return dap.CompletionItem{}
	}
	require.Equal(t, dap.CompletionItemType("variable"), byLabel("x").Type)
	require.Equal(t, "local variable", byLabel("x").Detail)
	require.Equal(t, "global variable", byLabel("g").Detail)
	require.Equal(t, dap.CompletionItemType("function"), byLabel("helper").Type)
	require.Equal(t, dap.CompletionItemType("module"), byLabel("dbg").Type)
	require.Equal(t, "package str", byLabel("str").Detail)
	require.Equal(t, dap.CompletionItemType("function"), byLabel("print").Type)

	// What has been typed is the prefix, and is what a completion replaces: where it
	// starts, in the client's columns, and how long it is.
	items := s.complete(t, "x")
	require.Equal(t, []string{"x", "xs"}, labelsOf(items))
	require.Equal(t, 1, items[0].Start)
	require.Equal(t, 1, items[0].Length)
	require.Equal(t, []string{"helper", "hex"}, labelsOf(s.complete(t, "he")), "a function of the package, and an import")
	items = s.complete(t, "1 + hel")
	require.Equal(t, []string{"helper"}, labelsOf(items))
	require.Equal(t, 5, items[0].Start)
	require.Equal(t, 3, items[0].Length)
	require.Empty(t, s.complete(t, "nosuch"), "nothing to offer is an empty list")

	// The members of a value that a path names: the keys of a map that can follow a dot.
	items = s.complete(t, "cfg.")
	require.Equal(t, []string{"name", "net"}, labelsOf(items))
	require.Equal(t, dap.CompletionItemType("property"), items[0].Type)
	require.Equal(t, "Str", items[0].Detail)
	require.Equal(t, "Map", items[1].Detail)
	require.Equal(t, 5, items[0].Start)
	require.Zero(t, items[0].Length)
	require.Equal(t, []string{"host", "port"}, labelsOf(s.complete(t, "cfg.net.")))
	items = s.complete(t, "x + cfg.n")
	require.Equal(t, []string{"name", "net"}, labelsOf(items))
	require.Equal(t, 9, items[0].Start)
	require.Equal(t, []string{"net"}, labelsOf(s.complete(t, "cfg.ne")))
	require.Equal(t, []string{"port"}, labelsOf(s.complete(t, "cfg.net.p")))
	require.Equal(t, []string{"net"}, labelsOf(s.complete(t, "cfg. ne")), "blanks before the word")

	// The symbols of a package.
	items = s.complete(t, "dbg.")
	require.Equal(t, []string{"block", "nap", "tick"}, labelsOf(items))
	require.Equal(t, dap.CompletionItemType("function"), items[0].Type)
	require.Equal(t, []string{"to_upper"}, labelsOf(s.complete(t, "str.to_u")))
	require.Contains(t, labelsOf(s.complete(t, "list.")), "append")

	// A position that has nothing to offer: after something that is not a name, or a path
	// that names nothing, or a value that has no members.
	for _, text := range []string{"f(x).", "xs[0].", `"s".`, "1.", "1.5", "nosuch.", "x.", "xs.", "nil.", "cfg.net.port.", "cfg.nosuch."} {
		require.Empty(t, s.complete(t, text), text)
	}
	require.Equal(t, "41", s.evaluate(t, "x").Result, "completing changed nothing")

	// Without a frame, the scope is the program's.
	resp := daptest.CallAs[*dap.CompletionsResponse](s.c, completionsRequest(0, "hel", 0, 4))
	require.Equal(t, []string{"helper"}, labelsOf(resp.Body.Targets))
	resp = daptest.CallAs[*dap.CompletionsResponse](s.c, completionsRequest(0, "cfg.", 0, 5))
	require.Empty(t, resp.Body.Targets)
}

// The position and the replaced word are in the client's own unit: UTF-16 code units, from
// 1 or from 0 as the client says, in the line that it names.
func TestCompletionsColumns(t *testing.T) {
	s := startEval(t, evalProgram, "dbg.tick()")

	// A character outside the basic plane is two units before the word.
	items := s.complete(t, `"😀" + cf`)
	require.Equal(t, []string{"cfg"}, labelsOf(items))
	require.Equal(t, 8, items[0].Start)
	require.Equal(t, 2, items[0].Length)

	// The line is the one that the request says, and the column is in it; one that has none
	// is the first line, and a column past the end of the line is the end of it.
	text := "x +\nxs + cf"
	items = daptest.CallAs[*dap.CompletionsResponse](s.c, completionsRequest(s.frame, text, 2, 10)).Body.Targets
	require.Equal(t, []string{"cfg"}, labelsOf(items))
	require.Equal(t, 6, items[0].Start)
	items = daptest.CallAs[*dap.CompletionsResponse](s.c, completionsRequest(s.frame, text, 1, 99)).Body.Targets
	require.Equal(t, 4, items[0].Start, "the end of the first line has no word: all names")
	require.Zero(t, items[0].Length)
	items = daptest.CallAs[*dap.CompletionsResponse](s.c, completionsRequest(s.frame, text, 0, 4)).Body.Targets
	require.Equal(t, 4, items[0].Start, "no line is the first")
	items = daptest.CallAs[*dap.CompletionsResponse](s.c, completionsRequest(s.frame, text, 9, 11)).Body.Targets
	require.Equal(t, []string{"cfg"}, labelsOf(items), "a line past the end is the last")

	// A position that no text has is the start or the end of one, and not a failure.
	for _, at := range [][2]int{{math.MaxInt, 1}, {math.MinInt, 1}, {1, math.MaxInt}, {1, math.MinInt}, {2, -5}} {
		resp := daptest.CallAs[*dap.CompletionsResponse](s.c, completionsRequest(s.frame, text, at[0], at[1]))
		require.NotNil(t, resp.Body.Targets, "line %d, column %d", at[0], at[1])
	}
}

// A client that counts from 0 has its columns from 0, including the start of a word that
// starts the text, which go-dap would leave out of the response, and DAP would then put at
// the column of the request.
func TestCompletionsForAClientThatCountsFromZero(t *testing.T) {
	eh := startExec(t, evalProgram)
	c := eh.dial()
	daptest.CallAs[*dap.InitializeResponse](c, &dap.InitializeRequest{
		Request:   dapwire.RequestHeader("initialize"),
		Arguments: dap.InitializeRequestArguments{AdapterID: "bag3l", LinesStartAt1: false, ColumnsStartAt1: false},
	})
	c.Attach(dapwire.AttachArguments{Token: testToken})
	callSetBreakpoints(t, c, "main.b3", dap.SourceBreakpoint{Line: lineOf(t, evalProgram, "dbg.tick()") - 1})
	c.ConfigurationDone()
	daptest.ExpectEvent[*dap.StoppedEvent](c)
	frame := callStackTrace(t, c, 1, 0, 1).StackFrames[0].Id

	items := daptest.CallAs[*dap.CompletionsResponse](c, completionsRequest(frame, "cf", 0, 2)).Body.Targets
	require.Equal(t, []string{"cfg"}, labelsOf(items))
	require.Zero(t, items[0].Start)
	require.Equal(t, 2, items[0].Length)
	frames := eh.tr.ServerFrames()
	require.Contains(t, frames[len(frames)-1], `"start":0`)

	items = daptest.CallAs[*dap.CompletionsResponse](c, completionsRequest(frame, "x\ncf", 1, 2)).Body.Targets
	require.Equal(t, []string{"cfg"}, labelsOf(items))
	require.Zero(t, items[0].Start)
}

// A map that has more keys than a response has completions is cut at the number that
// the engine says.
func TestCompletionsAreBounded(t *testing.T) {
	s := startEval(t, completionBigProgram, "dbg.tick()")

	// The first thousand keys of the map, by name.
	items := s.complete(t, "big.")
	require.Len(t, items, 1000)
	require.Equal(t, []string{"k0", "k1", "k10"}, labelsOf(items[:3]))
	require.NotContains(t, labelsOf(items), "k1000")
	require.Equal(t, "Int", items[0].Detail)

	// The limit is on what matches, which is what the user has typed.
	require.Len(t, s.complete(t, "big.k14"), 111)
}
