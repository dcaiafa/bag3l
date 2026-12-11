package global

import "github.com/dcaiafa/bag3l/internal/vm"

// NewPromptValidatorForTest returns the validator that prompt gives to survey for fn,
// the function of its validate option, and a function that returns the error that the
// validator kept, which ended the prompt: what prompt returns instead of the answer.
// It is nil while no error ended the prompt. It fails when fn is not callable.
func NewPromptValidatorForTest(
	m *vm.VM,
	fn vm.Value,
) (validate func(ans any) error, kept func() error, err error) {
	v, err := wrapSurveyValidator(m, fn)
	if err != nil {
		return nil, nil, err
	}
	return v.Validate, v.Err, nil
}

// PromptErrorForTest returns err, an error of survey, as prompt returns it.
func PromptErrorForTest(err error) error {
	return promptError(err)
}
