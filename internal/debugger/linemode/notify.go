package linemode

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/dcaiafa/bag3l/internal/debugger/client"
	"github.com/dcaiafa/bag3l/internal/debugger/cmds"
)

// This file is what the front end shows of what the session tells it.

// notes returns the channel of the session's notifications, which is nil once the
// session has ended the subscription: nothing is ever received from it then.
func (f *Frontend) notes() <-chan client.Notification {
	if f.sub == nil {
		return nil
	}
	return f.sub.C()
}

// notesEnded is what the front end does when the session has ended its subscription.
// One that was dropped for lagging is made again, and the user is told that some of what
// happened was missed. After a closed session there is nothing to hear any more.
func (f *Frontend) notesEnded() error {
	if errors.Is(f.sub.Err(), client.ErrLagged) {
		f.sub = f.sess.Subscribe()
		f.say("The debugger did not keep up with the debuggee, and missed some of what happened (status shows where the program is)")
		return nil
	}
	f.sub = nil
	return client.ErrSessionClosed
}

// handle shows a notification, and reports whether it ended the wait for the program: a
// stop, the exit, or the loss of the connection.
//
// What is shown of the stops and the exit depends on whether a command that waits for
// the program is running. That command is told of them, and answers with them, and what
// it answers is shown (as a stop that is shown twice would be wrong); so they are held
// until the command is done, which shows them if they turn out not to be its answer.
// The stops of a step with a count that are not the last are the ones that it passes.
// Otherwise a stop is news that nobody asked for, and is shown as it comes. The end of the
// program that quit asked for is not news, whether it comes before the command has ended
// or not: nothing is shown of it but its output, which makes what quit writes the same
// every time.
func (f *Frontend) handle(ctx context.Context, n client.Notification) (settled bool) {
	_, isOutput := n.(client.Output)
	if f.quitting && !isOutput {
		return false
	}
	switch n := n.(type) {
	case client.Output:
		f.DebuggeeOutput(n.Category, n.Text)
	case client.Stopped:
		if f.waiting {
			f.held = append(f.held, n)
			return false
		}
		f.showStop(ctx, n)
		return true
	case client.CoroutineStarted:
		f.show(ctx, func(r renderer) string { return r.coroutine(n.ID, true) })
	case client.CoroutineExited:
		f.show(ctx, func(r renderer) string { return r.coroutine(n.ID, false) })
	case client.WatchpointRemoved:
		removed := cmds.WatchpointRemovedOf(n)
		f.show(ctx, func(r renderer) string { return r.removed(removed) })
		f.noticeSlowdown()
	case client.StateChanged:
		switch n.State.Kind {
		case client.StateExited:
			if f.waiting {
				f.held = append(f.held, n)
				return false
			}
			exited := cmds.Exited{ExitCode: n.State.ExitCode}
			f.show(ctx, func(r renderer) string { return r.result("", exited, nil) })
			return true
		case client.StateDisconnected:
			// Closed is the end that was asked for. A command that waits reports the loss itself.
			if !f.waiting && !errors.Is(n.State.Err, client.ErrClosed) {
				f.show(ctx, func(r renderer) string { return r.disconnected(n.State.Err) })
			}
			return true
		}
	}
	return false
}

// slowdownNotice is what the user is told when the first watchpoint is enabled (spec 9.5).
const slowdownNotice = "While a watchpoint is enabled, the program runs several times slower."

// noticeSlowdown tells the user that the program runs slower while a watchpoint is enabled,
// when one becomes active and none was: once, and not at every stop. The notice is made
// again for the first watchpoint that is active after there were none. A watchpoint is
// active if the debuggee watches the location, which it says when it is set.
func (f *Frontend) noticeSlowdown() {
	active := slices.ContainsFunc(f.sess.Breakpoints(), func(b client.Breakpoint) bool {
		return b.Kind == client.DataBreakpoint && b.Enabled && b.Verified
	})
	switch {
	case !active:
		f.slowNoticed = false
	case !f.slowNoticed:
		f.slowNoticed = true
		f.say(slowdownNotice)
	}
}

// showStop shows a stop that no command waited for. The notification has the reason
// of the stop and the session has the frame that it selected.
func (f *Frontend) showStop(ctx context.Context, n client.Stopped) {
	l := f.looker()
	stop := l.stopOf(ctx, n)
	at := l.placeFor(ctx, stop) // With the display expressions, which the stop shows (spec 17).
	f.show(ctx, func(r renderer) string { return r.result("", stop, at) })
	f.reportDisplays(at)
	if n.Err != nil {
		f.say("What the stop shows could not be fetched: " + n.Err.Error())
	}
}

// stopOf describes the stop that a notification tells of: its reason, and the frame that it
// selected, which the session has if it fetched what the stop shows.
func (l looker) stopOf(ctx context.Context, n client.Stopped) cmds.Stop {
	stop := cmds.StopOf(n.Stop)
	if n.Err == nil {
		res, err := l.ex.Execute(ctx, cmdFrame)
		shown, ok := res.(cmds.SelectedFrame)
		if err == nil && ok {
			stop.Frame = &shown.Frame
		}
	}
	return stop
}

// placeFor looks up what is shown with the frame that a result is about: nil if it is
// about none. A stop is shown with its display expressions as well, which are evaluated in
// the frame that the stop selected.
func (l looker) placeFor(ctx context.Context, res cmds.Result) *place {
	var frame *cmds.Frame
	stop := false
	switch res := res.(type) {
	case cmds.Stop:
		frame, stop = res.Frame, true
	case cmds.SelectedFrame:
		frame = &res.Frame
	case cmds.SelectedCoroutine:
		frame = res.Frame
	}
	if frame == nil {
		return nil
	}
	p := l.look(ctx, *frame)
	if stop {
		p.displays, p.displaysErr = l.displays(ctx)
	}
	return p
}

// displays evaluates the display expressions for the stop that is shown. A program that is
// not in that stop any more (it ran again, or ended, or the connection did) has nothing
// for them to be of: the stop that follows shows them, and the end is told as it is.
func (l looker) displays(ctx context.Context) ([]cmds.Display, error) {
	list, err := l.ex.Displays(ctx)
	switch {
	case err == nil:
		return list, nil
	case ctx.Err() != nil,
		errors.Is(err, client.ErrStale), errors.Is(err, client.ErrNotStopped), errors.Is(err, client.ErrNotStarted),
		errors.Is(err, client.ErrExited), errors.Is(err, client.ErrClosed), errors.Is(err, client.ErrConnectionLost):
		return nil, nil
	}
	return nil, err
}

// reportDisplays says that the display expressions of the stop that was shown could not be
// evaluated, if that is so.
func (f *Frontend) reportDisplays(at *place) {
	if at != nil && at.displaysErr != nil {
		f.say("The display expressions could not be evaluated: " + at.displaysErr.Error())
	}
}

// look finds what a frame is shown with. It is the selected frame of the session, which
// is what the commands that give the arguments and the instruction are about.
func (l looker) look(ctx context.Context, frame cmds.Frame) *place {
	p := &place{frame: frame}
	res, err := l.ex.Execute(ctx, cmdArgs)
	args, ok := res.(cmds.VariableList)
	if err == nil && ok {
		p.args, p.hasArgs = args.Variables, true
	}

	if l.sess.Mode() == client.ModeIL {
		res, err = l.ex.Execute(ctx, cmdDisassemble)
		dis, ok := res.(cmds.Disassembly)
		if err == nil && ok {
			for i, in := range dis.Instructions {
				if in.Current {
					p.instr, p.ip, p.hasInstr = in.Text, i, true
				}
			}
		}
	} else if frame.File != "" && frame.Line > 0 {
		p.source, p.hasSource = l.sourceLine(ctx, frame.File, frame.Line)
	}
	return p
}

// sourceLine returns the text of a line of a file of the program, as the debuggee has it.
func (l looker) sourceLine(ctx context.Context, file string, line int) (string, bool) {
	for _, src := range l.sess.Sources() {
		if src.Path != file {
			continue
		}
		text, err := l.sess.SourceText(ctx, src)
		if err != nil {
			return "", false
		}
		lines := strings.Split(text, "\n")
		if line > len(lines) {
			return "", false
		}
		return strings.TrimSuffix(lines[line-1], "\r"), true
	}
	return "", false
}
