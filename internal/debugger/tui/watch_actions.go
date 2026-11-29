package tui

import (
	"context"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/dcaiafa/bag3l/internal/debugger/client"
	"github.com/google/go-dap"
)

// This file is what the keys of the Watch pane do: add an expression, delete one, and edit the one that the cursor is on
// or the value of a part of it.

// watchPrompt is the label of the prompt that asks for an expression.
const watchPrompt = "watch: "

// add is watch.add: the prompt for the expression, which is added to the list of the session when it is answered. The
// list tells of the change, and the pane shows it then.
func (p *WatchPane) add() (bool, tea.Cmd) {
	return true, p.env.Prompt(watchPrompt, "", func(text string) tea.Cmd {
		text = strings.TrimSpace(text)
		if text == "" {
			return p.env.Flash("no expression: nothing was added")
		}
		p.reveal = p.env.Session().AddWatch(text).ID
		return nil
	})
}

// watched returns the entry that the cursor is on and the id of its watch, if it is the row of a watch expression,
// and not a part of a value or a row that is not a node.
func (p *WatchPane) watched() (TreeEntry, int, bool) {
	e, ok := p.Cursor()
	if !ok || e.Parent != nil {
		return e, 0, false
	}
	id, err := strconv.Atoi(e.Key) // The key of a root is the id of its watch.
	return e, id, err == nil
}

// remove is item.delete: the expression that the cursor is on is taken off the list of the session.
func (p *WatchPane) remove() (bool, tea.Cmd) {
	_, id, ok := p.watched()
	if !ok {
		return true, p.env.Flash("the cursor is not on a watch expression")
	}
	if !p.env.Session().RemoveWatch(id) {
		return true, p.env.Flash("the watch is gone")
	}
	return true, nil
}

// edit is value.edit: the expression of the watch that the cursor is on, or the value of the part of one.
func (p *WatchPane) edit() (bool, tea.Cmd) {
	e, id, ok := p.watched()
	switch {
	case ok:
		return true, p.env.Prompt(watchPrompt, e.Name, func(text string) tea.Cmd { return p.replace(id, e.Name, text) })
	case e.Parent != nil:
		return true, p.editValue(e)
	}
	return true, p.env.Flash("no watch to edit")
}

// replace makes text the expression of the watch that has the id: the session has no call that changes one, so the
// watch is removed and the text is added, at the end of the list.
func (p *WatchPane) replace(id int, old, text string) tea.Cmd {
	text = strings.TrimSpace(text)
	switch {
	case text == "":
		return p.env.Flash("no expression: the watch is as it was")
	case text == old:
		return nil
	}
	s := p.env.Session()
	if !s.RemoveWatch(id) {
		return p.env.Flash("the watch is gone")
	}
	p.reveal = s.AddWatch(text).ID
	return nil
}

// editValue is the prompt that assigns a part of a value, as the Variables pane's: it has the value in it, and the
// text that the user enters goes to setVariable, with the reference of the container and the name of the part.
func (p *WatchPane) editValue(e TreeEntry) tea.Cmd {
	ref, _ := e.Ref.(variablesRef)
	parent, _ := e.Parent.Ref.(variablesRef)
	label := variablesLabel(e, ref)
	if ref.readOnly {
		return p.env.Flash(label + " is read-only")
	}
	return p.env.PromptWith(PromptMsg{
		Label:   "set " + label + " = ",
		Initial: e.Value,
		Submit:  func(text string) tea.Cmd { return p.set(parent.ref, ref.name, text, label) },
	})
}

// set returns the request that makes the part called name, of the container that has the reference, the value of
// the expression text: setVariable, which the debuggee evaluates in the scope of the frame.
func (p *WatchPane) set(container int, name, text, label string) tea.Cmd {
	s := p.env.Session()
	p.own++
	return p.env.Async(PaneWatch, watchSetTag{label: label}, func(ctx context.Context) (any, error) {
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

// onSet shows why an assignment failed, or evaluates the expressions again after one that worked: the expression
// may have changed more than the part.
func (p *WatchPane) onSet(tag watchSetTag, msg ResponseMsg) tea.Cmd {
	if msg.Err != nil {
		return p.env.FlashError(tag.label + ": " + treeErrorText(msg.Err))
	}
	p.round++
	return p.ask()
}
