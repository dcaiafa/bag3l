package tui_test

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/dcaiafa/bag3l/internal/debugger/client"
	"github.com/dcaiafa/bag3l/internal/debugger/cmds"
	"github.com/dcaiafa/bag3l/internal/debugger/tui"
	"github.com/dcaiafa/bag3l/internal/debugger/tui/tuitest"
	"github.com/google/go-dap"
	"github.com/stretchr/testify/require"
)

// recorder is a pane that tests the root model: it keeps what the root gives it, and does what the
// test says with it.
type recorder struct {
	id      tui.PaneID
	env     *tui.Env
	w, h    int
	focused bool
	msgs    []tea.Msg
	actions []tui.Action
	handle  func(a tui.Action) (bool, tea.Cmd)
	update  func(msg tea.Msg) tea.Cmd
}

func (r *recorder) ID() tui.PaneID    { return r.id }
func (r *recorder) Title() string     { return string(r.id) }
func (r *recorder) SetSize(w, h int)  { r.w, r.h = w, h }
func (r *recorder) SetFocused(f bool) { r.focused = f }
func (r *recorder) View() string      { return string(r.id) }

func (r *recorder) Handle(a tui.Action) (bool, tea.Cmd) {
	r.actions = append(r.actions, a)
	if r.handle == nil {
		return false, nil
	}
	return r.handle(a)
}

func (r *recorder) Update(msg tea.Msg) tea.Cmd {
	r.msgs = append(r.msgs, msg)
	if r.update == nil {
		return nil
	}
	return r.update(msg)
}

// count returns how many of the messages that the pane got are of the type of m.
func (r *recorder) count(m tea.Msg) int {
	n := 0
	for _, got := range r.msgs {
		if reflect.TypeOf(got) == reflect.TypeOf(m) {
			n++
		}
	}
	return n
}

// record returns the factory of a pane that is a recorder, and the recorder.
func record(id tui.PaneID) (tui.PaneFactory, *recorder) {
	r := &recorder{id: id}
	return func(env *tui.Env) tui.Pane { r.env = env; return r }, r
}

// withTitlePanes returns the panes of a test of the root model: the ones that it gives, and for the
// others panes that draw their title, so that what the tests see does not change when a pane is
// written.
func withTitlePanes(panes map[tui.PaneID]tui.PaneFactory) map[tui.PaneID]tui.PaneFactory {
	all := tuitest.TitlePanes()
	for id, factory := range panes {
		all[id] = factory
	}
	return all
}

// The frame that the tests share: a program stopped at line 12 of wc.b3, in the coroutine main,
// with the frames that the stack of the spec shows.
func stack() []dap.StackFrame {
	wc := &dap.Source{Name: "wc.b3", Path: "examples/wc.b3"}
	return []dap.StackFrame{
		{Id: 1, Name: "count", Line: 12, Source: wc},
		{Id: 2, Name: "<lambda>", Line: 21, Source: wc},
		{Id: 3, Name: "map", PresentationHint: "subtle"},
		{Id: 4, Name: "main", Line: 21, Source: wc},
	}
}

// newStopped makes a harness for a program that is stopped after a step.
func newStopped(tb testing.TB, cfg tui.Config, w, h int) *tuitest.Harness {
	tb.Helper()
	cfg.Addr = "127.0.0.1:4711"
	cfg.Panes = withTitlePanes(cfg.Panes)
	hn := tuitest.New(tb, cfg, w, h)
	hn.Session.SetCoroutines(client.Coroutine{ID: 1, Name: "main"})
	hn.Session.SetStack(stack()...)
	hn.Session.Stop(client.StopInfo{Reason: "step"})
	hn.Settle()
	return hn
}

// The default layout at the three sizes of the plan, and the il layout, as plain text.
func TestFrames(t *testing.T) {
	for _, size := range [][2]int{{120, 40}, {80, 24}, {70, 18}} {
		t.Run(fmt.Sprintf("default_%dx%d", size[0], size[1]), func(t *testing.T) {
			tuitest.RequireGolden(t, newStopped(t, tui.Config{}, size[0], size[1]).Frame())
		})
	}
	t.Run("il_120x40", func(t *testing.T) {
		h := newStopped(t, tui.Config{}, 120, 40)
		h.Key("m") // IL mode shows the il layout.
		tuitest.RequireGolden(t, h.Frame())
	})
	t.Run("too_small", func(t *testing.T) {
		tuitest.RequireGolden(t, newStopped(t, tui.Config{}, 29, 7).Frame())
	})
}

// Tab and Shift-Tab walk the panes in reading order, the tabs behind included, and bring the tab
// to the front; Ctrl-w and a direction goes to the neighbor; Ctrl-w and a number to the pane that
// has it; Ctrl-w z zooms a pane, with the numbers staying, and moving the focus out of the zoomed
// slot leaves the zoom.
func TestFocus(t *testing.T) {
	h := newStopped(t, tui.Config{}, 120, 40)
	require.Equal(t, tui.PaneSource, h.App.Focus())

	h.Key("tab")
	require.Equal(t, tui.PaneVariables, h.App.Focus())
	h.Key("tab", "tab")
	require.Equal(t, tui.PaneStack, h.App.Focus())
	h.Key("tab")
	require.Equal(t, tui.PaneCoroutines, h.App.Focus())
	require.Equal(t, tui.PaneCoroutines, h.App.Front(tui.PaneStack), "the tab comes to the front")
	h.Key("shift+tab", "shift+tab", "shift+tab", "shift+tab")
	require.Equal(t, tui.PaneSource, h.App.Focus())
	h.Key("shift+tab")
	require.Equal(t, tui.PaneOutput, h.App.Focus(), "it wraps around")

	h.Key("ctrl+w", "k") // From the console slot: the left-most slot above it.
	require.Equal(t, tui.PaneSource, h.App.Focus())
	require.Contains(t, h.Frame(), "┌ 1 Source")
	h.Key("ctrl+w", "l")
	require.Equal(t, tui.PaneVariables, h.App.Focus())
	h.Key("ctrl+w", "j")
	require.Equal(t, tui.PaneWatch, h.App.Focus())
	h.Key("ctrl+w", "j")
	require.Equal(t, tui.PaneStack, h.App.Focus())
	h.Key("ctrl+w", "h")
	require.Equal(t, tui.PaneSource, h.App.Focus())
	h.Key("ctrl+w", "h")
	require.Equal(t, tui.PaneSource, h.App.Focus(), "nothing is to the left")
	require.Contains(t, h.Status(), "no pane in that direction")

	h.Key("ctrl+w", "3")
	require.Equal(t, tui.PaneWatch, h.App.Focus())
	h.Key("ctrl+w", "6")
	require.Equal(t, tui.PaneBreakpoints, h.App.Focus())
	require.Equal(t, tui.PaneBreakpoints, h.App.Front(tui.PaneStack))
	h.Key("ctrl+w", "3", "ctrl+w", "j")
	require.Equal(t, tui.PaneBreakpoints, h.App.Focus(), "the direction goes to the tab that is in front")
	h.Key("ctrl+w", "9")
	require.Equal(t, tui.PaneBreakpoints, h.App.Focus(), "there is no pane 9")
	require.Contains(t, h.Status(), "no pane 9")
	h.Key("ctrl+w")
	require.Contains(t, h.Status(), "^W", "the keys typed so far are shown")
	h.Key("esc")
	require.NotContains(t, h.Status(), "^W")

	// Zoom: the slot of the focused pane fills the screen but for the status bar.
	h.Key("ctrl+w", "2")
	h.Key("ctrl+w", "z")
	zoomed, ok := h.App.Zoomed()
	require.True(t, ok)
	require.Equal(t, tui.PaneVariables, zoomed)
	require.Contains(t, h.Frame(), "┌ 2 Variables")
	require.NotContains(t, h.Frame(), "Source", "the other panes are not drawn")
	h.Key("ctrl+w", "z")
	_, ok = h.App.Zoomed()
	require.False(t, ok)
	require.Contains(t, h.Frame(), "┌ 1 Source")

	h.Key("ctrl+w", "4", "ctrl+w", "z", "tab") // Stack and Coroutines are the tabs of one slot.
	_, ok = h.App.Zoomed()
	require.True(t, ok, "a pane of the zoomed slot keeps the zoom")
	require.Equal(t, tui.PaneCoroutines, h.App.Focus())
	require.Contains(t, h.Frame(), "5 Coroutines", "the numbers stay while zoomed")
	h.Key("ctrl+w", "7")
	_, ok = h.App.Zoomed()
	require.False(t, ok, "the focus went to a pane that is not in the slot")
	require.Equal(t, tui.PaneConsole, h.App.Focus())

	// A terminal that is too narrow for a pane leaves it out: the focus is on one that is shown.
	h.Key("ctrl+w", "2")
	h.Resize(70, 18)
	require.Equal(t, tui.PaneSource, h.App.Focus())
}

// The input states: Normal, Command (the console line, which stays after Enter, repeats the last
// stepping command on an empty line, and is left with Esc) and the one-shot prompt that a pane asks
// for, which ends with Enter or Esc. The real cursor is on the line in the last two and hidden in
// the first.
func TestInputStates(t *testing.T) {
	makeSource, source := record(tui.PaneSource)
	makeConsole, console := record(tui.PaneConsole)
	var submitted []string
	source.handle = func(a tui.Action) (bool, tea.Cmd) {
		if a.ID != tui.ActSearch {
			return false, nil
		}
		return true, source.env.Prompt("/", "", func(text string) tea.Cmd {
			submitted = append(submitted, text)
			return nil
		})
	}
	h := newStopped(t, tui.Config{Panes: map[tui.PaneID]tui.PaneFactory{tui.PaneSource: makeSource, tui.PaneConsole: makeConsole}}, 120, 40)
	h.Executor.On("next", cmds.Stop{Reason: "step"}, nil)
	h.Executor.On("print", cmds.Printed{}, nil)

	lineOf := func(text string) int {
		for y, line := range strings.Split(h.Frame(), "\n") {
			if strings.Contains(line, text) {
				return y
			}
		}
		return -1
	}
	_, _, shown := h.Cursor()
	require.Equal(t, tui.InputNormal, h.App.Input())
	require.False(t, shown, "the cursor is hidden in the Normal state")
	require.True(t, source.focused)
	h.Key("ctrl+w", "8", "ctrl+w", "1") // Output is in front of the console, and the focus is back on Source.
	require.Equal(t, tui.PaneOutput, h.App.Front(tui.PaneConsole))

	// Command.
	h.Key(":")
	require.Equal(t, tui.InputCommand, h.App.Input())
	require.Equal(t, tui.PaneConsole, h.App.Front(tui.PaneConsole), "the console comes to the front")
	require.True(t, console.focused, "the console has the focus in the Command state")
	require.False(t, source.focused)
	h.Type("next")
	x, y, shown := h.Cursor()
	line := lineOf("(b3db) next")
	require.True(t, shown)
	require.Equal(t, line, y, "the cursor is on the console line")
	text := h.Line(line)
	end := strings.Index(text, "(b3db) next") + len("(b3db) next")
	require.Equal(t, utf8.RuneCountInString(text[:end]), x, "and after the text")
	h.Key("enter")
	require.Equal(t, tui.InputCommand, h.App.Input(), "Command stays after Enter")
	require.Equal(t, []tuitest.Executed{{Name: "next", Raw: "next"}}, h.Executor.Executed())
	require.Contains(t, h.Line(line), "(b3db) ", "the line is empty again")
	require.NotContains(t, h.Line(line), "next")
	require.Contains(t, console.msgs, tui.CommandMsg{Line: "next", Typed: true})
	require.Contains(t, console.msgs, tui.CommandResultMsg{Line: "next", Result: cmds.Stop{Reason: "step"}}, "the answer reaches the panes, which show the stop from its notification, once")
	h.Key("enter")
	require.Len(t, h.Executor.Executed(), 2, "an empty line repeats the last stepping command")
	require.Equal(t, "next", h.Executor.Executed()[1].Name)
	h.Type("print n")
	h.Key("enter", "enter")
	require.Equal(t, "next", h.Executor.Executed()[len(h.Executor.Executed())-1].Name, "print is not repeated")
	h.Key("f10") // The function keys keep their meaning.
	require.Len(t, h.Session.CallsOf("Next"), 1)
	h.Key("esc")
	require.Equal(t, tui.InputNormal, h.App.Input())
	_, _, shown = h.Cursor()
	require.False(t, shown)
	require.False(t, console.focused)
	require.True(t, source.focused)

	// layout and focus are the root model's, not the executor's.
	h.Key(":")
	h.Type("layout il")
	h.Key("enter")
	require.Equal(t, tui.LayoutIL, h.App.LayoutName())
	h.Type("focus IL Stack")
	h.Key("enter")
	require.Equal(t, tui.PaneILStack, h.App.Focus())
	h.Type("layout nope")
	h.Key("enter")
	require.Equal(t, tui.LayoutIL, h.App.LayoutName())
	last, ok := console.msgs[len(console.msgs)-1].(tui.CommandResultMsg)
	require.True(t, ok)
	require.ErrorContains(t, last.Err, `unknown layout "nope"`)
	for _, e := range h.Executor.Executed() {
		require.NotContains(t, []string{"layout", "focus"}, e.Name)
	}
	h.Key("esc")
	h.Key("ctrl+w", "1")

	// A one-shot prompt.
	h.Key("/")
	require.Equal(t, tui.InputPrompt, h.App.Input())
	require.Equal(t, tui.PaneSource, h.App.Focus(), "the pane that asked keeps the focus")
	h.Type("abc")
	require.Contains(t, h.Frame(), "│ /abc")
	_, _, shown = h.Cursor()
	require.True(t, shown)
	h.Key("enter")
	require.Equal(t, tui.InputNormal, h.App.Input())
	require.Equal(t, []string{"abc"}, submitted)
	h.Key("/")
	h.Type("x")
	h.Key("esc")
	require.Equal(t, tui.InputNormal, h.App.Input())
	require.Equal(t, []string{"abc"}, submitted, "Esc does not submit")
	_, _, shown = h.Cursor()
	require.False(t, shown)

	// A prompt needs the console on the screen: it leaves the zoom.
	h.Key("ctrl+w", "z")
	h.Key("/")
	_, zoomed := h.App.Zoomed()
	require.False(t, zoomed)
	require.Equal(t, tui.InputPrompt, h.App.Input())
}

// The status bar says the run state and the reason of a stop, and where.
func TestStatusBar(t *testing.T) {
	const tail = " │ main │ wc.b3:12 │ source │ 127.0.0.1:4711"
	stopped := func(info client.StopInfo) func(s *tuitest.Session) {
		return func(s *tuitest.Session) { s.Stop(info) }
	}
	tests := []struct {
		name string
		set  func(s *tuitest.Session)
		want string
	}{
		{"running", func(s *tuitest.Session) { s.Run() }, "RUNNING │ source │ 127.0.0.1:4711"},
		{"entry", stopped(client.StopInfo{Reason: "entry"}), "STOPPED entry" + tail},
		{"step", stopped(client.StopInfo{Reason: "step"}), "STOPPED step" + tail},
		{"pause", stopped(client.StopInfo{Reason: "pause"}), "STOPPED pause" + tail},
		{"breakpoint", stopped(client.StopInfo{Reason: "breakpoint", Breakpoints: []int{2}}), "STOPPED breakpoint 2" + tail},
		{"two breakpoints", stopped(client.StopInfo{Reason: "breakpoint", Breakpoints: []int{1, 3}}), "STOPPED breakpoint 1, 3" + tail},
		{"function breakpoint", stopped(client.StopInfo{Reason: "function breakpoint", Breakpoints: []int{4}}), "STOPPED function breakpoint 4" + tail},
		{"instruction breakpoint", stopped(client.StopInfo{Reason: "instruction breakpoint", Breakpoints: []int{5}}), "STOPPED instruction breakpoint 5" + tail},
		{"runtime error", stopped(client.StopInfo{
			Reason: "exception", Description: "runtime error", Text: "divide by zero",
			Exception: &client.ExceptionInfo{Filter: "runtime", Message: "divide by zero"},
		}), "STOPPED runtime error: divide by zero" + tail},
		{"uncaught error", stopped(client.StopInfo{
			Reason: "exception", Description: "uncaught error",
			Exception: &client.ExceptionInfo{Filter: "uncaught", Message: "boom"},
		}), "STOPPED uncaught error: boom" + tail},
		{"watchpoint", stopped(client.StopInfo{
			Reason: "data breakpoint", Breakpoints: []int{3},
			Changes: []client.DataChange{{Breakpoint: 3, Expr: "n", Old: client.DataValue{Value: "0"}, New: client.DataValue{Value: "4"}}},
		}), "STOPPED watch 3: n 0 → 4" + tail},
		{"text of the debuggee", stopped(client.StopInfo{Reason: "exception", Description: "error", Text: "a\x1b[31mb\nc"}), "STOPPED error: abc" + tail},
		{"exited", func(s *tuitest.Session) { s.Exit(1) }, "EXITED 1 │ source │ 127.0.0.1:4711"},
		{"connection lost", func(s *tuitest.Session) {
			s.Disconnect(fmt.Errorf("%w: the debuggee went away", client.ErrConnectionLost))
		}, "DISCONNECTED │ source │ connection lost"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newStopped(t, tui.Config{}, 120, 40)
			tt.set(h.Session)
			h.Settle()
			// A lost connection has the hint of the key that connects again (restart_test.go).
			require.Equal(t, tt.want, strings.TrimSpace(strings.TrimSuffix(h.Status(), "R reconnect")))
		})
	}

	// The mode, a native frame, and the keys typed so far.
	h := newStopped(t, tui.Config{}, 120, 40)
	h.Key("m")
	require.Equal(t, "STOPPED step │ main │ wc.b3:12 │ il │ 127.0.0.1:4711", h.Status())
	h.Key("m", "K", "K")
	require.Equal(t, "STOPPED step │ main │ <native> │ source │ 127.0.0.1:4711", h.Status(), "the frame above the lambda is the native map")
	h.Key("1", "2")
	require.True(t, strings.HasSuffix(h.Status(), " 12"), h.Status())
	h.Key("g")
	require.True(t, strings.HasSuffix(h.Status(), " 12g"), h.Status())
	h.Key("esc")
	require.NotContains(t, h.Status(), "12g")
}

// An answer to a request that is made about a stop is dropped if the program ran meanwhile, and the
// count of requests that the interface waits for goes back to zero; one that is made after is
// delivered.
func TestStaleResponseIsDropped(t *testing.T) {
	makeVariables, variables := record(tui.PaneVariables)
	variables.update = func(msg tea.Msg) tea.Cmd {
		_, ok := msg.(client.Stopped)
		if !ok {
			return nil
		}
		// What a pane does at a stop: ask for what it shows, which takes a while.
		return variables.env.Async(tui.PaneVariables, "text", func(ctx context.Context) (any, error) {
			return variables.env.Session().SourceText(ctx, dap.Source{Path: "examples/wc.b3"})
		})
	}
	h := tuitest.New(t, tui.Config{Panes: withTitlePanes(map[tui.PaneID]tui.PaneFactory{tui.PaneVariables: makeVariables})}, 120, 40)
	h.Session.SetSource("examples/wc.b3", "var n = 0\n")
	h.Session.SetStack(stack()...)
	gate := h.Session.Gate("SourceText")
	h.AllowInFlight = true

	h.Session.Stop(client.StopInfo{Reason: "breakpoint", Breakpoints: []int{1}})
	h.Settle()
	require.EqualValues(t, 1, h.App.Outstanding(), "the request is in flight")

	h.Key("n") // The program runs, and the answer is about a stop that is gone.
	h.Release(gate)
	require.Zero(t, h.App.Outstanding())
	require.EqualValues(t, 1, h.App.StaleDropped())
	require.Zero(t, variables.count(tui.ResponseMsg{}), "the pane never saw the answer")

	h.Session.Stop(client.StopInfo{Reason: "step"}) // The gate is open: this answer is good.
	h.Settle()
	require.Zero(t, h.App.Outstanding())
	require.EqualValues(t, 1, h.App.StaleDropped())
	var got []tui.ResponseMsg
	for _, m := range variables.msgs {
		r, ok := m.(tui.ResponseMsg)
		if ok {
			got = append(got, r)
		}
	}
	require.Len(t, got, 1)
	require.Equal(t, "text", got[0].Tag)
	require.Equal(t, "var n = 0\n", got[0].Value)
	require.NoError(t, got[0].Err)
}

// The keys that step ask the session for a line in source mode, and for an instruction in IL mode,
// and do nothing while the program runs.
func TestStepKeysUseTheGranularityOfTheMode(t *testing.T) {
	h := newStopped(t, tui.Config{}, 120, 40)
	steps := func() []string {
		var got []string
		for _, c := range h.Session.Calls() {
			switch c.Op {
			case "Next", "StepIn":
				got = append(got, fmt.Sprintf("%s(%v)", c.Op, c.Args[0]))
			default:
				got = append(got, c.Op)
			}
		}
		return got
	}
	press := func(key string) {
		h.Key(key)
		h.Session.SetStack(stack()...)
		h.Session.Stop(client.StopInfo{Reason: "step"})
		h.Settle()
	}

	press("n")
	press("f11")
	press("o")
	press("c")
	require.Equal(t, []string{"Next(line)", "StepIn(line)", "StepOut", "Continue"}, steps())

	h.Key("m")
	require.Equal(t, client.ModeIL, h.Session.Mode())
	require.Equal(t, tui.LayoutIL, h.App.LayoutName(), "the layout follows the mode")
	press("n")
	press("s")
	press("f10")
	require.Equal(t, []string{
		"Next(line)", "StepIn(line)", "StepOut", "Continue", "SetMode",
		"Next(instruction)", "StepIn(instruction)", "Next(instruction)",
	}, steps())
	h.Key("m")
	require.Equal(t, tui.LayoutDefault, h.App.LayoutName())

	// While the program runs a step is refused, and the status bar says why.
	h.Key("n") // The program runs now.
	calls := len(h.Session.Calls())
	h.Key("n")
	require.Len(t, h.Session.Calls(), calls, "no call while the program runs")
	require.Contains(t, h.Status(), "the program is running")
}

// A subscription that the session drops because the program did not keep up is made again, and the
// panes read the state from the session, which has changed in ways that no notification told: the
// layout follows the mode that it has now, and the status bar says where the program is.
func TestLaggedSubscriptionIsRebuilt(t *testing.T) {
	sess := tuitest.NewSession()
	sess.SetNotificationBuffer(2)
	sess.SetCoroutines(client.Coroutine{ID: 1, Name: "main"})
	sess.SetStack(stack()...)
	makeVariables, variables := record(tui.PaneVariables)
	app, err := tui.NewApp(tui.Config{
		Session: sess, Executor: tuitest.NewExecutor(), Subscribe: sess.Subscribe, Addr: "127.0.0.1:4711",
		Panes: withTitlePanes(map[tui.PaneID]tui.PaneFactory{tui.PaneVariables: makeVariables}),
	})
	require.NoError(t, err)
	app.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	listen := app.Init() // The command that waits for the next notification.
	require.Equal(t, 1, sess.Subscribes())
	require.Equal(t, 1, variables.count(tui.ResyncMsg{}), "the panes read the state at the start")

	// A stop makes three notifications, and the buffer holds two: the subscription is dropped, with
	// the third lost; and the mode changes after it, with nobody to tell.
	sess.Stop(client.StopInfo{Reason: "breakpoint", Breakpoints: []int{2}})
	sess.SetMode(client.ModeIL)
	msg := listen()
	batch, ok := msg.(tui.NotificationMsg)
	require.True(t, ok)
	require.Len(t, batch.Notifications, 2, "what the buffer held came in one message")
	_, listen = app.Update(msg)
	require.Equal(t, tui.LayoutDefault, app.LayoutName(), "the app was not told")
	require.Zero(t, variables.count(client.Stopped{}), "and it did not get the stop")

	msg = listen()
	ended, ok := msg.(tui.SubscriptionEndedMsg)
	require.True(t, ok)
	require.ErrorIs(t, ended.Err, client.ErrLagged)
	_, listen = app.Update(msg)
	require.Equal(t, 2, sess.Subscribes(), "it subscribed again")
	require.Equal(t, 2, variables.count(tui.ResyncMsg{}), "and has the panes read the state again")
	require.Equal(t, tui.LayoutIL, app.LayoutName(), "the state is the session's")
	require.Contains(t, ansi.Strip(app.View().Content), "STOPPED breakpoint 2 │ main │ wc.b3:12 │ il")

	// The new subscription is heard.
	sess.Run()
	msg = listen()
	require.IsType(t, tui.NotificationMsg{}, msg)
	app.Update(msg)
	require.Contains(t, ansi.Strip(app.View().Content), "RUNNING │ il")
}
