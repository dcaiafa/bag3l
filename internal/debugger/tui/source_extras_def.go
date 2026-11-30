package tui

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/dcaiafa/bag3l/internal/debugger/dapwire"
)

// This file is "gd" of the Source pane (spec 16.3): the definition of the function that the cursor line names,
// found among the functions of the program (bag3l/functions, spec 13.5), which the debuggee lists whatever the
// state of the program is. The pane shows the place where the function is declared, as a GotoMsg does.

// sourceErrNoConn is the error of a request that the pane makes of a session that has no connection.
var sourceErrNoConn = errors.New("not connected to the debuggee")

// sourceDefTag is the tag of the request for the functions of the program: Name is what the cursor line named.
type sourceDefTag struct{ Name string }

// sourceDefMaxShown is how many of the places that a name is ambiguous between the status bar lists.
const sourceDefMaxShown = 3

// gotoDefinition is "gd": it asks the debuggee for its functions, and the answer (defAnswered) shows where the one
// that the name stands for is declared. The name is the one that "p" and "w" take (Ident): the first of the
// line, or the one at the column that the count says. It is not for a pane that has no file to read a name
// from.
func (p *SourcePane) gotoDefinition(col int) (bool, tea.Cmd) {
	if p.file == nil {
		return false, nil
	}
	line := p.sc.Cursor()
	name, ok := p.file.Ident(line, col)
	if !ok {
		return true, p.env.Flash(fmt.Sprintf("no identifier on line %d", line+1))
	}
	s, here := p.env.Session(), p.file.Path()
	return true, p.env.Call(PaneSource, sourceDefTag{Name: name}, func(ctx context.Context) (any, error) {
		conn := s.Conn()
		if conn == nil {
			return nil, sourceErrNoConn
		}
		all, err := conn.Functions(ctx, "")
		if err != nil {
			return nil, err
		}
		return sourceDefFind(all, name, here), nil
	})
}

// defAnswered takes the answer to a request for the functions of the program: the pane goes to the place that
// the function that was named is declared, and a name that stands for none (a variable, or a native function,
// which has no source), or for several, is said on the status bar.
func (p *SourcePane) defAnswered(tag sourceDefTag, m ResponseMsg) tea.Cmd {
	defer p.tell()
	if m.Err != nil {
		return p.env.FlashError("go to definition: " + m.Err.Error())
	}
	found, _ := m.Value.([]dapwire.FunctionInfo)
	switch len(found) {
	case 0:
		return p.env.Flash(fmt.Sprintf("no definition of %s in the program", tag.Name))
	case 1:
		return p.goTo(GotoMsg{File: found[0].Source.Path, Line: found[0].Line})
	}
	var places []string
	for _, f := range found[:min(len(found), sourceDefMaxShown)] {
		places = append(places, fmt.Sprintf("%s:%d", f.Source.Path, f.Line))
	}
	more := ""
	if len(found) > sourceDefMaxShown {
		more = ", ..."
	}
	return p.env.Flash(fmt.Sprintf("%s is ambiguous: %s%s", tag.Name, strings.Join(places, ", "), more))
}

// sourceDefFind returns the functions that a name stands for, out of all those of the program (in the order of
// bag3l/functions: by package, and the main package last), for a use of the name in the file that has the
// path here. A function that has a name that is written and a place in a file is one that can be found: a
// function of a package, or one declared inside another that has a name (the named functions of a script are
// closures of its main function). The name is that of a function ("count"), which is a function of the package
// that the file is in or else of the main one, or has a package before the last dot ("str.fields"), which is the
// name of a package or the end of one on whole parts of its path ("greet.hello" is "main/greet.hello"), as a
// function breakpoint says it (spec 9.2). More than one is found if functions of one package have the same
// name, as two helpers that are declared in different functions may.
func sourceDefFind(all []dapwire.FunctionInfo, name, here string) []dapwire.FunctionInfo {
	pkg, fn := "", name
	dot := strings.LastIndexByte(name, '.')
	if dot >= 0 {
		pkg, fn = name[:dot], name[dot+1:]
	}
	var named []dapwire.FunctionInfo
	for _, f := range all {
		if f.Name == fn && f.Source != nil && f.Line > 0 && (f.Kind == "func" || f.Kind == "closure") {
			named = append(named, f)
		}
	}
	in := func(match func(pkg string) bool) []dapwire.FunctionInfo {
		return slices.DeleteFunc(slices.Clone(named), func(f dapwire.FunctionInfo) bool { return !match(f.Package) })
	}

	if pkg != "" {
		found := in(func(p string) bool { return p == pkg })
		if len(found) == 0 {
			found = in(func(p string) bool { return strings.HasSuffix(p, "/"+pkg) })
		}
		return found
	}
	own := ""
	for _, f := range all {
		if f.Source != nil && f.Source.Path == here {
			own = f.Package
			break
		}
	}
	mainPackage := ""
	if len(all) > 0 {
		mainPackage = all[len(all)-1].Package
	}
	for _, want := range []string{own, mainPackage} {
		found := in(func(p string) bool { return want != "" && p == want })
		if len(found) > 0 {
			return found
		}
	}
	return nil
}
