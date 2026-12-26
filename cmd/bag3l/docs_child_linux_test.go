//go:build linux

package main

import (
	"os"

	"github.com/dcaiafa/bag3l/internal/doc/model"
)

// The test of --docs at a terminal (docs_linux_test.go) needs a command that has documentation,
// which the binary that TestMain builds does not. So the test binary runs itself as that
// command, with docTestDocs in place of the embedded file.

// init is the command when the environment asks for it, and does nothing otherwise. It cannot be
// in TestMain, which would build the bag3l command first, nor in a test, where os.Exit(0)
// panics.
func init() {
	if os.Getenv("BAG3L_DOCS_CHILD") != "1" {
		return
	}
	// As the command line "bag3l --docs" has it, so that the terminal is found as main finds it.
	cfg := addDocFlags(NewFlags()).ViewerConfig(nil)
	cfg.Load = func() (*model.Docs, error) { return docTestDocs(), nil }
	os.Exit(runDocs(cfg))
}
