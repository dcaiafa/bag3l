package debugger

import (
	"cmp"
	"path"
	"slices"
	"sort"
	"strings"
)

// FileInfo describes a source file of the program, as the package debug table
// records it (vm.SourceInfo).
type FileInfo struct {
	// Path is the file name exactly as the compiler recorded it: the name in the
	// positions of the code and in the package's debug table.
	Path string

	// Package is the name of the package the file is compiled into
	// (vm.CompiledPackage.Name), and PackageIndex the position of that package in
	// vm.Program.Packages.
	Package      string
	PackageIndex int

	// SHA256 is the hash of the bytes of the file as the compiler read them.
	SHA256 [32]byte

	// HasText is true when the compiler retained the text of the file, which it
	// does only when it was asked to (Compiler.SetRetainSources).
	HasText bool
}

// Files returns the source files of the program. The order is stable: by the
// position of the package in vm.Program.Packages, and within a package in the
// order the compiler read the files. The main package, which is the last one,
// has one file.
//
// A file name can be listed twice if the program compiles the same file into two
// packages. The slice is the caller's.
func (ix *ProgramIndex) Files() []FileInfo {
	return slices.Clone(ix.files)
}

// ResolveFile resolves a file name, as a user or a client writes it, to the path
// the compiler recorded for one of the files of the program (the Path of a
// FileInfo).
//
// The name is compared with the recorded paths in three steps, and the first step
// that matches anything decides:
//
//  1. Exactly: the name is a recorded path, byte for byte.
//  2. After normalizing: the name and a recorded path are the same path written
//     differently.
//  3. By suffix: the name is a suffix of a recorded path, or a recorded path is a
//     suffix of the name, a suffix being made of whole path components.
//
// Normalizing a path turns every backslash into a slash, which makes the paths of
// a client on another operating system comparable, and then cleans it
// lexically: repeated slashes and "." components go, and ".." takes the
// component before it away. So "./main.b3", "main.b3" and "sub/../main.b3" are
// one path, but "/main.b3" is another (it is absolute). A ".." that has no
// component before it stays, and so does the difference between a relative and
// an absolute path, in steps 1 and 2.
//
// The suffix of step 3 is on components, never on characters: "wc.b3" matches
// "examples/wc.b3" and "/home/me/examples/wc.b3", and "c.b3" does not match
// "abc.b3". It works in both directions so that a client that writes absolute
// paths can use a program that was compiled from relative ones: the recorded
// "examples/wc.b3" is a suffix of "/home/me/examples/wc.b3". The leading ".."
// components of both paths are left out of this comparison, since they say
// nothing about the directories the path is in: the recorded "../app/wc.b3"
// matches "/home/me/app/wc.b3". Comparisons are case-sensitive. A name that has
// no component left after normalizing, such as "" or ".", matches no file.
//
// In steps 2 and 3, when more than one file matches, the error is an
// *AmbiguousFileError that lists their recorded paths in sorted order. When no
// file does, it is a *FileNotFoundError: the file is not part of the program, and
// a breakpoint in it is unverified. Both are matched by errors.Is with
// ErrAmbiguousFile and ErrFileNotFound.
func (ix *ProgramIndex) ResolveFile(name string) (string, error) {
	p, err := ix.paths.Resolve(name)
	if err != nil {
		return "", err
	}
	return p.Path, nil
}

// indexPathName is a path split for comparing: what indexPathSet.Resolve needs of
// a recorded path and of a name it is given.
type indexPathName struct {
	// Norm is the normalized path, in slash form, with a leading slash when it is
	// absolute. It is empty for a path that has no component.
	Norm string

	// Core is the normalized path without its leading ".." components, split into
	// components.
	Core []string
}

func newIndexPathName(name string) indexPathName {
	cleaned := path.Clean(strings.ReplaceAll(name, `\`, "/"))

	var comps []string
	for _, comp := range strings.Split(cleaned, "/") {
		if comp == "" || comp == "." {
			continue
		}
		comps = append(comps, comp)
	}

	norm := strings.Join(comps, "/")
	if norm != "" && strings.HasPrefix(cleaned, "/") {
		norm = "/" + norm
	}

	skip := 0
	for skip < len(comps) && comps[skip] == ".." {
		skip++
	}
	return indexPathName{Norm: norm, Core: comps[skip:]}
}

// IsEmpty reports whether the path has no component to compare.
func (n indexPathName) IsEmpty() bool {
	return n.Norm == ""
}

// SameAs reports whether the two are the same path written differently.
func (n indexPathName) SameAs(o indexPathName) bool {
	return !n.IsEmpty() && n.Norm == o.Norm
}

// Overlaps reports whether one path is a suffix of the other, on components.
func (n indexPathName) Overlaps(o indexPathName) bool {
	hasSuffix := func(long, short []string) bool {
		return len(short) > 0 &&
			len(short) <= len(long) &&
			slices.Equal(long[len(long)-len(short):], short)
	}
	return hasSuffix(n.Core, o.Core) || hasSuffix(o.Core, n.Core)
}

// indexStart is a statement start: the first instruction of a statement, with
// the position the statement has in the source.
type indexStart struct {
	Line, Col int
	Fn        *indexFn
	IP        int
}

// indexPath is a source file of the program, identified by its recorded path,
// with what is known about the code in it.
type indexPath struct {
	// Path is the recorded path.
	Path string

	// Name is Path prepared for comparison.
	Name indexPathName

	// Starts are the statement starts in the file, sorted by line, column,
	// package, literal index of the function and ip. Several starts share a
	// position when a statement start is reached at several ips, as a `for`
	// header is, or in several functions.
	Starts []indexStart

	// Extents are the functions declared in the file with a known extent: a
	// declaration position and an end position.
	Extents []*indexFn
}

func newIndexPath(path string) *indexPath {
	return &indexPath{
		Path: path,
		Name: newIndexPathName(path),
	}
}

// AddStart records a statement start. Seal must be called before the path is
// queried.
func (p *indexPath) AddStart(s indexStart) {
	p.Starts = append(p.Starts, s)
}

// AddExtent records a function that is declared in the file and has a known
// extent.
func (p *indexPath) AddExtent(f *indexFn) {
	p.Extents = append(p.Extents, f)
}

// Seal sorts the statement starts. After it the path is not written.
func (p *indexPath) Seal() {
	slices.SortFunc(p.Starts, func(a, b indexStart) int {
		return cmp.Or(
			cmp.Compare(a.Line, b.Line),
			cmp.Compare(a.Col, b.Col),
			cmp.Compare(a.Fn.Info.PackageIndex, b.Fn.Info.PackageIndex),
			cmp.Compare(a.Fn.Info.Literal, b.Fn.Info.Literal),
			cmp.Compare(a.IP, b.IP),
		)
	})
}

// FirstAtOrAfter returns the index in Starts of the first statement start at or
// after (line, col), or len(Starts) if there is none. Column 0 stands for the
// beginning of the line.
func (p *indexPath) FirstAtOrAfter(line, col int) int {
	return sort.Search(len(p.Starts), func(i int) bool {
		s := &p.Starts[i]
		return s.Line > line || (s.Line == line && s.Col >= col)
	})
}

// FirstAfter returns the index in Starts of the first statement start strictly
// after (line, col), or len(Starts) if there is none.
func (p *indexPath) FirstAfter(line, col int) int {
	return sort.Search(len(p.Starts), func(i int) bool {
		s := &p.Starts[i]
		return s.Line > line || (s.Line == line && s.Col > col)
	})
}

// indexPathSet is the set of the source files of the program. It is built once.
type indexPathSet struct {
	byPath map[string]*indexPath
	sorted []*indexPath
}

// newIndexPathSet returns the set of the files with the given paths. A path that
// is repeated is one file.
func newIndexPathSet(paths []string) *indexPathSet {
	s := &indexPathSet{byPath: make(map[string]*indexPath, len(paths))}
	for _, name := range paths {
		_, dup := s.byPath[name]
		if dup {
			continue
		}
		p := newIndexPath(name)
		s.byPath[name] = p
		s.sorted = append(s.sorted, p)
	}
	slices.SortFunc(s.sorted, func(a, b *indexPath) int {
		return strings.Compare(a.Path, b.Path)
	})
	return s
}

// Get returns the file with exactly this recorded path, or nil.
func (s *indexPathSet) Get(path string) *indexPath {
	return s.byPath[path]
}

// Seal seals every file of the set.
func (s *indexPathSet) Seal() {
	for _, p := range s.sorted {
		p.Seal()
	}
}

// Resolve finds the file that a name refers to. See ProgramIndex.ResolveFile for
// the rules.
func (s *indexPathSet) Resolve(name string) (*indexPath, error) {
	exact := s.byPath[name]
	if exact != nil {
		return exact, nil
	}

	want := newIndexPathName(name)

	var same []*indexPath
	for _, p := range s.sorted {
		if p.Name.SameAs(want) {
			same = append(same, p)
		}
	}
	if len(same) > 0 {
		return s.pick(name, same)
	}

	var overlapping []*indexPath
	for _, p := range s.sorted {
		if p.Name.Overlaps(want) {
			overlapping = append(overlapping, p)
		}
	}
	return s.pick(name, overlapping)
}

// pick returns the only candidate, or the error that says there is none or more
// than one. The candidates are in sorted order.
func (s *indexPathSet) pick(name string, candidates []*indexPath) (*indexPath, error) {
	switch len(candidates) {
	case 0:
		return nil, &FileNotFoundError{Name: name}
	case 1:
		return candidates[0], nil
	}
	paths := make([]string, len(candidates))
	for i, p := range candidates {
		paths[i] = p.Path
	}
	return nil, &AmbiguousFileError{Name: name, Candidates: paths}
}
