// Package doc is the documentation system of Bag3l (specs/docs.md): the build
// of the model that docgen writes as JSON, the parser of the Markdown subset
// that all prose is written in, and the diagnostics that report a problem with
// a file and a line.
//
// The types of the model are not here but in the package internal/doc/model
// (section 4.4 of specs/doc_cli.md): Build returns a model.Docs. That package
// imports the standard library only, so that the binary can read the
// documentation without carrying this package, which parses the sources (R3 of
// specs/doc_cli.md).
//
// A builtin is documented where it is declared, by a doc comment in its
// .stubgen spec under lib/, and topics and builtin value types are Markdown
// files under docs/. This package reads sources only: it must not import lib,
// internal/vm or internal/compiler, so that building the documentation never
// runs the language.
//
// ParseMarkdown covers the subset of section 6 of the design and nothing more;
// there is no Markdown dependency. Whatever is outside the subset is reported
// as a Diag, so that a front end never meets a construct that it cannot render.
package doc
