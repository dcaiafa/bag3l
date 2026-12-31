package debugger

import (
	"sort"

	"github.com/dcaiafa/bag3l/internal/vm"
)

// This file is the program index: a pure, read-only lookup structure built once
// from a compiled *vm.Program. It answers where a source position, a function
// name or an instruction address lives in the bytecode (specs/debugger.md,
// sections 9.1, 9.2 and 13.3). It runs no code and uses no VM, no network and no
// protocol: it reads the tables the compiler recorded (the position table, the
// function and package debug tables), and the engine and the protocol layer
// share it.
//
// The methods are in the files of the same prefix:
//
//   - index_files.go: the source files and ResolveFile;
//   - index_stmt.go: the statement starts, ResolveLine, LineCandidates and
//     LocationOf;
//   - index_func.go: functions by name, by address and by position, EntryIP and
//     the function listing;
//   - index_addr.go: addresses.

// indexGlobalPackage is the name of the builtin package whose symbols are visible
// without an import.
const indexGlobalPackage = "$global"

// ProgramIndex is the index of a program. Build it with NewProgramIndex.
//
// It is immutable: nothing writes it after NewProgramIndex returns, so any
// number of goroutines can call its methods at the same time, whatever the
// program is doing. It does not read instructions after it was built, only
// their number, which a breakpoint patching an OpBreak in place does not change,
// and it keeps nothing of the program that the VM changes while it runs.
//
// The slices and the structs it returns are the caller's to keep and change,
// except for what they point to: the *vm.Fn and *vm.CompiledPackage of the
// program.
//
// It assumes what the compiler guarantees about a program: the packages in
// Program.Packages are different, and a function is a literal of its own package,
// once. A function that is not (a hand-built program can say anything) is not
// part of the index.
type ProgramIndex struct {
	// pkgs holds, at each position of vm.Program.Packages, what the index knows
	// of the package. It is the position, not CompiledPackage.Index (0 for every
	// builtin package), that is the package index of an address.
	pkgs []indexPackage

	// main is the position of the main package in pkgs, which is the last one
	// (Program.MainPackageIndex), or -1 if the program has no packages. global is
	// the position of the builtin package $global, or -1.
	main   int
	global int

	// mainByName holds the functions of the main package that go by a name, which
	// a function breakpoint can name: every function but the ones the compiler
	// synthesized, whose names start with "$".
	mainByName map[string][]*indexFn

	// files lists the source files, in order of package and compilation.
	files []FileInfo

	// paths is the set of the source files, by recorded path.
	paths *indexPathSet

	// fns lists the functions of Bag3l of the program, ordered by package and
	// literal index, and byFn finds one by pointer.
	fns  []*indexFn
	byFn map[*vm.Fn]*indexFn
}

// NewProgramIndex builds the index of prog. It reads the program and writes
// nothing of it. A nil program, and a program without packages, have an index
// that finds nothing.
//
// It copies the code of every function once, to count the instructions
// (vm.Fn.Instrs), so it must not run while a breakpoint is being patched in
// (vm.Fn.PatchBreak): build the index before the program runs, or from a hook with
// the world stopped.
func NewProgramIndex(prog *vm.Program) *ProgramIndex {
	ix := &ProgramIndex{
		main:       -1,
		global:     -1,
		mainByName: make(map[string][]*indexFn),
		byFn:       make(map[*vm.Fn]*indexFn),
	}
	if prog == nil {
		ix.paths = newIndexPathSet(nil)
		return ix
	}

	// The packages, and their source files.
	ix.pkgs = make([]indexPackage, len(prog.Packages))
	infos := make([]vm.PkgDebugInfo, len(prog.Packages))
	seen := make(map[*vm.CompiledPackage]bool, len(prog.Packages))
	var paths []string
	for i, pkg := range prog.Packages {
		if pkg == nil || seen[pkg] {
			continue
		}
		seen[pkg] = true
		ix.pkgs[i] = newIndexPackage(pkg)
		infos[i] = pkg.DebugInfo()

		for _, src := range infos[i].Sources {
			ix.files = append(ix.files, FileInfo{
				Path:         src.Path,
				Package:      pkg.Name,
				PackageIndex: i,
				SHA256:       src.SHA256,
				HasText:      src.HasText,
			})
			paths = append(paths, src.Path)
		}

		if pkg.Builtin && pkg.Name == indexGlobalPackage && ix.global < 0 {
			ix.global = i
		}
	}
	ix.paths = newIndexPathSet(paths)
	if len(ix.pkgs) > 0 && ix.pkgs[len(ix.pkgs)-1].Pkg != nil {
		ix.main = len(ix.pkgs) - 1
	}

	// The functions of Bag3l.
	for i := range ix.pkgs {
		ip := &ix.pkgs[i]
		if ip.Pkg == nil {
			continue
		}
		for _, lit := range ip.Pkg.Fns() {
			fn := lit.Fn
			if fn == nil || fn.Pkg() != ip.Pkg {
				continue
			}
			_, dup := ix.byFn[fn]
			if dup {
				continue
			}
			rec := newIndexFn(fn, ip.Pkg, i, lit.Index)
			ix.byFn[fn] = rec
			ip.Fns[lit.Index] = rec
			ix.fns = append(ix.fns, rec)
		}
	}
	for _, rec := range ix.fns {
		rec.Depth = ix.depthOf(rec)
	}

	// The names the packages export, and the main package's functions by name.
	for i := range ix.pkgs {
		ip := &ix.pkgs[i]
		if ip.Pkg == nil {
			continue
		}
		for name, literal := range infos[i].Functions {
			ip.Symbols[name] = newIndexSymbol(ip, literal)
		}
	}
	if ix.main >= 0 {
		for _, rec := range ix.pkgs[ix.main].Fns {
			if rec == nil || rec.Info.Name == "" || rec.Info.Name[0] == '$' {
				continue
			}
			ix.mainByName[rec.Info.Name] = append(ix.mainByName[rec.Info.Name], rec)
		}
	}

	// The statement starts and the extents of functions, by file.
	for _, rec := range ix.fns {
		for _, loc := range rec.Locs {
			if !loc.Stmt {
				continue
			}
			p := ix.paths.Get(loc.File)
			if p == nil {
				continue
			}
			p.AddStart(indexStart{Line: loc.Line, Col: loc.Col, Fn: rec, IP: loc.IP})
		}
		if rec.HasExtent() {
			p := ix.paths.Get(rec.Info.DeclPos.File)
			if p != nil {
				p.AddExtent(rec)
			}
		}
	}
	ix.paths.Seal()

	return ix
}

// depthOf returns the number of functions that rec is nested in.
func (ix *ProgramIndex) depthOf(rec *indexFn) int {
	depth := 0
	cur := rec
	for depth <= len(ix.fns) {
		parent := ix.byFn[cur.Info.Parent]
		if parent == nil {
			break
		}
		depth++
		cur = parent
	}
	return depth
}

// indexPackage is what the index knows of a package.
type indexPackage struct {
	// Pkg is the package. It is nil at a position of Program.Packages that holds
	// no package, or one that is listed there already.
	Pkg *vm.CompiledPackage

	// Fns holds the functions of Bag3l at the index of their literal: it is as
	// long as the package's Literals, and nil at the literals that are not one.
	Fns []*indexFn

	// Symbols are the names the package exports, as vm.CompiledPackage.Symbols:
	// the functions declared at package level for a source package, and the
	// exports for a builtin one.
	Symbols map[string]indexSymbol
}

func newIndexPackage(pkg *vm.CompiledPackage) indexPackage {
	return indexPackage{
		Pkg:     pkg,
		Fns:     make([]*indexFn, len(pkg.Literals)),
		Symbols: make(map[string]indexSymbol, len(pkg.Symbols)),
	}
}

// indexSymbol is what a package exports under a name.
type indexSymbol struct {
	// Literal is the index of the value in the package's Literals.
	Literal int

	// Fn is set when the value is a function of Bag3l, and Native when it is a
	// native function. Neither is set for any other value.
	Fn     *indexFn
	Native vm.Value
}

// newIndexSymbol classifies what the package exports at a literal: a function of
// Bag3l, a native function (any other value that can be called, a type that can be
// called included), or another value. A function of Bag3l counts only at the
// literal where the index has it, which is the only one that FnAt finds: a
// function that the package lists under a literal of another package, or a second
// time, is not a function here.
func newIndexSymbol(pkg *indexPackage, literal int) indexSymbol {
	sym := indexSymbol{Literal: literal}
	if literal < 0 || literal >= len(pkg.Pkg.Literals) {
		return sym
	}
	switch v := pkg.Pkg.Literals[literal].(type) {
	case *vm.Fn:
		sym.Fn = pkg.Fns[literal]
	case *vm.Type:
		// Every type has the operation of a call, and only some can be called.
		if v.CanBeCalled() {
			sym.Native = v
		}
	default:
		if vm.IsCallable(v) {
			sym.Native = v
		}
	}
	return sym
}

// indexFn is a function of Bag3l, with the tables of it that the index queries.
// It is built once, and holds copies of what the VM exposes by copy, so that no
// query copies a table again.
type indexFn struct {
	Fn *vm.Fn

	// Info describes the function to the callers of the index.
	Info FuncInfo

	// QName is the qualified name that a function listing is filtered by.
	QName string

	// PrologueEnd is vm.FnDebugInfo.PrologueEnd.
	PrologueEnd int

	// Locs is the position table of the function, sorted by ip.
	Locs []vm.LocationInfo

	// StmtIPs are the ips of the statement starts, in ascending order.
	StmtIPs []int

	// Depth is the number of functions the function is nested in.
	Depth int
}

func newIndexFn(fn *vm.Fn, pkg *vm.CompiledPackage, pkgIndex, literal int) *indexFn {
	debug := fn.DebugInfo()

	rec := &indexFn{
		Fn:          fn,
		PrologueEnd: debug.PrologueEnd,
		Locs:        fn.Locations(),
	}
	for _, loc := range rec.Locs {
		if loc.Stmt {
			rec.StmtIPs = append(rec.StmtIPs, loc.IP)
		}
	}

	// A function whose literal or package index does not fit an address has no
	// address. The compiler cannot make one, and the index keeps it, with address 0.
	addr, err := vm.EncodeAddr(pkgIndex, literal, 0)
	if err != nil {
		addr = 0
	}
	rec.Info = FuncInfo{
		Fn:           fn,
		Name:         debug.Name,
		Package:      pkg.Name,
		PackageIndex: pkgIndex,
		Literal:      literal,
		Kind:         debug.Kind,
		DeclPos:      debug.DeclPos,
		EndPos:       debug.EndPos,
		Addr:         addr,
		NumInstrs:    len(fn.Instrs()),
		Parent:       debug.Parent,
	}
	rec.QName = pkg.Name + "." + debug.Name
	return rec
}

// LocationAt returns the entry of the position table that covers ip: the last
// entry at or before it. ok is false if there is none, and for an ip that is not
// an instruction of the function.
func (f *indexFn) LocationAt(ip int) (loc vm.LocationInfo, ok bool) {
	if ip < 0 || ip >= f.Info.NumInstrs {
		return vm.LocationInfo{}, false
	}
	i := sort.Search(len(f.Locs), func(i int) bool { return f.Locs[i].IP > ip })
	if i == 0 {
		return vm.LocationInfo{}, false
	}
	return f.Locs[i-1], true
}

// PlaceAt returns the source position to show for the instruction at ip: that of the
// entry that covers it or, if the compiler synthesized the instruction (the entry has
// no file), that of the nearest entry before it that has a position. The position of
// an earlier entry is where the code that the instruction belongs to came from, not a
// statement start of ip: its Stmt is false and its Col 0. ok is false as it is for
// LocationAt, and when no entry of the function up to ip has a position.
func (f *indexFn) PlaceAt(ip int) (loc vm.LocationInfo, ok bool) {
	if ip < 0 || ip >= f.Info.NumInstrs {
		return vm.LocationInfo{}, false
	}
	i := sort.Search(len(f.Locs), func(i int) bool { return f.Locs[i].IP > ip })
	for j := i - 1; j >= 0; j-- {
		loc = f.Locs[j]
		if loc.File == "" || loc.Line == 0 {
			continue
		}
		if j != i-1 {
			loc.Col, loc.Stmt = 0, false
		}
		return loc, true
	}
	return vm.LocationInfo{}, false
}

// HasExtent reports whether the function has a source extent: a declaration
// position and an end position in the same file. A function the compiler
// synthesized has none, or only the first: the main function of a script
// without `func main`, the thunk of a `defer`, a `.field` lambda, `$init` and
// `$main`.
func (f *indexFn) HasExtent() bool {
	d, e := f.Info.DeclPos, f.Info.EndPos
	return d.Line > 0 && e.Line > 0 && d.File != "" && d.File == e.File
}

// ExtentContains reports whether the function's extent contains the position.
// Both ends belong to it. With lineOnly the column is not compared, and the
// position is a whole line. It is false for a function with no extent.
func (f *indexFn) ExtentContains(line, col int, lineOnly bool) bool {
	if !f.HasExtent() {
		return false
	}
	d, e := f.Info.DeclPos, f.Info.EndPos
	if lineOnly {
		return d.Line <= line && line <= e.Line
	}
	afterDecl := line > d.Line || (line == d.Line && col >= d.Col)
	beforeEnd := line < e.Line || (line == e.Line && col <= e.Col)
	return afterDecl && beforeEnd
}

// MoreInnerThan reports whether f is the better answer than o to "the innermost
// function containing a position", when both contain it. Extents nest, so the
// one that starts later is inside; when they start together, the one that ends
// sooner; when they are the same, the one nested in more functions, which is the
// body of a generator against its outer function.
func (f *indexFn) MoreInnerThan(o *indexFn) bool {
	d, od := f.Info.DeclPos, o.Info.DeclPos
	if d.Line != od.Line {
		return d.Line > od.Line
	}
	if d.Col != od.Col {
		return d.Col > od.Col
	}
	e, oe := f.Info.EndPos, o.Info.EndPos
	if e.Line != oe.Line {
		return e.Line < oe.Line
	}
	if e.Col != oe.Col {
		return e.Col < oe.Col
	}
	return f.Depth > o.Depth
}

// EntryIP returns where a function breakpoint binds. See ProgramIndex.EntryIP.
func (f *indexFn) EntryIP() (ip int, stmt bool, err error) {
	from := max(f.PrologueEnd, 0)
	i := sort.SearchInts(f.StmtIPs, from)
	if i < len(f.StmtIPs) {
		return f.StmtIPs[i], true, nil
	}
	if from < f.Info.NumInstrs {
		return from, false, nil
	}
	return 0, false, ErrNoEntry
}
