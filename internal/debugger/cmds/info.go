package cmds

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"

	"github.com/dcaiafa/bag3l/internal/debugger/client"
	"github.com/dcaiafa/bag3l/internal/debugger/cmdlang"
)

// This file is the info and status commands of spec 15 "Code": what the program is made
// of, and where the session is. They work in every state of the program, as long as
// there is a connection to ask (info sources has the list that the session keeps, and
// works without).

// info answers info sources, info functions and info packages.
func (e *Executor) info(ctx context.Context, cmd *cmdlang.Command) (Result, error) {
	args, err := argsOf[cmdlang.InfoArgs](cmd)
	if err != nil {
		return nil, err
	}
	switch args.Kind {
	case cmdlang.InfoSources:
		return e.infoSources(), nil
	case cmdlang.InfoFunctions:
		return e.infoFunctions(ctx, args.Pattern)
	default:
		return e.infoPackages(ctx)
	}
}

func (e *Executor) infoSources() Result {
	sources := e.sess.Sources()
	out := SourceList{Sources: make([]SourceFile, len(sources))}
	for i, src := range sources {
		out.Sources[i].Path = src.Path
		for _, sum := range src.Checksums {
			if sum.Algorithm == "SHA256" {
				out.Sources[i].Checksum = sum.Checksum
			}
		}
	}
	return out
}

// infoFunctions lists the functions of Bag3l whose qualified name ("main.add") matches
// the regular expression, which is not anchored. The debuggee filters by a substring
// only, so it is asked for all of them.
func (e *Executor) infoFunctions(ctx context.Context, pattern string) (Result, error) {
	re, err := regexp.Compile(pattern)
	if err != nil {
		return nil, fmt.Errorf("invalid regular expression %q: %w", pattern, err)
	}
	funcs, err := e.sess.Conn().Functions(ctx, "")
	if err != nil {
		return nil, err
	}

	out := FunctionList{Functions: make([]FunctionInfo, 0, len(funcs))}
	for _, f := range funcs {
		name := f.Package + "." + f.Name
		if !re.MatchString(name) {
			continue
		}
		info := FunctionInfo{Name: name, Kind: f.Kind, Position: Position{Address: f.BaseAddress}, Instructions: f.InstructionCount}
		if f.Source != nil {
			info.File, info.Line, info.Column = f.Source.Path, f.Line, f.Column
		}
		out.Functions = append(out.Functions, info)
	}
	return out, nil
}

func (e *Executor) infoPackages(ctx context.Context) (Result, error) {
	pkgs, err := e.sess.Conn().Packages(ctx)
	if err != nil {
		return nil, err
	}
	out := PackageList{Packages: make([]PackageInfo, len(pkgs))}
	for i, p := range pkgs {
		info := PackageInfo{Name: p.Name, Builtin: p.Builtin}
		for _, imp := range p.Imports {
			item := ImportInfo{Name: imp.Name, Package: imp.Package}
			if imp.Source != nil {
				item.File = imp.Source.Path
			}
			info.Imports = append(info.Imports, item)
		}
		for _, g := range p.Globals {
			item := GlobalInfo{Name: g.Name}
			if g.Source != nil {
				item.File, item.Line, item.Column = g.Source.Path, g.Line, g.Column
			}
			info.Globals = append(info.Globals, item)
		}
		out.Packages[i] = info
	}
	return out, nil
}

// status describes the session: the run state and why the program is where it is, the
// selected coroutine and frame, the mode, and what the debuggee says of itself. It fails
// for no state of the program: with no connection to ask the debuggee, that part
// is empty, and says why.
func (e *Executor) status(ctx context.Context) (Result, error) {
	st := e.sess.State()
	out := Status{State: st.Kind.String(), Mode: e.sess.Mode().String()}
	switch st.Kind {
	case client.StateStopped:
		out.Stop = &Stop{
			Reason:      st.Stop.Reason,
			Description: st.Stop.Description,
			Text:        st.Stop.Text,
			Coroutine:   st.Stop.CoroutineID,
			Breakpoints: slices.Clone(st.Stop.Breakpoints),
		}
		if e.sess.Selection().Coroutine != 0 {
			selected := e.selectedCoroutine()
			out.Selected = &selected
		}
	case client.StateExited:
		out.Exited = &Exited{ExitCode: st.ExitCode}
	case client.StateDisconnected:
		if st.Err != nil {
			out.Error = st.Err.Error()
		}
	}

	body, err := e.sess.Conn().Status(ctx)
	switch {
	case errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded):
		return nil, err
	case err != nil:
		out.DebuggeeError = err.Error()
	default:
		out.Debuggee = &DebuggeeStatus{
			State:            body.State,
			StopReason:       body.StopReason,
			Program:          body.Program,
			Args:             slices.Clone(body.Args),
			WorkingDirectory: body.WorkingDirectory,
			VMVersion:        body.VMVersion,
			ProtocolVersion:  body.ProtocolVersion,
		}
	}
	return out, nil
}
