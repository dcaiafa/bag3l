package tui

import (
	"context"
	"errors"
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/dcaiafa/bag3l/internal/debugger/client"
	"github.com/dcaiafa/bag3l/internal/debugger/cmdlang"
	"github.com/dcaiafa/bag3l/internal/debugger/cmds"
	"github.com/dcaiafa/bag3l/internal/debugger/linemode"
	"github.com/google/go-dap"
)

// ConsolePane is the Console pane (spec 16.2 "Output / Console"): the scrollback of what the user
// asked and what the debugger answered. It keeps, in the order that they happened:
//
//   - the commands that were run, as they were typed after the prompt (a command that a pane asked
//     for with Env.Exec too), and what each answered: the text that line mode writes for the answer
//     (internal/debugger/linemode, which this pane takes the text of, so that the two say the same),
//     or "Error: ..." for a command that failed, or "Interrupted" for one that Ctrl-C ended;
//   - every stop, once, as line mode shows a stop that nobody waited for: why the program stopped
//     and where, with the arguments of the function, the line of source (the instruction, in IL
//     mode), what a watchpoint changed, and then the display expressions. The notification is the
//     one place that a stop is shown, whoever caused it: the answer of a command that waited for
//     it (a cmds.Stop, which the root passes on) is taken for what the notification has not, so
//     that a stop that is both is not written twice: the values that finish returned, which follow
//     the stop, and the stop that pause answers when the program was stopped already, which no
//     notification tells again (console_answer.go). The program that exits is shown in the same
//     way, and so is one that was stopped when the application subscribed, at the first ResyncMsg. The
//     arguments, the line and the displays are looked up in the debuggee, which takes time, so the
//     stop is written when they are here, and what comes after it waits for it (consoleSlot), to
//     keep the order;
//   - the notice that a watchpoint was removed by the debuggee, that the connection was lost, and,
//     once, that the program runs slower while a watchpoint is enabled (the first one that is
//     active after there were none; spec 9.5 and E4: ten times or more for a local variable);
//   - the lines that the other panes post (EchoMsg, Env.Echo), and the candidates of Tab.
//
// The scrollback is a Scroller that follows its end: the navigation keys of spec 16.3, the
// search, the wheel and the click are its, and it keeps consoleLimit rows. The text of the
// debuggee is made safe to show (spec 16.4) before it is a row. The console line, the last row of
// the slot, is the root's; the pane supplies what the line has no code for (LineHandler):
//
//   - Up and Down go through the history, which is the lines that the user typed (not the ones
//     that a pane asked to run, and not an empty line, nor the one that was typed twice in a row),
//     1,000 of them, which are those of the history file of the previous runs when there is one
//     (Config.History); the line that was being typed comes back after the newest.
//   - Ctrl-r looks for the line that has the text on the console line in it, from the newest
//     backwards, and again for the next older one while the line is the one that it put there
//     (case is not looked at unless the text has a capital, as the search of a pane).
//   - Tab completes the word under the cursor with cmdlang.Complete, as line mode does: the names
//     of the commands, the words and the flags at once, and what only the session knows (the
//     expression, the location, the file of source) from cmds.NewCompleter, when the executor is
//     the real one, in a request of its own that the line waits for. One candidate completes the
//     word, several complete what they have in common, and when several are left they are listed
//     in the scrollback, in columns, a hundred at most.
//
// The source command (the result cmds.RunScript) is carried out here: the file is read, and its
// commands are run one at a time with Env.ExecConfirmed, each when the one before has ended, with
// what asks for confirmation taken as agreed, as spec 17 says of line mode, and it ends at the
// first command that fails, unless the command starts with "-" (consoleScript). The commands of a
// text that is not a file run the same way (ScriptMsg).
//
// Where spec 16 is silent: the text of an answer is line mode's, with no prefix on the lines of a
// stop, and the command line is echoed after the prompt of the console line (Env.PromptText, which
// is DefaultPrompt unless Config.Prompt says another); a stop that is passed (a step with a
// count, or a program that ran again before its lookups were answered) is written with what the
// lookups got, which may be only why it stopped.
type ConsolePane struct {
	env *Env
	sc  *Scroller

	width int // The width of the content area, which the lists of candidates are laid out in.

	// The scrollback, and what is written after the slots that are not ready.
	rows  []consoleRow
	queue []*consoleSlot

	// The console line.
	hist      consoleHistory
	completer cmdlang.ArgCompleter // Nil unless the executor is a *cmds.Executor.
	listed    consoleListed

	// The watchpoint notice has been said, and no watchpoint has been inactive since.
	slowNoticed bool

	// What the answers of the commands that wait for the program need (console_answer.go): how many
	// stops have been told, the commands that began and have not ended, and the rows that wait for the
	// stop that their command is the answer to.
	stops int
	runs  map[string]consoleRun
	after []consoleRow

	synced bool // A ResyncMsg has come: the next one is not the start of the application.

	// The scripts that source runs, the innermost last.
	scripts []*consoleScript
	waiting string // The command line that the innermost script waits for the end of.
	gen     int    // Moves when the scripts end, so that the answer to a read of a file of an old one is ignored.
}

var (
	_ Pane         = (*ConsolePane)(nil)
	_ StatusHinter = (*ConsolePane)(nil)
	_ MouseHandler = (*ConsolePane)(nil)
	_ LineHandler  = (*ConsolePane)(nil)
)

// NewConsolePane makes the pane. env is what it has of the root: keep it.
func NewConsolePane(env *Env) *ConsolePane {
	p := &ConsolePane{env: env}
	p.sc = NewScroller(ScrollerConfig{
		Env:    env,
		Row:    p.paint,
		Text:   func(i int) string { return p.rows[i].text },
		Follow: true,
	})
	ex, ok := env.Executor().(*cmds.Executor)
	if ok {
		p.completer = cmds.NewCompleter(ex, 0)
	}
	p.hist.KeepIn(env.History())
	return p
}

// NewConsolePaneForTest makes the pane with the completer of the arguments that the test gives, in
// place of the one that asks the session (cmds.NewCompleter), which only a real executor has.
func NewConsolePaneForTest(env *Env, completer cmdlang.ArgCompleter) *ConsolePane {
	p := NewConsolePane(env)
	p.completer = completer
	return p
}

func (p *ConsolePane) ID() PaneID        { return PaneConsole }
func (p *ConsolePane) Title() string     { return "Console" }
func (p *ConsolePane) SetFocused(f bool) { p.sc.SetFocused(f) }
func (p *ConsolePane) View() string      { return p.sc.View() }
func (p *ConsolePane) StatusHint() string {
	return p.sc.StatusHint()
}

// SetSize gives the scrollback the area of the slot of the console less the console line.
func (p *ConsolePane) SetSize(w, h int) {
	p.width = w
	p.sc.SetSize(w, h)
}

// Handle gives the actions of the focused pane to the scrollback: the navigation and the search.
func (p *ConsolePane) Handle(a Action) (bool, tea.Cmd) {
	return p.sc.Handle(a)
}

// HandleMouse scrolls the scrollback with the wheel, and puts the cursor on the row that is clicked.
func (p *ConsolePane) HandleMouse(ev PaneMouse) tea.Cmd {
	if ev.Button == tea.MouseLeft {
		lo, _ := p.sc.Visible()
		p.sc.SetCursor(lo + ev.Y)
		return nil
	}
	p.sc.ScrollBy(ev.Delta)
	return nil
}

// paint draws row i of the scrollback.
func (p *ConsolePane) paint(i, _ int) string {
	r, th := p.rows[i], p.env.Theme()
	switch r.kind {
	case consoleEcho:
		return th.Accent.Apply(r.text[:r.accent]) + r.text[r.accent:]
	case consoleStopped:
		return th.Bold.Apply(r.text)
	case consoleError:
		return th.Error.Apply(r.text)
	case consoleNotice:
		return th.Dim.Apply(r.text)
	case consoleWarning:
		return th.Warning.Apply(r.text)
	}
	return r.text
}

// Update handles the messages of the commands and of the session that the console writes down.
func (p *ConsolePane) Update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case CommandMsg:
		p.onCommand(msg)
	case CommandResultMsg:
		return p.onResult(msg)
	case EchoMsg:
		p.add(consoleRow{text: SanitizeText(msg.Text)})
	case ResponseMsg:
		return p.onResponse(msg)
	case ResyncMsg:
		return p.resynced(msg)
	case ScriptMsg:
		return p.runText(msg.Name, msg.Text)

	case client.Stopped:
		return p.stopped(msg)
	case client.StateChanged:
		if msg.State.Kind == client.StateExited {
			p.addText(linemode.ResultText(context.Background(), p.env.Executor(), p.env.Session(), cmds.Exited{ExitCode: msg.State.ExitCode}), consolePlain)
		}
	case client.WatchpointRemoved:
		p.addText(linemode.RemovedText(cmds.WatchpointRemovedOf(msg)), consoleWarning)
		p.noticeSlowdown()
	case client.BreakpointsChanged:
		p.noticeSlowdown()
	case client.Disconnected:
		if msg.Err != nil && !errors.Is(msg.Err, client.ErrClosed) { // Closed is the end that was asked for.
			p.addText(linemode.DisconnectedText(msg.Err), consoleError)
		}
	}
	return nil
}

// addText writes the lines of a text that line mode writes, all of the same kind.
func (p *ConsolePane) addText(text string, kind consoleKind) {
	p.add(consoleRows(text, kind, kind)...)
}

// onCommand echoes a command line. A line that the user typed goes in the history, and ends the
// script that is running: the user has taken over.
func (p *ConsolePane) onCommand(m CommandMsg) {
	if m.Typed {
		p.hist.add(m.Line)
		if len(p.scripts) > 0 {
			p.endScripts()
			p.add(consoleRow{text: "source: ended by the command that was typed", kind: consoleNotice})
		}
	}
	prompt := p.env.PromptText()
	p.add(consoleRow{text: prompt + m.Line, kind: consoleEcho, accent: len(prompt)})
	p.begin(m.Line)
}

// onResult writes what a command answered, and goes on with the script that waited for it.
func (p *ConsolePane) onResult(m CommandResultMsg) tea.Cmd {
	run, known := p.end(m.Line)
	script := p.scriptOf(m.Line)
	where := ""
	if script != nil {
		where = script.where()
	}
	if m.Err != nil {
		p.addFailure(where, m.Err)
		if script != nil {
			return p.scriptFailed()
		}
		return nil
	}

	var cmd tea.Cmd
	switch res := m.Result.(type) {
	case nil, cmds.Exited:
		// Nothing, or what a notification shows: the exit is written once, from it.
	case cmds.Stop:
		cmd = p.answeredStop(run, known, res) // The stop is written from its notification: see console_answer.go.
	case cmds.RunScript:
		return p.source(res.File, where) // The script that sourced it goes on when this one has ended.
	default:
		cmd = p.lookup(consolePlain, p.env.Executor(), func(ctx context.Context, ex linemode.LookExecutor, sess linemode.LookSession) string {
			return linemode.ResultText(ctx, ex, sess, res)
		})
	}
	p.noticeSlowdown()
	if script != nil {
		return tea.Batch(cmd, p.scriptAdvance())
	}
	return cmd
}

// addFailure writes the error of a command, in a script if where says so: a command that Ctrl-C
// ended is not an error, and says so.
func (p *ConsolePane) addFailure(where string, err error) {
	if errors.Is(err, context.Canceled) {
		p.add(consoleRow{text: "Interrupted", kind: consoleNotice})
		return
	}
	p.addText(linemode.FailureText(where, err), consoleError)
}

// onResponse handles the answers to the requests of the pane.
func (p *ConsolePane) onResponse(m ResponseMsg) tea.Cmd {
	switch tag := m.Tag.(type) {
	case *consoleSlot:
		text, _ := m.Value.(string)
		p.fill(tag, consoleRows(text, tag.first, consolePlain))
	case *consoleRead:
		return p.onRead(tag, m)
	case *consoleCompletion:
		return p.onCompletion(tag, m)
	}
	return nil
}

// consoleLookupTimeout is how long the text of an answer waits for what is looked up in the debuggee
// to write it, before it is written without it: what is written after it waits for it, and a
// debuggee that does not answer must not stop the console.
const consoleLookupTimeout = 5 * time.Second

// lookup reserves a place in the scrollback for the text that render makes, and returns the command
// that makes it: it asks the executor ex and the session, so it is not for the goroutine of the
// program. first is the kind of the first row of the text.
func (p *ConsolePane) lookup(first consoleKind, ex linemode.LookExecutor, render func(ctx context.Context, ex linemode.LookExecutor, sess linemode.LookSession) string) tea.Cmd {
	slot := p.reserve(first)
	sess := p.env.Session()
	return p.env.Call(PaneConsole, slot, func(ctx context.Context) (any, error) {
		ctx, cancel := context.WithTimeout(ctx, consoleLookupTimeout)
		defer cancel()
		done := make(chan string, 1)
		go func() { done <- render(ctx, ex, sess) }()
		select {
		case text := <-done:
			return text, nil
		case <-ctx.Done():
			return render(context.Background(), consoleBare{}, consoleBare{}), nil
		}
	})
}

// consoleBare is an executor and a session that know nothing: the text of an answer that is
// written without what would have been looked up for it.
type consoleBare struct{}

func (consoleBare) Execute(context.Context, *cmdlang.Command) (cmds.Result, error) {
	return nil, errors.New("not looked up")
}
func (consoleBare) Displays(context.Context) ([]cmds.Display, error) { return nil, nil }
func (consoleBare) Mode() client.Mode                                { return client.ModeSource }
func (consoleBare) Sources() []dap.Source                            { return nil }
func (consoleBare) SourceText(context.Context, dap.Source) (string, error) {
	return "", errors.New("not looked up")
}

// consoleSlowdown is the notice that the program runs slower while a watchpoint is enabled. Spec 9.5
// says that it is several times, and E4 measured 3x to 6x for a global and up to 14x for a local
// variable of the running frame: the notice says both.
const consoleSlowdown = "While a watchpoint is enabled, the program runs several times slower (ten times or more for a local variable)."

// noticeSlowdown says that the program runs slower, when a watchpoint becomes active and none was:
// once, and not at every stop. It says it again for the first one that is active after there were
// none. A watchpoint is active if the debuggee watches the location, which it says when it is set.
// It is looked at when the list of breakpoints changes, and after each command.
func (p *ConsolePane) noticeSlowdown() {
	active := slices.ContainsFunc(p.env.Session().Breakpoints(), func(b client.Breakpoint) bool {
		return b.Kind == client.DataBreakpoint && b.Enabled && b.Verified
	})
	switch {
	case !active:
		p.slowNoticed = false
	case !p.slowNoticed:
		p.slowNoticed = true
		p.add(consoleRow{text: consoleSlowdown, kind: consoleWarning})
	}
}
