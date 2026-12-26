// Package tuikit is what the two terminal user interfaces of bag3l, the debugger and the
// documentation viewer, share: the paints that they draw with and the names of the keys. It also
// fits a line to a width, which only the debugger has a use for: the viewer cuts its lines where a
// link or a match starts, by glyph. Anything else that belongs to one of the two stays in it.
// The package is a leaf, which imports no other of this repository.
//
// The design is section 9.2 of specs/docs-tui.md.
package tuikit
