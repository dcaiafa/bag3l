package compiler

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/dcaiafa/bag3l/internal/ast"
	"github.com/dcaiafa/bag3l/internal/errlogger"
	"github.com/dcaiafa/bag3l/internal/parser"
	"github.com/dcaiafa/bag3l/internal/token"
	"github.com/dcaiafa/bag3l/internal/vm"
)

// This file compiles the expressions of the debugger: the text the user types to
// print a value, assign to a variable or watch something, compiled in the scope
// of a frame of the program being debugged. See docs/debugger.md section 11 and
// docs/debugger_notes/S3.md, which this follows.
//
// CompileEval parses the text with the parser of programs, and compiles it as the
// body of a function of its own, in a package of its own, the eval package. What
// the expression names is looked up in the tables the compiler recorded for the
// program (vm.FnDebugInfo, vm.PkgDebugInfo) and not in its AST. A variable of the
// frame becomes a capture of the function, which whoever runs it binds to the
// variable. Everything else, the globals and functions of the frame's package, its
// imports, the builtins, is reached through the eval package, which shares the
// globals of the frame's package and lists the frame's package and its
// dependencies among its own. The program is never touched, so compiling is a
// matter of reading immutable data, and it is safe to do while the program runs.

// evalFilename is the file name in the positions of an expression. Diagnostics
// carry no file name, but stack traces of an evaluation show it.
const evalFilename = "<eval>"

// evalPackageName is the name of the eval package.
const evalPackageName = "$eval"

// EvalScope says where an expression is compiled: in the scope of a frame, or,
// when there is none, of a package.
//
// A frame is described by its function and its ip, which is all the compiler needs
// to tell what a name stands for. Finding the variables in the frame is for whoever
// runs the expression: EvalProgram.Captures lists the ones to bind.
type EvalScope struct {
	// Pkg is the package of the frame, which is the one Fn belongs to. For an
	// evaluation without a frame, because the program has not started or the
	// context is a native function, it is the main package.
	//
	// It must be a package compiled from source, and the VM of its program must
	// have been created (vm.NewVM) before CompileEval is called: the expression
	// shares the globals of the package, which the VM allocates. See
	// vm.CompiledPackage.AliasGlobals.
	Pkg *vm.CompiledPackage

	// Fn is the function of the frame. If it is nil, there is no frame and the
	// expression sees only what the package scope holds: the globals and
	// functions of Pkg, the imports every file of it has, and the builtins. A
	// function that has no debug table (vm.FnKindUnknown) counts as no function,
	// too.
	Fn *vm.Fn

	// IP is where the frame is: the ip it will execute next if it is the top
	// frame of its coroutine, and the ip of the call instruction it is waiting on
	// for any other frame. It decides which of the local variables of Fn are in
	// scope, and which file's imports the expression sees.
	//
	// A frame that has not finished its prologue, with IP before
	// vm.FnDebugInfo.PrologueEnd, has no variables: its parameters are not set up
	// yet. The expression then sees the package scope only, as if Fn were nil.
	IP int

	// Pseudo lists the debugger pseudo-variables that exist at this stop, such as
	// "$ret" and "$error". Each is spelled `$` followed by letters, digits and
	// underscores.
	//
	// The text can name them, which no program can, and they are read-only. They
	// come first in name resolution, and each one the expression uses becomes a
	// capture of kind EvalVarPseudo.
	Pseudo []string
}

// EvalVarKind says where a variable an expression uses is, in the frame it is
// compiled for.
type EvalVarKind int

const (
	// EvalVarParam is a parameter of the frame's function. Its slot is
	// bp - argSlots + Index of the frame, in its operand stack.
	EvalVarParam EvalVarKind = iota

	// EvalVarLocal is a local variable. Its slot is bp + Index.
	EvalVarLocal

	// EvalVarCapture is a variable the frame's function captured. Its box is
	// caps[Index] of the frame.
	EvalVarCapture

	// EvalVarPseudo is a debugger pseudo-variable, one of EvalScope.Pseudo. It is
	// not part of the frame: whoever runs the expression chooses its value.
	EvalVarPseudo
)

func (k EvalVarKind) String() string {
	switch k {
	case EvalVarParam:
		return "param"
	case EvalVarLocal:
		return "local"
	case EvalVarCapture:
		return "capture"
	case EvalVarPseudo:
		return "pseudo"
	default:
		return fmt.Sprintf("EvalVarKind(%d)", int(k))
	}
}

// EvalCapture is a variable an expression uses, that it reaches through a
// capture of its function.
type EvalCapture struct {
	// Name is the name the expression uses for the variable.
	Name string

	Kind EvalVarKind

	// Index is the index of the parameter, the slot of the local, or the index of
	// the capture of the frame's function, depending on Kind. It is 0 for a
	// pseudo-variable.
	Index int

	// Lifted says the variable is in a box (vm.ValueRef) that the frame shares
	// with the closures that captured it, as opposed to living in its slot of the
	// operand stack: it is true for every frame capture, and for the parameters
	// and locals the compiler lifted. Such a variable is bound by giving the
	// expression its box. One that is not lifted has to be bound some other way,
	// because nothing but the frame holds it. It is false for a pseudo-variable.
	Lifted bool

	// InLambda says that the expression uses the variable from inside a function
	// of its own, a lambda. Assignments made there to a variable that is not
	// lifted are the ones to take care of: the lambda can outlive the evaluation.
	InLambda bool
}

// EvalProgram is the result of compiling an expression.
type EvalProgram struct {
	// Fn is the body of the expression: a function taking no arguments, in the
	// eval package, which is Fn.Pkg(). It is not called directly: it is meant to
	// be the function of a closure, vm.NewClosure(Fn, boxes), where the box i is
	// the variable Captures[i]. A closure of it is called with no arguments and
	// NRet results.
	Fn *vm.Fn

	// Captures lists the variables the expression uses, which the closure
	// captures, in the order of the captures: capture i of the closure is bound
	// to Captures[i].
	Captures []EvalCapture

	// NRet is the number of values the closure returns: 1 for an expression, the
	// value of which it returns, and 0 for an assignment.
	NRet int
}

// EvalDiag is a problem in the text of an expression.
type EvalDiag struct {
	// Line and Col are where it is in the text, counting from 1. Col is a byte
	// offset in the line.
	Line, Col int

	// Msg is what is wrong, in the words of the compiler. A note the compiler
	// attached to the error, such as where a name was declared before, is in it, in
	// parentheses.
	Msg string
}

// EvalError is the error CompileEval returns when the text is not a valid
// expression in the scope. It says everything the compiler found wrong with it in
// the pass that failed, in the order the compiler found it.
type EvalError struct {
	// Diags is never empty.
	Diags []EvalDiag
}

// Error returns the diagnostics as "line:col: message", one to a line.
func (e *EvalError) Error() string {
	lines := make([]string, len(e.Diags))
	for i, d := range e.Diags {
		lines[i] = fmt.Sprintf("%d:%d: %s", d.Line, d.Col, d.Msg)
	}
	return strings.Join(lines, "\n")
}

// CompileEval compiles text, an expression or an assignment, in the scope sc.
//
// The text is a single statement of one of two kinds. An expression, anything the
// language has as one, lambdas and pipelines and calls included, compiles to a
// function that returns its value (NRet is 1). An assignment, `x = v`,
// `a.b[0] = v`, `x += 1` or `x++`, compiles to a function that does it and returns
// nothing (NRet is 0). Several statements, no statement, declarations and control
// flow are errors.
//
// A name in the text is looked up, innermost first, among:
//
//   - the pseudo-variables in sc.Pseudo;
//   - the local variables of sc.Fn in scope at sc.IP, then its parameters, then
//     its captures;
//   - the imports of the file that holds sc.IP, which the position table of the
//     function tells;
//   - the globals and the functions of sc.Pkg;
//   - the imports of the package scope: the builtin packages the main package
//     imports automatically;
//   - the builtins (package `$global`).
//
// That is the order of the language itself, which gives a file's imports
// precedence over the package's own names (EvalNames lists the names that it
// finds, for completion). A local variable, a parameter and a
// capture of the same name as an import or a function shadows it, as it would in
// the code of the frame. A closure only captures the variables its body mentions,
// so a variable of an enclosing function that sc.Fn does not use is not found.
// Assignments, to globals and to the variables of the frame, are real, those
// inside lambdas of the expression included.
//
// The variables of the frame the text uses come back as EvalProgram.Captures, to
// be bound by whoever runs the program. Everything else the program reaches, it
// reaches itself.
//
// If the text is not valid in the scope, the error is an *EvalError, with the
// position in the text and the message of every error of the first pass of the
// compiler that found any. Nothing is printed, to the standard error or to a
// logger. A compiler bug is not allowed to take the program down: a panic is
// recovered and returned as an *EvalError whose last diagnostic says "internal
// compiler error". Any other error is not about the text: the scope is not usable.
//
// CompileEval does not change the package, its functions or the program: the eval
// package is a new one. It only reads data that does not change after the
// compilation, so it can be called from any goroutine, and while the program runs.
func CompileEval(sc EvalScope, text string) (prog *EvalProgram, err error) {
	logger := &evalLogger{}
	defer func() {
		r := recover()
		if r != nil {
			prog = nil
			err = logger.internalError(r)
		}
	}()

	err = checkEvalScope(sc)
	if err != nil {
		return nil, err
	}

	// The eval package has the frame's package, which an expression reaches
	// functions of through the literal symbols of the resolver, in the last slot of
	// the dependencies. The imports of the frame's package keep the index they
	// have in it, so that the imports of its debug table mean the same here.
	frame := sc.Pkg
	deps := make([]*vm.CompiledPackage, 0, len(frame.Deps)+1)
	deps = append(deps, nil) // The eval package itself.
	deps = append(deps, frame.Deps[1:]...)
	deps = append(deps, frame)
	selfSlot := len(deps) - 1

	errWrapper := errlogger.NewErrLoggerBase(logger)
	ctx := ast.NewContext(errWrapper, deps)

	pkg := ctx.Emitter().ToCompiledPackage()
	pkg.Name = evalPackageName
	pkg.Deps = deps
	pkg.Deps[0] = pkg // Where the literals of the package itself are.
	err = pkg.AliasGlobals(frame)
	if err != nil {
		return nil, fmt.Errorf("compiler: eval: package %s: %w", frame.Name, err)
	}

	unit, err := parser.ParseEvalUnit(evalFilename, []byte(text), sc.Pseudo, logger)
	if err != nil {
		return nil, logger.parseError(err)
	}

	body, nret := evalBody(unit, logger)
	if body == nil {
		return nil, logger.error()
	}

	// The eval package has the shape of a package of one file with one function,
	// which the resolver is the scope of. Anything a name is not in the function
	// is looked for there.
	fn := &evalFunc{}
	fn.DebugName = "$eval"
	fn.SetPos(body.Pos())
	fn.Block = &ast.StmtBlock{Stmts: ast.ASTs{body}}
	resolver := newEvalResolver(sc, selfSlot, fn)
	root := &evalRoot{fn: fn, resolver: resolver}

	for _, pass := range passes {
		root.RunPass(ctx, pass)
		if errWrapper.Error() != nil {
			return nil, logger.error()
		}
	}

	return &EvalProgram{
		Fn:       pkg.Literals[fn.IdxFunc()].(*vm.Fn),
		Captures: resolver.captureList(),
		NRet:     nret,
	}, nil
}

// checkEvalScope returns an error if the scope cannot be compiled in. The error is
// not an *EvalError: it is a problem with how CompileEval is called, not with the
// text.
func checkEvalScope(sc EvalScope) error {
	switch {
	case sc.Pkg == nil:
		return errors.New("compiler: eval: no package")
	case sc.Pkg.Builtin:
		return fmt.Errorf("compiler: eval: package %s is a builtin package", sc.Pkg.Name)
	case len(sc.Pkg.Deps) == 0 || sc.Pkg.Deps[0] != sc.Pkg:
		return fmt.Errorf("compiler: eval: package %s has not been compiled", sc.Pkg.Name)
	case sc.Fn != nil && sc.Fn.Pkg() != sc.Pkg:
		return fmt.Errorf("compiler: eval: the function is not in package %s", sc.Pkg.Name)
	}

	hasGlobal := slices.ContainsFunc(sc.Pkg.Deps[1:], func(dep *vm.CompiledPackage) bool {
		return dep.Name == globalPackageName
	})
	if !hasGlobal {
		return fmt.Errorf("compiler: eval: package %s does not depend on %s",
			sc.Pkg.Name, globalPackageName)
	}

	for _, name := range sc.Pseudo {
		if !validPseudoName(name) {
			return fmt.Errorf("compiler: eval: %q is not a name for a pseudo-variable", name)
		}
	}
	return nil
}

// globalPackageName is the name of the package of the builtins that every package
// depends on.
const globalPackageName = "$global"

// validPseudoName reports whether name can be written in an expression: `$`
// followed by at least one letter, digit or underscore. It is what the lexer
// reads as a debugger variable.
func validPseudoName(name string) bool {
	if len(name) < 2 || name[0] != '$' {
		return false
	}
	for i := 1; i < len(name); i++ {
		c := name[i]
		isWord := c == '_' ||
			('a' <= c && c <= 'z') ||
			('A' <= c && c <= 'Z') ||
			('0' <= c && c <= '9')
		if !isWord {
			return false
		}
	}
	return true
}

// evalBody picks the statement CompileEval compiles out of the parsed text, and
// returns it with the number of values the function it compiles to returns. An
// expression is turned into a statement that returns it. If there is no such
// statement, it logs why and returns nil.
func evalBody(unit *ast.Unit, logger *evalLogger) (body ast.AST, nret int) {
	const only = "only an expression or an assignment can be evaluated"

	switch {
	case len(unit.Meta) > 0:
		logger.Failf(unit.Meta[0].Pos(), "%s", only)
		return nil, 0
	case len(unit.Imports) > 0:
		logger.Failf(unit.Imports[0].Pos(), "%s", only)
		return nil, 0
	case len(unit.Block) == 0:
		logger.Failf(token.Pos{Line: 1, Col: 1}, "expected an expression or an assignment")
		return nil, 0
	case len(unit.Block) > 1:
		logger.Failf(unit.Block[1].Pos(), "%s: there is more than one statement", only)
		return nil, 0
	}

	switch stmt := unit.Block[0].(type) {
	case *ast.ExprStmt:
		// The statement is not compiled: it only accepts a call, and the value
		// of a call is thrown away. The expression is what the user asks for.
		ret := &ast.ReturnStmt{Values: ast.Exprs{stmt.Expr}}
		ret.SetPos(stmt.Pos())
		return ret, 1

	case *ast.AssignStmt, *ast.AssignOpStmt, *ast.IncDecStmt:
		return stmt, 0

	default:
		logger.Failf(stmt.Pos(), "%s", only)
		return nil, 0
	}
}
