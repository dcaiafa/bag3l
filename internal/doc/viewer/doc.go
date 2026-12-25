// Package viewer is the documentation viewer, bag3l --docs: a full-screen view
// of the pages of the user documentation at the terminal, whose links can be
// followed. It takes its pages from internal/doc/render and its keys from
// internal/doc/lookup. It never imports internal/doc, which builds the
// documentation from its sources, since the binary carries the built
// documentation only (R3 of specs/doc_cli.md, which TestDependencies in
// cmd/bag3l checks). The design is specs/docs-tui.md.
package viewer
