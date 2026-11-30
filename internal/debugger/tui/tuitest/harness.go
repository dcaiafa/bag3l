package tuitest

import (
	"go/ast"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/dcaiafa/bag3l/internal/debugger/tui"
	"github.com/stretchr/testify/require"
)

// guard is how long the harness waits for a command before it fails the test, which is a command
// that waits for what the test does not provide: a gate that is not opened, a timer. It is the one
// clock of the harness, and in a synctest bubble it is a fake one.
const guard = 5 * time.Second

// Harness runs an application on the goroutine of the test, with no terminal and no program: it
// plays the part of the Bubble Tea runtime. A message that it sends is handled, and the commands
// that come of it are run, and the messages that they return are handled in their turn, until none
// is left; and the notifications of the fake session are delivered in the same way. Nothing
// is waited for with a sleep: a command either returns, or waits at a Gate that the test opened
// itself, and the harness does not wait for it (see Release). The result is the same on every run.
//
// It knows the messages that the runtime makes of the commands of Bubble Tea: tea.Batch (the commands
// run), tea.Sequence (they run in order, each to its end, and the application has the message of one
// before the next starts), tea.Quit (Quit is set), tea.ClearScreen (there is no terminal to clear)
// and tea.SetClipboard (Clipboard has the text). A command that returns any other message of the
// runtime (tea.RequestWindowSize, tea.Println, tea.Exec and the like) fails the test: the harness
// has no terminal to do what it asks, and the application must not be given a message that only the
// runtime handles. A test of that, if there ever is one, uses Program.
//
// A harness is for one test, on the goroutine of the test.
type Harness struct {
	TB testing.TB

	// App is the application that is driven.
	App *tui.App

	// Session and Executor are the fakes that it is made on, or nil when the config that made it
	// had a session or an executor of another kind.
	Session  *Session
	Executor *Executor

	// AllowInFlight lets a step end with requests still in flight (App.Outstanding is not zero),
	// which is a test of a stale response, and which fails the test otherwise: a request that is
	// left is an answer that the test did not see.
	AllowInFlight bool

	// Quit is set when a command ended the program (tea.Quit).
	Quit bool

	// Clipboard is the text that commands asked the terminal to copy (tea.SetClipboard, which is
	// how a pane copies a value), in the order that they asked.
	Clipboard []string

	w, h     int
	inflight []flight // Commands that wait at a gate.
}

// flight is a command that waits at a gate: when it ends, its message arrives on done.
type flight struct {
	done chan tea.Msg
	gate *Gate
}

// New makes an application for the config, on fakes that it makes if the config has no session or
// no executor, starts it, sends it the size of the terminal, and runs what that starts. The
// application listens to no subscription: the harness delivers the notifications of the fake session
// itself (unless the config has its own Subscribe).
func New(tb testing.TB, cfg tui.Config, w, h int) *Harness {
	tb.Helper()
	hn := Prepare(tb, cfg, w, h)
	hn.Start()
	return hn
}

// Prepare makes the application as New does, and does not start it: the application has subscribed to
// the session (NewApp), and has not been given the size of the terminal or been asked to read the
// session (Init). It is for a test of what comes between the two, which is what a launched program
// does: it is started, and stops at its entry, after the application is made and before the program
// runs it. Call Start to go on.
func Prepare(tb testing.TB, cfg tui.Config, w, h int) *Harness {
	tb.Helper()
	hn := &Harness{TB: tb, w: w, h: h}
	if cfg.Session == nil {
		cfg.Session = NewSession()
	}
	if cfg.Executor == nil {
		cfg.Executor = NewExecutor()
	}
	hn.Session, _ = cfg.Session.(*Session)
	hn.Executor, _ = cfg.Executor.(*Executor)
	if cfg.Subscribe == nil && hn.Session != nil {
		cfg.Subscribe = hn.Session.SubscribeManual
	}
	app, err := tui.NewApp(cfg)
	require.NoError(tb, err)
	hn.App = app
	return hn
}

// Start starts an application that Prepare made: it runs what Init returns (the panes read the
// session, and the notifications that it made since are delivered after), and sends the size of the
// terminal.
func (h *Harness) Start() {
	h.TB.Helper()
	h.Run(h.App.Init())
	h.Send(tea.WindowSizeMsg{Width: h.w, Height: h.h})
}

// Send handles a message, and everything that follows from it, and fails the test if a request
// is left in flight (see AllowInFlight).
func (h *Harness) Send(msg tea.Msg) {
	h.TB.Helper()
	_, cmd := h.App.Update(msg)
	h.Run(cmd)
	n := h.App.Outstanding()
	if n > int64(len(h.inflight)) {
		h.TB.Fatalf("%d requests were made with Env.Async or Env.Call whose commands were never run: a pane made one and did not return it", n-int64(len(h.inflight)))
	}
	if n != 0 && !h.AllowInFlight {
		h.TB.Fatalf("%d requests are still outstanding after the message: a pane asked for what the test did not answer", n)
	}
}

// Settle delivers the notifications that the fake session made since the last step, which a test
// that changes the session itself (Session.Stop, Session.Exit) calls before it looks at the screen.
func (h *Harness) Settle() {
	h.TB.Helper()
	h.Run(nil)
}

// Key presses the keys, one after the other, named as a binding of the key map names them:
// h.Key("ctrl+w", "l").
func (h *Harness) Key(names ...string) {
	h.TB.Helper()
	for _, name := range names {
		h.Send(ParseKey(name))
	}
}

// Type types the text, a key for each character.
func (h *Harness) Type(text string) {
	h.TB.Helper()
	for _, key := range TypedKeys(text) {
		h.Send(key)
	}
}

// Click presses the left button of the mouse on the cell (x, y) of the screen.
func (h *Harness) Click(x, y int) {
	h.TB.Helper()
	h.Send(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
}

// WheelUp turns the wheel of the mouse one step up, on the cell (x, y) of the screen.
func (h *Harness) WheelUp(x, y int) {
	h.TB.Helper()
	h.Send(tea.MouseWheelMsg{X: x, Y: y, Button: tea.MouseWheelUp})
}

// WheelDown turns the wheel of the mouse one step down, on the cell (x, y) of the screen.
func (h *Harness) WheelDown(x, y int) {
	h.TB.Helper()
	h.Send(tea.MouseWheelMsg{X: x, Y: y, Button: tea.MouseWheelDown})
}

// Resize changes the size of the terminal.
func (h *Harness) Resize(w, hh int) {
	h.TB.Helper()
	h.w, h.h = w, hh
	h.Send(tea.WindowSizeMsg{Width: w, Height: hh})
}

// Run runs a command, and every command that its message returns, and delivers the notifications
// that the fake session made meanwhile, until nothing is left to do. A command that waits at a gate
// is set aside, in flight.
func (h *Harness) Run(cmd tea.Cmd) {
	h.TB.Helper()
	queue := []tea.Cmd{cmd}
	for len(queue) > 0 {
		for len(queue) > 0 {
			c := queue[0]
			queue = queue[1:]
			if c == nil {
				continue
			}
			msg, ok := h.runOne(c)
			if ok {
				queue = append(queue, h.deliver(msg)...)
			}
		}
		queue = h.notifications()
	}
}

// runOne runs a command on a goroutine, and waits for it: it returns its message, or reports that
// the command waits at a gate and was set aside.
func (h *Harness) runOne(c tea.Cmd) (tea.Msg, bool) {
	done := make(chan tea.Msg, 1)
	go func() { done <- c() }()
	return h.await(done)
}

func (h *Harness) await(done chan tea.Msg) (tea.Msg, bool) {
	h.TB.Helper()
	var parked <-chan *Gate
	if h.Session != nil {
		parked = h.Session.parked
	}
	select {
	case msg := <-done:
		return msg, true
	case gate := <-parked:
		h.inflight = append(h.inflight, flight{done: done, gate: gate})
		return nil, false
	case <-time.After(guard):
		h.TB.Fatalf("a command did not end in %v: it waits for what the test does not provide (a gate that was not opened, a timer)", guard)
	}
	return nil, false
}

// The messages that the runtime of Bubble Tea makes of the commands that it runs, which the harness
// plays the part of. They are values of unexported types, so they are told by their type.
var (
	cmdsType         = reflect.TypeFor[[]tea.Cmd]()
	sequenceType     = reflect.TypeOf(tea.Sequence(tea.Quit, tea.Quit)())
	clearScreenType  = reflect.TypeOf(tea.ClearScreen())
	setClipboardType = reflect.TypeOf(tea.SetClipboard("")())
)

// forTheRuntime reports whether the message is one that only the runtime of Bubble Tea handles, and
// that the harness does not know: a message of unexported type of the package, or one of the exported
// ones that ask the runtime to act (tea.Interrupt, tea.Suspend, tea.Raw). The input events, and the
// rest of the messages that the package exports, are the application's.
func forTheRuntime(msg tea.Msg) bool {
	t := reflect.TypeOf(msg)
	if t.PkgPath() != reflect.TypeFor[tea.BatchMsg]().PkgPath() {
		return false
	}
	switch msg.(type) {
	case tea.InterruptMsg, tea.SuspendMsg, tea.RawMsg:
		return true
	}
	return !ast.IsExported(t.Name())
}

// deliver handles the message that a command returned, and returns the commands that follow.
func (h *Harness) deliver(msg tea.Msg) []tea.Cmd {
	switch m := msg.(type) {
	case nil:
		return nil
	case tea.BatchMsg:
		return m
	case tea.QuitMsg:
		h.Quit = true
		return nil
	}
	t := reflect.TypeOf(msg)
	switch {
	case t == sequenceType:
		return h.runSequence(reflect.ValueOf(msg).Convert(cmdsType).Interface().([]tea.Cmd))
	case t == clearScreenType:
		return nil // There is no terminal to clear.
	case t == setClipboardType:
		h.Clipboard = append(h.Clipboard, reflect.ValueOf(msg).String())
		return nil
	case forTheRuntime(msg):
		h.TB.Helper()
		h.TB.Fatalf("a command returned a message of Bubble Tea that the harness does not know (%T): only its runtime handles it, and the harness has none", msg)
		return nil
	}
	_, cmd := h.App.Update(msg)
	return []tea.Cmd{cmd}
}

// runSequence runs the commands of a tea.Sequence in order, as the runtime does: each one ends, and the
// application has its message, before the next one starts. A batch in it ends before the next command
// starts, too. It returns the commands that the application returned for the messages, which run
// after the sequence. A command that waits at a gate cannot be in a sequence, since the harness
// does not hold the rest of it: that fails the test.
func (h *Harness) runSequence(cmds []tea.Cmd) []tea.Cmd {
	h.TB.Helper()
	var follow []tea.Cmd
	for _, c := range cmds {
		if c == nil {
			continue
		}
		msg, ok := h.runOne(c)
		if !ok {
			h.TB.Fatalf("a command of a tea.Sequence waits at a gate: the harness does not hold the rest of a sequence")
		}
		batch, isBatch := msg.(tea.BatchMsg)
		if isBatch {
			follow = append(follow, h.runSequence(batch)...)
			continue
		}
		follow = append(follow, h.deliver(msg)...)
	}
	return follow
}

// notifications delivers what the fake session made since the last time, in one message as the
// bridge of a program does, and returns the commands that the application returned.
func (h *Harness) notifications() []tea.Cmd {
	if h.Session == nil {
		return nil
	}
	list := h.Session.TakeNotifications()
	if len(list) == 0 {
		return nil
	}
	_, cmd := h.App.Update(tui.NotificationMsg{Notifications: list})
	return []tea.Cmd{cmd}
}

// Release opens the gate, and finishes the commands that waited at it: their answers are handled,
// and what follows from them is run, as for any message. The commands that wait at another gate
// stay in flight.
func (h *Harness) Release(g *Gate) {
	h.TB.Helper()
	g.Open()
	var released []flight
	h.inflight = slices.DeleteFunc(h.inflight, func(f flight) bool {
		if f.gate != g {
			return false
		}
		released = append(released, f)
		return true
	})
	for _, f := range released {
		msg, ok := h.await(f.done)
		if ok {
			h.Run(tea.Batch(h.deliver(msg)...))
		}
	}
}

// Frame returns the screen as plain text: Height lines of Width cells, with no escape sequences, which
// is what a golden file holds.
func (h *Harness) Frame() string {
	return ansi.Strip(h.App.View().Content)
}

// Styled returns the screen as the program draws it, with its escape sequences, to test the paints.
func (h *Harness) Styled() string {
	return h.App.View().Content
}

// Line returns a line of the screen, as plain text.
func (h *Harness) Line(y int) string {
	h.TB.Helper()
	lines := strings.Split(h.Frame(), "\n")
	require.Less(h.TB, y, len(lines), "the screen has %d lines", len(lines))
	return lines[y]
}

// Status returns the text of the status bar, without the border and the spaces around it, and
// without the hint of the help at its right (App.HelpHint: "F1 help"), which a bar that has the
// room for it always has, so that what a test compares is what the bar says. Line has all of it.
func (h *Harness) Status() string {
	h.TB.Helper()
	text := strings.TrimSpace(strings.Trim(h.Line(h.h-2), "│"))
	return strings.TrimSpace(strings.TrimSuffix(text, h.App.HelpHint()))
}

// Cursor returns where the application puts the cursor of the terminal, and whether it shows it.
func (h *Harness) Cursor() (x, y int, shown bool) {
	c := h.App.View().Cursor
	if c == nil {
		return 0, 0, false
	}
	return c.Position.X, c.Position.Y, true
}
