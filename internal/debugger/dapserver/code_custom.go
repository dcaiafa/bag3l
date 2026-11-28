package dapserver

import (
	"maps"
	"slices"

	"github.com/dcaiafa/bag3l/internal/debugger"
	"github.com/dcaiafa/bag3l/internal/debugger/dapwire"
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/google/go-dap"
)

// This file is the custom requests of spec 13.5 other than bag3l/status: what DAP
// cannot say. Their messages are in dapwire/code_messages.go.

// coroutines answers bag3l/coroutines: the live coroutines of the stopped program,
// with where each is. It is the engine's list, which exists only at a stop: the
// error of a program that is not stopped is "notStopped".
func (g *codeGroup) coroutines(rc *RequestContext, req *dapwire.CoroutinesRequest) (*dapwire.CoroutinesResponse, error) {
	list, err := g.eng.Coroutines()
	if err != nil {
		return nil, err
	}
	out := make([]dapwire.CoroutineInfo, 0, len(list))
	for _, co := range list {
		info := dapwire.CoroutineInfo{
			ID:        int(co.ID),
			Name:      co.Name,
			State:     co.State.String(),
			BlockedIn: co.BlockedIn,
			Entry:     co.Entry,
		}
		if co.Top.ID != 0 {
			info.Top = g.stackFrame(rc.Session(), co.Top)
		}
		out = append(out, info)
	}
	return &dapwire.CoroutinesResponse{Body: dapwire.CoroutinesBody{Coroutines: out}}, nil
}

// stackFrame describes a frame as DAP does in a stackTrace: a position that is the
// client's, and the address of the instruction.
func (g *codeGroup) stackFrame(sess *Session, f debugger.Frame) *dap.StackFrame {
	client := sess.Client()
	frame := &dap.StackFrame{Id: int(f.ID), Name: f.Name}
	if !f.Native {
		frame.InstructionPointerReference = vm.FormatAddr(f.Addr)
	}
	if f.File != "" {
		frame.Source = g.sourceOf(sess, f.File)
		col := max(f.Col, 1) // A frame has a column: for a position that has none, the first.
		frame.Line, frame.Column = g.sources.columns(f.File).clientPos(client, f.Line, col)
	}
	return frame
}

// functions answers bag3l/functions: the functions of Bag3l whose qualified name
// contains the filter.
func (g *codeGroup) functions(rc *RequestContext, req *dapwire.FunctionsRequest) (*dapwire.FunctionsResponse, error) {
	filter := ""
	if req.Arguments != nil {
		filter = req.Arguments.Filter
	}
	funcs := g.ix.Funcs(filter)
	out := make([]dapwire.FunctionInfo, 0, len(funcs))
	for _, f := range funcs {
		out = append(out, g.functionInfo(rc.Session(), f))
	}
	return &dapwire.FunctionsResponse{Body: dapwire.FunctionsBody{Functions: out}}, nil
}

// functionAt answers bag3l/functionAt: the function that contains an address or a
// source position, so that a client can disassemble a whole function without
// guessing where it ends.
func (g *codeGroup) functionAt(rc *RequestContext, req *dapwire.FunctionAtRequest) (*dapwire.FunctionAtResponse, error) {
	args := req.Arguments
	var info debugger.FuncInfo
	var err error
	switch {
	case args.Address != "":
		addr, parseErr := vm.ParseAddr(args.Address)
		if parseErr != nil {
			return nil, requestError("address: %v", parseErr)
		}
		info, err = g.ix.FuncAtAddr(addr)
	case args.Source != nil:
		entry, resolveErr := g.resolve(*args.Source)
		if resolveErr != nil {
			return nil, lookupError(resolveErr)
		}
		line, col := entry.cols.serverPos(rc.Session().Client(), args.Line, args.Column)
		info, err = g.ix.FuncAtPos(entry.path, line, col)
	default:
		return nil, requestError("%s needs an address or a source position", dapwire.CmdFunctionAt)
	}
	if err != nil {
		return nil, lookupError(err)
	}
	return &dapwire.FunctionAtResponse{Body: g.functionInfo(rc.Session(), info)}, nil
}

// functionInfo describes a function, with the position of its source as the client
// counts it.
func (g *codeGroup) functionInfo(sess *Session, f debugger.FuncInfo) dapwire.FunctionInfo {
	client := sess.Client()
	info := dapwire.FunctionInfo{
		Name:             f.Name,
		Package:          f.Package,
		Kind:             f.Kind.String(),
		BaseAddress:      vm.FormatAddr(f.Addr),
		InstructionCount: f.NumInstrs,
	}
	if f.DeclPos.File == "" || f.DeclPos.Line < 1 {
		return info
	}
	cols := g.sources.columns(f.DeclPos.File)
	info.Source = g.sourceOf(sess, f.DeclPos.File)
	info.Line, info.Column = cols.clientPos(client, f.DeclPos.Line, f.DeclPos.Col)
	if f.EndPos.File == f.DeclPos.File && f.EndPos.Line >= 1 {
		info.EndLine, info.EndColumn = cols.clientPos(client, f.EndPos.Line, f.EndPos.Col)
	}
	return info
}

// packages answers bag3l/packages: every package of the program, with the names it
// imports other packages by and its global variables.
func (g *codeGroup) packages(rc *RequestContext, req *dapwire.PackagesRequest) (*dapwire.PackagesResponse, error) {
	sess := rc.Session()
	client := sess.Client()
	prog := g.eng.Program()

	position := make(map[*vm.CompiledPackage]int, len(prog.Packages))
	for i, pkg := range prog.Packages {
		_, listed := position[pkg]
		if !listed {
			position[pkg] = i
		}
	}

	out := make([]dapwire.PackageInfo, 0, len(prog.Packages))
	for i, pkg := range prog.Packages {
		debug := pkg.DebugInfo()
		info := dapwire.PackageInfo{
			Name:    pkg.Name,
			Index:   i,
			Builtin: pkg.Builtin,
			Imports: []dapwire.ImportInfo{},
			Globals: []dapwire.GlobalInfo{},
		}

		// names maps a name to the index of a package in the Deps of this one.
		addImports := func(names map[string]int, src *dap.Source) {
			for _, name := range slices.Sorted(maps.Keys(names)) {
				dep := names[name]
				if dep < 0 || dep >= len(pkg.Deps) {
					continue
				}
				info.Imports = append(info.Imports, dapwire.ImportInfo{
					Name:         name,
					Package:      pkg.Deps[dep].Name,
					PackageIndex: position[pkg.Deps[dep]],
					Source:       src,
				})
			}
		}
		addImports(debug.PkgImports, nil)
		for _, file := range debug.Sources {
			addImports(debug.FileImports[file.Path], g.sourceOf(sess, file.Path))
		}

		for _, global := range debug.Globals {
			gi := dapwire.GlobalInfo{Name: global.Name, Index: global.Index}
			if global.DeclPos.File != "" && global.DeclPos.Line >= 1 {
				gi.Source = g.sourceOf(sess, global.DeclPos.File)
				gi.Line, gi.Column = g.sources.columns(global.DeclPos.File).clientPos(client, global.DeclPos.Line, global.DeclPos.Col)
			}
			info.Globals = append(info.Globals, gi)
		}
		out = append(out, info)
	}
	return &dapwire.PackagesResponse{Body: dapwire.PackagesBody{Packages: out}}, nil
}
