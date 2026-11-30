package cmds

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/dcaiafa/bag3l/internal/debugger/client"
	"github.com/dcaiafa/bag3l/internal/debugger/cmdlang"
	"github.com/dcaiafa/bag3l/internal/debugger/dapwire"
	"github.com/google/go-dap"
)

// This file is the commands of spec 15 "Data" that read a scope of the selected frame:
// locals, args, captures, globals, stack and regs. They need a stop, like the commands of
// "Stack and coroutines" do, and read the frame's scopes through Session.Query, so that
// an answer that arrives after the program ran again is dropped. The commands that
// evaluate an expression are in eval.go.

// The scopes of a frame, by the names that spec 10.1 gives them.
const (
	scopeLocals    = "Locals"
	scopeArguments = "Arguments"
	scopeCaptures  = "Captures"
	scopeGlobals   = "Globals"
	scopeILStack   = "IL Stack"
	scopeRegisters = "Registers"
)

func (e *Executor) data(ctx context.Context, cmd *cmdlang.Command) (Result, error) {
	switch cmd.Name {
	case "locals":
		return e.readScope(ctx, scopeLocals)
	case "captures":
		return e.readScope(ctx, scopeCaptures)
	case "stack":
		return e.readScope(ctx, scopeILStack)
	case "regs":
		return e.readScope(ctx, scopeRegisters)
	case "args":
		return e.arguments(ctx)
	default:
		return e.globals(ctx, cmd)
	}
}

// readScope answers with the variables of one scope of the selected frame.
func (e *Executor) readScope(ctx context.Context, name string) (Result, error) {
	return e.inFrame(ctx, func(ctx context.Context, s *frameScopes) (VariableList, error) {
		return s.List(ctx, name)
	})
}

// arguments answers args: the Arguments scope of a native frame, and for a frame of Bag3l
// code its parameters, which it has no scope for.
func (e *Executor) arguments(ctx context.Context) (Result, error) {
	return e.inFrame(ctx, func(ctx context.Context, s *frameScopes) (VariableList, error) {
		if s.Has(scopeArguments) {
			return s.List(ctx, scopeArguments)
		}
		return s.Parameters(ctx)
	})
}

// globals answers globals: the Globals scope of the selected frame, which is its
// package's. The debuggee gives the values of no other package's globals (an expression
// names only what the file of the frame imports), so a package that is not the frame's is
// not available yet.
func (e *Executor) globals(ctx context.Context, cmd *cmdlang.Command) (Result, error) {
	args, err := argsOf[cmdlang.GlobalsArgs](cmd)
	if err != nil {
		return nil, err
	}
	return e.inFrame(ctx, func(ctx context.Context, s *frameScopes) (VariableList, error) {
		if args.Package != "" {
			err := s.InPackage(ctx, args.Package)
			if err != nil {
				return VariableList{}, err
			}
		}
		return s.List(ctx, scopeGlobals)
	})
}

// inFrame runs read on the scopes of the selected frame, in a query of the session. It
// needs a stop.
func (e *Executor) inFrame(ctx context.Context, read func(ctx context.Context, s *frameScopes) (VariableList, error)) (Result, error) {
	_, err := e.needStop()
	if err != nil {
		return nil, err
	}
	frame, ok := e.selectedFrame()
	if !ok {
		return nil, errStopNotFetched
	}

	var list VariableList
	err = e.sess.Query(ctx, func(ctx context.Context, conn *client.Conn) error {
		scopes, err := conn.Scopes(ctx, frame.ID)
		if err != nil {
			return err
		}
		list, err = read(ctx, &frameScopes{Conn: conn, Frame: frame, Scopes: scopes})
		return err
	})
	if err != nil {
		return nil, err
	}
	return list, nil
}

// frameScopes is the scopes of a frame, and what it takes to read the variables of one.
type frameScopes struct {
	Conn   *client.Conn
	Frame  Frame
	Scopes []dap.Scope
}

// index returns the position of the scope called name, or -1.
func (s *frameScopes) index(name string) int {
	return slices.IndexFunc(s.Scopes, func(sc dap.Scope) bool { return sc.Name == name })
}

// Has reports whether the frame has the scope.
func (s *frameScopes) Has(name string) bool {
	return s.index(name) >= 0
}

// read reads the first page of the variables of the scope called name, which is as
// many as the debuggee gives, with the scope that has them.
func (s *frameScopes) read(ctx context.Context, name string) (dap.Scope, []dap.Variable, error) {
	i := s.index(name)
	if i < 0 {
		return dap.Scope{}, nil, s.noScope(name)
	}
	vars, err := s.Conn.Variables(ctx, dap.VariablesArguments{VariablesReference: s.Scopes[i].VariablesReference})
	if err != nil {
		return dap.Scope{}, nil, err
	}
	return s.Scopes[i], vars, nil
}

// describe makes the answer of variables that were read from the scope called name.
func (s *frameScopes) describe(name string, vars []dap.Variable, total int) VariableList {
	list := VariableList{Scope: name, Frame: s.Frame, Variables: make([]Variable, len(vars)), Total: total}
	for i, v := range vars {
		list.Variables[i] = variableOf(v)
	}
	return list
}

// List reads the variables of the scope called name.
func (s *frameScopes) List(ctx context.Context, name string) (VariableList, error) {
	scope, vars, err := s.read(ctx, name)
	if err != nil {
		return VariableList{}, err
	}
	return s.describe(name, vars, max(scope.NamedVariables, len(vars))), nil
}

// noScope is the error of a scope that the frame does not have: a native frame has
// only its arguments, and a frame of Bag3l code has all the others.
func (s *frameScopes) noScope(name string) error {
	if s.Frame.Native {
		return fmt.Errorf("the selected frame (%s) is a native function: it has only arguments (args)", s.Frame.Function)
	}
	return fmt.Errorf("the selected frame (%s) has no %s scope", s.Frame.Function, name)
}

// Parameters lists the arguments of a frame of Bag3l code. They are in its Locals scope,
// with the locals, and the debuggee marks them there: the parameters and the arguments
// that the caller passed beyond them (args[N]) carry the attributes of dapwire. A
// parameter that a local of the same name hides is not in Locals, and is not listed: the
// local is in its place.
func (s *frameScopes) Parameters(ctx context.Context) (VariableList, error) {
	_, vars, err := s.read(ctx, scopeLocals)
	if err != nil {
		return VariableList{}, err
	}
	vars = slices.DeleteFunc(vars, func(v dap.Variable) bool { return !isArgument(v) })
	return s.describe(scopeArguments, vars, len(vars)), nil
}

// InPackage checks that the package that the user named is the one of the frame.
func (s *frameScopes) InPackage(ctx context.Context, name string) error {
	if s.Frame.Native || s.Frame.Address == "" {
		return s.noScope(scopeGlobals)
	}
	fn, err := s.Conn.FunctionAt(ctx, dapwire.FunctionAtArguments{Address: s.Frame.Address})
	if err != nil {
		return err
	}
	if fn.Package == name || strings.HasSuffix(fn.Package, "/"+name) {
		return nil
	}
	return fmt.Errorf("%w: the globals of %s can be read only while the selected frame is in that package, and it is in %s (info packages lists their names)",
		ErrNotAvailableYet, name, fn.Package)
}

// variableOf describes a variable of the debuggee.
func variableOf(v dap.Variable) Variable {
	return Variable{Name: v.Name, Value: v.Value, Type: v.Type, HasChildren: v.VariablesReference > 0}
}

// isArgument reports whether the debuggee says that the variable is a parameter, or an
// argument that no parameter takes.
func isArgument(v dap.Variable) bool {
	if v.PresentationHint == nil {
		return false
	}
	attrs := v.PresentationHint.Attributes
	return slices.Contains(attrs, dapwire.AttrParam) || slices.Contains(attrs, dapwire.AttrExtraArg)
}
