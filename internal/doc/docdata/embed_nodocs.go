//go:build !bag3ldocs

package docdata

// compressed is empty: this build has no documentation, and Load says so with
// ErrNoDocs (R5 of specs/doc_cli.md).
var compressed []byte
