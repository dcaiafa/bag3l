package tui_test

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/dcaiafa/bag3l/internal/debugger/client"
	"github.com/dcaiafa/bag3l/internal/debugger/tui"
	"github.com/dcaiafa/bag3l/internal/debugger/tui/tuitest"
	"github.com/stretchr/testify/require"
)

// treePane is a pane that is a Tree and nothing else, as the Watch and IL Stack panes are written: it embeds the
// *Tree, takes the answers to its requests with HandleResponse, and gives it the actions.
type treePane struct{ *tui.Tree }

func (p *treePane) ID() tui.PaneID                      { return tui.PaneVariables }
func (p *treePane) Title() string                       { return "Tree" }
func (p *treePane) Handle(a tui.Action) (bool, tea.Cmd) { return p.Tree.Handle(a) }

func (p *treePane) Update(msg tea.Msg) tea.Cmd {
	resp, ok := msg.(tui.ResponseMsg)
	if !ok {
		return nil
	}
	_, cmd := p.HandleResponse(resp)
	return cmd
}

// treeNewApp makes the application with a treePane in the place of the Variables pane, in a program that is
// stopped. Its Load returns the entries of kids that are named by the Ref of the node, a page of three, and
// asks the session, as the real panes do, so that a test can hold a request at a gate; *fail is the error that
// it returns, if it is not nil.
func treeNewApp(t *testing.T, kids map[string][]tui.TreeNode, fail *error) (*tuitest.Harness, *treePane) {
	t.Helper()
	p := &treePane{}
	panes := tuitest.TitlePanes(tui.PaneVariables)
	panes[tui.PaneVariables] = func(env *tui.Env) tui.Pane {
		p.Tree = tui.NewTree(tui.TreeConfig{
			Env:  env,
			Pane: tui.PaneVariables,
			Load: func(ctx context.Context, req tui.TreeLoad) ([]tui.TreeNode, error) {
				err := env.Session().Query(ctx, func(context.Context, *client.Conn) error { return *fail })
				if err != nil {
					return nil, err
				}
				all := kids[req.Ref.(string)]
				return all[min(req.Start, len(all)):min(req.Start+req.Count, len(all))], nil
			},
			PageSize: 3,
		})
		return p
	}
	h := tuitest.New(t, tui.Config{Panes: panes, Theme: tui.NewTheme(true)}, 120, 40)
	h.Key("ctrl+w", "2")
	h.Session.Stop(client.StopInfo{Reason: "step"})
	h.Settle()
	return h, p
}

// What a pane that is not the Variables pane can count on: a node that says why it has no value, the children that
// Load returns a page at a time with the row that asks for the next, the node that the cursor is on, a failure of
// Load as a row that Enter turns into the request again, what is remembered by path when the roots are set
// again, the notice of a tree that has no rows, and the requests that are ended while the nodes stay.
func TestTreeContract(t *testing.T) {
	kids := map[string][]tui.TreeNode{"list": nil, "pair": {{Name: "x", Value: "1"}, {Name: "y", Value: "2"}}}
	for i := 1; i <= 8; i++ {
		kids["list"] = append(kids["list"], tui.TreeNode{Name: fmt.Sprintf("e%d", i), Value: strconv.Itoa(i), Type: "Int"})
	}
	var fail error
	h, p := treeNewApp(t, kids, &fail)
	roots := []tui.TreeNode{
		{Name: "list", Value: "list(8)", Expandable: true, Children: 8, Open: true, Ref: "list"},
		{Name: "bad", Value: "ignored", Type: "Int", Err: "undefined: bad"},
		{Name: "pair", Key: "k", Value: "pair(2)", Children: 2, Ref: "pair"},
	}

	p.SetNotice("nothing to show", false)
	require.Equal(t, []string{" nothing to show"}, variablesShown(h))
	h.Run(p.SetRoots("frame", roots))
	require.Equal(t, []string{
		" ▾ list  list(8)",
		"     e1  1  Int",
		"     e2  2  Int",
		"     e3  3  Int",
		"     … 5 more",
		"   bad   ! undefined: bad",
		" ▸ pair  pair(2)",
	}, variablesShown(h), "the notice is for a tree that has no rows, and Err is in the place of the value and the type")

	// The row of "more" asks for the next page, and the cursor goes to the first child that comes.
	h.Key("5", "G", "enter")
	require.Equal(t, "     e4  4  Int", variablesLines(h)[4])
	require.Contains(t, h.Status(), "Ln 5/10")
	h.Key("8", "G", "enter")
	require.Equal(t, []string{"     e7  7  Int", "     e8  8  Int", "   bad   ! undefined: bad"}, variablesShown(h)[7:10])

	// The search finds the text where it is drawn, and puts the cursor on the row.
	h.Key("1", "G", "/")
	h.Type("e7")
	h.Key("enter")
	require.Contains(t, h.Status(), "/e7 [1/1]")
	require.Contains(t, h.Styled(), tui.NewTheme(true).Match.Apply("e7"))
	h.Key("esc")

	// What the cursor is on, as the pane made it, and where it is.
	h.Key("3", "G")
	e, ok := p.Cursor()
	require.True(t, ok)
	require.Equal(t, tui.TreeNode{Name: "e2", Value: "2", Type: "Int"}, e.TreeNode)
	require.Equal(t, []string{"list", "e2"}, e.Path)
	require.Equal(t, 1, e.Depth)
	require.Equal(t, "list", e.Parent.Ref)

	// A failure of Load is a row of its own, and Enter on it asks again.
	fail = errors.New("no luck\nand the reason")
	h.Key("1", "1", "G", "enter")
	require.Equal(t, "     ! no luck", variablesShown(h)[len(variablesShown(h))-1])
	fail = nil
	h.Key("j", "enter")
	require.Equal(t, []string{" ▾ pair  pair(2)", "     x  1", "     y  2"}, variablesShown(h)[len(variablesShown(h))-3:])

	// The roots again, for the next stop: what was open is open, with as many children as were loaded (in one
	// request, and not in pages of three); and what the user closed is closed although the root says Open.
	h.Run(p.SetRoots("frame", roots))
	require.Equal(t, []string{
		" ▾ list  list(8)",
		"     e1  1  Int", "     e2  2  Int", "     e3  3  Int", "     e4  4  Int",
		"     e5  5  Int", "     e6  6  Int", "     e7  7  Int", "     e8  8  Int",
		"   bad   ! undefined: bad",
		" ▾ pair  pair(2)",
		"     x  1",
		"     y  2",
	}, variablesShown(h))
	h.Key("1", "G", "h")
	h.Run(p.SetRoots("frame", roots))
	require.Equal(t, []string{
		" ▸ list  list(8)",
		"   bad   ! undefined: bad",
		" ▾ pair  pair(2)",
		"     x  1",
		"     y  2",
	}, variablesShown(h))

	// A request that is ended leaves the nodes, and says why where it was to be answered.
	h.AllowInFlight = true
	gate := h.Session.Gate("Query")
	p.Clear()
	p.SetNotice("gone", true)
	require.Equal(t, []string{" ! gone"}, variablesShown(h))
	kids["list"] = kids["list"][:2]
	h.Run(p.SetRoots("frame", roots))
	h.Key("1", "G", "l")
	require.Equal(t, "     … loading", variablesLines(h)[1])
	p.Abandon("the connection to the debuggee ended")
	require.Equal(t, "     ! the connection to the debuggee ended", variablesLines(h)[1])
	h.Release(gate)
	require.Equal(t, "     ! the connection to the debuggee ended", variablesLines(h)[1])
	require.Equal(t, int64(0), h.App.Outstanding())
}
