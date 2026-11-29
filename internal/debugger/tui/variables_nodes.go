package tui

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/dcaiafa/bag3l/internal/debugger/client"
	"github.com/google/go-dap"
)

// This file is what the Variables pane makes of the answers of the debuggee: the nodes of the tree for
// the scopes of a frame and for the variables in them, and the request for the children of a node.

// The names of the scopes (spec 10.1) that the pane has to know.
const (
	variablesILStack   = "IL Stack"  // Has a pane of its own, which is in the il layout.
	variablesLocals    = "Locals"    // Open the first time.
	variablesArguments = "Arguments" // The one scope of a native frame, open the first time.
)

// variablesReadOnly is the attribute of the presentationHint of a variable that cannot be assigned.
const variablesReadOnly = "readOnly"

// variablesRef is the Ref of the nodes of the Variables pane: what the pane needs to say to the debuggee
// of a node, which the debuggee gave it. The Watch and IL Stack panes, whose children are the variables of
// the debuggee as well (the children of the value of an expression, the slots of the stack), make their
// nodes with variablesNode and fetch them with variablesLoad, and so the Ref is the same.
type variablesRef struct {
	ref      int    // The variablesReference of the children of the node: 0 if it has none.
	name     string // The name that the debuggee gave it, which setVariable and dataBreakpointInfo name it by.
	evalName string // An expression that gives its value again, if the debuggee has one.
	scope    bool   // It is a scope, and not a variable.
	readOnly bool   // The debuggee says that it cannot be assigned.
}

var variablesErrNoConn = errors.New("not connected to the debuggee")

// variablesScopeNode makes the root of a scope. A scope that has no variables has no children to show.
func variablesScopeNode(s dap.Scope) TreeNode {
	count := s.NamedVariables + s.IndexedVariables
	return TreeNode{
		Name:       s.Name,
		Expandable: s.VariablesReference > 0 && count > 0,
		Children:   count,
		Open:       s.Name == variablesLocals || s.Name == variablesArguments,
		Ref:        variablesRef{ref: s.VariablesReference, name: s.Name, scope: true},
	}
}

// variablesObvious says that the summary of a value shows what its type is, so that a hint would say it
// twice: a literal of an int, a bool or a string (a float prints as an int does, so it is not obvious),
// nil, and the summaries that begin with the name of the type ("list(3) [1, 2, 3]", "func add").
func variablesObvious(value, typ string) bool {
	switch typ {
	case "Int":
		digits := strings.TrimPrefix(value, "-")
		return digits != "" && digits[0] >= '0' && digits[0] <= '9'
	case "Bool":
		return value == "true" || value == "false"
	case "str":
		return strings.HasPrefix(value, `"`)
	}
	return strings.HasPrefix(strings.ToLower(value), strings.ToLower(typ))
}

// variablesNode makes the node of a variable, with its type as the hint if the summary does not say it.
func variablesNode(v dap.Variable) TreeNode {
	typ := v.Type
	if variablesObvious(v.Value, typ) {
		typ = ""
	}
	ref := variablesRef{ref: v.VariablesReference, name: v.Name, evalName: v.EvaluateName}
	if v.PresentationHint != nil {
		ref.readOnly = slices.Contains(v.PresentationHint.Attributes, variablesReadOnly)
	}
	return TreeNode{
		Name:       v.Name,
		Value:      v.Value,
		Type:       typ,
		Expandable: v.VariablesReference > 0,
		Children:   v.NamedVariables + v.IndexedVariables,
		Ref:        ref,
	}
}

// variablesLoad is the TreeConfig.Load of the pane: a page of the children of a scope or of a value, asked
// for in a query of the session, which fails with client.ErrStale if the program ran meanwhile. It runs on
// the goroutine of the request and touches nothing of the pane, and it is the Load of the other panes of
// the tree for any node that variablesNode made.
func variablesLoad(ctx context.Context, s Session, req TreeLoad) ([]TreeNode, error) {
	ref, ok := req.Ref.(variablesRef)
	if !ok || ref.ref <= 0 {
		return nil, errors.New("the node has no children")
	}
	var vars []dap.Variable
	err := s.Query(ctx, func(ctx context.Context, conn *client.Conn) error {
		if conn == nil {
			return variablesErrNoConn
		}
		var err error
		vars, err = conn.Variables(ctx, dap.VariablesArguments{VariablesReference: ref.ref, Start: req.Start, Count: req.Count})
		return err
	})
	if err != nil {
		return nil, err
	}
	nodes := make([]TreeNode, len(vars))
	for i, v := range vars {
		nodes[i] = variablesNode(v)
	}
	return nodes, nil
}
