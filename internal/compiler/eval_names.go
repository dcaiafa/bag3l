package compiler

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/dcaiafa/bag3l/internal/vm"
)

// This file lists the names that an expression of the debugger can use in a scope,
// which is what completion needs (specs/debugger.md, section 13.3, completions). The
// list is made from the resolver of CompileEval (eval_resolver.go), which is the one
// place of the order of resolution: a name is listed if, and as what, the resolver
// finds it.

// EvalNameKind says which step of the resolution of CompileEval finds a name. The
// kinds are in the order of the steps: a name that one of them has hides the names of
// the kinds that follow it.
type EvalNameKind int

const (
	// EvalNamePseudo is a debugger pseudo-variable, one of EvalScope.Pseudo.
	EvalNamePseudo EvalNameKind = iota + 1

	// EvalNameLocal is a local variable of the function of the frame that is in scope
	// at the frame's ip.
	EvalNameLocal

	// EvalNameParam is a parameter of the function of the frame.
	EvalNameParam

	// EvalNameCapture is a variable that the function of the frame captured.
	EvalNameCapture

	// EvalNameFileImport is an import of the source file that holds the frame's ip.
	EvalNameFileImport

	// EvalNameGlobal is a global variable of the frame's package.
	EvalNameGlobal

	// EvalNameFunction is a function declared at package level in the frame's package.
	EvalNameFunction

	// EvalNamePackageImport is an import of the package scope: the builtin packages
	// that the main package imports by itself.
	EvalNamePackageImport

	// EvalNameBuiltin is a symbol of the package `$global`, which is visible without an
	// import.
	EvalNameBuiltin
)

func (k EvalNameKind) String() string {
	switch k {
	case EvalNamePseudo:
		return "pseudo"
	case EvalNameLocal:
		return "local"
	case EvalNameParam:
		return "param"
	case EvalNameCapture:
		return "capture"
	case EvalNameFileImport:
		return "fileImport"
	case EvalNameGlobal:
		return "global"
	case EvalNameFunction:
		return "function"
	case EvalNamePackageImport:
		return "packageImport"
	case EvalNameBuiltin:
		return "builtin"
	default:
		return fmt.Sprintf("EvalNameKind(%d)", int(k))
	}
}

// EvalName is a name that an expression can use in a scope.
type EvalName struct {
	Name string
	Kind EvalNameKind

	// Pkg is the package that the name stands for, for an import (EvalNameFileImport and
	// EvalNamePackageImport): what an expression can follow the name and a dot with is
	// in Pkg.Symbols and Pkg.Globals. It is nil for any other name.
	Pkg *vm.CompiledPackage
}

// EvalNames lists the names that an expression compiled in sc can use: for each name
// that CompileEval would resolve, the step of the resolution that finds it. A name
// that a step shadows is listed once, as the first step has it, and a local variable
// that is not in scope at sc.IP is not listed, as it would not be found. The list is
// in the order of the resolution, and by name within a kind.
//
// Only what an expression can say is listed: the pseudo-variables of sc and the
// identifiers. The names that the compiler makes up for what it synthesizes (they
// start with `$`: the initializer of a package, the builtins that implement the
// language's own syntax) are not, and neither is the blank identifier. A name that is
// a keyword of the language would be, if a package exported one: the caller that
// offers names to be typed leaves those out.
//
// The scope is checked as CompileEval checks it, and the error is not about a name,
// but about the scope. Like CompileEval, it reads data that does not change after the
// compilation, so it may be called while the program runs.
func EvalNames(sc EvalScope) ([]EvalName, error) {
	err := checkEvalScope(sc)
	if err != nil {
		return nil, err
	}
	r := newEvalResolver(sc, len(sc.Pkg.Deps), &evalFunc{})
	return r.names(), nil
}

// names lists the names that lookup finds, each once: every source of a name of the
// scope is visited, and what lookup says of the name is what is listed.
func (r *evalResolver) names() []EvalName {
	var candidates []string
	for name := range r.pseudo {
		candidates = append(candidates, name)
	}
	if r.hasFrame {
		for _, l := range r.info.Locals {
			candidates = append(candidates, l.Name)
		}
		for _, p := range r.info.Params {
			candidates = append(candidates, p.Name)
		}
		for _, c := range r.info.Captures {
			candidates = append(candidates, c.Name)
		}
	}
	for name := range r.fileImports {
		candidates = append(candidates, name)
	}
	for _, g := range r.pkgInfo.Globals {
		candidates = append(candidates, g.Name)
	}
	for name := range r.pkgInfo.Functions {
		candidates = append(candidates, name)
	}
	for name := range r.pkgInfo.PkgImports {
		candidates = append(candidates, name)
	}
	if r.global != nil {
		for name := range r.global.Symbols {
			candidates = append(candidates, name)
		}
	}

	seen := make(map[string]bool, len(candidates))
	var names []EvalName
	for _, name := range candidates {
		if seen[name] || !r.sayable(name) {
			continue
		}
		seen[name] = true

		hit, ok := r.lookup(name)
		if !ok {
			continue // Not in scope at the ip: a local of another block.
		}
		n := EvalName{Name: name, Kind: hit.kind}
		isImport := hit.kind == EvalNameFileImport || hit.kind == EvalNamePackageImport
		if isImport && hit.index >= 0 && hit.index < len(r.frame.Deps) {
			n.Pkg = r.frame.Deps[hit.index]
		}
		names = append(names, n)
	}

	slices.SortFunc(names, func(a, b EvalName) int {
		return cmp.Or(cmp.Compare(a.Kind, b.Kind), strings.Compare(a.Name, b.Name))
	})
	return names
}

// sayable reports whether an expression can use name as it is: it is a pseudo-variable
// of the scope, or an identifier of the language (ID in parser/lexer.lox) that is not
// the blank identifier.
func (r *evalResolver) sayable(name string) bool {
	if r.pseudo[name] {
		return true
	}
	if name == "_" {
		return false
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		letter := c == '_' || 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z'
		digit := '0' <= c && c <= '9'
		if !letter && !(digit && i > 0) {
			return false
		}
	}
	return name != ""
}
