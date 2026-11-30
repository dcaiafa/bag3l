package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/dcaiafa/bag3l/internal/debugger/client"
	"github.com/dcaiafa/bag3l/internal/debugger/cmds"
	"github.com/dcaiafa/bag3l/internal/debugger/config"
	"github.com/dcaiafa/bag3l/internal/debugger/launch"
	"github.com/dcaiafa/bag3l/internal/debugger/linemode"
	"github.com/dcaiafa/bag3l/internal/debugger/tui"
)

// This file is the debug subcommand (docs/debugger.md sections 4, 14 and 17):
//
//	bag3l debug [flags] program.b3 [program-args...]
//	bag3l debug [flags] -c CODE [program-args...]
//
// It starts the program as a debuggee that listens (internal/debugger/launch), and
// debugs it in line mode the way attach does, with what sets a session up in
// linesession.go, which is also where --init, --exec and --json are. What launch mode
// adds is the output of the debuggee, which is on pipes and not in the session, and
// restart, signal and stdin, which the Launcher does. main calls it when debug is the
// first argument.

// runDebugCommand runs the debug subcommand with its arguments, which are the ones after
// the word debug, and returns the exit status of the command:
//
//   - 3, if a command of --init or --exec failed, and did not start with - (spec 17). The
//     program is ended, as it is at the end of the input.
//   - The exit code of the program, if it ended: 0, or 1 if it ended in an error or was
//     ended by kill (the debuggee reports 1 for both, spec 5).
//   - 0, if the debugger ended a program that was alive: quit, or the end of the input,
//     which is also where --init and --exec leave a debugger whose input is not a
//     terminal. It has no exit code then, and ending it was asked for.
//   - If the process of the debuggee ended otherwise (it crashed, or was killed from
//     outside), its status: 128 plus the number of the signal that ended it, if one did.
//   - 128 plus the number of the signal, if the debugger was told to end by SIGTERM or
//     SIGHUP (the terminal went away), or 130 for Ctrl-C while the debuggee starts. The
//     debuggee is ended first.
//   - The exit code of the debuggee, if that ended before the debugger could attach to
//     it (a compile error is 2, as it is for bag3l without the debugger), and 2 if that
//     is 0. 2 is also the status when the debugger cannot start (a flag, --stdin).
//   - 1 if the session ended in an error.
//
// Ctrl-C pauses the program, and never reaches the debuggee, which is in a process group
// of its own.
//
// The front end is the TUI when the standard input and output are terminals and none of
// --no-tui, --exec and --json is given (spec 4): debugTUI has the statuses above but 3,
// since a command of --init that fails is shown in the console and the user goes on.
//
// The configuration file is read first (spec 14.1): one that is wrong ends the command with 2, before
// the program is launched.
func runDebugCommand(args []string) int {
	// SIGTERM and SIGHUP end the debugger, which has to end the debuggee and remove its
	// directory first. Until the program is started, so does Ctrl-C.
	ctx, cancel := context.WithCancelCause(context.Background())
	defer cancel(nil)
	defer cancelOnTermination(cancel)()
	startCtx, stopStarting := signal.NotifyContext(ctx, os.Interrupt)
	defer stopStarting()

	flags := NewFlags()
	flagCode := flags.AddFlag(&Flag{Name: "c", Desc: "Debug the code that follows, instead of a file", Value: new(string)})
	flagStdin := flags.AddFlag(&Flag{Name: "stdin", Desc: "Connect the standard input of the program to a file", Value: new(string)})
	lineFlags := addLineModeFlags(flags)

	rest, err := flags.Parse(args)
	if flags.Help {
		printSubcommandUsage(flags,
			"bag3l debug [flags] program.b3 [program-args...]",
			"bag3l debug [flags] -c CODE [program-args...]")
	}
	if err != nil {
		return endedWith(ctx, 2, err)
	}
	// The debuggee is run as bag3l is: the program and its arguments, or -c and the code,
	// in one argument, which a code that starts with - needs.
	programArgs := rest
	code := *flagCode.Value.(*string)
	switch {
	case code != "":
		programArgs = append([]string{"-c=" + code}, rest...)
	case len(rest) == 0:
		return endedWith(ctx, 2, errors.New("debug needs a program to run: bag3l debug [flags] program.b3 [program-args...]"))
	}
	userCfg, err := loadUserConfig()
	if err != nil {
		return endedWith(ctx, 2, err)
	}
	scripts, err := lineFlags.Scripts()
	if err != nil {
		return endedWith(ctx, 2, err)
	}

	// What the debuggee writes goes to the front end: line mode writes it with its own output, and the TUI
	// shows it in its Output pane, and the terminal gets it only where there is no screen to show it.
	useTUI := lineFlags.useTUI()
	var front atomic.Pointer[linemode.Frontend]
	output := func(stream, text string) { debuggeeOutput(&front, stream, text) }
	var sink *tui.OutputSink
	if useTUI {
		sink = tui.NewOutputSink(terminalOutput)
		output = sink.Write
	}
	l, err := launch.Start(startCtx, launch.Config{
		Args:        programArgs,
		StdinFile:   *flagStdin.Value.(*string),
		StopOnEntry: !lineFlags.NoStop(),
		Output:      output,
	})
	var ended *launch.ExitError
	switch {
	case errors.As(err, &ended):
		return endedWith(ctx, cmp.Or(ended.Exit.Code, 2), err)
	case errors.Is(err, context.Canceled):
		return endedWith(ctx, 128+int(syscall.SIGINT), errors.New("interrupted"))
	case err != nil:
		return endedWith(ctx, 2, err)
	}
	defer l.Close()
	sess := l.Session()
	err = applyErrorFilters(ctx, sess, userCfg)
	if err != nil {
		return endedWith(ctx, 1, err)
	}

	startup := lineFlags.StartupCommands(userCfg)
	if useTUI {
		return debugTUI(ctx, l, sink, lineFlags.NoStop(), startup, scripts, userCfg)
	}
	ls, err := newLineSession(lineSessionConfig{Session: sess, Launch: l, JSON: lineFlags.JSON(), Settle: l.Settle})
	if err != nil {
		return endedWith(ctx, 2, err)
	}
	defer ls.Close()
	fe := ls.Front
	front.Store(fe)

	// The program waits for the debugger to start it, which stops it at its entry unless
	// --no-stop says otherwise: the commands that need a stop fail until that is shown.
	err = sess.Start(ctx)
	if err != nil {
		return endedWith(ctx, 1, fmt.Errorf("starting the program: %w", err))
	}
	if !lineFlags.NoStop() {
		err = fe.AwaitStop(ctx)
		if err != nil {
			return endedWith(ctx, 1, err)
		}
	}
	end, err := ls.Run(ctx, withStartup(startup, scripts))
	var failed *linemode.ScriptError
	aborted := errors.As(err, &failed) && ctx.Err() == nil // A failure has been shown. A signal is not one.
	if err != nil && !aborted {
		return endedWith(ctx, 1, err)
	}

	// What the program was when the client ended, before it is ended, and then its process,
	// with everything it wrote shown. A program that quit ended is given a moment to end,
	// so that what it writes as it does (its deferred calls) is shown whatever the timing.
	state, quit := sess.State(), fe.QuitResult()
	if end == linemode.EndQuit && quit.Killed {
		awaitExit(sess)
	}
	_ = l.Close()
	exit, _ := l.Exit()
	return debugStatus(end, quit, state, exit, aborted)
}

// debugTUI debugs the program that the launcher started in the TUI, and returns the exit status of the
// command, which is the one of runDebugCommand: the program's exit code if it ended, 0 if the debugger ended a
// program that was alive, 128 plus the number of the signal if one ended the debugger, and 1 if the TUI failed.
// There is no 3 here: a command of --init that fails is shown in the console, and the user goes on.
func debugTUI(ctx context.Context, l *launch.Launcher, sink *tui.OutputSink, noStop bool, startup []string, scripts []script, userCfg *config.Config) int {
	sess := l.Session()
	ex, err := cmds.New(cmds.Config{Session: sess, Launch: l})
	if err != nil {
		return endedWith(ctx, 2, err)
	}
	sink.Hold() // The program starts as the screen is made, and its output is for the screen.
	cfg := tuiConfig{Session: sess, Executor: ex, Addr: "launched", Launched: true, Output: sink, Startup: startup, AwaitStop: !noStop, UserConfig: userCfg}
	if len(scripts) > 0 {
		cfg.Init = scripts[0].name // Only --init: --exec asks for line mode.
	}
	quit, err := runTUI(ctx, cfg)
	if err != nil || ctx.Err() != nil {
		return endedWith(ctx, 1, err)
	}

	// What the program was when the TUI ended, before it is ended, and then its process, with everything it
	// wrote shown: as line mode does it, a program that quit ended is given a moment to end.
	state := sess.State()
	if quit.Killed {
		awaitExit(sess)
	}
	_ = l.Close()
	exit, _ := l.Exit()
	return debugStatus(linemode.EndQuit, quit, state, exit, false)
}

// quitWait is how long a debugger that quit waits for the program to end, which it does
// at once unless a deferred call of it does not return: it is ended then anyway.
const quitWait = 3 * time.Second

// awaitExit waits until the program of the session has exited, or the connection to it has
// ended, or quitWait has passed.
func awaitExit(sess *client.Session) {
	sub := sess.Subscribe() // First: a change after it is delivered, and State is read next.
	defer sub.Unsubscribe()
	timeout := time.NewTimer(quitWait)
	defer timeout.Stop()
	for {
		kind := sess.State().Kind
		if kind == client.StateExited || kind == client.StateDisconnected {
			return
		}
		select {
		case _, ok := <-sub.C():
			if !ok {
				return
			}
		case <-timeout.C:
			return
		}
	}
}

// debugStatus is the exit status of the command, after the client ended (see
// runDebugCommand): end is how line mode ended, quit what the quit command did if it
// did, state the state of the program when it ended, exit the process of the debuggee,
// which has ended by now, and aborted says that a command of a script failed.
func debugStatus(end linemode.End, quit cmds.Quit, state client.RunState, exit launch.Exit, aborted bool) int {
	switch {
	case aborted:
		return statusScriptFailed
	case end == linemode.EndQuit && quit.Killed:
		return 0 // Alive: the end of it, which the exit event says is 1, was asked for.
	case state.Kind == client.StateExited:
		return state.ExitCode
	case exit.Killed:
		return 0 // The debugger ended it: the end of the input, or a connection given up.
	default:
		return exit.Code
	}
}

// endedWith shows the error that ended the command, and returns its exit status; or,
// if a signal made the debugger end, which is no error, the status for that.
func endedWith(ctx context.Context, status int, err error) int {
	t, ok := context.Cause(ctx).(terminated)
	if ok {
		return 128 + int(t.Signal)
	}
	fmt.Fprintf(os.Stderr, "Error: %v\n", err)
	return status
}

// debuggeeOutput shows what the debuggee wrote. The front end exists once the debugger is
// attached, which is after the debuggee has compiled its program: what it writes before,
// which is the errors of the compiler, goes to the same stream of the debugger as it
// would if bag3l ran the program.
func debuggeeOutput(front *atomic.Pointer[linemode.Frontend], stream, text string) {
	fe := front.Load()
	if fe != nil {
		fe.DebuggeeOutput(stream, text)
		return
	}
	w := os.Stderr
	if stream == launch.Stdout {
		w = os.Stdout
	}
	_, _ = io.WriteString(w, linemode.Sanitize(text))
}

// terminated is the cause of the end of the context of the command, when a signal made
// it end.
type terminated struct {
	Signal syscall.Signal
}

func (t terminated) Error() string { return "terminated by " + t.Signal.String() }

// cancelOnTermination calls cancel, with a terminated as the cause, when the debugger is
// told to end by SIGTERM or SIGHUP (which the terminal sends when it goes away), so that
// it can end the debuggee and remove its directory: the Linux kernel ends the debuggee of
// a debugger that dies, and nothing removes the directory. It returns the function that
// stops it.
func cancelOnTermination(cancel context.CancelCauseFunc) (stop func()) {
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGTERM, syscall.SIGHUP)

	done := make(chan struct{})
	var wg sync.WaitGroup
	wg.Go(func() {
		select {
		case s := <-signals:
			sig, _ := s.(syscall.Signal)
			cancel(terminated{sig})
		case <-done:
		}
	})
	return func() {
		signal.Stop(signals)
		close(done)
		wg.Wait()
	}
}
