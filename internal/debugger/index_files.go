package debugger

import (
	"cmp"
	"slices"
	"sort"
	"strings"

	"github.com/dcaiafa/bag3l/internal/debugger/filematch"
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
// The rules are those of filematch.Set.Match, which the debugger client applies
// too, so that it knows which names are one file: the name is a recorded path
// exactly; or it is the same path written differently (backslashes, repeated
// slashes, "." and ".." components); or it is a suffix of a recorded path, or a
// recorded path is a suffix of it, on whole path components. The first of the
// three that matches anything decides.
//
// When more than one file matches by the second or the third, the error is an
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
	return &indexPath{Path: path}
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

	// files matches the names that users write to the recorded paths.
	files *filematch.Set
}

// newIndexPathSet returns the set of the files with the given paths. A path that
// is repeated is one file.
func newIndexPathSet(paths []string) *indexPathSet {
	s := &indexPathSet{
		byPath: make(map[string]*indexPath, len(paths)),
		files:  filematch.NewSet(paths),
	}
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
	matches := s.files.Match(name)
	switch len(matches) {
	case 0:
		return nil, &FileNotFoundError{Name: name}
	case 1:
		return s.byPath[matches[0]], nil
	}
	return nil, &AmbiguousFileError{Name: name, Candidates: matches}
}
