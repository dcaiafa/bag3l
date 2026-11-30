package vm

import (
	"maps"
	"slices"
)

// This file holds the package debug table: what a debugger needs to know about a
// compiled package beyond its code and the debug tables of its functions: the
// named global variables, the imports that are in scope in each source file and
// the source files themselves. The compiler records it through Emitter methods
// (DeclareGlobal, DeclareFileImport, DeclarePackageImport, AddSource) once it has
// compiled the package. The interpreter never reads it;
// (*CompiledPackage).DebugInfo is the way out.

// GlobalInfo describes a named global variable of a package: a package-level
// `var`, or a script parameter declared with `!param` or `!flag`.
type GlobalInfo struct {
	Name string

	// Index is the position of the variable in the package's globals, and the
	// operand of the instructions that access it (OpLoadGlobal and OpStoreGlobal).
	Index int

	// DeclPos is where the variable is declared: its name, for a `var`; the
	// `!param` or `!flag` token, for a script parameter.
	DeclPos SourcePos
}

// SourceInfo describes a source file compiled into a package.
type SourceInfo struct {
	// Path is the file name exactly as the compiler was given it: the program path
	// as it was passed to the compiler (the command line argument verbatim, or
	// `<inline>` for the code of `-c`), or, for a file of an imported package, the
	// directory of the package joined with the name of the file. It is therefore
	// usually relative to the working directory at compile time. It is also the file
	// name the position tables and SourcePos use, and the key of
	// PkgDebugInfo.FileImports.
	Path string

	// SHA256 is the hash of the bytes of the file as the compiler read them. It is
	// always recorded, whether or not the text is.
	SHA256 [32]byte

	// Text is the content of the file as the compiler read it. It is recorded only
	// when the compiler was asked to retain sources (Compiler.SetRetainSources) and
	// is empty otherwise.
	Text string

	// HasText is true when Text was recorded. It tells the retained text of an empty
	// file from text that was not retained.
	HasText bool
}

// PkgDebugInfo is the debug table of a package. It is a copy: changing it does
// not change the package.
//
// A name that is not a local variable, a parameter or a capture of the function
// being looked at is resolved by the compiler innermost scope first: the imports of
// the file that contains the instruction (FileImports), then the package scope,
// which holds the globals (Globals), the functions (Functions) and, in the main
// package, the automatic imports (PkgImports), then the builtin package `$global`.
// A file's import therefore shadows a package-level name of the same name. The file
// of an instruction is the one its position table entry names (Fn.Locations), not
// the one of the function's DeclPos: `$init` runs the initializers of every file of
// the package, and its first instructions have no position.
type PkgDebugInfo struct {
	// Globals lists the named global variables of the package, sorted by Index.
	// The blank identifier `_` declares nothing: it has no slot and no entry.
	// Script parameters (`!param`, `!flag`) are globals too.
	Globals []GlobalInfo

	// Functions maps the name of each function declared at package level to its
	// index in the package's Literals, where it is the *Fn. It has the content of
	// CompiledPackage.Symbols. It includes the functions the compiler synthesizes:
	// `$init`, which every source package has, `$main`, which the main package has,
	// and the `main` of a script that has no `func main` (the compiler wraps the whole
	// script in it, so all the functions of the script are nested in `main` and are
	// not in this table). Functions nested in other functions are never in it.
	//
	// A builtin package has no source, and this is the list of its exports: each
	// index is the literal of a native function (a *NativeFn) or of the plain value
	// an export holds.
	Functions map[string]int

	// PkgImports maps the name of each import that is in scope in every file of the
	// package to its index in the package's Deps. Only the main package has any:
	// the compiler imports every builtin package into it automatically, under the
	// last element of the package's path (`path/filepath` is `filepath`). That
	// includes `$global`, which no user code can name.
	PkgImports map[string]int

	// FileImports maps a source file, by its Path, to the imports its `import`
	// statements declare, which are in scope in that file only: the name the package
	// is known by in the file (the alias, or the last element of the path of the
	// package) to the index of the package in the package's Deps. Two files of a
	// package can use the same name for different packages. Every file of the
	// package has an entry, which is empty when the file imports nothing.
	//
	// The order of Deps is not specified for a package that is not the main one.
	FileImports map[string]map[string]int

	// Sources lists the files compiled into the package, in the order they were
	// compiled. A builtin package has none.
	Sources []SourceInfo
}

// pkgDebug is the storage of a package's debug table. It is written by the Emitter
// as the package is compiled and read only by (*CompiledPackage).DebugInfo.
type pkgDebug struct {
	globals     []GlobalInfo // sorted by Index
	pkgImports  map[string]int
	fileImports map[string]map[string]int
	sources     []SourceInfo
}

// DebugInfo returns a copy of the package's debug table. A builtin package has no
// globals, no imports and no sources, and its Functions are its exports.
//
// Maps are never nil, so they can be read without checking; a slice is nil when it
// has no elements.
func (p *CompiledPackage) DebugInfo() PkgDebugInfo {
	d := &p.debug

	info := PkgDebugInfo{
		Globals:     slices.Clone(d.globals),
		Functions:   cloneNameMap(p.Symbols),
		PkgImports:  cloneNameMap(d.pkgImports),
		FileImports: make(map[string]map[string]int, len(d.sources)),
		Sources:     slices.Clone(d.sources),
	}

	for _, src := range d.sources {
		info.FileImports[src.Path] = make(map[string]int)
	}
	for file, imports := range d.fileImports {
		info.FileImports[file] = cloneNameMap(imports)
	}

	return info
}

// cloneNameMap returns a copy of m that is not nil, even when m is.
func cloneNameMap(m map[string]int) map[string]int {
	c := make(map[string]int, len(m))
	maps.Copy(c, m)
	return c
}
