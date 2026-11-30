package main

import (
	"os"
	"os/signal"
	"sync"
	"syscall"

	"golang.org/x/term"
)

// stdTTY is the terminal that the standard input and output are, which the line editor of
// line mode puts in raw mode while it reads a line (linemode.TTY).
type stdTTY struct {
	in, out int // The file descriptors of the input and of the output.
}

func (t stdTTY) Size() (width, height int, err error) {
	return term.GetSize(t.out)
}

// MakeRaw puts the terminal in raw mode, and returns the function that puts it back as it
// was. A signal that ends the process while the terminal is raw puts it back too, and is
// then given to the process again as if nothing had been done: a program that handles it
// (debug does SIGTERM and SIGHUP, to end its debuggee) goes on to, and any other is ended
// by it as it would have been.
func (t stdTTY) MakeRaw() (restore func() error, err error) {
	state, err := term.MakeRaw(t.in)
	if err != nil {
		return nil, err
	}

	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGTERM, syscall.SIGHUP, syscall.SIGQUIT)
	done := make(chan struct{})

	var once sync.Once
	var restoreErr error
	restore = func() error {
		once.Do(func() {
			signal.Stop(signals)
			close(done)
			restoreErr = term.Restore(t.in, state)
		})
		return restoreErr
	}

	go func() {
		select {
		case sig := <-signals:
			_ = restore() // Which stops this channel from taking the signal.
			p, err := os.FindProcess(os.Getpid())
			if err == nil {
				_ = p.Signal(sig)
			}
		case <-done:
		}
	}()
	return restore, nil
}
