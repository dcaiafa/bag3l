package global

import (
	"errors"
	"fmt"
	"io"

	"github.com/AlecAivazis/survey/v2"
	"github.com/AlecAivazis/survey/v2/terminal"
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/dcaiafa/bag3l/lib/core"
)

func init() {
	survey.InputQuestionTemplate = `
{{- if .ShowHelp }}{{- color .Config.Icons.Help.Format }}{{ .Config.Icons.Help.Text }} {{ .Help }}{{color "reset"}}{{"\n"}}{{end}}
{{- color .Config.Icons.Question.Format }}{{ .Config.Icons.Question.Text }} {{color "reset"}}
{{- color "default+hb"}}{{ .Message }} {{color "reset"}}
{{- if .ShowAnswer}}
  {{- color "cyan"}}{{.Answer}}{{color "reset"}}{{"\n"}}
{{- else if .PageEntries -}}
  {{- .Answer}}
  {{- "\n"}}
  {{- range $ix, $choice := .PageEntries}}
    {{- if eq $ix $.SelectedIndex }}{{color $.Config.Icons.SelectFocus.Format }}{{ $.Config.Icons.SelectFocus.Text }} {{else}}{{color "default"}}  {{end}}
    {{- $choice.Value}}
    {{- color "reset"}}{{"\n"}}
  {{- end}}
{{- else }}
  {{- if .Default}}{{color "white"}}({{.Default}}) {{color "reset"}}{{end}}
  {{- .Answer -}}
{{- end}}`

	survey.SelectQuestionTemplate = `
{{- if .ShowHelp }}{{- color .Config.Icons.Help.Format }}{{ .Config.Icons.Help.Text }} {{ .Help }}{{color "reset"}}{{"\n"}}{{end}}
{{- color .Config.Icons.Question.Format }}{{ .Config.Icons.Question.Text }} {{color "reset"}}
{{- color "default+hb"}}{{ .Message }}{{ .FilterMessage }}{{color "reset"}}
{{- if .ShowAnswer}}{{color "cyan"}} {{.Answer}}{{color "reset"}}{{"\n"}}
{{- else}}
  {{- "\n"}}
  {{- range $ix, $choice := .PageEntries}}
    {{- if eq $ix $.SelectedIndex }}{{color $.Config.Icons.SelectFocus.Format }}{{ $.Config.Icons.SelectFocus.Text }} {{else}}{{color "default"}}  {{end}}
    {{- $choice.Value}}
    {{- color "reset"}}{{"\n"}}
  {{- end}}
{{- end}}`

}

type promptOptions struct {
	Type          string   `nitro:"type"`
	Message       string   `nitro:"message"`
	Default       string   `nitro:"default"`
	Help          string   `nitro:"help"`
	Options       []string `nitro:"options"`
	PageSize      int      `nitro:"pagesize"`
	FilterMessage string   `nitro:"filtermessage"`
	Validate      vm.Value `nitro:"validate"`
	VimMode       bool     `nitro:"vimmode"`
}

var promptOptionsConv core.Value2Structer

// prompt0 asks for a line of input, with message as the question.
func prompt0(m *vm.VM, message string) (vm.Value, error) {
	return runPrompt(m, promptOptions{Message: message})
}

// prompt1 asks what the options describe.
func prompt1(m *vm.VM, opts *vm.Map) (vm.Value, error) {
	var opt promptOptions
	err := promptOptionsConv.Convert(opts, &opt)
	if err != nil {
		return nil, err
	}
	return runPrompt(m, opt)
}

// runPrompt asks the question that opt describes and returns the answer: the
// string typed for an "input", the index of the option chosen for a "select"
// (nil if none was), and the list of the indexes chosen for a "multi-select".
func runPrompt(m *vm.VM, opt promptOptions) (vm.Value, error) {
	askOptions := []survey.AskOpt{
		survey.WithIcons(func(icons *survey.IconSet) {
			icons.Question.Text = ""
		}),
		survey.WithShowCursor(true),
	}

	var p survey.Prompt
	var validator *surveyValidator

	if opt.Validate != nil {
		var err error
		validator, err = wrapSurveyValidator(m, opt.Validate)
		if err != nil {
			return nil, fmt.Errorf("invalid validator: %v", err)
		}
		askOptions = append(askOptions, survey.WithValidator(validator.Validate))
	}

	// ask asks p and stores the answer in resp. It fails with the error that the
	// validator kept, which ended the prompt, or else with the error of survey.
	ask := func(resp any) error {
		err := survey.AskOne(p, resp, askOptions...)
		if validator != nil && validator.Err() != nil {
			return validator.Err()
		}
		if err != nil {
			return promptError(err)
		}
		return nil
	}

	if opt.Type == "" {
		opt.Type = "input"
	}

	switch opt.Type {
	case "input":
		p = &survey.Input{
			Message: opt.Message,
			Default: opt.Default,
			Help:    opt.Help,
		}

		var resp string
		err := ask(&resp)
		if err != nil {
			return nil, err
		}

		return vm.NewString(resp), nil

	case "select":
		if len(opt.Options) == 0 {
			return nil, fmt.Errorf("options cannot be nil or an empty list")
		}

		if opt.Default == "" {
			opt.Default = opt.Options[0]
		}

		p = &survey.Select{
			Message:       opt.Message,
			Options:       opt.Options,
			Default:       opt.Default,
			Help:          opt.Help,
			PageSize:      opt.PageSize,
			FilterMessage: opt.FilterMessage,
			VimMode:       opt.VimMode,
		}

		var selIndex int
		err := ask(&selIndex)
		if err != nil {
			return nil, err
		}

		if selIndex < 0 {
			return nil, nil
		}

		return vm.NewInt(int64(selIndex)), nil

	case "multi-select":
		if len(opt.Options) == 0 {
			return nil, fmt.Errorf("options cannot be nil or an empty list")
		}

		if opt.Default == "" {
			opt.Default = opt.Options[0]
		}

		p = &survey.MultiSelect{
			Message:       opt.Message,
			Options:       opt.Options,
			Default:       opt.Default,
			Help:          opt.Help,
			PageSize:      opt.PageSize,
			FilterMessage: opt.FilterMessage,
			VimMode:       opt.VimMode,
		}

		var sels []int
		err := ask(&sels)
		if err != nil {
			return nil, err
		}

		res := make([]vm.Value, len(sels))
		for i, sel := range sels {
			res[i] = vm.NewInt(int64(sel))
		}

		return vm.NewListWithSlice(res), nil

	default:
		return nil, fmt.Errorf("invalid type %q", opt.Type)
	}
}

// promptError returns the error of survey as the error of prompt: an error.IO,
// because survey fails when the terminal does (there is none, or its input ended).
// io.EOF is the end of the input here, not the end of a stream, so it is wrapped,
// which core.IOError does not do. An interrupt (Ctrl-C at the prompt) is returned
// as it is: a plain error.
func promptError(err error) error {
	if errors.Is(err, terminal.InterruptErr) {
		return err
	}
	if err == io.EOF {
		return vm.WrapError(core.IOErrorType, err, nil)
	}
	return core.IOError(err)
}

// surveyValidator is the validator that prompt gives to survey for its validate
// option: Validate calls the function of the program with the answer.
//
// The function rejects the answer by throwing an error with a type. Its message is
// what Validate returns, and survey shows it and asks again. Any other error (a
// fault, or an error that was injected) ends the prompt and propagates unchanged.
// survey asks again whenever a validator returns an error, and has no way to end the
// prompt, so Validate keeps that error and returns nil: survey accepts the answer
// and returns, and prompt returns Err() instead of the answer.
type surveyValidator struct {
	m    *vm.VM
	call vm.Callable
	err  error
}

func wrapSurveyValidator(m *vm.VM, fn vm.Value) (*surveyValidator, error) {
	call, ok := fn.(vm.Callable)
	if !ok {
		return nil, fmt.Errorf("value type %v is not callable", vm.TypeName(fn))
	}
	return &surveyValidator{m: m, call: call}, nil
}

// Validate is the survey.Validator.
func (v *surveyValidator) Validate(ans interface{}) error {
	ansStr := ans.(string)
	_, err := v.m.Call(v.call, []vm.Value{vm.NewString(ansStr)}, 0)
	if err == nil {
		return nil
	}
	var rerr *vm.RuntimeError
	if errors.As(err, &rerr) && rerr.ErrType() != nil {
		return fmt.Errorf("%v", rerr.Message())
	}
	v.err = err
	return nil
}

// Err returns the error that ended the prompt, which Validate kept: nil if none did.
func (v *surveyValidator) Err() error {
	return v.err
}
