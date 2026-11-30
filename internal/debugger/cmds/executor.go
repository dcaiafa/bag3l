package cmds

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/dcaiafa/bag3l/internal/debugger/client"
	"github.com/dcaiafa/bag3l/internal/debugger/cmdlang"
)

// Config is the input to New. It is not retained.
type Config struct {
	// Session is the debugging session that the commands run against. Required. The
	// executor does not close it.
	Session *client.Session

	// Launch gives the commands that only launch mode has. Nil in attach mode, which
	// also is how the executor knows what quit does.
	Launch Launch

	// Reconnect is what reconnect does, in attach mode: it connects to the debuggee again,
	// with what the first connection was made with, and gives the new connection to the
	// session (Session.Reconnect does that). Nil if the debugger cannot connect again: it
	// launched the debuggee, or no one knows where it listens.
	Reconnect func(ctx context.Context) error
}

// Executor runs parsed commands of the command language (internal/debugger/cmdlang)
// against a session, and answers each with a Result. It is safe for concurrent use:
// pause may be executed while another command waits for the program to stop. Create
// it with New. The package documentation is the reference.
type Executor struct {
	sess      *client.Session
	launch    Launch
	reconnect func(ctx context.Context) error

	mu     sync.Mutex
	view   *View    // What the user looks at, if a command said so (SetView).
	listed *listing // What the last list command showed, which the next one may continue.

	// catchMu makes the changes of the error filters that catch makes one after the other.
	catchMu sync.Mutex
}

// New returns an executor for the session of cfg.
func New(cfg Config) (*Executor, error) {
	if cfg.Session == nil {
		return nil, errors.New("cmds: an executor needs a session")
	}
	return &Executor{sess: cfg.Session, launch: cfg.Launch, reconnect: cfg.Reconnect}, nil
}

// Execute runs one command, and returns its answer, or an *Error. A command that
// runs the program waits for it to stop or to exit, and stops waiting when ctx is
// done: the error is then that of ctx, the program is still running and the session
// is as it was, so a front end that cancels the wait on Ctrl-C goes on with pause.
//
// A command that is not implemented yet fails with ErrNotAvailableYet. IgnoreFailure
// of the command is for the caller that runs scripts: Execute does not look at it.
func (e *Executor) Execute(ctx context.Context, cmd *cmdlang.Command) (Result, error) {
	return e.execute(ctx, cmd, false)
}

// ExecuteConfirmed is Execute with the user's consent to what the command asks to be
// confirmed: the answer of a command is ConfirmationNeeded when it is not given. It
// is the same as Execute for a command that asks for no confirmation.
func (e *Executor) ExecuteConfirmed(ctx context.Context, cmd *cmdlang.Command) (Result, error) {
	return e.execute(ctx, cmd, true)
}

func (e *Executor) execute(ctx context.Context, cmd *cmdlang.Command, confirmed bool) (Result, error) {
	if cmd == nil {
		return nil, errors.New("cmds: no command")
	}
	res, err := e.dispatch(ctx, cmd, confirmed)
	if err != nil {
		return nil, failure(cmd.Name, err)
	}
	return res, nil
}

// dispatch sends the command to the code of its group. To add a command, add it to
// the case of its group and write the method that runs it; the arguments are
// cmd.Args, as argsOf gets them.
func (e *Executor) dispatch(ctx context.Context, cmd *cmdlang.Command, confirmed bool) (Result, error) {
	switch cmd.Name {
	// Execution.
	case "continue", "next", "step", "nexts", "steps", "nexti", "stepi", "finish",
		"pause", "kill", "detach", "quit":
		return e.execution(ctx, cmd, confirmed)
	case "restart", "signal", "stdin":
		return e.launchCommand(ctx, cmd)
	case "reconnect":
		return e.reconnectCommand(ctx)

	// Breakpoints.
	case "break", "breakpoints", "delete", "enable", "disable", "clear":
		return e.breakpoints(ctx, cmd, confirmed)
	case "catch":
		return e.catch(ctx, cmd)
	case "watch":
		return e.watch(ctx, cmd)

	// Stack and coroutines.
	case "backtrace", "frame", "up", "down", "coroutines", "coroutine":
		return e.stack(ctx, cmd)

	// Data.
	case "locals", "args", "captures", "globals", "stack", "regs":
		return e.data(ctx, cmd)
	case "print", "set", "whatis", "display", "undisplay":
		return e.evaluation(ctx, cmd)

	// Code.
	case "list":
		return e.list(ctx, cmd)
	case "disassemble":
		return e.disassemble(ctx, cmd)
	case "info":
		return e.info(ctx, cmd)
	case "status":
		return e.status(ctx)

	// Client.
	case "mode", "source", "layout", "focus", "help":
		return e.ui(cmd)

	default:
		return nil, fmt.Errorf("internal error: %q is not a command of the command table", cmd.Name)
	}
}

// argsOf returns the arguments of the command as the type that its name says they
// are. A command that cmdlang parsed always has it: a mismatch is the mistake of a
// caller that built the command by hand.
func argsOf[T cmdlang.Args](cmd *cmdlang.Command) (T, error) {
	args, ok := cmd.Args.(T)
	if !ok {
		var zero T
		return zero, fmt.Errorf("internal error: the arguments of %s are %T, not %T", cmd.Name, cmd.Args, zero)
	}
	return args, nil
}

// needStop returns the run state, which is that of a stop that the session has
// fetched, or the error that says why the command that needs one cannot run: the
// running-state rule of spec 14.
func (e *Executor) needStop() (client.RunState, error) {
	st := e.sess.State()
	if st.Kind != client.StateStopped {
		return st, stateCause(st)
	}
	if e.sess.Selection().Coroutine == 0 {
		return st, errStopNotFetched
	}
	return st, nil
}
