package tui

import (
	"context"
	"errors"
	"fmt"
	"slices"

	tea "charm.land/bubbletea/v2"
	"github.com/dcaiafa/bag3l/internal/debugger/client"
	"github.com/google/go-dap"
)

// This file is what the keys of the Variables pane do with the variable that the cursor is on: edit it,
// set a data breakpoint on it, copy it, print it, and watch it.

// variablesSlowdownNotice is what the user is told when a watchpoint becomes active and none was (spec 9.5,
// and E4, which measured 3x to 6x for a global and up to 14x for a local variable of the running frame).
const variablesSlowdownNotice = "While a watchpoint is enabled, the program runs several times slower, and ten times or more when it is on a local variable."

// variablesSetTag tags the request that assigns a variable: label says which, for the message.
type variablesSetTag struct{ label string }

// variablesWatchTag tags the request that sets a data breakpoint: expr is what it watches.
type variablesWatchTag struct{ expr string }

// variablesWatchResult is the answer of that request: the entry of the list, and whether it is the first
// watchpoint that is enabled.
type variablesWatchResult struct {
	bp    client.Breakpoint
	first bool
}

// variablesNotWatchable is the error of a variable that the debuggee says cannot be watched, and why.
type variablesNotWatchable struct{ name, reason string }

func (e *variablesNotWatchable) Error() string { return "cannot watch " + e.name + ": " + e.reason }

// variablesErrUnsupported is the error of a debuggee that has no data breakpoints.
var variablesErrUnsupported = errors.New("the debuggee does not support data breakpoints")

// variablesLabel is what the messages call a variable: its expression if it has one, and else its name.
func variablesLabel(e TreeEntry, ref variablesRef) string {
	if ref.evalName != "" {
		return ref.evalName
	}
	return e.Name
}

// variable returns the entry that the cursor is on, with its Ref and that of its container, if it is a
// variable: a scope is not, and neither is a row that is not a node.
func (p *VariablesPane) variable() (e TreeEntry, ref, parent variablesRef, ok bool) {
	e, ok = p.Cursor()
	if !ok {
		return e, ref, parent, false
	}
	ref, _ = e.Ref.(variablesRef)
	if ref.scope || e.Parent == nil {
		return e, ref, parent, false
	}
	parent, _ = e.Parent.Ref.(variablesRef)
	return e, ref, parent, true
}

// edit is value.edit: the prompt with the value of the variable, and the assignment when it is answered.
func (p *VariablesPane) edit() (bool, tea.Cmd) {
	e, ref, parent, ok := p.variable()
	if !ok {
		return true, p.env.Flash("no variable to edit")
	}
	label := variablesLabel(e, ref)
	if ref.readOnly {
		return true, p.env.Flash(label + " is read-only")
	}
	return true, p.env.PromptWith(PromptMsg{
		Label:   "set " + label + " = ",
		Initial: e.Value,
		Submit:  func(text string) tea.Cmd { return p.set(parent.ref, ref.name, text, label) },
	})
}

// set returns the request that makes the variable called name, of the container that ref is the reference
// of, the value of the expression text: setVariable, which the debuggee evaluates in the scope of the frame.
func (p *VariablesPane) set(container int, name, text, label string) tea.Cmd {
	s := p.env.Session()
	p.own++
	return p.env.Async(PaneVariables, variablesSetTag{label: label}, func(ctx context.Context) (any, error) {
		var body dap.SetVariableResponseBody
		err := s.Query(ctx, func(ctx context.Context, conn *client.Conn) error {
			if conn == nil {
				return variablesErrNoConn
			}
			var err error
			body, err = conn.SetVariable(ctx, dap.SetVariableArguments{VariablesReference: container, Name: name, Value: text})
			return err
		})
		return body, err
	})
}

// onSet shows why an assignment failed, or reads the frame again after one that worked: the expression may
// have changed more than the variable.
func (p *VariablesPane) onSet(tag variablesSetTag, msg ResponseMsg) tea.Cmd {
	if msg.Err != nil {
		return p.env.FlashError(tag.label + ": " + treeErrorText(msg.Err))
	}
	return p.refresh()
}

// watchpoint is value.data_breakpoint: it asks the debuggee whether the variable can be watched, in the
// stop that the user is looking at, and sets the data breakpoint for the location that it names.
func (p *VariablesPane) watchpoint() (bool, tea.Cmd) {
	e, ref, parent, ok := p.variable()
	if !ok {
		return true, p.env.Flash("no variable to watch")
	}
	expr := variablesLabel(e, ref)
	s := p.env.Session()
	p.own++
	return true, p.env.Async(PaneVariables, variablesWatchTag{expr: expr}, func(ctx context.Context) (any, error) {
		var info dap.DataBreakpointInfoResponseBody
		err := s.Query(ctx, func(ctx context.Context, conn *client.Conn) error {
			if conn == nil {
				return variablesErrNoConn
			}
			if !conn.Capabilities().SupportsDataBreakpoints {
				return variablesErrUnsupported
			}
			var err error
			info, err = conn.DataBreakpointInfo(ctx, dap.DataBreakpointInfoArguments{VariablesReference: parent.ref, Name: ref.name})
			return err
		})
		if err != nil {
			return nil, err
		}
		id, watchable := info.DataId.(string)
		if !watchable {
			return nil, &variablesNotWatchable{name: expr, reason: info.Description}
		}
		first := !slices.ContainsFunc(s.Breakpoints(), func(b client.Breakpoint) bool {
			return b.Kind == client.DataBreakpoint && b.Enabled
		})
		bp, err := s.AddDataBreakpoint(ctx, client.DataBreakpointRequest{Expr: expr, DataID: id, Description: info.Description})
		if err != nil {
			// The list has it, and sends it again with the next edit.
			return nil, fmt.Errorf("watchpoint %d is in the list, but the debuggee was not told: %w", bp.ID, err)
		}
		return variablesWatchResult{bp: bp, first: first}, nil
	})
}

// onWatchpoint says what became of the data breakpoint: why it was not set, or which it is and, for the first
// one that is enabled, what it costs.
func (p *VariablesPane) onWatchpoint(tag variablesWatchTag, msg ResponseMsg) tea.Cmd {
	if msg.Err != nil {
		return p.env.FlashError(treeErrorText(msg.Err))
	}
	res, _ := msg.Value.(variablesWatchResult)
	bp := res.bp
	if !bp.Verified {
		text := fmt.Sprintf("watchpoint %d on %s is not bound", bp.ID, tag.expr)
		if bp.Message != "" {
			text += ": " + bp.Message
		}
		return p.env.FlashError(text)
	}
	what := bp.Description
	if what == "" {
		what = tag.expr
	}
	cmds := []tea.Cmd{p.env.Flash(fmt.Sprintf("watchpoint %d: %s", bp.ID, what))}
	if res.first {
		cmds = append(cmds, p.env.Echo(variablesSlowdownNotice))
	}
	return tea.Batch(cmds...)
}

// copyValue is value.copy: the value as the row shows it, made safe, goes to the clipboard.
func (p *VariablesPane) copyValue() (bool, tea.Cmd) {
	e, ok := p.Cursor()
	if !ok || e.Value == "" {
		return true, p.env.Flash("no value to copy")
	}
	text := SanitizeText(e.Value)
	return true, tea.Batch(tea.SetClipboard(text), p.env.Flash(fmt.Sprintf("copied %d bytes", len(text))))
}

// printValue is value.print: the command that prints the variable, in the console.
func (p *VariablesPane) printValue() (bool, tea.Cmd) {
	e, ref, _, ok := p.variable()
	if !ok || ref.evalName == "" {
		return true, p.env.Flash(p.noExpression(e, ok, "print"))
	}
	return true, p.env.Exec("print " + ref.evalName)
}

// watch is watch.add_cursor: the variable becomes a watch expression.
func (p *VariablesPane) watch() (bool, tea.Cmd) {
	e, ref, _, ok := p.variable()
	if !ok || ref.evalName == "" {
		return true, p.env.Flash(p.noExpression(e, ok, "watch"))
	}
	p.env.Session().AddWatch(ref.evalName)
	return true, p.env.Flash("watching " + ref.evalName)
}

// noExpression says why a variable cannot be printed or watched.
func (p *VariablesPane) noExpression(e TreeEntry, isVariable bool, verb string) string {
	if !isVariable {
		return "no variable to " + verb
	}
	return fmt.Sprintf("%s has no expression to %s", e.Name, verb)
}
