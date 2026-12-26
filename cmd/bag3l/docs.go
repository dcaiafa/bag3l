package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"sync"
	"syscall"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/dcaiafa/bag3l/internal/doc/docdata"
	"github.com/dcaiafa/bag3l/internal/doc/model"
	"github.com/dcaiafa/bag3l/internal/doc/viewer"
	"golang.org/x/term"
)

// This file is the documentation viewer on the command line (sections 9.3 and 10 of
// specs/docs-tui.md):
//
//	bag3l --docs [KEY]
//
// The flag is declared and checked with the other flags of the documentation, in doc.go. The
// viewer is internal/doc/viewer, which this file runs at the terminal, with the signals of the
// process.

// docsConfig is the input of runDocs. It is not retained.
type docsConfig struct {
	// Key is what to open: "" is the home page.
	Key string

	// Load returns the documentation: docdata.Load, or what a test gives in its place.
	Load func() (*model.Docs, error)

	Terminal bool // The standard input and output are both terminals.
	NoColor  bool // NO_COLOR is set and not empty.

	// Stderr gets the messages. The viewer itself is on the standard input and output of the
	// process.
	Stderr io.Writer
}

// ViewerConfig returns the input of runDocs, to run on the standard streams, and after
// Validate: args is what is left of the command line, which is nothing or the key.
func (d *docFlags) ViewerConfig(args []string) docsConfig {
	cfg := docsConfig{
		Load:     docdata.Load,
		Terminal: term.IsTerminal(int(os.Stdin.Fd())) && term.IsTerminal(int(os.Stdout.Fd())),
		NoColor:  os.Getenv("NO_COLOR") != "",
		Stderr:   os.Stderr,
	}
	if len(args) > 0 {
		cfg.Key = args[0]
	}
	return cfg
}

// runDocs runs --docs, and returns the exit status (section 10 of specs/docs-tui.md):
//
//   - 0 when the user quit.
//   - 2 when there is no terminal, when the binary has no documentation or it cannot be
//     loaded, and when the viewer failed, which includes a panic.
//   - 128 plus the number of the signal, when SIGINT, SIGTERM or SIGHUP ended it. Nothing is
//     printed then.
//
// However the viewer ends, the terminal is as it was before (V20). A SIGQUIT ends the process
// as it ends any Go program, with the dump of its goroutines, after the terminal is given back.
func runDocs(cfg docsConfig) int {
	if !cfg.Terminal {
		fmt.Fprintln(cfg.Stderr, "Error: --docs needs a terminal; use --doc-get or --doc-search")
		return 2
	}
	docs, ok := docLoad(cfg.Load, cfg.Stderr)
	if !ok {
		return 2
	}

	ctx, cancel := context.WithCancelCause(context.Background())
	defer cancel(nil)
	defer cancelOnTermination(cancel)()

	// Bubble Tea reads NO_COLOR as a boolean, so "yes" would not be one for it: with the ASCII
	// profile the program drops every color, and keeps the attributes.
	opts := []tea.ProgramOption{tea.WithContext(ctx), tea.WithoutSignalHandler()}
	if cfg.NoColor {
		opts = append(opts, tea.WithColorProfile(colorprofile.Ascii))
	}
	app := viewer.New(viewer.Config{Docs: docs, Key: cfg.Key, Colors: !cfg.NoColor})

	err := docsRunProgram(tea.NewProgram(app, opts...), cancel)
	t, ok := context.Cause(ctx).(terminated)
	if ok {
		return 128 + int(t.Signal)
	}
	if err != nil {
		fmt.Fprintf(cfg.Stderr, "Error: %v\n", err)
		return 2
	}
	return 0
}

// docsRunProgram runs the program of the viewer until it ends, and returns its error. It takes
// the signals that cancelOnTermination leaves: a SIGINT from outside, which ends the program
// through cancel, and a SIGQUIT, which Bubble Tea does not see and which would leave the
// terminal as the viewer had it. On that one the terminal is given back first, and then the
// signal is taken as it is anywhere else.
func docsRunProgram(program *tea.Program, cancel context.CancelCauseFunc) error {
	interrupts := make(chan os.Signal, 1)
	signal.Notify(interrupts, os.Interrupt)
	defer signal.Stop(interrupts)
	quits := make(chan os.Signal, 1)
	signal.Notify(quits, syscall.SIGQUIT)
	defer signal.Stop(quits)

	done := make(chan struct{})
	var wg sync.WaitGroup
	wg.Go(func() {
		select {
		case <-interrupts:
			cancel(terminated{syscall.SIGINT})
		case <-done:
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
		case <-done:
		}
	})

	_, err := program.Run()
	close(done)
	wg.Wait()
	return err
}
