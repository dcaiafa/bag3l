package tuitest

import (
	"context"
	"errors"
	"slices"
	"sync"

	"github.com/dcaiafa/bag3l/internal/debugger/cmdlang"
	"github.com/dcaiafa/bag3l/internal/debugger/cmds"
	"github.com/dcaiafa/bag3l/internal/debugger/tui"
)

// Executed is a command that was run on the fake executor.
type Executed struct {
	Name      string // The canonical name of the command: "next".
	Raw       string // The command as it was written.
	Confirmed bool   // It was run with ExecuteConfirmed.
}

// errNotScripted is the error of a command that the test did not script.
var errNotScripted = errors.New("tuitest: the fake executor has no answer for this command: script it with Executor.On")

// Executor is a fake executor, which satisfies tui.Executor: it answers each command with what the
// test scripted for its name (On, OnFunc), and records the commands that it ran (Executed). A
// command that is not scripted fails.
type Executor struct {
	mu        sync.Mutex
	answers   map[string]func(ctx context.Context, cmd *cmdlang.Command, confirmed bool) (cmds.Result, error)
	executed  []Executed
	displays  []cmds.Display
	view      cmds.View
	hasView   bool
	clearings int
}

var _ tui.Executor = (*Executor)(nil)

// NewExecutor returns an executor that has no answers.
func NewExecutor() *Executor {
	return &Executor{answers: make(map[string]func(context.Context, *cmdlang.Command, bool) (cmds.Result, error))}
}

// On scripts the answer to the command that has the name: the same result and error every time.
func (e *Executor) On(name string, res cmds.Result, err error) {
	e.OnFunc(name, func(context.Context, *cmdlang.Command, bool) (cmds.Result, error) { return res, err })
}

// OnFunc scripts the answers to the command that has the name with a function, which runs on the
// goroutine of the command, and may wait for its context, as a command that waits for the program does.
func (e *Executor) OnFunc(name string, f func(ctx context.Context, cmd *cmdlang.Command, confirmed bool) (cmds.Result, error)) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.answers[name] = f
}

// SetDisplays sets what Displays answers.
func (e *Executor) SetDisplays(list ...cmds.Display) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.displays = slices.Clone(list)
}

// Executed returns the commands that were run, in order.
func (e *Executor) Executed() []Executed {
	e.mu.Lock()
	defer e.mu.Unlock()
	return slices.Clone(e.executed)
}

// ViewCleared returns how many times the application cleared the view of the executor.
func (e *Executor) ViewCleared() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.clearings
}

func (e *Executor) run(ctx context.Context, cmd *cmdlang.Command, confirmed bool) (cmds.Result, error) {
	e.mu.Lock()
	e.executed = append(e.executed, Executed{Name: cmd.Name, Raw: cmd.Raw, Confirmed: confirmed})
	answer := e.answers[cmd.Name]
	e.mu.Unlock()
	if answer == nil {
		return nil, &cmds.Error{Command: cmd.Name, Err: errNotScripted}
	}
	return answer(ctx, cmd, confirmed)
}

func (e *Executor) Execute(ctx context.Context, cmd *cmdlang.Command) (cmds.Result, error) {
	return e.run(ctx, cmd, false)
}

func (e *Executor) ExecuteConfirmed(ctx context.Context, cmd *cmdlang.Command) (cmds.Result, error) {
	return e.run(ctx, cmd, true)
}

func (e *Executor) Displays(context.Context) ([]cmds.Display, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	return slices.Clone(e.displays), nil
}

func (e *Executor) Resolve(context.Context, cmdlang.Location) (cmds.Target, error) {
	return cmds.Target{}, errNotScripted
}

func (e *Executor) SetView(v cmds.View) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.view, e.hasView = v, true
}

func (e *Executor) ClearView() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.hasView = false
	e.clearings++
}

func (e *Executor) Current() (cmds.View, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.hasView {
		return cmds.View{}, errNotScripted
	}
	return e.view, nil
}
