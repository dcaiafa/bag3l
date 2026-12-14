//go:build bag3ldocs

package docdata

import _ "embed"

// compressed is the gzipped JSON of the documentation: the file that "make
// build" writes with docgen (D1 and D2 of specs/doc_cli.md). A build with this
// tag and without the file does not compile.
//
//go:embed docs.json.gz
var compressed []byte
