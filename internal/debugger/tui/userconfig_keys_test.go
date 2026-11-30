package tui_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/dcaiafa/bag3l/internal/debugger/client"
	"github.com/dcaiafa/bag3l/internal/debugger/config"
	"github.com/dcaiafa/bag3l/internal/debugger/tui"
	"github.com/dcaiafa/bag3l/internal/debugger/tui/tuitest"
	"github.com/stretchr/testify/require"
)

// parseUserConfig reads the text of a configuration file that is right as far as package config can tell.
func parseUserConfig(t *testing.T, text string) *config.Config {
	t.Helper()
	cfg, err := config.Parse("debugger.yaml", []byte(text))
	require.NoError(t, err)
	return cfg
}

// A key that the configuration file remaps does what the action does, in the place of the keys that the
// action had, and the help overlay, which is generated from the key map, lists the keys that are in force: the
// new ones, with the text of the file, and not the ones that the file took away.
func TestUserKeysTakeEffectAndAreInTheHelp(t *testing.T) {
	cfg := parseUserConfig(t, `
keys:
  - {group: global, action: run.continue, keys: [x, f5], help: Run on}
  - {group: global, action: help.toggle, keys: [H]}
  - {group: global, action: view.redraw, keys: []}
`)
	h := newStopped(t, tui.Config{UserConfig: cfg}, 120, 70)

	h.Key("c")
	require.Empty(t, h.Session.CallsOf("Continue"), "c is no longer a key of the action: the file says all of its keys")
	h.Key("x")
	require.Len(t, h.Session.CallsOf("Continue"), 1)
	h.Session.Stop(client.StopInfo{Reason: "breakpoint"})
	h.Settle()
	h.Key("f5")
	require.Len(t, h.Session.CallsOf("Continue"), 2, "F5 is in the file's list")

	require.Contains(t, h.Line(68), "H help", "the status bar says the key that opens the help")
	h.Key("f1")
	require.NotContains(t, h.Frame(), "Help  keys", "F1 is no longer bound")
	h.Key("H")
	frame := h.Frame()
	require.Regexp(t, `x, F5 +Run on`, frame, "the keys and the text of the entry, the letter first")
	require.Regexp(t, `n, F10 +Step over`, frame, "what the file does not say is as it was")
	require.NotContains(t, frame, "Redraw", "the keys of an action that the file took away are not listed")
	require.Contains(t, frame, "Esc, q, H close")
}

// A file that the key map would refuse is refused, and each mistake is said at its place in the file, with
// the key that is at fault: an action that does not exist, a key that is not one, and what KeyMap.Validate
// finds, which names both key sequences and says where the other one is. Every mistake is said, in the order of the
// file, and NewApp refuses the file in the same words.
func TestUserKeysThatTheKeyMapRefusesAreReportedWithTheirKey(t *testing.T) {
	tests := []struct {
		name string
		text string
		want []string // The start of each line of the message.
	}{
		{"an action that does not exist", `
keys:
  - {group: global, action: run.contnue, keys: [x]}
`, []string{`debugger.yaml:3: keys[0].action: unknown action "run.contnue" (the actions of the group global are `}},
		{"an action of another group", `
keys:
  - {group: navigation, action: run.continue, keys: [x]}
`, []string{`debugger.yaml:3: keys[0].action: the action run.continue is not in the group navigation (it is in global)`}},
		{"an argument that does not exist", `
keys:
  - {group: global, action: focus.dir, arg: sideways, keys: ["ctrl+w s"]}
`, []string{`debugger.yaml:3: keys[0]: unknown argument "sideways" of the action focus.dir (the arguments are left, down, up, right)`}},
		{"a pane where the action does not work", `
keys:
  - {group: pane, panes: [source], action: item.delete, keys: [x]}
`, []string{`debugger.yaml:3: keys[0]: the action item.delete does not work in the pane source (the panes where it does are watch, breakpoints)`}},
		{"a key that is not one", `
keys:
  - {group: global, action: run.continue, keys: [c, "ctrl+W h"]}
`, []string{`debugger.yaml:3: keys[0].keys[1]: key "ctrl+W" in the sequence "ctrl+W h": write the letter in lower case`}},
		{"a prefix", `
keys:
  - {group: global, action: view.zoom, keys: [z]}
`, []string{`debugger.yaml:3: keys[0].keys[0]: "z" (view.zoom, global) is the start of "z z" (nav.center, navigation) in the default map, so it can never fire`}},
		{"a key that hides another", `
keys:
  - {group: navigation, action: search.start, keys: ["?"]}
`, []string{`debugger.yaml:3: keys[0].keys[0]: "?" (search.start, navigation) hides "?" (help.toggle, global) in the default map, so it can never run`}},
		{"a digit", `
keys:
  - {group: global, action: focus.number, arg: 3, keys: ["3"]}
`, []string{`debugger.yaml:3: keys[0].keys[0]: "3" (focus.number, global) starts with a digit, so a count (12G, 5j) could not be typed`}},
		{"two entries that clash", `
keys:
  - {group: global, action: view.zoom, keys: [Z]}
  - {group: navigation, action: nav.top, keys: [Z Z]}
`, []string{`debugger.yaml:3: keys[0].keys[0]: "Z" (view.zoom, global) is the start of "Z Z" (nav.top, navigation) in keys[1] (line 4), so it can never fire`}},
		{"a key that was freed is free", `
keys:
  - {group: global, action: app.quit, keys: [Q]}
  - {group: global, action: run.pause, keys: [q]}
`, nil},
		{"all of them", `
keys:
  - {group: global, action: view.zoom, keys: [z]}
  - {group: global, action: run.contnue, keys: [x]}
  - {group: global, action: run.continue, keys: ["ctrl+W"]}
  - {group: global, action: focus.number, arg: 3, keys: ["3"]}
`, []string{
			`debugger.yaml:3: keys[0].keys[0]: "z" (view.zoom, global) is the start of "z z"`,
			`debugger.yaml:4: keys[1].action: unknown action "run.contnue"`,
			`debugger.yaml:5: keys[2].keys[0]: key "ctrl+W"`,
			`debugger.yaml:6: keys[3].keys[0]: "3" (focus.number, global) starts with a digit`,
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := parseUserConfig(t, tt.text)
			err := tui.CheckUserConfig(cfg)
			if tt.want == nil {
				require.NoError(t, err)
				return
			}
			require.Error(t, err)
			lines := strings.Split(err.Error(), "\n")
			require.Len(t, lines, len(tt.want), "%v", err)
			for i, want := range tt.want {
				require.True(t, strings.HasPrefix(lines[i], want), "line %d is %q, which does not start with %q", i+1, lines[i], want)
			}
			var found *config.Error
			require.True(t, errors.As(err, &found), "a *config.Error, as the mistakes of the package are: %v", err)

			_, appErr := tui.NewApp(tui.Config{
				Session:    tuitest.NewSession(),
				Executor:   tuitest.NewExecutor(),
				Subscribe:  func() tui.Subscription { return nil },
				UserConfig: cfg,
			})
			require.EqualError(t, appErr, err.Error())
		})
	}
}
