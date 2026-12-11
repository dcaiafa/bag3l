package global_test

import (
	"errors"
	"io"
	"testing"

	"github.com/AlecAivazis/survey/v2/terminal"
	"github.com/dcaiafa/bag3l/internal/compiler"
	"github.com/dcaiafa/bag3l/internal/export"
	"github.com/dcaiafa/bag3l/internal/fs"
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/dcaiafa/bag3l/lib"
	"github.com/dcaiafa/bag3l/lib/core"
	"github.com/dcaiafa/bag3l/lib/global"
	"github.com/stretchr/testify/require"
)

// runValidator runs src, a program that calls host.validate(fn) with the function fn
// that it gives as the validate option of a prompt. host.validate wraps fn as prompt
// does and calls the validator with an answer. runValidator returns what the
// validator returned to survey, and the error that it kept, which is what prompt
// returns instead of the answer.
func runValidator(t *testing.T, src string) (returned, kept error) {
	t.Helper()

	host := export.Exports{
		{N: "validate", T: export.Func, F: func(m *vm.VM, args []vm.Value, nret int) ([]vm.Value, error) {
			validate, stored, err := global.NewPromptValidatorForTest(m, args[0])
			if err != nil {
				return nil, err
			}
			returned = validate("answer")
			kept = stored()
			return nil, nil
		}},
	}

	c := compiler.New()
	lib.RegisterAll(c)
	c.RegisterBuiltins("host", host)
	files := fs.NewMem()
	files.Put("main.b3", []byte(src))
	c.SetFS(files)

	prog, err := c.Compile("main.b3")
	require.NoError(t, err)
	require.NoError(t, vm.NewVM(prog).Run(nil))
	return returned, kept
}

// The validator of a prompt: a function that accepts the answer returns nil, and an
// error with a type that the function throws is the validation message, which makes
// prompt ask again. Any other error ends the prompt: survey cannot be told to stop,
// so the validator accepts the answer and keeps the error for prompt to return.
func TestPromptValidator(t *testing.T) {
	t.Run("accepts", func(t *testing.T) {
		returned, kept := runValidator(t, `host.validate(func(ans) {})`)
		require.NoError(t, returned)
		require.NoError(t, kept)
	})

	t.Run("typed_error_is_the_validation_message", func(t *testing.T) {
		returned, kept := runValidator(t, `
			var Invalid = error.new("invalid answer")
			host.validate(func(ans) { throw Invalid("too short") })
		`)
		require.EqualError(t, returned, "invalid answer: too short")
		require.NoError(t, kept)
	})

	t.Run("fault_ends_the_prompt", func(t *testing.T) {
		returned, kept := runValidator(t, `host.validate(func(ans) { var x = 1 / 0 })`)
		require.NoError(t, returned)
		require.ErrorIs(t, kept, vm.ErrDivideByZero)
		var rerr *vm.RuntimeError
		require.ErrorAs(t, kept, &rerr)
		require.Nil(t, rerr.ErrType(), "a fault has no type")
	})
}

// The errors of survey are the terminal failing, and prompt returns them as an
// error.IO, with the message they had. That includes the end of the input, which
// survey reports as io.EOF. An interrupt (Ctrl-C at the prompt) is returned as it is.
func TestPromptSurveyErrors(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
	}{
		{"end_of_input", io.EOF},
		{"no_terminal", errors.New("inappropriate ioctl for device")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := global.PromptErrorForTest(tc.err)
			var rerr *vm.RuntimeError
			require.ErrorAs(t, got, &rerr)
			require.Same(t, core.IOErrorType, rerr.ErrType())
			require.Equal(t, tc.err.Error(), rerr.Message())
			require.ErrorIs(t, got, tc.err)
		})
	}

	t.Run("interrupt", func(t *testing.T) {
		require.Equal(t, terminal.InterruptErr, global.PromptErrorForTest(terminal.InterruptErr))
	})
}
