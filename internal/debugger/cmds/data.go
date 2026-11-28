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
// an answer that arrives after the program ran again is dropped. print, set, whatis,
// display, undisplay and watch wait for evaluation (T5.4).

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
// package's. The debuggee gives the values of no other package's globals (they are
// read through evaluation, T5.4), so a package that is not the frame's is not
// available yet.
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

// List reads the variables of the scope called name, the first page of them that the
// debuggee gives.
func (s *frameScopes) List(ctx context.Context, name string) (VariableList, error) {
	i := s.index(name)
	if i < 0 {
		return VariableList{}, s.noScope(name)
	}
	vars, err := s.Conn.Variables(ctx, dap.VariablesArguments{VariablesReference: s.Scopes[i].VariablesReference})
	if err != nil {
		return VariableList{}, err
	}
	list := VariableList{
		Scope:     name,
		Frame:     s.Frame,
		Variables: make([]Variable, len(vars)),
		Total:     max(s.Scopes[i].NamedVariables, len(vars)),
	}
	for j, v := range vars {
		list.Variables[j] = variableOf(v)
	}
	return list, nil
}

// noScope is the error of a scope that the frame does not have: a native frame has
// only its arguments, and a frame of Bag3l code has all the others.
func (s *frameScopes) noScope(name string) error {
	if s.Frame.Native {
		return fmt.Errorf("the selected frame (%s) is a native function: it has only arguments (args)", s.Frame.Function)
	}
	return fmt.Errorf("the selected frame (%s) has no %s scope", s.Frame.Function, name)
}

// Parameters lists the arguments of a frame of Bag3l code. They are in its Locals
// scope, with the locals, and nothing there says which they are. The IL Stack scope
// does: it names the slots of the arguments after the parameters ("2 arg path"). So the
// arguments are the variables of Locals that have those names, and the ones that the
// caller passed beyond the parameters, which Locals lists as args[N]. A local that hides
// a parameter takes its place in Locals, and is listed for it.
func (s *frameScopes) Parameters(ctx context.Context) (VariableList, error) {
	slots, err := s.List(ctx, scopeILStack)
	if err != nil {
		return VariableList{}, err
	}
	names := make(map[string]bool)
	for _, slot := range slots.Variables {
		fields := strings.Fields(slot.Name) // The index, the role, and the name if the slot has one.
		if len(fields) == 3 && fields[1] == "arg" {
			names[fields[2]] = true
		}
	}

	list, err := s.List(ctx, scopeLocals)
	if err != nil {
		return VariableList{}, err
	}
	list.Scope = scopeArguments
	list.Variables = slices.DeleteFunc(list.Variables, func(v Variable) bool {
		return !names[v.Name] && !strings.HasPrefix(v.Name, "args[")
	})
	list.Total = len(list.Variables)
	return list, nil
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
