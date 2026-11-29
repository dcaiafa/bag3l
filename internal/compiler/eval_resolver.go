package compiler

import (
	"fmt"
	"sort"

	"github.com/dcaiafa/bag3l/internal/ast"
	"github.com/dcaiafa/bag3l/internal/errlogger"
	"github.com/dcaiafa/bag3l/internal/scope"
	"github.com/dcaiafa/bag3l/internal/symbol"
	"github.com/dcaiafa/bag3l/internal/token"
	"github.com/dcaiafa/bag3l/internal/vm"
)

// This file holds the parts of CompileEval that adapt it to the compiler it reuses:
// the logger that keeps the errors, and the AST nodes that stand for the package and
// the unit around the expression, which look the names up.

// evalLogger is the errlogger.ErrLogger of an evaluation. It keeps the diagnostics
// instead of printing them, which is what the logger of a compilation does.
type evalLogger struct {
	diags []EvalDiag
}

var _ errlogger.ErrLogger = (*evalLogger)(nil)

func (l *evalLogger) Failf(pos token.Pos, msg string, args ...interface{}) {
	line, col := evalPos(pos)
	l.diags = append(l.diags, EvalDiag{Line: line, Col: col, Msg: formatDiag(msg, args)})
}

// Detailf is the note the compiler adds to an error, to say where the thing it is
// about was declared, or the like. It is added to the error that came before it.
func (l *evalLogger) Detailf(pos token.Pos, msg string, args ...interface{}) {
	line, col := evalPos(pos)
	detail := formatDiag(msg, args)
	if len(l.diags) == 0 {
		l.diags = append(l.diags, EvalDiag{Line: line, Col: col, Msg: detail})
		return
	}
	last := &l.diags[len(l.diags)-1]
	last.Msg = fmt.Sprintf("%s (%d:%d: %s)", last.Msg, line, col, detail)
}

// error returns the diagnostics reported so far as the error of the compilation. It
// is only called once one was.
func (l *evalLogger) error() error {
	if len(l.diags) == 0 {
		l.diags = append(l.diags, EvalDiag{Line: 1, Col: 1, Msg: "compilation failed"})
	}
	return &EvalError{Diags: l.diags}
}

// parseError returns the error of a parse that failed with err. The diagnostics
// are all in the logger, but for a failure the parser did not report.
func (l *evalLogger) parseError(err error) error {
	if len(l.diags) == 0 {
		l.diags = append(l.diags, EvalDiag{Line: 1, Col: 1, Msg: err.Error()})
	}
	return l.error()
}

// internalError returns the error for a panic of the compiler: the diagnostics
// reported before it, if any, and one that says what the panic was. A panic is a bug
// in the compiler. It must not take the debuggee down, and the user gets an answer.
func (l *evalLogger) internalError(panicValue any) error {
	l.diags = append(l.diags, EvalDiag{
		Line: 1,
		Col:  1,
		Msg:  fmt.Sprintf("internal compiler error: %v", panicValue),
	})
	return l.error()
}

// evalPos returns the line and column of pos, which are always positive: the
// compiler logs the occasional error at the zero position, of a node it made up.
func evalPos(pos token.Pos) (line, col int) {
	if pos.Line < 1 {
		return 1, 1
	}
	return pos.Line, max(pos.Col, 1)
}

// formatDiag formats a message the way the logger of a compilation does, which
// also gives fmt.Errorf's %w a meaning.
func formatDiag(msg string, args []interface{}) string {
	return fmt.Errorf(msg, args...).Error()
}

// evalFunc is the function the expression is compiled into. It is not a closure for
// the compiler, which creates a closure in the function that contains one, and none
// does here: whoever runs the expression makes it, with vm.NewClosure. The variables
// of the frame are its captures all the same, created by the resolver.
type evalFunc struct {
	ast.Func
}

func (f *evalFunc) RunPass(ctx *ast.Context, pass ast.Pass) {
	ctx.RunPassChild(f, &f.Func, pass)
}

// evalRoot is the node at the top of the AST of the expression. It stands for the
// package and the unit at once, because that is where the names that are not in the
// function are looked up: its scope is the resolver.
type evalRoot struct {
	ast.PosImpl

	fn       *evalFunc
	resolver *evalResolver
}

var _ ast.Scope = (*evalRoot)(nil)

func (r *evalRoot) RunPass(ctx *ast.Context, pass ast.Pass) {
	ctx.RunPassChild(r, r.fn, pass)
}

func (r *evalRoot) Scope() scope.Scope {
	return r.resolver
}

// evalResolver resolves the names of an expression that its function does not
// declare, from the tables the compiler recorded about the frame and its package.
// It is the outermost scope of the expression. Everything inside it, the
// function, its lambdas and its blocks, is the language's own machinery.
//
// It does not use the symbols of the compilation of the program, which are gone,
// and could not be reused if they were: capturing a variable marks it lifted, which
// would change the code that was emitted for it already. A variable of the frame
// becomes a capture of the eval function, and everything else is made from scratch.
type evalResolver struct {
	frame    *vm.CompiledPackage
	selfSlot int
	fn       *evalFunc

	// global is the package of the builtins, which the compiler looks in when the
	// resolver has nothing of the name. Nil if the frame's package does not depend on
	// it, which checkEvalScope refuses.
	global *vm.CompiledPackage

	pseudo map[string]bool

	// hasFrame says the variables of the function are visible, and then fn, info and
	// ip describe it.
	hasFrame bool
	ip       int
	info     vm.FnDebugInfo

	pkgInfo     vm.PkgDebugInfo
	fileImports map[string]int
	imports     map[string]*symbol.Import

	// captures are the frame variables the expression uses, in the order of the
	// captures of the function, and syms the capture symbols that stand for them.
	captures []EvalCapture
	syms     []*symbol.CaptureSymbol
}

var _ scope.Scope = (*evalResolver)(nil)

func newEvalResolver(sc EvalScope, selfSlot int, fn *evalFunc) *evalResolver {
	r := &evalResolver{
		frame:    sc.Pkg,
		selfSlot: selfSlot,
		fn:       fn,
		pseudo:   make(map[string]bool, len(sc.Pseudo)),
		pkgInfo:  sc.Pkg.DebugInfo(),
		imports:  make(map[string]*symbol.Import),
	}
	for _, name := range sc.Pseudo {
		r.pseudo[name] = true
	}
	for _, dep := range sc.Pkg.Deps[1:] {
		if dep.Name == globalPackageName {
			r.global = dep
			break
		}
	}

	if sc.Fn != nil {
		info := sc.Fn.DebugInfo()
		// A function without a table has no variables, and no place in a file.
		if info.Kind != vm.FnKindUnknown {
			file := fileAt(sc.Fn, info, sc.IP)
			r.fileImports = r.pkgInfo.FileImports[file]
			r.info = info
			r.ip = sc.IP
			r.hasFrame = sc.IP >= info.PrologueEnd
		}
	}
	return r
}

// fileAt returns the name of the source file the instruction at ip of fn is from,
// or "" if it is from none.
//
// The position table knows it, and the function's declaration position does not:
// `$init` runs the initializers of every file of its package. Its entry at ip is not
// necessarily the one that says: the compiler leaves the code it synthesizes without
// a position, such as the beginning of `$init`, and an instruction like that is in
// the file of the last positioned instruction before it. If there is none, the
// function is where it was declared, which is the case of the first instructions of
// the thunk of a `defer`: the position of the `defer` keyword is known, and the
// thunk has none of its own.
func fileAt(fn *vm.Fn, info vm.FnDebugInfo, ip int) string {
	locs := fn.Locations()

	// The first entry that starts after ip.
	i := sort.Search(len(locs), func(i int) bool { return locs[i].IP > ip })
	for i--; i >= 0; i-- {
		if locs[i].File != "" {
			return locs[i].File
		}
	}
	return info.DeclPos.File
}

func (r *evalResolver) Type() scope.Type {
	return scope.Package
}

// PutSymbol is not supported: nothing is declared in the scope around the
// expression. Declarations of its own are made in its function.
func (r *evalResolver) PutSymbol(l errlogger.ErrLogger, sym symbol.Symbol) bool {
	if l != nil {
		l.Failf(sym.Pos(), "%q cannot be declared here", sym.Name())
	}
	return false
}

// evalHit is what lookup finds for a name: the step of the resolution order that has
// it, and what the symbol of the name is made from.
type evalHit struct {
	kind EvalNameKind

	// capture is the variable of the frame that the name stands for, for the kinds
	// that are one: a pseudo-variable, a local, a parameter and a capture.
	capture EvalCapture

	// index is, for an import, the index of its package in the dependencies of the
	// frame's package; for a global, its slot; for a function, its literal.
	index int
}

// lookup finds what name stands for, in the order of the language, innermost first
// (the order that CompileEval documents), and says false if nothing in the scope has
// it. It is the one place of that order: GetSymbol makes the symbol from what it
// finds, and EvalNames lists the names that it finds.
func (r *evalResolver) lookup(name string) (evalHit, bool) {
	// The pseudo-variables are not names a program can have, so nothing could be
	// shadowed by them. They are first all the same.
	if r.pseudo[name] {
		return evalHit{kind: EvalNamePseudo, capture: EvalCapture{Name: name, Kind: EvalVarPseudo}}, true
	}

	// What the frame has declared, the innermost first.
	capture, ok := r.frameVar(name)
	if ok {
		return evalHit{kind: nameKindOf(capture.Kind), capture: capture}, true
	}

	// The imports of the file come before what the package declares, because the
	// scope of a file is inside the scope of its package. This is the order in
	// the language: an import shadows a global or a function of the same name.
	index, ok := r.fileImports[name]
	if ok {
		return evalHit{kind: EvalNameFileImport, index: index}, true
	}

	for _, g := range r.pkgInfo.Globals {
		if g.Name == name {
			return evalHit{kind: EvalNameGlobal, index: g.Index}, true
		}
	}

	index, ok = r.pkgInfo.Functions[name]
	if ok {
		return evalHit{kind: EvalNameFunction, index: index}, true
	}

	index, ok = r.pkgInfo.PkgImports[name]
	if ok {
		return evalHit{kind: EvalNamePackageImport, index: index}, true
	}

	// The builtins are the last: the resolver does not make a symbol for them (see
	// GetSymbol), the compiler finds them.
	if r.global != nil {
		_, ok = r.global.Symbols[name]
		if ok {
			return evalHit{kind: EvalNameBuiltin}, true
		}
	}

	return evalHit{}, false
}

// nameKindOf returns the kind of name that a variable of the frame of kind k is.
func nameKindOf(k EvalVarKind) EvalNameKind {
	switch k {
	case EvalVarPseudo:
		return EvalNamePseudo
	case EvalVarParam:
		return EvalNameParam
	case EvalVarCapture:
		return EvalNameCapture
	default:
		return EvalNameLocal
	}
}

// GetSymbol finds what name stands for outside of the function of the expression,
// or returns nil if it is not there, and the compiler looks in the builtins next.
func (r *evalResolver) GetSymbol(name string) symbol.Symbol {
	hit, ok := r.lookup(name)
	if !ok {
		return nil
	}

	switch hit.kind {
	case EvalNamePseudo:
		return r.newCapture(hit.capture, true)

	case EvalNameLocal, EvalNameParam, EvalNameCapture:
		return r.newCapture(hit.capture, false)

	case EvalNameFileImport, EvalNamePackageImport:
		return r.importSymbol(name, hit.index)

	case EvalNameGlobal:
		sym := &symbol.GlobalVarSymbol{GlobalNdx: hit.index}
		sym.SetName(name)
		return sym

	case EvalNameFunction:
		// The functions of the package are in the frame's package, which is the last
		// of the dependencies of the eval package.
		sym := &symbol.LiteralSymbol{PackageIdx: r.selfSlot, LiteralIdx: hit.index}
		sym.SetName(name)
		sym.SetReadOnly(true)
		return sym
	}

	// A builtin: the compiler looks in the builtins next.
	return nil
}

// frameVar finds the variable of the frame that name denotes at the ip of the
// frame, if there is one: among the local variables whose scope has the ip, the
// innermost, which is the one that came into scope last; then the parameters; then
// the captures. A variable is only in scope after it is initialized, and the
// parameters only after the prologue, which hasFrame has taken care of.
func (r *evalResolver) frameVar(name string) (EvalCapture, bool) {
	if !r.hasFrame {
		return EvalCapture{}, false
	}

	var local *vm.LocalInfo
	for i := range r.info.Locals {
		l := &r.info.Locals[i]
		if l.Name != name || r.ip < l.ScopeStart || r.ip >= l.ScopeEnd {
			continue
		}
		if local == nil || l.ScopeStart > local.ScopeStart {
			local = l
		}
	}
	if local != nil {
		return EvalCapture{
			Name:   name,
			Kind:   EvalVarLocal,
			Index:  local.Slot,
			Lifted: local.Lifted,
		}, true
	}

	for _, p := range r.info.Params {
		if p.Name == name {
			return EvalCapture{
				Name:   name,
				Kind:   EvalVarParam,
				Index:  p.Index,
				Lifted: p.Lifted,
			}, true
		}
	}

	for _, c := range r.info.Captures {
		if c.Name == name {
			return EvalCapture{
				Name:   name,
				Kind:   EvalVarCapture,
				Index:  c.Index,
				Lifted: true, // A capture is always a box.
			}, true
		}
	}

	return EvalCapture{}, false
}

// importSymbol returns the symbol of the import called name, of the package that is
// at index of the dependencies of the frame's package.
func (r *evalResolver) importSymbol(name string, index int) symbol.Symbol {
	imp := r.imports[name]
	if imp == nil {
		imp = symbol.NewImport(r.frame.Deps[index], index)
		imp.SetName(name)
		imp.SetReadOnly(true)
		r.imports[name] = imp
	}
	return imp
}

// newCapture makes capture the next capture of the eval function, and returns the
// symbol that stands for it.
func (r *evalResolver) newCapture(c EvalCapture, readOnly bool) symbol.Symbol {
	// The compiler asks what a capture is of, which is a variable of the function
	// around: there is none. A symbol that is not a parameter, a local or a capture
	// is recorded as having no origin.
	origin := &symbol.GlobalVarSymbol{}
	origin.SetName(c.Name)

	sym := r.fn.NewCapture(origin)
	sym.SetReadOnly(readOnly)
	if sym.CaptureNdx != len(r.captures) {
		panic("capture index out of step with the captures of the expression")
	}
	r.captures = append(r.captures, c)
	r.syms = append(r.syms, sym)
	return sym
}

// captureList returns the captures of the function, once it is compiled. The
// symbol of a capture is lifted if a lambda of the expression uses the variable.
func (r *evalResolver) captureList() []EvalCapture {
	captures := make([]EvalCapture, len(r.captures))
	copy(captures, r.captures)
	for i, sym := range r.syms {
		captures[i].InLambda = sym.Lifted()
	}
	return captures
}
