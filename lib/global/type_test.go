package global_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
)

func TestType(t *testing.T) {
	btesting.RunSubO(t, "values", `
		print(type(1), type(1.5), type("s"), type(true), type([]), type({}))
	`, `Int float str Bool list map`)

	btesting.RunSubO(t, "nil", `
		print(type(nil))
	`, `nil`)
}
