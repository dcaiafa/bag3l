package linemode

import (
	"context"

	"github.com/dcaiafa/bag3l/internal/debugger/client"
	"github.com/dcaiafa/bag3l/internal/debugger/cmdlang"
	"github.com/dcaiafa/bag3l/internal/debugger/cmds"
	"github.com/google/go-dap"
)

// This file is what another front end takes of line mode: the text that it writes for the answers
// of the commands, the stops and the notices, so that the TUI console says what line mode says (the
// same words, the same columns), and what has to be looked up to say it (the arguments of the
// function of a frame, its line of source, the display expressions of a stop). Each function makes
// the text of one thing and keeps no state, so the lines of the debuggee's output, which a stream
// has to keep in order, are not here.

// LookExecutor is what looking up what a frame is shown with asks of the executor: the commands
// that give the arguments and the instruction of the frame, and the display expressions. A
// *cmds.Executor satisfies it, and so does the executor of the TUI.
type LookExecutor interface {
	Execute(ctx context.Context, cmd *cmdlang.Command) (cmds.Result, error)
	Displays(ctx context.Context) ([]cmds.Display, error)
}

// LookSession is what looking up what a frame is shown with asks of the session: the mode, which
// says whether the instruction or the line of source is shown, and the text of the files. A
// *client.Session satisfies it, and so does the session of the TUI.
type LookSession interface {
	Mode() client.Mode
	Sources() []dap.Source
	SourceText(ctx context.Context, src dap.Source) (string, error)
}

var (
	_ LookExecutor = (*cmds.Executor)(nil)
	_ LookSession  = (*client.Session)(nil)
)

// looker looks up what a result shows besides its own data (see place): it is what the front end
// asks of the executor and of the session to show a stop or a frame.
type looker struct {
	ex   LookExecutor
	sess LookSession
}

func (f *Frontend) looker() looker { return looker{ex: f.ex, sess: f.sess} }

// MaxListed is how many candidates of a completion a list shows: more would push what the user
// was reading off the screen.
const MaxListed = maxListed

// Columns lays words out in columns that fit in width, filled down the columns and not across, as
// ls does, and returns the lines, each ended by a newline: how a list of candidates is shown.
func Columns(words []string, width int) string { return columns(words, width) }

// CommonPrefix returns the longest text, of whole characters, that all the words start with. There
// must be at least one word.
func CommonPrefix(words []string) string { return commonPrefix(words) }

// ResultText returns what line mode writes for the answer of a command: lines of text that each
// end with a newline, with everything that comes from the debuggee passed through Sanitize. It is
// empty for an answer that has nothing to show (Quit, RunScript and ConfirmationNeeded are for
// the front end to act on). An answer about a frame (a stop, frame, up, down, coroutine) is shown
// with what is looked up for the frame: the arguments of its function, its line of source or, in
// IL mode, its instruction, and for a stop the display expressions. That is asked of ex and sess,
// of the frame that the session has selected, and takes as long as the debuggee does: call
// ResultText on a goroutine of its own. Display expressions that could not be evaluated are
// told in a line after the text.
func ResultText(ctx context.Context, ex LookExecutor, sess LookSession, res cmds.Result) string {
	at := looker{ex: ex, sess: sess}.placeFor(ctx, res)
	return (&textRenderer{}).result("", res, at) + displaysFailureText(at)
}

// StopText returns what line mode writes for a stop that no command waited for, which the
// notification n tells of (ResultText for the stop, and the line that says that what the stop
// shows could not be fetched, if that is so). The frame that the stop selected is found in the
// session through ex, which is why StopText asks the same of ex and sess as ResultText does.
func StopText(ctx context.Context, ex LookExecutor, sess LookSession, n client.Stopped) string {
	l := looker{ex: ex, sess: sess}
	text := ResultText(ctx, ex, sess, l.stopOf(ctx, n))
	if n.Err != nil {
		text += noticeText("What the stop shows could not be fetched: " + n.Err.Error())
	}
	return text
}

// FailureText returns what line mode writes for a command that failed: "Error: ", the place in
// the script (where, which ends with ": ", or is empty for a command that was typed) and the
// text of the error.
func FailureText(where string, err error) string {
	return (&textRenderer{}).failure(where, err)
}

// RemovedText returns what line mode writes when the debuggee removes a watchpoint by itself.
func RemovedText(w cmds.WatchpointRemoved) string {
	return (&textRenderer{}).removed(w)
}

// DisconnectedText returns what line mode writes when the connection to the debuggee is lost,
// whose cause is err.
func DisconnectedText(err error) string {
	return (&textRenderer{}).disconnected(err)
}

// noticeText is a message of the front end, as a line.
func noticeText(text string) string {
	return (&textRenderer{}).notice(text)
}

// displaysFailureText is the line that says that the display expressions of the stop that was
// shown could not be evaluated, if that is so (Frontend.reportDisplays).
func displaysFailureText(at *place) string {
	if at == nil || at.displaysErr == nil {
		return ""
	}
	return noticeText("The display expressions could not be evaluated: " + at.displaysErr.Error())
}
