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
	"github.com/dcaiafa/bag3l/internal/debugger/dapwire"
	"github.com/dcaiafa/bag3l/internal/debugger/linemode"
	"github.com/fatih/color"
	"golang.org/x/term"
)

// This file is the attach subcommand (docs/debugger.md sections 4 and 17):
//
//	bag3l attach [--token=T | --token-file=PATH] [--no-tui] [--no-stop] ADDR
//
// It connects to a debuggee that listens (bag3l --debug-listen=ADDR), and debugs it in
// line mode. main calls it when attach is the first argument.

// attachPrompt is the prompt of line mode (spec 17).
const attachPrompt = "(b3db) "

// runAttach runs the attach subcommand with its arguments, which are the ones after the
// word attach, and returns the exit status of the command: 0 for a normal end, 2 if the
// session could not be started (a flag, the token, the connection, the version of the
// protocol), 1 if it ended in an error.
func runAttach(args []string) int {
	flags := NewFlags()
	flagToken := flags.AddFlag(&Flag{Name: "token", Desc: "Session token of the debuggee", Value: new(string)})
	flagTokenFile := flags.AddFlag(&Flag{Name: "token-file", Desc: "Read the session token from a file", Value: new(string)})
	flags.AddFlag(&Flag{Name: "no-tui", Desc: "Line mode (it is the only mode until the TUI exists)", Value: new(bool)})
	flagNoStop := flags.AddFlag(&Flag{Name: "no-stop", Desc: "Do not stop at the entry of the program", Value: new(bool)})

	rest, err := flags.Parse(args)
	if flags.Help {
		printAttachUsage(flags)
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

	token, err := attachToken(flagToken, flagTokenFile)
	if err != nil {
		return attachFailed(err)
	}

	ctx := context.Background()
	noStop := *flagNoStop.Value.(*bool)
	conn, err := client.Connect(ctx, client.Config{Addr: addr, Token: token, StopOnEntry: !noStop, ForwardOutput: true})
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
	ex, err := cmds.New(cmds.Config{Session: sess})
	if err != nil {
		return attachFailed(err)
	}

	// Ctrl-C is for the debugger from here on: it pauses the program (spec 14).
	interrupts := make(chan os.Signal, 1)
	signal.Notify(interrupts, os.Interrupt)
	defer signal.Stop(interrupts)

	inTerm := term.IsTerminal(int(os.Stdin.Fd()))
	cfg := linemode.Config{
		Session:          sess,
		Executor:         ex,
		In:               os.Stdin,
		Out:              os.Stdout,
		InputIsTerminal:  inTerm,
		OutputIsTerminal: term.IsTerminal(int(os.Stdout.Fd())),
		Interrupts:       interrupts,
	}
	if inTerm {
		cfg.Prompt = attachPrompt // A prompt is for a person: a script has no use for it.
	}
	fe, err := linemode.New(cfg)
	if err != nil {
		return attachFailed(err)
	}
	defer fe.Close()

	err = sess.Start(ctx)
	if err != nil {
		return attachFailed(fmt.Errorf("starting the program: %w", err))
	}
	// A program that waited for this client stops at its entry, and one that had stopped
	// or ended tells so: the commands that need a stop fail until that has been shown.
	// One that runs says nothing.
	entry := status.State == dapwire.StateWaiting && !noStop
	if entry || status.State == dapwire.StateStopped || status.State == dapwire.StateExited {
		err = fe.AwaitStop(ctx)
		if err != nil {
			return attachFailed(err)
		}
	}

	end, err := fe.Run(ctx)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		return 1
	}
	if end == linemode.EndInput {
		_ = sess.Detach(ctx) // Nobody is there to type: leave the program as it was found, running.
	}
	return 0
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

// printAttachUsage shows the usage of attach, and ends the command, as printSysUsage does.
func printAttachUsage(flags *Flags) {
	bold := color.New(color.Bold)
	bold.Fprintln(os.Stderr, "USAGE")
	fmt.Fprintln(os.Stderr, "  bag3l attach [flags] ADDR")
	fmt.Fprintln(os.Stderr, "")
	bold.Fprintln(os.Stderr, "FLAGS")
	flags.PrintFlags(os.Stderr)
	os.Exit(1)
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
