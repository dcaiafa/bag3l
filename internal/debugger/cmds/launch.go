package cmds

import (
	"context"
	"fmt"

	"github.com/dcaiafa/bag3l/internal/debugger/cmdlang"
)

// Launch is what the commands of launch mode need of the code that started the
// debuggee (bag3l --debug, T4.4). The executor of an attach has none, and answers
// these commands with ErrLaunchOnly.
type Launch interface {
	// Restart ends the debuggee, starts the program again with the same arguments,
	// attaches the session to the new debuggee (Session.Reattach, which sends it the
	// breakpoints and the error filters), and starts the program (Session.Start, with
	// a stop at the entry if that is what the session had). It returns when that is
	// done, and the executor then waits for the program to stop or to exit.
	Restart(ctx context.Context) error

	// Signal delivers a signal to the debuggee process: "SIGINT" or "SIGTERM".
	Signal(ctx context.Context, name string) error

	// Stdin sends text to the standard input of the debuggee. It ends with the
	// newline.
	Stdin(ctx context.Context, text string) error
}

// launchCommand runs restart, signal and stdin, which are the Launch's.
func (e *Executor) launchCommand(ctx context.Context, cmd *cmdlang.Command) (Result, error) {
	if e.launch == nil {
		return nil, ErrLaunchOnly
	}
	switch cmd.Name {
	case "restart":
		return e.restart(ctx)
	case "signal":
		args, err := argsOf[cmdlang.SignalArgs](cmd)
		if err != nil {
			return nil, err
		}
		if args.Signal != "SIGINT" && args.Signal != "SIGTERM" {
			return nil, fmt.Errorf("%s cannot be sent: only SIGINT and SIGTERM can", args.Signal)
		}
		err = e.launch.Signal(ctx, args.Signal)
		if err != nil {
			return nil, err
		}
		return Signaled{Signal: args.Signal}, nil
	default:
		args, err := argsOf[cmdlang.StdinArgs](cmd)
		if err != nil {
			return nil, err
		}
		text := args.Text + "\n"
		err = e.launch.Stdin(ctx, text)
		if err != nil {
			return nil, err
		}
		return StdinSent{Bytes: len(text)}, nil
	}
}

// restart has the Launch start the program again, and waits for it to stop or to
// exit, as a command that runs the program does.
func (e *Executor) restart(ctx context.Context) (Result, error) {
	sub := e.sess.Subscribe()
	defer sub.Unsubscribe()
	err := e.launch.Restart(ctx)
	if err != nil {
		return nil, err
	}
	e.ClearView()
	return e.await(ctx, sub, waitOpts{afterRestart: true})
}
