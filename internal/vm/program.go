package vm

import (
	"github.com/dcaiafa/bag3l/internal/meta"
)

type PackageSymbolType uint8

type Program struct {
	Packages []*CompiledPackage
}

func (p *Program) MainPackage() *CompiledPackage {
	return p.Packages[len(p.Packages)-1]
}

// MainPackageIndex returns the index of the main package in Packages. It is the
// last one: a package is compiled after the packages it imports.
func (p *Program) MainPackageIndex() int {
	return len(p.Packages) - 1
}

// MainFn returns the function that starts the program: `$main` of the main
// package. It runs the package initializers (`$init`) and then calls the `main` of
// the program.
func (p *Program) MainFn() *Fn {
	main := p.MainPackage()
	return main.Literals[main.MainFnNdx].(*Fn)
}

func (p *Program) Metadata() *meta.Metadata {
	return p.MainPackage().Metadata
}

type CompiledPackage struct {
	Name    string
	Builtin bool

	// Index is the index of the CompiledPackage in the list of program packages.
	// The compiler sets it for the packages it compiles from source only: every
	// builtin package has 0.
	Index int

	Metadata  *meta.Metadata
	MainFnNdx int

	numGlobals int
	globals    []Value
	Literals   []Value
	params     map[string]*Param
	reqParamN  int

	Deps    []*CompiledPackage
	Symbols map[string]int // symbolName => LiteralsIndex

	// Globals has the index of each variable that the package declares, by name:
	// the packages that import it can read them (OpLoadPkgGlobal). It is nil for a
	// builtin package, which has none.
	Globals map[string]int

	// debug is the package's debug table. The emitter writes it as the package is
	// compiled. The interpreter never reads it.
	debug pkgDebug
}

// FnLiteral is an entry of a package's Literals that holds a Bag3l function.
type FnLiteral struct {
	// Index is the index of the function in the package's Literals.
	Index int

	// Fn is the function itself, not a copy of it.
	Fn *Fn
}

// Fns returns the Bag3l functions of the package, in the order of their literal
// index. They are all the functions the compiler emitted: the ones declared at
// package level, the ones nested in other functions (closures, lambdas, generator
// bodies and defer thunks) and the synthesized `$init` and `$main`. A builtin
// package has none: its literals are native functions. The slice is a copy, and
// the functions are not.
func (p *CompiledPackage) Fns() []FnLiteral {
	var fns []FnLiteral
	for i, lit := range p.Literals {
		fn, ok := lit.(*Fn)
		if ok {
			fns = append(fns, FnLiteral{Index: i, Fn: fn})
		}
	}
	return fns
}
