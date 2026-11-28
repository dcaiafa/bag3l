package debugger

import (
	"fmt"
	"math"
	"strings"

	"github.com/dcaiafa/bag3l/internal/vm"
)

// FuncRef is a function that a name refers to: a function of Bag3l or a native
// one.
type FuncRef struct {
	// Package is the package the function is in, and PackageIndex its position
	// in vm.Program.Packages.
	Package      *vm.CompiledPackage
	PackageIndex int

	// Name is the name the package knows the function by: the name it exports it
	// under for a native function, and the key of vm.CompiledPackage.Symbols for
	// a function declared at package level. For a function of the main package
	// that is declared inside another one, which the package does not export, it
	// is the name it was declared with.
	Name string

	// Literal is the index of the function's literal in Package.Literals.
	Literal int

	// Fn is the function, if it is a function of Bag3l, and nil for a native one.
	Fn *vm.Fn

	// Native is the function, if it is native, and nil for a function of Bag3l.
	// For a builtin package it is the *vm.NativeFn of the literal, and it is the
	// value that Debugger.OnNativeCall reports as the callee.
	Native vm.Callable

	// DeclPos is where a function of Bag3l is declared, and the zero value for a
	// native function.
	DeclPos vm.SourcePos
}

// IsNative reports whether the function is a native function.
func (r FuncRef) IsNative() bool {
	return r.Fn == nil
}

// QualifiedName is the name of the package, a dot, and Name: "main.add",
// "main/greet.hello", "str.split", "$global.print".
func (r FuncRef) QualifiedName() string {
	pkg := ""
	if r.Package != nil {
		pkg = r.Package.Name
	}
	return pkg + "." + r.Name
}

// String is the qualified name, followed by the declaration position of a function
// of Bag3l, which tells apart functions that go by one name.
func (r FuncRef) String() string {
	if r.DeclPos.Line > 0 {
		return fmt.Sprintf("%s (%s:%d:%d)", r.QualifiedName(),
			r.DeclPos.File, r.DeclPos.Line, r.DeclPos.Col)
	}
	return r.QualifiedName()
}

// FuncInfo describes a function of Bag3l: what the bag3l/functions and
// bag3l/functionAt requests report.
type FuncInfo struct {
	// Fn is the function.
	Fn *vm.Fn

	// Name is the display name of the function as stack traces show it
	// (vm.FnDebugInfo.Name): "$anon" for a function literal and the body of a
	// generator, "$defer" for the thunk of a `defer`, "$init" and "$main" for the
	// functions the compiler synthesizes for a package. Kind and Parent tell what
	// it is.
	Name string

	// Package is the name of the function's package (vm.CompiledPackage.Name) and
	// PackageIndex its position in vm.Program.Packages.
	Package      string
	PackageIndex int

	// Literal is the index of the function in the package's Literals.
	Literal int

	Kind vm.FnKind

	// DeclPos and EndPos are where the function is declared and where its closing
	// token is, as vm.FnDebugInfo has them. A position is the zero value when the
	// function has none, which is the case of the functions the compiler
	// synthesizes.
	DeclPos, EndPos vm.SourcePos

	// Addr is the address of the function's first instruction, ip 0. The
	// function's instructions are the NumInstrs addresses from it.
	Addr      uint64
	NumInstrs int

	// Parent is the function this one is declared in, or nil for a function at
	// package level.
	Parent *vm.Fn
}

// QualifiedName is the name of the package, a dot, and Name: "main.add",
// "main/greet.hello", "main.$anon". Funcs filters on it.
func (f FuncInfo) QualifiedName() string {
	return f.Package + "." + f.Name
}

// LookupFunc finds the function a name refers to, for a function breakpoint
// (docs/debugger.md, section 9.2). There are two forms of name.
//
//   - "f" is a function of the main package called f: a function declared at
//     package level (the keys of the package's symbols, which include the
//     synthesized "$init" and "$main"), or, when there is none, one declared
//     inside another function, so that the functions of a script without
//     `func main`, which the compiler makes closures of the `main` it wraps the
//     script in, can be named. The search of the second kind goes through every
//     function of the main package by its declared name, leaves out the names
//     that start with "$" (function literals, generator bodies, thunks) and fails
//     with an *AmbiguousFuncError if two functions have the name, as two nested
//     helpers of different functions can. A function of the script that is
//     declared under the name of a builtin hides it, as it does in the program.
//     If the main package has no such function, "f" is a function exported by the
//     builtin package $global: "print", "len", "map".
//   - "pkg.f" is the function f of a package. The name is split at the last dot,
//     so a package name can be a path, as in "path/filepath.join" or
//     "main/greet.hello", or can contain dots. pkg is a package of the program by
//     its name, which is the registered name for a builtin package
//     ("encoding/hex"), the expanded path for an imported package ("main/greet")
//     and the module name for the main package. If no package has exactly that
//     name, pkg is the suffix, on components of the name (the "/" separated
//     parts), of the names of packages: "hex.encode" is "encoding/hex.encode"
//     and "greet.hello" is "main/greet.hello". The function must exist in the
//     package, so a name that is a suffix of two packages is ambiguous only if
//     both have f. In the main package, f is found as in the first form.
//
// An empty name, or a "pkg.f" with an empty pkg or f, finds nothing.
//
// The function is a Bag3l function (FuncRef.Fn) or a native one
// (FuncRef.Native). Nothing is found for a name a package exports that is not a
// function, such as "crypto.ALPHANUM".
//
// When nothing matches the error is a *FuncNotFoundError, and when several
// functions do it is an *AmbiguousFuncError that lists them, ordered by package
// and literal index. They match ErrFuncNotFound and ErrAmbiguousFunc.
func (ix *ProgramIndex) LookupFunc(name string) (FuncRef, error) {
	dot := strings.LastIndexByte(name, '.')
	if dot < 0 {
		return ix.lookupPlainFunc(name)
	}
	return ix.lookupQualifiedFunc(name, name[:dot], name[dot+1:])
}

// lookupPlainFunc is LookupFunc for a name without a dot.
func (ix *ProgramIndex) lookupPlainFunc(name string) (FuncRef, error) {
	if name == "" {
		return FuncRef{}, &FuncNotFoundError{Name: name, Reason: "the name is empty"}
	}

	refs, notFunc := ix.funcsNamed(ix.main, name)
	if len(refs) == 0 {
		var other bool
		refs, other = ix.funcsNamed(ix.global, name)
		notFunc = notFunc || other
	}

	reason := "there is no such function in the main package or in $global"
	if notFunc {
		reason = fmt.Sprintf("%q is not a function", name)
	}
	return ix.pickFunc(name, refs, reason)
}

// lookupQualifiedFunc is LookupFunc for a name that is a package name, a dot and
// a function name.
func (ix *ProgramIndex) lookupQualifiedFunc(name, pkgName, fnName string) (FuncRef, error) {
	if pkgName == "" || fnName == "" {
		return FuncRef{}, &FuncNotFoundError{Name: name, Reason: "the package or the function name is empty"}
	}

	positions := ix.packagesNamed(pkgName)
	if len(positions) == 0 {
		return FuncRef{}, &FuncNotFoundError{
			Name:   name,
			Reason: fmt.Sprintf("no package is called %q", pkgName),
		}
	}

	var refs []FuncRef
	notFunc := false
	for _, pos := range positions {
		found, other := ix.funcsNamed(pos, fnName)
		refs = append(refs, found...)
		notFunc = notFunc || other
	}

	reason := fmt.Sprintf("package %q has no function %q", pkgName, fnName)
	if len(positions) > 1 {
		reason = fmt.Sprintf("the packages that %q names have no function %q", pkgName, fnName)
	}
	if notFunc {
		reason = fmt.Sprintf("%q is not a function", name)
	}
	return ix.pickFunc(name, refs, reason)
}

// pickFunc returns the only function of refs, or the error for none or for
// several.
func (ix *ProgramIndex) pickFunc(name string, refs []FuncRef, notFoundReason string) (FuncRef, error) {
	switch len(refs) {
	case 0:
		return FuncRef{}, &FuncNotFoundError{Name: name, Reason: notFoundReason}
	case 1:
		return refs[0], nil
	}
	return FuncRef{}, &AmbiguousFuncError{Name: name, Candidates: refs}
}

// packagesNamed returns the positions of the packages that a package name refers
// to: the ones with exactly that name, or if there are none, the ones whose name
// ends with it on a component.
func (ix *ProgramIndex) packagesNamed(name string) []int {
	var exact []int
	for i := range ix.pkgs {
		pkg := ix.pkgs[i].Pkg
		if pkg != nil && pkg.Name == name {
			exact = append(exact, i)
		}
	}
	if len(exact) > 0 {
		return exact
	}

	want := strings.Split(name, "/")
	var suffixed []int
	for i := range ix.pkgs {
		pkg := ix.pkgs[i].Pkg
		if pkg == nil {
			continue
		}
		have := strings.Split(pkg.Name, "/")
		if len(have) < len(want) {
			continue
		}
		tail := have[len(have)-len(want):]
		same := true
		for k := range want {
			if tail[k] != want[k] {
				same = false
				break
			}
		}
		if same {
			suffixed = append(suffixed, i)
		}
	}
	return suffixed
}

// funcsNamed returns the functions that go by name in the package at position
// pos: the one the package exports under that name, or, for the main package
// only, if it exports none, the functions declared under the name in other
// functions. notFunc is true if the package exports the name and it is not a
// function.
func (ix *ProgramIndex) funcsNamed(pos int, name string) (refs []FuncRef, notFunc bool) {
	if pos < 0 || pos >= len(ix.pkgs) || ix.pkgs[pos].Pkg == nil {
		return nil, false
	}
	pkg := &ix.pkgs[pos]

	sym, exported := pkg.Symbols[name]
	if exported {
		ref := FuncRef{
			Package:      pkg.Pkg,
			PackageIndex: pos,
			Name:         name,
			Literal:      sym.Literal,
		}
		switch {
		case sym.Fn != nil:
			ref.Fn = sym.Fn.Fn
			ref.DeclPos = sym.Fn.Info.DeclPos
			return []FuncRef{ref}, false
		case sym.Native != nil:
			ref.Native = sym.Native
			return []FuncRef{ref}, false
		}
		return nil, true
	}

	if pos != ix.main {
		return nil, false
	}
	for _, rec := range ix.mainByName[name] {
		refs = append(refs, FuncRef{
			Package:      pkg.Pkg,
			PackageIndex: pos,
			Name:         rec.Info.Name,
			Literal:      rec.Info.Literal,
			Fn:           rec.Fn,
			DeclPos:      rec.Info.DeclPos,
		})
	}
	return refs, false
}

// EntryIP returns the ip a function breakpoint on fn binds to (docs/debugger.md,
// section 9.2), and whether that instruction starts a statement.
//
// It is the first statement start at or after the end of the function's
// prologue (vm.FnDebugInfo.PrologueEnd, the ip after OpInitCallFrame and the
// OpLiftArgs that box the lifted parameters), so that the parameters are padded
// and readable when it stops, and a lifted one is boxed. A function with no
// statement start, which is one with an empty body, one with only declarations
// that emit nothing, the outer function of a generator and `$main`, binds to the
// first instruction after the prologue, which is not a statement start. The body
// of a generator is a function of its own with statements; a function breakpoint
// on the generator binds to the outer function, as the name that LookupFunc finds
// is that one.
//
// A function that has no instruction after its prologue has nowhere to bind: the
// error is ErrNoEntry. The compiler cannot make one, since it ends every function
// with a return, but a function with no instructions at all, or with a prologue
// that is all of them, has none. A fn that is nil or not part of the program is
// an error matching ErrNotInProgram.
func (ix *ProgramIndex) EntryIP(fn *vm.Fn) (ip int, stmt bool, err error) {
	rec := ix.byFn[fn]
	if rec == nil {
		return 0, false, ErrNotInProgram
	}
	return rec.EntryIP()
}

// Funcs lists the functions of Bag3l of the program, nested functions included:
// the functions of every source package, and the `$init` and `$main` the compiler
// synthesizes. The builtin packages have none. A function is listed if its
// qualified name (FuncInfo.QualifiedName: the package name, a dot and the display
// name) contains filter; the match is a case-sensitive substring, and an empty
// filter lists every function. The caller can filter the result further.
//
// The order is stable: by the position of the package in vm.Program.Packages and
// then by the index of the function's literal. The slice is the caller's.
func (ix *ProgramIndex) Funcs(filter string) []FuncInfo {
	var funcs []FuncInfo
	for _, rec := range ix.fns {
		if filter == "" || strings.Contains(rec.QName, filter) {
			funcs = append(funcs, rec.Info)
		}
	}
	return funcs
}

// FuncAtAddr returns the function that contains an instruction address. The
// address must be that of an instruction of a function of the program, as FnAt
// requires: the error matches ErrInvalidAddress otherwise.
func (ix *ProgramIndex) FuncAtAddr(addr uint64) (FuncInfo, error) {
	rec, _, err := ix.lookupAddr(addr)
	if err != nil {
		return FuncInfo{}, err
	}
	return rec.Info, nil
}

// FuncAtPos returns the innermost function that contains a source position, so
// that a client can ask for the function around the cursor. The file is resolved
// as ResolveFile does. A line below 1 or a negative column is an error matching
// ErrInvalidPosition. Column 0 means no column; see below.
//
// A function contains the position if it is between the function's declaration
// position (DeclPos) and its end position (EndPos), both included, in the same
// file. Positions compare by line and then by column. EndPos is where the closing
// token starts, so a position inside a closing token that is longer than a byte,
// as the last token of a short lambda can be, past its first byte, is outside.
// Of the functions that contain the position the innermost is the one that
// starts last, then the one that ends first, then the one nested in more
// functions: a position in a generator is in the body of the generator, which is
// nested in the outer function and has the same extent.
//
// Without a column the position is the line. If the line has a statement start,
// the position is that of the first one, as ResolveLine would bind it, so that a
// line that holds a statement and a lambda gives the function of the statement.
// If it has none, any function whose lines include the line contains it.
//
// Some functions have no known extent: EndPos is zero for the main function of a
// script without `func main`, for the thunk of a `defer`, for the lambda of a
// `.field` shorthand, and for `$init` and `$main` (which have no DeclPos either).
// When no function with an extent contains the position, which is the case of the
// statements of such a script and of the initializers of package-level variables,
// the answer is found from the statements instead: the function that owns the
// nearest statement start at or before the position in the file (the first one,
// when there are several functions at that position). If that function has an
// extent, which the position is not in, or is one of the small synthesized ones
// (a thunk, a `.field` lambda), the search goes to the function it is declared in,
// and on, until it reaches a function of kind func or pkgMain that has no known
// extent: the main function of a script, or `$init`. A position that is before
// every statement of the file, or that follows only functions that ended, has no
// function and the error is a *FuncNotFoundError.
func (ix *ProgramIndex) FuncAtPos(file string, line, col int) (FuncInfo, error) {
	p, err := ix.paths.Resolve(file)
	if err != nil {
		return FuncInfo{}, err
	}
	if line < 1 || col < 0 {
		return FuncInfo{}, indexInvalidPosition(line, col)
	}

	lineOnly := false
	if col == 0 {
		i := p.FirstAtOrAfter(line, 0)
		if i < len(p.Starts) && p.Starts[i].Line == line {
			col = p.Starts[i].Col
		} else {
			lineOnly = true
		}
	}

	var best *indexFn
	for _, f := range p.Extents {
		if !f.ExtentContains(line, col, lineOnly) {
			continue
		}
		if best == nil || f.MoreInnerThan(best) {
			best = f
		}
	}
	if best != nil {
		return best.Info, nil
	}

	// No function with an extent contains the position. Look for the statement
	// before it.
	probeCol := col
	if lineOnly {
		probeCol = math.MaxInt
	}
	after := p.FirstAfter(line, probeCol)
	if after > 0 {
		last := p.Starts[after-1]
		first := p.FirstAtOrAfter(last.Line, last.Col)
		f := p.Starts[first].Fn
		for depth := 0; f != nil && depth <= len(ix.fns); depth++ {
			unbounded := !f.HasExtent() &&
				(f.Info.Kind == vm.FnKindFunc || f.Info.Kind == vm.FnKindPkgMain)
			if unbounded {
				return f.Info, nil
			}
			f = ix.byFn[f.Info.Parent]
		}
	}

	return FuncInfo{}, &FuncNotFoundError{
		Name:   fmt.Sprintf("%s:%d:%d", p.Path, line, col),
		Reason: "no function contains the position",
	}
}
