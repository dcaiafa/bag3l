package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"strings"

	"github.com/dcaiafa/bag3l/internal/debugger/client"
	"github.com/dcaiafa/bag3l/internal/debugger/cmds"
	"github.com/dcaiafa/bag3l/internal/debugger/config"
	"github.com/dcaiafa/bag3l/internal/debugger/dapwire"
	"github.com/dcaiafa/bag3l/internal/debugger/linemode"
	"golang.org/x/term"
)

// This file is the attach subcommand (docs/debugger.md sections 4 and 17):
//
//	bag3l attach [--token=T | --token-file=PATH] [flags] ADDR
//
// It connects to a debuggee that listens (bag3l --debug-listen=ADDR), and debugs it in
// line mode. main calls it when attach is the first argument.

// runAttach runs the attach subcommand with its arguments, which are the ones after the
// word attach, and returns the exit status of the command: 0 for a normal end, which for
// an input that is not a terminal is the end of the input, and of the commands of --init
// and --exec, where the debugger detaches and leaves the program running; 3 if a command
// of --init or --exec failed, and did not start with -, which detaches too (spec 17); 2 if
// the session could not be started (a flag, the token, the connection, the version of the
// protocol), 1 if it ended in an error.
//
// The front end is the TUI when the standard input and output are terminals and none of
// --no-tui, --exec and --json is given (spec 4): attachTUI has the statuses above but 3, and
// also 128 plus the number of the signal if SIGTERM or SIGHUP ended the debugger.
//
// The configuration file is read first (spec 14.1): one that is wrong ends the command with 2, before
// the token is asked for or the connection is made.
func runAttach(args []string) int {
	flags := NewFlags()
	flagToken := flags.AddFlag(&Flag{Name: "token", Desc: "Session token of the debuggee", Value: new(string)})
	flagTokenFile := flags.AddFlag(&Flag{Name: "token-file", Desc: "Read the session token from a file", Value: new(string)})
	lineFlags := addLineModeFlags(flags)

	rest, err := flags.Parse(args)
	if flags.Help {
		printSubcommandUsage(flags, "bag3l attach [flags] ADDR")
	}
	if err != nil {
		return attachFailed(err)
	}
	switch {
	case len(rest) == 0:
		return attachFailed(errors.New("attach needs the address of the debuggee: bag3l attach [flags] ADDR"))
	case len(rest) > 1:
		return attachFailed(fmt.Errorf("unexpected argument %q: the flags come before the address of the debuggee", rest[1]))
	}
	addr := rest[0]

	userCfg, err := loadUserConfig()
	if err != nil {
		return attachFailed(err)
	}
	token, err := attachToken(flagToken, flagTokenFile)
	if err != nil {
		return attachFailed(err)
	}
	scripts, err := lineFlags.Scripts()
	if err != nil {
		return attachFailed(err)
	}

	ctx := context.Background()
	noStop := lineFlags.NoStop()
	connCfg := client.Config{Addr: addr, Token: token, StopOnEntry: !noStop, ForwardOutput: true}
	conn, err := client.Connect(ctx, connCfg)
	if err != nil {
		return attachFailed(attachError(addr, err))
	}
	status, err := conn.Status(ctx)
	if err != nil {
		_ = conn.Close()
		return attachFailed(err)
	}
	sess, err := client.NewSession(ctx, client.SessionConfig{Conn: conn})
	if err != nil {
		_ = conn.Close()
		return attachFailed(err)
	}
	defer sess.Close()
	err = applyErrorFilters(ctx, sess, userCfg)
	if err != nil {
		return attachFailed(err)
	}
	// A program that waited for this client stops at its entry, and one that had stopped
	// or ended tells so: the commands that need a stop fail until that has been shown.
	// One that runs says nothing.
	entry := status.State == dapwire.StateWaiting && !noStop
	stopComing := entry || status.State == dapwire.StateStopped || status.State == dapwire.StateExited
	startup := lineFlags.StartupCommands(userCfg)
	if lineFlags.useTUI() {
		return attachTUI(ctx, sess, connCfg, stopComing, startup, scripts, userCfg)
	}
	ls, err := newLineSession(lineSessionConfig{Session: sess, Reconnect: reconnector(sess, connCfg), JSON: lineFlags.JSON()})
	if err != nil {
		return attachFailed(err)
	}
	defer ls.Close()
	fe := ls.Front

	err = sess.Start(ctx)
	if err != nil {
		return attachFailed(fmt.Errorf("starting the program: %w", err))
	}
	if stopComing {
		err = fe.AwaitStop(ctx)
		if err != nil {
			return attachFailed(err)
		}
	}

	end, err := ls.Run(ctx, withStartup(startup, scripts))
	var failed *linemode.ScriptError
	switch {
	case errors.As(err, &failed):
		_ = sess.Detach(ctx) // As at the end of the input: the failure has been shown.
		return statusScriptFailed
	case err != nil:
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		return 1
	}
	if end == linemode.EndInput {
		_ = sess.Detach(ctx) // Nobody is there to type: leave the program as it was found, running.
	}
	return 0
}

// attachTUI debugs the debuggee that the session is attached to in the TUI, and returns the exit status
// of the command, which is that of runAttach: 0 when the user quits, which detaches and leaves the program as
// it was, 128 plus the number of the signal if one ended the debugger, and 1 if the TUI failed. There is no 3: a
// command of --init that fails is shown in the console, and the user goes on. The connection that is lost
// does not end it: the status bar says so, and reconnect (the R key) connects again, with what the first
// connection was made with (cfg).
func attachTUI(ctx context.Context, sess *client.Session, cfg client.Config, stopComing bool, startup []string, scripts []script, userCfg *config.Config) int {
	// SIGTERM and SIGHUP end the debugger, with the terminal given back first.
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	defer cancelOnTermination(cancel)()

	ex, err := cmds.New(cmds.Config{Session: sess, Reconnect: reconnector(sess, cfg)})
	if err != nil {
		return attachFailed(err)
	}
	tcfg := tuiConfig{Session: sess, Executor: ex, Addr: cfg.Addr, Startup: startup, AwaitStop: stopComing, UserConfig: userCfg}
	if len(scripts) > 0 {
		tcfg.Init = scripts[0].name // Only --init: --exec asks for line mode.
	}
	_, err = runTUI(ctx, tcfg)
	var notStarted *startError
	switch {
	case errors.As(err, &notStarted):
		return attachFailed(err) // As in line mode: the session could not be started.
	case err != nil || ctx.Err() != nil:
		return endedWith(ctx, 1, err)
	}
	return 0
}

// reconnector returns what the reconnect command does in attach mode: it connects again with the
// configuration of the first connection, and attaches the session to the debuggee, which kept its state.
func reconnector(sess *client.Session, cfg client.Config) func(ctx context.Context) error {
	return func(ctx context.Context) error {
		err := sess.Reconnect(ctx, cfg)
		if err != nil {
			return attachError(cfg.Addr, err)
		}
		return nil
	}
}

// attachError makes the error of Connect say what the user can do about it: the others
// (the address does not answer, the debuggee speaks another version of the protocol) are
// clear as they are.
func attachError(addr string, err error) error {
	switch {
	case errors.Is(err, client.ErrAuthFailed):
		return fmt.Errorf("the debuggee at %s refused the token (%w)", addr, err)
	case errors.Is(err, client.ErrBusy):
		return fmt.Errorf("the debuggee at %s has another debugger attached (%w)", addr, err)
	}
	return err
}

// attachFailed shows the error that ended attach before it began, and returns its exit
// status, which is the one of fatal.
func attachFailed(err error) int {
	fmt.Fprintf(os.Stderr, "Error: %v\n", err)
	return 2
}

// attachToken returns the session token: the one of --token, or in the file of
// --token-file (the file is read as the debuggee reads its own: one newline at the end
// is not part of the token), or, if neither is given, the one that the user types, which
// is not shown.
func attachToken(flagToken, flagTokenFile *Flag) (string, error) {
	switch {
	case flagToken.Set && flagTokenFile.Set:
		return "", errors.New("--token and --token-file cannot be used together")
	case flagToken.Set:
		token := *flagToken.Value.(*string)
		if token == "" {
			return "", errors.New("--token: the token is empty")
		}
		return token, nil
	case flagTokenFile.Set:
		path := *flagTokenFile.Value.(*string)
		raw, err := os.ReadFile(path)
		if err != nil {
			return "", fmt.Errorf("--token-file: %w", err)
		}
		token := strings.TrimSuffix(strings.TrimSuffix(string(raw), "\n"), "\r")
		if token == "" {
			return "", fmt.Errorf("--token-file: %s has no token", path)
		}
		return token, nil
	default:
		return promptToken()
	}
}

// promptToken asks for the token on the terminal, without echo. Ctrl-C ends it, and
// gives the terminal back as it was: a read with no echo that is killed leaves it so.
func promptToken() (string, error) {
	fd := int(os.Stdin.Fd())
	if !term.IsTerminal(fd) {
		return "", errors.New("no token: give --token or --token-file (the token can be typed only at a terminal)")
	}
	saved, err := term.GetState(fd)
	if err != nil {
		return "", err
	}
	interrupts := make(chan os.Signal, 1)
	signal.Notify(interrupts, os.Interrupt)
	defer signal.Stop(interrupts)

	type typed struct {
		text []byte
		err  error
	}
	read := make(chan typed, 1)
	fmt.Fprint(os.Stderr, "Token: ")
	go func() {
		text, err := term.ReadPassword(fd)
		read <- typed{text, err}
	}()

	select {
	case t := <-read:
		fmt.Fprintln(os.Stderr) // The newline that was typed was not echoed.
		if t.err != nil {
			return "", t.err
		}
		if len(t.text) == 0 {
			return "", errors.New("the token is empty")
		}
		return string(t.text), nil
	case <-interrupts:
		_ = term.Restore(fd, saved)
		fmt.Fprintln(os.Stderr)
		return "", errors.New("interrupted")
	}
}
