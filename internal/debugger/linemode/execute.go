package linemode

import (
	"context"
	"errors"
	"io"
	"strings"
	"sync"

	"github.com/dcaiafa/bag3l/internal/debugger/client"
	"github.com/dcaiafa/bag3l/internal/debugger/cmdlang"
	"github.com/dcaiafa/bag3l/internal/debugger/cmds"
)

// The commands that the front end runs for itself, to show what it shows. They are made
// here, as the parser would make them, so that nothing is parsed when the program starts.
var (
	cmdArgs        = &cmdlang.Command{Name: "args", Args: cmdlang.NoArgs{}, Raw: "args"}
	cmdDisassemble = &cmdlang.Command{Name: "disassemble", Args: cmdlang.DisassembleArgs{}, Raw: "disassemble"}
	cmdFrame       = &cmdlang.Command{Name: "frame", Args: cmdlang.FrameArgs{}, Raw: "frame"}
	cmdPause       = &cmdlang.Command{Name: "pause", Args: cmdlang.NoArgs{}, Raw: "pause"}
)

// waits says whether the command waits for the program to stop or to exit, which is to
// say that what it answers is the stop or the exit.
func waits(name string) bool {
	switch name {
	case "continue", "next", "step", "nexts", "steps", "nexti", "stepi", "finish", "pause", "restart", "kill":
		return true
	}
	return false
}

// resumes says whether the command resumes the program from the stop that it is in.
// The session does not say that the program runs until the debuggee has answered the
// request, or told it by the continued event.
func resumes(name string) bool {
	switch name {
	case "continue", "next", "step", "nexts", "steps", "nexti", "stepi", "finish":
		return true
	}
	return false
}

// outcome is how a command ended.
type outcome struct {
	res cmds.Result
	err error

	// held are the stops and the exit that the session told while a command that waits
	// for the program ran, which the command is the answer to if it ended with a stop or
	// an exit (a step with a count has stopped at each of its steps), and which are news
	// of their own if it did not.
	held []client.Notification

	// interrupted says that Ctrl-C ended the wait.
	interrupted bool
}

// run executes a command and shows the answer. consent is given already if confirmed is
// true. where is the place of the command in a script, for the error. It returns the
// error of the command, which has been shown.
func (f *Frontend) run(ctx context.Context, cmd *cmdlang.Command, confirmed bool, where string) error {
	o := f.execute(ctx, cmd, confirmed)
	if o.interrupted && errors.Is(o.err, context.Canceled) && f.sess.State().Kind == client.StateRunning {
		// Ctrl-C ended the wait for the program, which goes on: it means pause (spec 14).
		next := f.execute(ctx, cmdPause, false)
		next.held = append(o.held, next.held...)
		o = next
	}
	return f.conclude(ctx, cmd, o, where)
}

// execute runs the command, and shows what the session tells meanwhile: the output of the
// program, and a stop or an exit that no command waits for. Ctrl-C ends the command's
// context, which is how a wait for the program ends (spec 14).
//
// A command that resumes the program is not cut short until the session says that it
// runs, or has stopped again: before that the request may not have been sent, or its
// answer not read, and ending the command then would drop the resume, or leave the
// program running with the session saying that it is stopped, and neither is paused by
// the Ctrl-C that came right after continue. The first Ctrl-C waits for the program to
// run, and ends the wait then, which pauses it; a second one ends the command at once.
func (f *Frontend) execute(ctx context.Context, cmd *cmdlang.Command, confirmed bool) outcome {
	f.drain(ctx) // What happened before the command is shown before its answer.
	f.waiting, f.held, f.quitting = waits(cmd.Name), nil, cmd.Name == "quit"

	leaving := resumes(cmd.Name) && f.sess.State().Kind == client.StateStopped
	deferred := false // A Ctrl-C is waiting for the program to leave the stop.

	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	done := make(chan outcome, 1)
	var wg sync.WaitGroup
	defer wg.Wait()
	wg.Go(func() {
		var o outcome
		if confirmed {
			o.res, o.err = f.ex.ExecuteConfirmed(runCtx, cmd)
		} else {
			o.res, o.err = f.ex.Execute(runCtx, cmd)
		}
		done <- o
	})

	interrupted := false
	ctxDone := ctx.Done()
	for {
		select {
		case o := <-done:
			// The executor was told of a stop as this front end was, by the session, which
			// holds its lock while it tells them all. When State has the lock, they have been.
			_ = f.sess.State()
			f.drain(ctx)
			o.held, f.held = f.held, nil
			o.interrupted = interrupted
			f.waiting, f.quitting = false, false
			return o
		case n, ok := <-f.notes():
			if !ok {
				_ = f.notesEnded()
				continue
			}
			f.handle(ctx, n)
			if leaving && leftStop(n) {
				leaving = false
				// A program that has stopped again, or exited, is not paused: its stop is
				// the answer of the command.
				if deferred && f.sess.State().Kind == client.StateRunning {
					cancel()
				}
			}
		case <-f.interrupts:
			interrupted = true
			if leaving && !deferred {
				deferred = true
				continue
			}
			cancel()
		case <-ctxDone:
			cancel()
			ctxDone = nil
		}
	}
}

// leftStop says whether the notification is the session telling that the program is not
// stopped any more: it runs, or has exited, or the connection is gone.
func leftStop(n client.Notification) bool {
	change, ok := n.(client.StateChanged)
	return ok && change.State.Kind != client.StateStopped
}

// drain shows the notifications that are waiting.
func (f *Frontend) drain(ctx context.Context) {
	for {
		select {
		case n, ok := <-f.notes():
			if !ok {
				_ = f.notesEnded()
				return
			}
			f.handle(ctx, n)
		default:
			return
		}
	}
}

// conclude shows how a command ended, and does what the answer asks of the front end:
// quit, ask for consent, run the commands of a file.
func (f *Frontend) conclude(ctx context.Context, cmd *cmdlang.Command, o outcome, where string) error {
	switch o.res.(type) {
	case cmds.Stop, cmds.Exited:
		o.held = nil // The command was told of them, and answers.
	}
	for _, n := range o.held {
		f.handle(ctx, n)
	}

	if o.err != nil {
		canceled := errors.Is(o.err, context.Canceled)
		switch {
		case canceled && ctx.Err() != nil:
			// The wait was cut short because the debugger is ending (a signal): that is
			// no failure of the command, and whoever ended it says so.
		case canceled && o.interrupted:
			f.say("Interrupted")
		default:
			f.emit(func(r renderer) string { return r.failure(where, o.err) })
		}
		return o.err
	}

	switch res := o.res.(type) {
	case cmds.ConfirmationNeeded:
		if !f.confirm(ctx, res) {
			f.say("Not confirmed")
			return nil
		}
		return f.run(ctx, cmd, true, where)
	case cmds.RunScript:
		err := f.source(ctx, res.File)
		var failed *ScriptError
		switch {
		case err == nil:
			f.emit(func(r renderer) string { return r.result(cmd.Name, res, nil) })
		case !errors.As(err, &failed): // A command of the file that failed has been shown.
			f.emit(func(r renderer) string { return r.failure(where, err) })
		}
		return err
	case cmds.Quit:
		f.quit, f.quitRes = true, res
		f.emit(func(r renderer) string { return r.result(cmd.Name, res, nil) })
		return nil
	case cmds.Stop, cmds.Exited:
		f.settle(ctx) // The output of the program that came before it is shown first.
	}

	at := f.looker().placeFor(ctx, o.res)
	f.emit(func(r renderer) string { return r.result(cmd.Name, o.res, at) })
	f.reportDisplays(at)
	f.noticeSlowdown()
	return nil
}

// confirm asks the user to agree to what a command does, and says whether they do. From
// an input that is not a terminal the answer is yes: nobody is there to ask.
func (f *Frontend) confirm(ctx context.Context, c cmds.ConfirmationNeeded) bool {
	q := question(c) + " (y or n) "
	if !f.inTerm {
		f.say(q + "[answered y; input is not a terminal]")
		return true
	}
	line, err := f.nextLine(ctx, q, true)
	answer := strings.ToLower(strings.TrimSpace(line))
	return err == nil && (answer == "y" || answer == "yes")
}

// interrupted is what Ctrl-C does when no command is waiting for the program: it pauses
// it if it runs, and otherwise there is nothing to stop, and the prompt is shown again
// on a line of its own (the terminal has echoed ^C). The editor shows the prompt again
// as it asks for the next line, after the Ctrl-C that is a key of its own.
func (f *Frontend) interrupted(ctx context.Context) {
	if f.sess.State().Kind == client.StateRunning {
		_ = f.run(ctx, cmdPause, false, "")
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.prompting && f.ed == nil {
		_, _ = io.WriteString(f.out, "\n"+f.promptText)
	}
}
