package main

import (
	"context"
	"io"
	"os"
	"os/signal"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/dcaiafa/bag3l/internal/debugger/client"
	"github.com/dcaiafa/bag3l/internal/debugger/cmds"
	"github.com/dcaiafa/bag3l/internal/debugger/config"
	"github.com/dcaiafa/bag3l/internal/debugger/launch"
	"github.com/dcaiafa/bag3l/internal/debugger/linemode"
	"github.com/dcaiafa/bag3l/internal/debugger/tui"
	"golang.org/x/term"
)

// This file is what the debugger subcommands that debug with the TUI (docs/debugger.md sections 4 and
// 16) have in common: attach (attach.go) and debug (debugcmd.go). The TUI is the front end when both the
// standard input and the standard output are terminals and none of --no-tui, --exec and --json asks for
// line mode (tui.Selection); line mode, which linesession.go is the front end of, is the other.

// useTUI says whether the subcommand runs the TUI, from the flags and from what the standard input and the
// standard output are.
func (f *lineModeFlags) useTUI() bool {
	return tui.Selection{
		InputIsTerminal:  term.IsTerminal(int(os.Stdin.Fd())),
		OutputIsTerminal: term.IsTerminal(int(os.Stdout.Fd())),
		NoTUI:            f.NoTUI(),
		Exec:             len(*f.exec) > 0,
		JSON:             f.JSON(),
	}.UseTUI()
}

// terminalOutput writes what a debuggee wrote on a stream to the same stream of this process. It is where
// the output of a launched debuggee goes when there is no screen to show it on.
func terminalOutput(stream, text string) {
	w := os.Stderr
	if stream == launch.Stdout {
		w = os.Stdout
	}
	_, _ = io.WriteString(w, linemode.Sanitize(text))
}

// tuiConfig is the input to runTUI. It is not retained.
type tuiConfig struct {
	Session  *client.Session
	Executor *cmds.Executor

	// Addr is how the status bar names the debuggee.
	Addr string

	// Launched says that the debugger started the debuggee (bag3l debug), which is what a standard input
	// for the program, and restart, need.
	Launched bool

	// Output is where what a launched debuggee writes goes, which is the Output pane while the screen is
	// up. It is nil if the debugger did not launch the debuggee, which forwards its output through the
	// session.
	Output *tui.OutputSink

	// UserConfig is the configuration file, whose keys, colors and layout the TUI takes (spec 14.1). It has
	// been checked with loadUserConfig, before the terminal is touched.
	UserConfig *config.Config

	// Startup are the startup commands of the configuration, which run in the console before those of
	// Init. A command that fails ends them, and so the file of Init is not run.
	Startup []string

	// Init is the file of --init, whose commands run in the console, before the user types: "" if there
	// is none.
	Init string

	// AwaitStop says that the program is about to stop (at its entry, or it is stopped already), which
	// the commands of Startup and Init wait for: they need the stop to be there.
	AwaitStop bool
}

// settleWait is the longest that the commands of --init wait for the stop that they need, which comes at
// once unless the debuggee could not be asked what it shows.
const settleWait = 5 * time.Second

// startError is the error of runTUI when the program could not be started, which is before the screen is
// taken: for the status of attach, the session could not be started.
type startError struct {
	err error
}

func (e *startError) Error() string { return "starting the program: " + e.err.Error() }
func (e *startError) Unwrap() error { return e.err }

// ctrlC is the key that pauses the program, which the terminal does not send as a signal while the TUI has it
// in raw mode, and which a SIGINT from outside is taken for.
var ctrlC = tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}

// runTUI runs the TUI for a session that the debugger has attached to, and has not started yet: the program
// is started when the application has subscribed to the session. It returns when the user quits, which
// leaves what quitting did to the program in the Quit that it returns; when ctx is done (a signal ended the
// debugger), with the error of the program, which says that it was killed; or when the program of the TUI
// fails, which includes a panic. In every case the terminal is as it was before: Bubble Tea gives it back
// when the program ends, and restores it when it panics. A SIGQUIT is the one signal that ends the process
// and that it does not see: it is given back first, and then the signal is taken as the debugger takes it
// anywhere, with the dump of its goroutines.
//
// Ctrl-C is the key that pauses the program, and a SIGINT from outside is that key: the debugger is not
// ended by one, or by two. A signal that ends the debugger (SIGTERM, SIGHUP) is for the caller to turn into
// the end of ctx (cancelOnTermination), so that the debuggee is ended and its directory removed after the
// terminal is back.
func runTUI(ctx context.Context, cfg tuiConfig) (cmds.Quit, error) {
	// The console keeps the commands that are typed in the history file (spec 14.1). A line that could not
	// be written is said when the screen is gone, which is when this function returns.
	hist := openHistory()
	defer warnAboutHistory(hist)

	app, err := tui.NewApp(tui.Config{
		Session:    cfg.Session,
		Executor:   cfg.Executor,
		Addr:       cfg.Addr,
		Launched:   cfg.Launched,
		History:    hist,
		UserConfig: cfg.UserConfig,
	})
	if err != nil {
		return cmds.Quit{}, err
	}
	defer app.Close()
	err = cfg.Session.Start(ctx)
	if err != nil {
		return cmds.Quit{}, &startError{err}
	}

	// The theme of the app has no colors with NO_COLOR (tui.NoColor: any text that is not empty, as
	// no-color.org says). Bubble Tea reads NO_COLOR as a boolean, so "yes" would not be one for it: with the
	// ASCII profile the program drops the colors that anything else would add, and keeps the attributes.
	opts := []tea.ProgramOption{tea.WithContext(ctx), tea.WithoutSignalHandler()}
	if tui.NoColor() {
		opts = append(opts, tea.WithColorProfile(colorprofile.Ascii))
	}
	program := tea.NewProgram(app, opts...)

	running, stop := context.WithCancel(ctx)
	defer stop()
	interrupts := make(chan os.Signal, 1)
	signal.Notify(interrupts, os.Interrupt)
	defer signal.Stop(interrupts)
	quits := make(chan os.Signal, 1)
	signal.Notify(quits, syscall.SIGQUIT)
	defer signal.Stop(quits)

	var wg sync.WaitGroup
	if cfg.Output != nil {
		wg.Go(func() { cfg.Output.Attach(program) })
	}
	if cfg.Init != "" || len(cfg.Startup) > 0 {
		wg.Go(func() {
			if cfg.AwaitStop {
				awaitSettled(running, cfg.Session)
			}
			program.Send(initMessage(cfg.Startup, cfg.Init))
		})
	}
	wg.Go(func() {
		for {
			select {
			case <-interrupts:
				program.Send(ctrlC)
			case <-running.Done():
				return
			}
		}
	})
	wg.Go(func() {
		select {
		case sig := <-quits:
			program.Kill() // The terminal is as it was when it returns.
			signal.Stop(quits)
			p, err := os.FindProcess(os.Getpid())
			if err == nil {
				_ = p.Signal(sig)
			}
		case <-running.Done():
		}
	})

	_, err = program.Run()
	stop()
	wg.Wait()
	if cfg.Output != nil {
		cfg.Output.Detach()
	}
	return app.QuitResult(), err
}

// initMessage returns the message that has the console run the commands that the debugger starts with: the
// source command for the file of --init, as it runs it alone, or, when there are startup commands, one script of
// them and of that command, so that the file is not run if one of them fails.
func initMessage(startup []string, init string) tea.Msg {
	if len(startup) == 0 {
		return tui.ExecMsg{Line: "source " + init, Confirmed: true}
	}
	lines := slices.Clone(startup)
	if init != "" {
		lines = append(lines, "source "+init)
	}
	return tui.ScriptMsg{Name: startupScriptName, Text: strings.Join(lines, "\n")}
}

// awaitSettled waits until the program of the session has stopped and the stop has been fetched, or has
// ended, or settleWait has passed: the state that the commands of a script can rely on.
func awaitSettled(ctx context.Context, sess *client.Session) {
	sub := sess.Subscribe() // First: a change after it is delivered, and the state is read next.
	defer sub.Unsubscribe()
	timeout := time.NewTimer(settleWait)
	defer timeout.Stop()
	for {
		st := sess.State()
		switch {
		case st.Kind == client.StateStopped && sess.Selection().Coroutine != 0:
			return
		case st.Kind == client.StateExited, st.Kind == client.StateDisconnected:
			return
		}
		select {
		case _, ok := <-sub.C():
			if !ok {
				return
			}
		case <-timeout.C:
			return
		case <-ctx.Done():
			return
		}
	}
}
