package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"strings"

	"github.com/dcaiafa/bag3l/internal/debugger/client"
	"github.com/dcaiafa/bag3l/internal/debugger/cmds"
	"github.com/dcaiafa/bag3l/internal/debugger/config"
	"github.com/dcaiafa/bag3l/internal/debugger/linemode"
	"github.com/fatih/color"
	"golang.org/x/term"
)

// This file is what the debugger subcommands that debug in line mode have in common
// (docs/debugger.md section 4): attach (attach.go) and debug (debugcmd.go).

// linePrompt is the prompt of line mode (spec 17).
const linePrompt = "(b3db) "

// statusScriptFailed is the exit status of a command that a command of --init or --exec
// ended, by failing (spec 17).
const statusScriptFailed = 3

// lineModeFlags are the debugger flags that are about the front end, which both subcommands
// take: line mode's, and the ones that choose between it and the TUI.
type lineModeFlags struct {
	noTUI  *Flag
	noStop *Flag
	exec   *[]string // The values of --exec and -x, in the order they were given.
	init   *Flag
	json   *Flag
}

// addLineModeFlags adds the flags to a subcommand's.
func addLineModeFlags(flags *Flags) *lineModeFlags {
	noTUI := flags.AddFlag(&Flag{Name: "no-tui", Desc: "Line mode, also at a terminal", Value: new(bool)})
	execs := new([]string)
	flags.AddFlag(&Flag{Name: "exec", Desc: "Line mode: run the debugger commands CMDS, which are separated by ;, once connected (may be repeated)", Value: execs})
	flags.AddFlag(&Flag{Name: "x", Desc: "The same as --exec", Value: execs})
	return &lineModeFlags{
		noTUI:  noTUI,
		noStop: flags.AddFlag(&Flag{Name: "no-stop", Desc: "Do not stop at the entry of the program", Value: new(bool)}),
		exec:   execs,
		init:   flags.AddFlag(&Flag{Name: "init", Desc: "Run the debugger commands in FILE once connected, before those of --exec", Value: new(string)}),
		json:   flags.AddFlag(&Flag{Name: "json", Desc: "Line mode: write a JSON object for each result and event, and no text", Value: new(bool)}),
	}
}

// NoTUI returns the value of --no-tui.
func (f *lineModeFlags) NoTUI() bool {
	return *f.noTUI.Value.(*bool)
}

// NoStop returns the value of --no-stop.
func (f *lineModeFlags) NoStop() bool {
	return *f.noStop.Value.(*bool)
}

// JSON returns the value of --json.
func (f *lineModeFlags) JSON() bool {
	return *f.json.Value.(*bool)
}

// script is commands to run once the session is started: what --init or --exec says.
type script struct {
	name string // What the messages call it: the file of --init, or "--exec".
	text string
}

// Scripts returns the scripts that --init and --exec ask for, in the order that they are
// run: the file of --init, and then the --exec values, one after the other. It reads the
// file, so it is called before anything is started, and a file that cannot be read ends
// the command as a flag that is wrong does.
func (f *lineModeFlags) Scripts() ([]script, error) {
	var scripts []script
	if f.init.Set {
		file := *f.init.Value.(*string)
		text, err := os.ReadFile(file)
		if err != nil {
			return nil, fmt.Errorf("--init: %w", err)
		}
		scripts = append(scripts, script{name: file, text: string(text)})
	}
	if len(*f.exec) > 0 {
		// Each value is a line of its own, which is what an error says: --exec:2 is the
		// second one, and a ";" does not end the line.
		scripts = append(scripts, script{name: "--exec", text: strings.Join(*f.exec, "\n")})
	}
	return scripts, nil
}

// lineSession is a debugging session as line mode shows it: the front end, with the
// executor that it runs commands with, and Ctrl-C. Create it with newLineSession, before
// the session is started, and close it.
type lineSession struct {
	Front *linemode.Frontend

	interrupts chan os.Signal
	history    *config.History // Nil unless the line editor, which keeps one, reads the commands.
}

// lineSessionConfig is the input to newLineSession. It is not retained.
type lineSessionConfig struct {
	Session *client.Session

	// Launch is what the executor runs restart, signal and stdin with: nil if the debugger
	// did not launch the debuggee.
	Launch cmds.Launch

	// Reconnect is what the executor runs reconnect with: nil if the debugger launched the
	// debuggee.
	Reconnect func(ctx context.Context) error

	// JSON makes the front end write JSON objects (--json).
	JSON bool

	// Settle is called before a stop or an exit is shown (linemode.Config.Settle), and may
	// be nil.
	Settle func(ctx context.Context)
}

// newLineSession creates the front end for the session. The front end reads the commands
// from the standard input, and writes to the standard output; Ctrl-C is for the debugger
// from here on, and pauses the program (spec 14).
func newLineSession(cfg lineSessionConfig) (*lineSession, error) {
	ex, err := cmds.New(cmds.Config{Session: cfg.Session, Launch: cfg.Launch, Reconnect: cfg.Reconnect})
	if err != nil {
		return nil, err
	}

	interrupts := make(chan os.Signal, 1)
	signal.Notify(interrupts, os.Interrupt)

	inTerm := term.IsTerminal(int(os.Stdin.Fd()))
	outTerm := term.IsTerminal(int(os.Stdout.Fd()))
	feCfg := linemode.Config{
		Session:          cfg.Session,
		Executor:         ex,
		In:               os.Stdin,
		Out:              os.Stdout,
		InputIsTerminal:  inTerm,
		OutputIsTerminal: outTerm,
		Interrupts:       interrupts,
		JSON:             cfg.JSON,
		Settle:           cfg.Settle,
	}
	if inTerm {
		feCfg.Prompt = linePrompt // A prompt is for a person: a script has no use for it.
	}
	var hist *config.History
	if inTerm && outTerm {
		// The front end reads the commands with its line editor, which needs the terminal
		// in raw mode while it does.
		feCfg.TTY = stdTTY{in: int(os.Stdin.Fd()), out: int(os.Stdout.Fd())}
		if !cfg.JSON {
			// The editor keeps the commands that are typed in the history file (spec 14.1): a
			// run that nobody types to has no use for it, and does not read or write it.
			hist = openHistory()
			feCfg.History = hist
		}
	}
	fe, err := linemode.New(feCfg)
	if err != nil {
		signal.Stop(interrupts)
		return nil, err
	}
	return &lineSession{Front: fe, interrupts: interrupts, history: hist}, nil
}

// Run runs the scripts, and then reads commands from the input, until the user quits or
// the input ends (an input that is not a terminal and has no commands ends at once). A
// script ends at its first command that fails, unless the command starts with -, and
// then Run returns the *linemode.ScriptError, which has been shown, without reading the
// input.
func (s *lineSession) Run(ctx context.Context, scripts []script) (linemode.End, error) {
	for _, sc := range scripts {
		err := s.Front.RunScript(ctx, sc.name, sc.text)
		if err != nil {
			return 0, err
		}
	}
	return s.Front.Run(ctx)
}

// Close ends what newLineSession set up. It does not close the session. It says if the commands that were
// typed could not be kept in the history file.
func (s *lineSession) Close() {
	s.Front.Close()
	signal.Stop(s.interrupts)
	if s.history != nil {
		warnAboutHistory(s.history)
	}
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
