package global

import (
	"errors"
	"fmt"

	"github.com/AlecAivazis/survey/v2"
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

	if opt.Validate != nil {
		validator, err := wrapSurveyValidator(m, opt.Validate)
		if err != nil {
			return nil, fmt.Errorf("invalid validator: %v", err)
		}
		askOptions = append(askOptions, survey.WithValidator(validator))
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
		err := survey.AskOne(p, &resp, askOptions...)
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
		err := survey.AskOne(p, &selIndex, askOptions...)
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
		err := survey.AskOne(p, &sels, askOptions...)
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

func wrapSurveyValidator(m *vm.VM, fn vm.Value) (survey.Validator, error) {
	call, ok := fn.(vm.Callable)
	if !ok {
		return nil, fmt.Errorf("value type %v is not callable", vm.TypeName(fn))
	}
	return func(ans interface{}) error {
		ansStr := ans.(string)
		_, err := m.Call(call, []vm.Value{vm.NewString(ansStr)}, 0)
		if err != nil {
			var rerr *vm.RuntimeError
			if errors.As(err, &rerr) {
				err = fmt.Errorf("%v", rerr.Message())
			}
			return err
		}
		return nil
	}, nil
}
