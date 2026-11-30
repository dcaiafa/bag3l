package tui

import (
	"context"

	tea "charm.land/bubbletea/v2"
	"github.com/dcaiafa/bag3l/internal/debugger/client"
	"github.com/google/go-dap"
)

// This file is what the key of the IL Stack pane that is its own does: edit the value of the slot under the cursor.

// ilstackSetTag tags the request that assigns a slot, or a part of its value: label says which, for the message.
type ilstackSetTag struct{ label string }

// edit is value.edit: the prompt with the value of the slot, and the assignment when it is answered. The container of
// a slot is the scope that it is a variable of, and that of a part of its value is the value.
func (p *ILStackPane) edit() (bool, tea.Cmd) {
	e, ok := p.Cursor()
	ref, isVariable := e.Ref.(variablesRef) // The row that says how many slots are left out is not one.
	if !ok || !isVariable {
		return true, p.env.Flash("no slot to edit")
	}
	container := p.container
	if e.Parent != nil {
		parent, _ := e.Parent.Ref.(variablesRef)
		container = parent.ref
	}
	label := ref.name // What the debuggee calls it: "1 local n" for a slot, and not the name of its row.
	if ref.readOnly {
		return true, p.env.Flash(label + " is read-only")
	}
	return true, p.env.PromptWith(PromptMsg{
		Label:   "set " + label + " = ",
		Initial: e.Value,
		Submit:  func(text string) tea.Cmd { return p.set(container, ref.name, text, label) },
	})
}

// set returns the request that makes the slot, or the part of a value, called name in the container that has the
// reference, the value of the expression text: setVariable, which the debuggee evaluates in the scope of the frame.
func (p *ILStackPane) set(container int, name, text, label string) tea.Cmd {
	s := p.env.Session()
	p.own++
	return p.env.Async(PaneILStack, ilstackSetTag{label: label}, func(ctx context.Context) (any, error) {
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

// onSet shows why an assignment failed, or reads the stack again after one that worked: the expression may have
// changed more than the slot.
func (p *ILStackPane) onSet(tag ilstackSetTag, msg ResponseMsg) tea.Cmd {
	if msg.Err != nil {
		return p.env.FlashError(tag.label + ": " + treeErrorText(msg.Err))
	}
	return p.refresh()
}
