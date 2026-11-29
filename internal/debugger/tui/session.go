package tui

import (
	"context"

	"github.com/dcaiafa/bag3l/internal/debugger/client"
	"github.com/dcaiafa/bag3l/internal/debugger/cmdlang"
	"github.com/dcaiafa/bag3l/internal/debugger/cmds"
	"github.com/google/go-dap"
)

// Session is what the TUI uses of the debugging session: the accessors and the operations of
// client.Session that a front end needs, and none of the ones that start, end or replace it
// (Start, Close, Reattach, Terminate, Detach: the executor's quit does those). A *client.Session
// satisfies it, and so does the fake of package tuitest. Subscribe is left out, because the
// notifications are the bridge's (see Config.Subscribe).
//
// The accessors return snapshots and are cheap, but the operations that send a request (Query,
// SourceText, SelectCoroutine, the steps, the breakpoint list changes) wait for the debuggee: a
// pane runs them in a command (Env.Async, Env.Call), never in Update or Handle. What the session
// has is the debuggee's text: sanitize it (SanitizeText) before it is drawn.
type Session interface {
	State() client.RunState
	Mode() client.Mode
	SetMode(m client.Mode)

	Coroutines() []client.Coroutine
	Selection() client.Selection
	Stack() client.Stack
	SelectedFrame() (dap.StackFrame, bool)
	SelectCoroutine(ctx context.Context, id int) error
	SelectFrame(index int) error

	Sources() []dap.Source
	SourceText(ctx context.Context, src dap.Source) (string, error)

	// Query is for the requests about a stop (scopes, variables, evaluations): it returns
	// client.ErrStale if the program ran meanwhile.
	Query(ctx context.Context, f func(ctx context.Context, conn *client.Conn) error) error

	Continue(ctx context.Context) error
	Next(ctx context.Context, g client.Granularity) error
	StepIn(ctx context.Context, g client.Granularity) error
	StepOut(ctx context.Context) error
	Pause(ctx context.Context) error

	Breakpoints() []client.Breakpoint
	AddSourceBreakpoint(ctx context.Context, file string, line, column int) (client.Breakpoint, error)
	AddFunctionBreakpoint(ctx context.Context, name string) (client.Breakpoint, error)
	AddInstructionBreakpoint(ctx context.Context, address string) (client.Breakpoint, error)
	AddDataBreakpoint(ctx context.Context, req client.DataBreakpointRequest) (client.Breakpoint, error)
	EnableBreakpoints(ctx context.Context, ids ...int) error
	DisableBreakpoints(ctx context.Context, ids ...int) error
	DeleteBreakpoints(ctx context.Context, ids ...int) error
	ClearBreakpoints(ctx context.Context) error

	AddWatch(expr string) client.Watch
	RemoveWatch(id int) bool
	Watches() []client.Watch
}

// Executor is what the TUI uses of cmds.Executor: it runs the commands of the command language and
// answers each with a result. A *cmds.Executor satisfies it, and so does the fake of package
// tuitest. layout and focus are answered with cmds.ErrTUIOnly, and the root model carries them out
// before they reach it.
type Executor interface {
	Execute(ctx context.Context, cmd *cmdlang.Command) (cmds.Result, error)
	ExecuteConfirmed(ctx context.Context, cmd *cmdlang.Command) (cmds.Result, error)
	Displays(ctx context.Context) ([]cmds.Display, error)
	Resolve(ctx context.Context, loc cmdlang.Location) (cmds.Target, error)
	SetView(v cmds.View)
	ClearView()
	Current() (cmds.View, error)
}

// Subscription is a stream of the notifications of the session: what a *client.Subscription is.
type Subscription interface {
	// C is the channel of the notifications, closed when the subscription ends. A nil channel
	// makes a subscription that is never heard (see Config.Subscribe).
	C() <-chan client.Notification

	// Err says why C was closed: client.ErrLagged if the session dropped the subscriber.
	Err() error

	Unsubscribe()
}

var (
	_ Session      = (*client.Session)(nil)
	_ Executor     = (*cmds.Executor)(nil)
	_ Subscription = (*client.Subscription)(nil)
)
