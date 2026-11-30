package cmds

import (
	"context"
	"slices"
	"strconv"

	"github.com/dcaiafa/bag3l/internal/debugger/client"
	"github.com/google/go-dap"
)

// The limits of print.
const (
	// DefaultPrintDepth is how many levels of parts print shows below the value when it
	// has no -d: one, the parts of the value and not the parts of those. -d 0 is the
	// summary alone.
	DefaultPrintDepth = 1

	// PrintChildLimit is the most parts of a value that print reads, and shows: the first
	// PrintChildLimit of a value that has more, in each level of the tree. The value says
	// how many it has (ValueNode.Total), so that a front end can tell that it is cut.
	PrintChildLimit = 100
)

// The names that the debuggee gives what print has to know of (spec 10.2): the type of a
// string, and the one part of a string that a summary cut.
const (
	typeString = "str"
	fullName   = "full"
)

// treeReader reads the value of an expression, and the tree of its parts, in the stop
// that the connection is about. The tree is bounded by Depth, and by PrintChildLimit parts
// for each value: a value that has none is a leaf, and so is every value at the depth
// where the reading stops. The parts of a value are read from its reference one level at a
// time, so a value that contains itself is as deep as Depth says and no more. A string has
// no parts that it shows: the part that the debuggee gives a string that its summary cut is
// its whole text, which only Raw asks for.
type treeReader struct {
	Expr   string
	Frame  int // The id of the frame that the expression is evaluated in, or 0 for none.
	Depth  int // At least 0.
	Raw    bool
	Format *dap.ValueFormat
}

// Read evaluates the expression and reads its tree. The requests are all made on conn, in
// one query of the session.
func (r *treeReader) Read(ctx context.Context, conn *client.Conn) (ValueNode, error) {
	body, err := request(ctx, conn, func(ctx context.Context) (dap.EvaluateResponseBody, error) {
		return conn.Evaluate(ctx, dap.EvaluateArguments{
			Expression: r.Expr, FrameId: r.Frame, Context: contextREPL, Format: r.Format,
		})
	})
	if err != nil {
		return ValueNode{}, evalFailure(err)
	}

	root := nodeOf("", body.Result, body.Type, body.NamedVariables+body.IndexedVariables)
	if r.Raw && root.Type == typeString {
		err = r.raw(ctx, conn, &root, body.VariablesReference)
	} else {
		err = r.expand(ctx, conn, &root, body.VariablesReference, 0)
	}
	if err != nil {
		return ValueNode{}, err
	}
	return root, nil
}

// nodeOf describes a value that the debuggee gave, with the number of its parts.
func nodeOf(name, value, typ string, parts int) ValueNode {
	if typ == typeString {
		parts = 0
	}
	return ValueNode{Name: name, Value: value, Type: typ, Total: parts}
}

// expand reads the parts of the node, which are those of the reference, and the parts of
// those, as far as the depth goes: level is how deep the node is.
func (r *treeReader) expand(ctx context.Context, conn *client.Conn, n *ValueNode, ref, level int) error {
	if ref <= 0 || n.Total == 0 || level >= r.Depth {
		return nil
	}
	vars, err := conn.Variables(ctx, dap.VariablesArguments{VariablesReference: ref, Count: PrintChildLimit, Format: r.Format})
	if err != nil {
		return inStop(err)
	}
	vars = vars[:min(len(vars), PrintChildLimit)]

	n.Children = make([]ValueNode, len(vars))
	for i, v := range vars {
		n.Children[i] = nodeOf(v.Name, v.Value, v.Type, v.NamedVariables+v.IndexedVariables)
		err = r.expand(ctx, conn, &n.Children[i], v.VariablesReference, level+1)
		if err != nil {
			return err
		}
	}
	return nil
}

// raw makes the node the whole text of the string that it is the summary of, with no
// quotes. The summary of a string is a string literal; a string that it cuts has one
// part, its whole text, as such a literal too, which the debuggee itself cuts at
// 1,048,576 characters, and then says how many the string has, after the closing quote.
// A literal that cannot be read leaves the summary as it is.
func (r *treeReader) raw(ctx context.Context, conn *client.Conn, n *ValueNode, ref int) error {
	text := n.Value
	if ref > 0 {
		vars, err := conn.Variables(ctx, dap.VariablesArguments{VariablesReference: ref, Count: 1})
		if err != nil {
			return inStop(err)
		}
		i := slices.IndexFunc(vars, func(v dap.Variable) bool { return v.Name == fullName })
		if i >= 0 {
			text = vars[i].Value
		}
	}

	literal, err := strconv.QuotedPrefix(text)
	if err != nil {
		return nil
	}
	whole, err := strconv.Unquote(literal)
	if err != nil {
		return nil
	}
	n.Value, n.Raw, n.Note = whole, true, text[len(literal):]
	return nil
}
