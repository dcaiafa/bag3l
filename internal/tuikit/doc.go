// Package tuikit is what the two terminal user interfaces of bag3l, the debugger and the
// documentation viewer, share: the paints that they draw with, the names of the keys, and the
// fitting of a line to a width. It is a leaf, which imports no package of this repository. It takes
// no more than what both of its callers need: what belongs to one of them stays in it.
//
// The design is section 9.2 of specs/docs-tui.md.
package tuikit
