package tui

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"

	tea "charm.land/bubbletea/v2"
	"github.com/dcaiafa/bag3l/internal/debugger/client"
	"github.com/google/go-dap"
)

// This file is what the Watch pane knows of the values of its expressions: what it asks the debuggee for, what comes
// back, and the roots of the tree that it makes of the list and the values.

// watchContext is the context of the evaluation of a watch expression (spec 13.3): the one that the debuggee gives a
// second.
const watchContext = "watch"

// watchValue is what the debuggee answered for one watch expression.
type watchValue struct {
	round int                      // The round that it was asked in.
	body  dap.EvaluateResponseBody // The value, if the expression has one.
	err   string                   // Why it has none, in one line: it is empty if the expression has one.
}

// watchEvalTag tags the request that evaluates expressions: the round that it is for, the frame, as the tree
// remembers the values by it (variablesFrameKey), and the watches that it evaluates, by id, in the order of the answer.
type watchEvalTag struct {
	round int
	key   string
	ids   []int
}

// watchAnswer is the answer of that request: what each expression came to, in order. When the request fails it has
// the ones that it had done.
type watchAnswer struct{ values []watchValue }

// watchSetTag tags the request that assigns a part of a value: label says which, for the message.
type watchSetTag struct{ label string }

// watchEvaluate evaluates the expressions in the frame in one query of the session, and returns what each came to. An
// expression that fails does not end the query, since what its row says is the failure; one that the stop is the reason
// for does (the program ran, the connection is gone, the context is done), and the expressions that it did not get to
// have that error.
func watchEvaluate(ctx context.Context, s Session, list []client.Watch, frame int) (watchAnswer, error) {
	ans := watchAnswer{values: make([]watchValue, 0, len(list))}
	err := s.Query(ctx, func(ctx context.Context, conn *client.Conn) error {
		if conn == nil {
			return variablesErrNoConn
		}
		for _, w := range list {
			body, err := conn.Evaluate(ctx, dap.EvaluateArguments{Expression: w.Expr, FrameId: frame, Context: watchContext})
			switch {
			case err == nil:
				ans.values = append(ans.values, watchValue{body: body})
			case watchOwnFailure(err):
				ans.values = append(ans.values, watchValue{err: watchFailure(err)})
			case errors.Is(err, client.ErrNotStopped):
				// The program ran, and the notification of it is on its way: the answer is out of date.
				return fmt.Errorf("%w: %w", client.ErrStale, err)
			default:
				return err
			}
		}
		return nil
	})
	return ans, err
}

// watchOwnFailure says that the error of a request that evaluates is the expression's own, which its row tells, and
// not the stop's or the connection's: the debuggee answered, and not to say that the program is not stopped, has not
// started or has exited.
func watchOwnFailure(err error) bool {
	var re *client.RequestError
	return errors.As(err, &re) && !errors.Is(err, client.ErrNotStopped) && !errors.Is(err, client.ErrNotStarted) && !errors.Is(err, client.ErrExited)
}

// watchFailure returns what a row says of the failure of its expression, in one line: the first line of what the
// debuggee said, and, for a text that does not compile, that it does not, since the position in it (line:column)
// is in the expression and not in the program.
func watchFailure(err error) string {
	text := treeErrorText(err)
	if errors.Is(err, client.ErrEvalCompile) {
		text = "compile error: " + text
	}
	return text
}

// sync brings what is drawn up to date with the session: the roots are made again of the list and the values, and
// the expressions that have no value for this stop are asked for. A pane that is hidden does it when it becomes
// visible.
func (p *WatchPane) sync() tea.Cmd {
	if !p.visible {
		p.dirty = true
		return nil
	}
	p.dirty = false
	p.forgetGone()
	return tea.Batch(p.show(), p.ask())
}

// forgetGone drops the values of the watches that the list no longer has.
func (p *WatchPane) forgetGone() {
	list := p.env.Session().Watches()
	for id := range p.values {
		if !slices.ContainsFunc(list, func(w client.Watch) bool { return w.ID == id }) {
			delete(p.values, id)
		}
	}
}

// show makes the roots of the tree of the list and what is known of each watch, and returns the requests for the
// children of the ones that are open.
func (p *WatchPane) show() tea.Cmd {
	list := p.env.Session().Watches()
	roots := make([]TreeNode, len(list))
	for i, w := range list {
		roots[i] = p.root(w)
	}
	p.SetNotice("", false)
	if len(list) == 0 {
		p.SetNotice("no watch expressions: a adds one", false)
	}
	cmd := p.SetRoots(p.key, roots)
	if p.reveal != 0 {
		if slices.ContainsFunc(list, func(w client.Watch) bool { return w.ID == p.reveal }) {
			p.Tree.Handle(Action{ID: ActNavBottom}) // The new watch is the last of the list.
		}
		p.reveal = 0
	}
	return cmd
}

// root makes the root of a watch: its value, if it has one for this stop, which is open to its parts; the value that
// it had, if it is of a stop that is over; the reason that it has none; or only the expression.
func (p *WatchPane) root(w client.Watch) TreeNode {
	key := strconv.Itoa(w.ID)
	v, known := p.values[w.ID]
	switch {
	case !known:
		hint := "(not evaluated)"
		if p.stopped {
			hint = "…"
		}
		return TreeNode{Name: w.Expr, Key: key, Type: hint}
	case v.err != "":
		return TreeNode{Name: w.Expr, Key: key, Err: v.err}
	}
	n := variablesNode(dap.Variable{
		Name:               w.Expr,
		Value:              v.body.Result,
		Type:               v.body.Type,
		EvaluateName:       w.Expr,
		VariablesReference: v.body.VariablesReference,
		NamedVariables:     v.body.NamedVariables,
		IndexedVariables:   v.body.IndexedVariables,
	})
	n.Key = key
	if !p.stopped || v.round != p.round {
		n.Expandable, n.Children = false, 0 // The references are of a stop that is over: they are not to be asked for.
	}
	return n
}

// ask returns the request that evaluates the expressions that have no value for this stop, if the pane is visible,
// the program is stopped and no request is in flight.
func (p *WatchPane) ask() tea.Cmd {
	if !p.visible {
		p.dirty = true
		return nil
	}
	s := p.env.Session()
	if !p.stopped || p.evaluating || s.State().Kind != client.StateStopped {
		return nil
	}
	var need []client.Watch
	for _, w := range s.Watches() {
		v, known := p.values[w.ID]
		if !known || v.round != p.round {
			need = append(need, w)
		}
	}
	if len(need) == 0 {
		return nil
	}
	frame, key := 0, "" // No frame is the scope of the program (spec 11.1).
	f, ok := s.SelectedFrame()
	if ok {
		frame, key = f.Id, variablesFrameKey(s, f)
	}
	ids := make([]int, len(need))
	for i, w := range need {
		ids[i] = w.ID
	}
	p.evaluating = true
	p.own++
	tag := watchEvalTag{round: p.round, key: key, ids: ids}
	return p.env.Async(PaneWatch, tag, func(ctx context.Context) (any, error) {
		return watchEvaluate(ctx, s, need, frame)
	})
}

// onEvaluated keeps what came back, shows it, and asks for what is still missing.
func (p *WatchPane) onEvaluated(tag watchEvalTag, msg ResponseMsg) tea.Cmd {
	p.evaluating = false
	ans, _ := msg.Value.(watchAnswer)
	p.key = tag.key
	for i, id := range tag.ids {
		v := watchValue{err: "no answer"}
		switch {
		case i < len(ans.values):
			v = ans.values[i]
		case msg.Err != nil:
			v.err = watchFailure(msg.Err) // The query ended before it got to it.
		}
		v.round = tag.round
		p.values[id] = v
	}
	return p.sync()
}
