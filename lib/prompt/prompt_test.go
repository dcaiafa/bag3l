package prompt_test

import (
	"errors"
	"io"
	"testing"

	"github.com/AlecAivazis/survey/v2/terminal"
	"github.com/dcaiafa/bag3l/internal/btesting"
	"github.com/dcaiafa/bag3l/internal/stub"
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/dcaiafa/bag3l/lib/core"
	"github.com/dcaiafa/bag3l/lib/prompt"
	"github.com/stretchr/testify/require"
)

// The prompts need a terminal, so these tests cover only what is rejected before
// anything is asked. The answers are tested at a pseudo-terminal, in cmd/bag3l.

func TestArguments(t *testing.T) {
	for _, tc := range []struct {
		name string
		call string
		want error
	}{
		{"ask_no_args", `ask()`, stub.ErrInsufficientArgs},
		{"ask_not_a_string", `ask({message: "name"})`, stub.ErrInvalidArg},
		{"ask_too_many_args", `ask("name", "other")`, stub.ErrTooManyArgs},
		{"confirm_no_args", `confirm()`, stub.ErrInsufficientArgs},
		{"confirm_not_a_string", `confirm(1)`, stub.ErrInvalidArg},
		{"confirm_too_many_args", `confirm("sure?", true)`, stub.ErrTooManyArgs},
		{"select_no_choices", `select("pick")`, stub.ErrInsufficientArgs},
		{"select_choices_not_a_list", `select("pick", "a")`, stub.ErrInvalidArg},
		{"select_options_not_a_map", `select("pick", ["a"], "a")`, stub.ErrInvalidArg},
		{"select_unknown_option", `select("pick", ["a"], {foo: 1})`, stub.ErrInvalidArg},
		{"select_default_not_a_string", `select("pick", ["a"], {default: 0})`, stub.ErrInvalidArg},
		{"select_too_many_args", `select("pick", ["a"], {}, 1)`, stub.ErrTooManyArgs},
		{"multi_select_no_choices", `multi_select("pick")`, stub.ErrInsufficientArgs},
		{"multi_select_unknown_option", `multi_select("pick", ["a"], {foo: 1})`, stub.ErrInvalidArg},
		{"multi_select_default_not_a_list", `multi_select("pick", ["a"], {default: "a"})`, stub.ErrInvalidArg},
		{"multi_select_too_many_args", `multi_select("pick", ["a"], {}, 1)`, stub.ErrTooManyArgs},
	} {
		btesting.RunSubErr(t, tc.name, `
			import "prompt"
			prompt.`+tc.call, tc.want)
	}
}

// A wrong value is a mistake of the caller, so a fault, which a try does not catch.
func TestInvalidValues(t *testing.T) {
	for _, tc := range []struct {
		name string
		args string
		want string
	}{
		{"empty_choices", `[]`, `choices cannot be an empty list`},
		{"choice_not_a_string", `["a", 1]`,
			`choices must be a list of Str, but element 1 is Int`},
		{"negative_page_size", `["a"], {page_size: -1}`, `page_size cannot be negative: -1`},
	} {
		for _, fn := range []string{"select", "multi_select"} {
			runFault(t, fn+"_"+tc.name, fn, tc.args, tc.want)
		}
	}
	runFault(t, "select_unknown_default", "select", `["a"], {default: "b"}`,
		`default "b" is not one of the choices`)
	runFault(t, "multi_select_unknown_default", "multi_select", `["a"], {default: ["a", "b"]}`,
		`default "b" is not one of the choices`)
	runFault(t, "multi_select_default_not_strings", "multi_select", `["a"], {default: [0]}`,
		`default must be a list of Str, but element 0 is Int`)
}

func runFault(t *testing.T, name, fn, args, want string) {
	t.Helper()
	btesting.RunSubFault(t, name, `
		import "prompt"
		try {
			prompt.`+fn+`("pick", `+args+`)
		} catch e {
			print(e.message)
		}
	`, want)
}

// The errors of survey are the terminal failing, and a prompt returns them as an
// error.IO, with the message they had. That includes the end of the input, which
// survey reports as io.EOF. An interrupt (Ctrl-C at the prompt) is returned as it is.
func TestSurveyErrors(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
	}{
		{"end_of_input", io.EOF},
		{"no_terminal", errors.New("inappropriate ioctl for device")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := prompt.SurveyErrorForTest(tc.err)
			var rerr *vm.RuntimeError
			require.ErrorAs(t, got, &rerr)
			require.Same(t, core.IOErrorType, rerr.ErrType())
			require.Equal(t, tc.err.Error(), rerr.Message())
			require.ErrorIs(t, got, tc.err)
		})
	}

	t.Run("interrupt", func(t *testing.T) {
		require.Equal(t, terminal.InterruptErr, prompt.SurveyErrorForTest(terminal.InterruptErr))
	})
}
