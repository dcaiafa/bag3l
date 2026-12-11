package dapserver

import (
	"github.com/dcaiafa/bag3l/internal/debugger"
	"github.com/dcaiafa/bag3l/internal/debugger/dapwire"
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/google/go-dap"
)

// This file is the inspection requests (specs/debugger.md sections 10 and 13.3):
// stackTrace, scopes, variables and setVariable. They map the engine's data view
// (Frames, Scopes, Children, SetChildExpr) onto DAP, and are valid only while the program
// is stopped: otherwise the engine says so, and the error response is the
// "notStopped" of spec 13.3. The ids that they give out, the frameId of a frame and the
// variablesReference of a scope or a value, are the engine's handles, which are
// positive and good until the program runs again: a client that uses one after that
// is answered with an error that says the reference is stale.

// stackTrace answers stackTrace for a coroutine, in the page that startFrame and
// levels ask for (levels 0 is all the frames that are left), with the total number of
// frames, which is what lets a client load the rest of a deep stack when it needs it.
//
// A frame of Bag3l has its source, when its position is known, and the line and column
// of the client's; a column that the position table does not have (an instruction that
// is not the start of a statement) is the first column of the line. Every frame that
// has an address has an instructionPointerReference. A frame of a native function has
// no source, and is presented as subtle (spec 13.3).
func (g *execution) stackTrace(rc *RequestContext, req *dap.StackTraceRequest) (*dap.StackTraceResponse, error) {
	args := req.Arguments
	co, err := threadID(args.ThreadId)
	if err != nil {
		return nil, err
	}

	type page struct {
		frames []debugger.Frame
		total  int
	}
	got, err := engineCall(g, rc, func() (page, error) {
		frames, total, err := g.eng.Frames(co, args.StartFrame, args.Levels)
		return page{frames, total}, err
	})
	if err != nil {
		return nil, engineFailure(err)
	}

	cols := g.cols.For(rc.Session().Client())
	withRef := rc.Session().Options().SourceReferences
	frames := make([]dap.StackFrame, len(got.frames))
	for i, f := range got.frames {
		frames[i] = g.stackFrame(cols, withRef, f)
	}
	return &dap.StackTraceResponse{Body: dap.StackTraceResponseBody{
		StackFrames: frames,
		TotalFrames: got.total,
	}}, nil
}

// stackFrame describes a frame of the engine as a DAP stack frame.
func (g *execution) stackFrame(cols clientColumns, withRef bool, f debugger.Frame) dap.StackFrame {
	sf := dap.StackFrame{Id: int(f.ID), Name: f.Name}
	if f.Native {
		sf.PresentationHint = "subtle"
		return sf
	}
	sf.InstructionPointerReference = vm.FormatAddr(f.Addr)
	if f.File != "" {
		sf.Source = g.sources.Describe(f.File, withRef)
		sf.Line = cols.ToClientLine(f.Line)
		sf.Column = cols.ToClientColumn(f.File, f.Line, f.Col)
	}
	return sf
}

// scopes answers scopes for a frame: the scopes of the engine in order, each with the
// reference to fetch its variables with, and the number of them. The IL stack and the
// registers are presented as registers, and are expensive, which is to say that a
// client should not fetch them unless the user asks (spec 13.3).
func (g *execution) scopes(rc *RequestContext, req *dap.ScopesRequest) (*dap.ScopesResponse, error) {
	frame := debugger.FrameID(req.Arguments.FrameId)
	list, err := engineCall(g, rc, func() ([]debugger.Scope, error) {
		return g.eng.Scopes(frame)
	})
	if err != nil {
		return nil, engineFailure(err)
	}

	scopes := make([]dap.Scope, len(list))
	for i, s := range list {
		scopes[i] = dap.Scope{
			Name:               s.Name,
			PresentationHint:   scopeHint(s.Kind),
			VariablesReference: int(s.Handle),
			NamedVariables:     s.NamedCount,
			IndexedVariables:   s.IndexedCount,
			Expensive:          s.Expensive,
		}
	}
	return &dap.ScopesResponse{Body: dap.ScopesResponseBody{Scopes: scopes}}, nil
}

// scopeHint is the presentationHint of a scope: DAP has names for the locals, the
// arguments (all a native frame has) and the registers.
func scopeHint(kind debugger.ScopeKind) string {
	switch kind {
	case debugger.ScopeLocals:
		return "locals"
	case debugger.ScopeArguments:
		return "arguments"
	case debugger.ScopeILStack, debugger.ScopeRegisters:
		return "registers"
	default:
		return ""
	}
}

// viewOptions returns the options of the engine for the format that a request gave,
// which is only the hexadecimal flag (supportsValueFormattingOptions).
func viewOptions(f *dap.ValueFormat) []debugger.ViewOption {
	if f == nil || !f.Hex {
		return nil
	}
	return []debugger.ViewOption{debugger.WithFormat(debugger.ValueFormat{Hex: true})}
}

// variables answers variables for a scope or a value: its children, in the page that
// start and count ask for (a count of 0 is all of them, as far as the engine goes). The
// children of a list are indexed, and those of every other value and of every scope are
// named, so a request for the kind that the node has none of, with the filter of the
// request, gets an empty page, whatever start says.
func (g *execution) variables(rc *RequestContext, req *dap.VariablesRequest) (*dap.VariablesResponse, error) {
	args := req.Arguments
	ref := debugger.Handle(args.VariablesReference)
	opts := viewOptions(args.Format)
	list, err := engineCall(g, rc, func() ([]debugger.Variable, error) {
		return g.eng.Children(ref, args.Start, args.Count, opts...)
	})
	if err != nil {
		return nil, engineFailure(err)
	}

	if len(list) > 0 {
		indexed := list[0].Kind == debugger.KindElement // The children of a node are all of one kind.
		if (args.Filter == "indexed" && !indexed) || (args.Filter == "named" && indexed) {
			list = nil
		}
	}

	vars := make([]dap.Variable, len(list))
	for i, v := range list {
		vars[i] = variableOf(v)
	}
	return &dap.VariablesResponse{Body: dap.VariablesResponseBody{Variables: vars}}, nil
}

// variableOf describes a variable of the engine as a DAP variable. One that cannot be
// assigned is marked readOnly, and a parameter and an extra argument are marked with the
// attributes of dapwire (AttrParam, AttrExtraArg), which is all that the client is told
// of the kind of a variable.
func variableOf(v debugger.Variable) dap.Variable {
	out := dap.Variable{
		Name:               v.Name,
		Value:              v.Value,
		Type:               v.Type,
		EvaluateName:       v.EvaluateName,
		VariablesReference: int(v.Handle),
		NamedVariables:     v.NamedCount,
		IndexedVariables:   v.IndexedCount,
	}
	var attrs []string
	if v.ReadOnly {
		attrs = append(attrs, "readOnly")
	}
	switch v.Kind {
	case debugger.KindParam:
		attrs = append(attrs, dapwire.AttrParam)
	case debugger.KindExtraArg:
		attrs = append(attrs, dapwire.AttrExtraArg)
	}
	if len(attrs) > 0 {
		out.PresentationHint = &dap.VariablePresentationHint{Attributes: attrs}
	}
	return out
}

// setVariable answers setVariable: the child of a scope or a value, by the name that
// variables gave it, becomes the value of the expression in the request, which is
// evaluated in the scope of the frame that the reference is of (Engine.SetChildExpr), and
// so is anything that evaluate takes: a literal is the simplest. The engine says what
// cannot be assigned: a variable that is read-only, a name the container has no child
// of, a value the container refuses (a list index out of range). The expression is
// evaluated before any of that is known, so its side effects are there when the
// assignment is refused (spec 11.2). Like evaluate, it can run user code for as long as
// it takes, and it is answered as eval_errors.go says.
//
// The response is the variable as it is after the assignment, with a reference of its
// own if the new value has children.
func (g *execution) setVariable(rc *RequestContext, req *dap.SetVariableRequest) (*dap.SetVariableResponse, error) {
	args := req.Arguments
	err := checkTextSize("value", args.Value)
	if err != nil {
		return nil, err
	}

	ref := debugger.Handle(args.VariablesReference)
	v, err := g.eng.SetChildExpr(rc.Context(), ref, args.Name, args.Value, viewOptions(args.Format)...)
	if err != nil {
		return nil, variableError(evalFailure(rc, err, args.Value, true))
	}
	return &dap.SetVariableResponse{Body: dap.SetVariableResponseBody{
		Value:              v.Value,
		Type:               v.Type,
		VariablesReference: int(v.Handle),
		NamedVariables:     v.NamedCount,
		IndexedVariables:   v.IndexedCount,
	}}, nil
}
