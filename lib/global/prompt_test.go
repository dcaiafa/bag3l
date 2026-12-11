package global_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
	"github.com/dcaiafa/bag3l/internal/stub"
)

// prompt needs a terminal, so only what it rejects before it asks anything is
// tested.
func TestPrompt(t *testing.T) {
	// Wrong arguments fail with the errors of the generated wrapper.
	btesting.RunSubErr(t, "no_args", `prompt()`, stub.ErrInsufficientArgs)
	btesting.RunSubErr(t, "not_a_string_or_map", `prompt(1)`, stub.ErrInvalidArg)
	btesting.RunSubErr(t, "too_many_args", `prompt("name", "other")`, stub.ErrTooManyArgs)

	// The errors of prompt itself keep their text. They are plain errors, so
	// faults, which a try does not catch.
	for _, tc := range []struct {
		name string
		opts string
		want string
	}{
		{"unknown_option", `{foo: 1}`, `invalid option foo`},
		{"invalid_type", `{type: "bogus"}`, `invalid type "bogus"`},
		{"select_without_options", `{type: "select"}`,
			`options cannot be nil or an empty list`},
		{"select_empty_options", `{type: "select", options: []}`,
			`options cannot be nil or an empty list`},
		{"multi_select_without_options", `{type: "multi-select"}`,
			`options cannot be nil or an empty list`},
		{"validate_not_callable", `{validate: 1}`,
			`invalid validator: value type Int is not callable`},
	} {
		btesting.RunSubFault(t, tc.name, `
			try {
				prompt(`+tc.opts+`)
			} catch e {
				print(e.message)
			}
		`, tc.want)
	}
}
