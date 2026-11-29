package tuitest

import (
	"fmt"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/exp/teatest/v2"
	"github.com/dcaiafa/bag3l/internal/debugger/tui"
	"github.com/stretchr/testify/require"
)

// probe is a message that the application never sees: the filter of the program takes it, on the
// goroutine of the program, runs fn there, where it may look at the application, and says that it
// did. The program handles one message at a time, so when done is closed every message that was
// sent before the probe has been handled, which is what makes a probe with no fn a barrier.
type probe struct {
	fn   func(app *tui.App)
	done chan struct{}
}

// Program is an application running in a real Bubble Tea program (through teatest) that has no
// terminal: it has the size that the test gave, and what a program has and the Harness does not, which
// is the message queue, the renderer, the goroutines that run the commands, and a subscription to the
// fake session that another goroutine listens to. It is for the few tests that go from the keys to
// the end of the program; the rest is tested with the Harness, which has no goroutines to wait for.
//
// The test is on one goroutine and the application on another, so the test never looks at the
// application directly: Send, Key and Type put messages in the queue, Observe, Frame and WaitFor
// run what the test asks on the goroutine of the program, and Finish gives the application back
// when the program has ended. Nothing waits with a sleep: Settle is the barrier of the S6 spike, and
// WaitFor asks again until what it waits for is true, with five seconds to turn a mistake into a
// failure.
type Program struct {
	// Session and Executor are the fakes that the application is made on, or nil when the config that
	// made it had a session or an executor of another kind.
	Session  *Session
	Executor *Executor

	tb      testing.TB
	app     *tui.App
	tm      *teatest.TestModel
	ended   chan struct{} // Closed when the program is told to quit.
	endOnce sync.Once

	// The notifications of the fake session, which the application hears through a subscription
	// that a goroutine of the program listens to: the session says how many it made (base is how
	// many it had made when the application subscribed), and the filter counts those that the
	// program got.
	counted  bool
	base     int
	received atomic.Int64
}

// NewProgram makes an application for the config, on fakes that it makes if the config has no
// session or no executor, and runs it in a program that has a terminal of w by h cells. The
// application listens to the session through its subscription, as it does in the real thing.
// It returns when the program has handled the size. The program is told to quit when the test ends.
func NewProgram(tb testing.TB, cfg tui.Config, w, h int) *Program {
	tb.Helper()
	p := &Program{tb: tb, ended: make(chan struct{})}
	if cfg.Session == nil {
		cfg.Session = NewSession()
	}
	if cfg.Executor == nil {
		cfg.Executor = NewExecutor()
	}
	p.Session, _ = cfg.Session.(*Session)
	p.Executor, _ = cfg.Executor.(*Executor)
	if cfg.Subscribe == nil && p.Session != nil {
		cfg.Subscribe = p.Session.Subscribe
		p.counted = true
	}
	app, err := tui.NewApp(cfg)
	require.NoError(tb, err)
	p.app = app
	if p.counted {
		p.base = p.Session.Emitted()
	}
	p.tm = teatest.NewTestModel(tb, app,
		teatest.WithInitialTermSize(w, h),
		teatest.WithProgramOptions(tea.WithColorProfile(colorprofile.Ascii), tea.WithFilter(p.filter)))
	tb.Cleanup(func() { _ = p.tm.Quit() })
	p.Settle()
	return p
}

// filter is the filter of the program: it runs on the goroutine of the program before the
// application sees a message. It takes the probes, counts the notifications of the session that
// the program gets, and notes that the program was told to quit.
func (p *Program) filter(m tea.Model, msg tea.Msg) tea.Msg {
	switch msg := msg.(type) {
	case probe:
		if msg.fn != nil {
			msg.fn(m.(*tui.App))
		}
		close(msg.done)
		return nil
	case tui.NotificationMsg:
		p.received.Add(int64(len(msg.Notifications)))
	case tea.QuitMsg:
		p.endOnce.Do(func() { close(p.ended) })
	}
	return msg
}

// Send puts a message in the queue of the program.
func (p *Program) Send(msg tea.Msg) {
	p.tm.Send(msg)
}

// Key presses the keys, named as a binding of the key map names them: p.Key("ctrl+w", "l"). They
// are messages, which the program has not necessarily handled when Key returns (see Settle).
func (p *Program) Key(names ...string) {
	for _, name := range names {
		p.tm.Send(ParseKey(name))
	}
}

// Type types the text, a key for each character.
func (p *Program) Type(text string) {
	for _, key := range TypedKeys(text) {
		p.tm.Send(key)
	}
}

// Observe runs fn once on the goroutine of the program, after every message that was sent before
// it was handled, and waits for it to return. It is the one way for the test to look at the
// application, or at a pane that the test made, while the program runs: anything else is a race.
func (p *Program) Observe(fn func(app *tui.App)) {
	p.tb.Helper()
	done := make(chan struct{})
	p.tm.Send(probe{fn: fn, done: done})
	select {
	case <-done:
	case <-p.ended:
		p.tb.Fatalf("the program has ended")
	case <-time.After(guard):
		p.tb.Fatalf("the program did not take a message in %v", guard)
	}
}

// spin yields the processor until cond is true. It is how the test waits for what another goroutine
// does, with no sleep and no polling interval, and the time that it has is only there so that a
// mistake is a failure and not a hang.
func (p *Program) spin(what string, cond func() bool) {
	p.tb.Helper()
	deadline := time.Now().Add(guard)
	for !cond() {
		if time.Now().After(deadline) {
			p.tb.Fatalf("timed out after %v waiting for %s", guard, what)
		}
		runtime.Gosched()
	}
}

// Settle brings the program to rest, which is what a test does after it made something happen and
// before it looks at what the panes show (the recipe of the S6 spike, section 8.4). First, the
// program has received the notifications that the fake session has made so far: the filter sees a
// message before the application has handled it, so what the panes ask for in answer to a
// notification is not asked for yet. Then a barrier: a message that the application ignores,
// whose arrival at the filter means that everything sent before it, and every request that came of
// it, has been handled. Then the requests of the panes (App.Outstanding) have been answered, and
// their answers handled, which may have asked for more, or made the session notify: all of it is
// done again until nothing is left.
//
// What it does not cover is a command that has not made its message yet: a step key calls the
// session on a goroutine, and the program has not seen its effect when Settle returns. Wait for
// that with WaitFor.
func (p *Program) Settle() {
	p.tb.Helper()
	for {
		want := p.notified()
		p.spin("the program to receive the notifications of the session", func() bool {
			return p.received.Load() >= want
		})
		p.Observe(nil)
		p.spin("the requests of the panes to be answered (one that a pane made with Env.Async or Env.Call, and whose command it did not return, never is)", func() bool {
			return p.app.Outstanding() == 0
		})
		if p.notified() == want {
			return
		}
	}
}

// notified returns how many notifications the fake session has made since the application
// subscribed: what the program is to receive. It is 0 if the application listens to something else.
func (p *Program) notified() int64 {
	if !p.counted {
		return 0
	}
	return int64(p.Session.Emitted() - p.base)
}

// WaitFor waits until cond is true. cond runs on the goroutine of the program, so it may look at
// the application, between two messages, and is asked again after each answer that is false: what is
// being waited for is said in what, for the failure, which shows the screen. It does not settle the
// program: do that after it if the test looks at what the panes show.
func (p *Program) WaitFor(what string, cond func(app *tui.App) bool) {
	p.tb.Helper()
	deadline := time.Now().Add(guard)
	for {
		ok := false
		p.Observe(func(app *tui.App) { ok = cond(app) })
		if ok {
			return
		}
		if time.Now().After(deadline) {
			p.tb.Fatalf("timed out after %v waiting for %s; the screen is:\n%s", guard, what, p.Frame())
		}
		runtime.Gosched()
	}
}

// WaitForText waits until the screen, as plain text, shows the text.
func (p *Program) WaitForText(text string) {
	p.tb.Helper()
	p.WaitFor(fmt.Sprintf("the screen to show %q", text), func(app *tui.App) bool {
		return strings.Contains(frameOf(app), text)
	})
}

// Frame returns the screen as plain text, as the program has it after it handled what was sent.
func (p *Program) Frame() string {
	p.tb.Helper()
	frame := ""
	p.Observe(func(app *tui.App) { frame = frameOf(app) })
	return frame
}

// frameOf returns the screen of the application as plain text.
func frameOf(app *tui.App) string {
	return ansi.Strip(app.View().Content)
}

// Finish waits for the program to end, which the test made happen (quit with its confirmation),
// and returns the application as the program left it: the test may look at it, since the program
// has ended. It fails the test if the program does not end in five seconds.
func (p *Program) Finish() *tui.App {
	p.tb.Helper()
	final := p.tm.FinalModel(p.tb, teatest.WithFinalTimeout(guard))
	app, ok := final.(*tui.App)
	require.True(p.tb, ok, "the program ended with a %T, not an *tui.App", final)
	return app
}
