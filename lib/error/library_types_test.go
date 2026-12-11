package error_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
)

// The package exports the library types, with the descriptions that the design
// gives them.
func TestLibraryTypeDescriptions(t *testing.T) {
	btesting.RunSubO(t, "descriptions", `
		print(error.IO.description)
		print(error.NotFound.description)
		print(error.Parse.description)
		print(error.Exec.description)
		print(error.Timeout.description)
	`, `
I/O error
not found
parse error
command failed
timeout
`)
}

// NotFound is a child of IO. The other library types are children of the root
// type.
func TestLibraryTypeParents(t *testing.T) {
	btesting.RunSubO(t, "not_found_is_an_io_error", `
		print(error.NotFound.parent == error.IO)
	`, `true`)

	btesting.RunSubO(t, "root_children", `
		print(error.IO.parent == error.Error, error.Parse.parent == error.Error)
		print(error.Exec.parent == error.Error, error.Timeout.parent == error.Error)
	`, `
true true
true true
`)
}
