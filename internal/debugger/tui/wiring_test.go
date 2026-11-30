package tui_test

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/dcaiafa/bag3l/internal/debugger/client"
	"github.com/dcaiafa/bag3l/internal/debugger/cmds"
	"github.com/dcaiafa/bag3l/internal/debugger/tui"
	"github.com/dcaiafa/bag3l/internal/debugger/tui/tuitest"
	"github.com/stretchr/testify/require"
)

// These tests are of what the commands that run the application need of it: how a session that has
// ended is started again, what quitting asks, and the output that the session does not know of. They
// use the fake session; the real one is in real_debuggee_test.go.

// The states that a session can be in when the user looks at it, as functions of the fake session.
var (
	lostConnection = func(s *tuitest.Session) {
		s.Disconnect(fmt.Errorf("%w: the debuggee went away", client.ErrConnectionLost))
	}
	programExited  = func(s *tuitest.Session) { s.Exit(1) }
	programStopped = func(s *tuitest.Session) {}
	programRunning = func(s *tuitest.Session) { s.Run() }
)

// When the program that the debugger launched has ended, or its debuggee has gone, and when a
// connection that the debugger made is gone, the status bar says which key starts the session again
// and with which command, and the key runs the command as if it was typed. In any other state the
// bar says nothing, and the key does not run the command: it says why on the status bar.
func TestRestartKeyAndItsHint(t *testing.T) {
	tests := []struct {
		name     string
		launched bool
		state    func(s *tuitest.Session)
		hint     string // What the status bar says of the key, if it does.
		command  string // The command that the key runs, if it does.
		refusal  string // What the status bar says if the key does not run it.
	}{
		{"launched, exited", true, programExited, "R restart", "restart", ""},
		{"launched, no debuggee", true, lostConnection, "R restart", "restart", ""},
		{"launched, stopped", true, programStopped, "", "", `the program is alive: ":restart" ends it and starts it again`},
		{"launched, running", true, programRunning, "", "", `the program is alive: ":restart" ends it and starts it again`},
		{"attached, connection lost", false, lostConnection, "R reconnect", "reconnect", ""},
		{"attached, stopped", false, programStopped, "", "", "the connection to the debuggee is open"},
		{"attached, exited", false, programExited, "", "", "the program has exited: there is no debuggee to connect to"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newStopped(t, tui.Config{Launched: tt.launched}, 120, 40)
			h.Executor.On("restart", cmds.Stop{Reason: "entry"}, nil)
			h.Executor.On("reconnect", cmds.Reconnected{}, nil)
			tt.state(h.Session)
			h.Settle()
			if tt.hint == "" {
				require.NotContains(t, h.Status(), "R re")
			} else {
				require.True(t, strings.HasSuffix(h.Status(), tt.hint), "%q has no %q at its right", h.Status(), tt.hint)
			}

			h.Key("R")
			if tt.command != "" {
				require.Equal(t, []tuitest.Executed{{Name: tt.command, Raw: tt.command}}, h.Executor.Executed())
				return
			}
			require.Empty(t, h.Executor.Executed())
			require.Contains(t, h.Status(), tt.refusal)
		})
	}
}

// The hint names the key that the key map has for the action, and says nothing if no key has it.
func TestRestartHintFollowsTheKeyMap(t *testing.T) {
	remap := func(keys ...string) *tui.KeyMap {
		bindings := tui.DefaultBindings()
		for i := range bindings {
			if bindings[i].Action == tui.ActRestart {
				bindings[i].Keys = keys
			}
		}
		km, err := tui.NewKeyMap(bindings)
		require.NoError(t, err)
		return km
	}
	h := newStopped(t, tui.Config{Launched: true, KeyMap: remap("x", "f6")}, 120, 40)
	h.Session.Exit(0)
	h.Settle()
	require.True(t, strings.HasSuffix(h.Status(), "x restart"), h.Status())

	var without []tui.Binding
	for _, b := range tui.DefaultBindings() {
		if b.Action != tui.ActRestart {
			without = append(without, b)
		}
	}
	km, err := tui.NewKeyMap(without)
	require.NoError(t, err)
	h = newStopped(t, tui.Config{Launched: true, KeyMap: km}, 120, 40)
	h.Session.Exit(0)
	h.Settle()
	require.NotContains(t, h.Status(), "restart")
}

// The key is Normal state's: at the console prompt it is a letter that is typed, and the hint is not
// on the bar, where the line is.
func TestRestartKeyIsTypedAtThePrompt(t *testing.T) {
	h := newStopped(t, tui.Config{Launched: true}, 120, 40)
	h.Session.Exit(0)
	h.Settle()
	h.Key(":")
	require.NotContains(t, h.Status(), "R restart")
	h.Type("R")
	require.Empty(t, h.Executor.Executed())
	require.Contains(t, h.Frame(), "(b3db) R")
}

// The quit key asks what quitting does here: a program that the debugger launched is ended, and one that
// it attached to is left running, and the one that is stopped is let go, which is the question that the
// executor would ask, so that there is one. The answer yes runs quit as confirmed.
func TestQuitQuestion(t *testing.T) {
	tests := []struct {
		name     string
		launched bool
		state    func(s *tuitest.Session)
		question string
	}{
		{"launched, stopped", true, programStopped, "Quit the debugger and end the program?"},
		{"launched, running", true, programRunning, "Quit the debugger and end the program?"},
		{"launched, exited", true, programExited, "Quit the debugger?"},
		{"attached, stopped", false, programStopped, "The program is stopped, and quitting lets it run. Quit anyway?"},
		{"attached, running", false, programRunning, "Quit the debugger? The program keeps running."},
		{"attached, exited", false, programExited, "Quit the debugger?"},
		{"attached, connection lost", false, lostConnection, "Quit the debugger?"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newStopped(t, tui.Config{Launched: tt.launched}, 120, 40)
			h.Executor.On("quit", cmds.Quit{Killed: tt.launched, Detached: !tt.launched}, nil)
			tt.state(h.Session)
			h.Settle()

			h.Key("q")
			require.Equal(t, tt.question+" (y/n)", h.Status())
			require.Empty(t, h.Executor.Executed(), "nothing is run before the answer")

			h.Key("n")
			require.Empty(t, h.Executor.Executed())
			require.False(t, h.Quit)

			h.Key("q", "y")
			require.Equal(t, []tuitest.Executed{{Name: "quit", Raw: "quit", Confirmed: true}}, h.Executor.Executed())
			require.True(t, h.Quit)
			require.Equal(t, cmds.Quit{Killed: tt.launched, Detached: !tt.launched}, h.App.QuitResult())
		})
	}
}

// Output that did not come through the session is for the Output pane as the output that the session
// forwards is: the owner of the program sends it as a NotificationMsg. It does not make the root wait
// for the subscription again, since it took nothing from it, and each wait would take notifications
// out of order; the bridge's messages do.
func TestNotificationFromOutsideDoesNotListenAgain(t *testing.T) {
	sess := tuitest.NewSession()
	app, err := tui.NewApp(tui.Config{
		Session: sess, Executor: tuitest.NewExecutor(), Subscribe: sess.Subscribe, Launched: true,
		Panes: withTitlePanes(nil),
	})
	require.NoError(t, err)
	app.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	listen := app.Init() // The command that waits for the next notification.
	require.NotNil(t, listen)

	_, again := app.Update(tui.NotificationMsg{Notifications: []client.Notification{client.Output{Category: "stdout", Text: "from the pipe\n"}}})
	require.Nil(t, again, "nothing to wait for again")

	sess.Run()
	msg := listen()
	require.IsType(t, tui.NotificationMsg{}, msg)
	_, again = app.Update(msg)
	require.NotNil(t, again, "the bridge's message makes the root wait again")
}

// The output of a program that the debugger launched, which comes on the pipes of the process, is
// in the Output pane, with its stream: stderr is marked.
func TestOutputFromOutsideReachesTheOutputPane(t *testing.T) {
	r := newOutputRig(t, tui.Config{Launched: true}, 120, 40)
	r.focusOutput(t, 120, 40, true)
	r.Send(tui.NotificationMsg{Notifications: []client.Notification{
		client.Output{Category: "stdout", Text: "hello\n"},
		client.Output{Category: "stderr", Text: "boom\n"},
	}})
	lines := outputLines(r, outputArea(t, true))
	require.Contains(t, lines, "  hello")
	require.Contains(t, lines, "! boom")
}
