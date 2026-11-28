package main

import (
	"fmt"
	"os"
	"os/signal"

	"github.com/dcaiafa/bag3l/internal/debugger/client"
	"github.com/dcaiafa/bag3l/internal/debugger/cmds"
	"github.com/dcaiafa/bag3l/internal/debugger/linemode"
	"github.com/fatih/color"
	"golang.org/x/term"
)

// This file is what the debugger subcommands that debug in line mode have in common
// (docs/debugger.md section 4): attach (attach.go) and debug (debugcmd.go).

// linePrompt is the prompt of line mode (spec 17).
const linePrompt = "(b3db) "

// lineModeFlags are the debugger flags that are about line mode, which both subcommands
// take. The flags that T4.5 adds (--exec, --init, --json) are added here as well.
type lineModeFlags struct {
	noStop *Flag
}

// addLineModeFlags adds the flags to a subcommand's.
func addLineModeFlags(flags *Flags) *lineModeFlags {
	flags.AddFlag(&Flag{Name: "no-tui", Desc: "Line mode (it is the only mode until the TUI exists)", Value: new(bool)})
	return &lineModeFlags{
		noStop: flags.AddFlag(&Flag{Name: "no-stop", Desc: "Do not stop at the entry of the program", Value: new(bool)}),
	}
}

// NoStop returns the value of --no-stop.
func (f *lineModeFlags) NoStop() bool {
	return *f.noStop.Value.(*bool)
}

// lineSession is a debugging session as line mode shows it: the front end, with the
// executor that it runs commands with, and Ctrl-C. Create it with newLineSession, before
// the session is started, and close it.
type lineSession struct {
	Front *linemode.Frontend

	interrupts chan os.Signal
}

// newLineSession creates the front end for the session. launch is what the executor runs
// restart, signal and stdin with: nil if the debugger did not launch the debuggee. The
// front end reads the commands from the standard input, and writes to the standard
// output; Ctrl-C is for the debugger from here on, and pauses the program (spec 14).
func newLineSession(sess *client.Session, launch cmds.Launch) (*lineSession, error) {
	ex, err := cmds.New(cmds.Config{Session: sess, Launch: launch})
	if err != nil {
		return nil, err
	}

	interrupts := make(chan os.Signal, 1)
	signal.Notify(interrupts, os.Interrupt)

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
		cfg.Prompt = linePrompt // A prompt is for a person: a script has no use for it.
	}
	fe, err := linemode.New(cfg)
	if err != nil {
		signal.Stop(interrupts)
		return nil, err
	}
	return &lineSession{Front: fe, interrupts: interrupts}, nil
}

// Close ends what newLineSession set up. It does not close the session.
func (s *lineSession) Close() {
	s.Front.Close()
	signal.Stop(s.interrupts)
}

// printSubcommandUsage shows the usage of a subcommand, and ends the command, as
// printSysUsage does.
func printSubcommandUsage(flags *Flags, usage ...string) {
	bold := color.New(color.Bold)
	bold.Fprintln(os.Stderr, "USAGE")
	for _, line := range usage {
		fmt.Fprintln(os.Stderr, "  "+line)
	}
	fmt.Fprintln(os.Stderr, "")
	bold.Fprintln(os.Stderr, "FLAGS")
	flags.PrintFlags(os.Stderr)
	os.Exit(1)
}
