// Package filematch finds the file of a program that a name stands for
// (specs/debugger.md, section 9.1): a client writes the path of a file as it likes,
// which may be absolute, may come from another system, or may be only the end of
// one, and the file is known by the path that the compiler recorded.
//
// The engine's program index uses it to resolve every file name that a request
// has (debugger.ProgramIndex.ResolveFile), and the debugger client uses it to
// tell which names are one file, as the engine does, so that the two never
// disagree. It imports nothing of the debugger.
package filematch

import (
	"path"
	"slices"
	"strings"
)

// Set is the set of the recorded paths of the files of a program, ready to be
// matched against. It is immutable: it is safe for concurrent use.
type Set struct {
	exact map[string]bool
	files []file // Sorted by path, once each.
}

// file is a recorded path, and the form that names are compared in.
type file struct {
	Path string
	Norm normalized
}

// NewSet returns the set of the files with the given recorded paths. A path that is
// repeated is one file.
func NewSet(paths []string) *Set {
	s := &Set{exact: make(map[string]bool, len(paths))}
	for _, p := range paths {
		if s.exact[p] {
			continue
		}
		s.exact[p] = true
		s.files = append(s.files, file{Path: p, Norm: normalize(p)})
	}
	slices.SortFunc(s.files, func(a, b file) int {
		return strings.Compare(a.Path, b.Path)
	})
	return s
}

// Match returns the recorded paths of the files that a name, as a user or a client
// writes it, stands for, in sorted order: none if the name is not that of a file of
// the program, one if it is, and more than one if it is ambiguous.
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
// The slice is the caller's.
func (s *Set) Match(name string) []string {
	if s.exact[name] {
		return []string{name}
	}

	want := normalize(name)

	var same []string
	for _, f := range s.files {
		if f.Norm.SameAs(want) {
			same = append(same, f.Path)
		}
	}
	if len(same) > 0 {
		return same
	}

	var overlapping []string
	for _, f := range s.files {
		if f.Norm.Overlaps(want) {
			overlapping = append(overlapping, f.Path)
		}
	}
	return overlapping
}

// normalized is a path split for comparing: what Match needs of a recorded path
// and of a name it is given.
type normalized struct {
	// Full is the normalized path, in slash form, with a leading slash when it is
	// absolute. It is empty for a path that has no component.
	Full string

	// Core is the normalized path without its leading ".." components, split into
	// components.
	Core []string
}

func normalize(p string) normalized {
	cleaned := path.Clean(strings.ReplaceAll(p, `\`, "/"))

	var comps []string
	for _, comp := range strings.Split(cleaned, "/") {
		if comp == "" || comp == "." {
			continue
		}
		comps = append(comps, comp)
	}

	full := strings.Join(comps, "/")
	if full != "" && strings.HasPrefix(cleaned, "/") {
		full = "/" + full
	}

	skip := 0
	for skip < len(comps) && comps[skip] == ".." {
		skip++
	}
	return normalized{Full: full, Core: comps[skip:]}
}

// IsEmpty reports whether the path has no component to compare.
func (n normalized) IsEmpty() bool {
	return n.Full == ""
}

// SameAs reports whether the two are the same path written differently.
func (n normalized) SameAs(o normalized) bool {
	return !n.IsEmpty() && n.Full == o.Full
}

// Overlaps reports whether one path is a suffix of the other, on components.
func (n normalized) Overlaps(o normalized) bool {
	hasSuffix := func(long, short []string) bool {
		return len(short) > 0 &&
			len(short) <= len(long) &&
			slices.Equal(long[len(long)-len(short):], short)
	}
	return hasSuffix(n.Core, o.Core) || hasSuffix(o.Core, n.Core)
}
