package prompt

import (
	"errors"
	"fmt"
	"io"
	"slices"

	"github.com/AlecAivazis/survey/v2"
	"github.com/AlecAivazis/survey/v2/terminal"
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/dcaiafa/bag3l/lib/core"
)

//go:generate go run ../../internal/stub/stubgen prompt.stubgen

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

func ask0(m *vm.VM, message string) (string, error) {
	var answer string
	err := askSurvey(&survey.Input{Message: message}, &answer)
	return answer, err
}

func confirm0(m *vm.VM, message string) (bool, error) {
	var answer bool
	err := askSurvey(&survey.Confirm{Message: message}, &answer)
	return answer, err
}

func select0(
	m *vm.VM,
	message string,
	choices *vm.List,
	options *SelectOptions,
) (int64, error) {
	texts, err := choiceTexts(choices)
	if err != nil {
		return 0, err
	}
	if options == nil {
		options = &SelectOptions{}
	}
	err = checkPageSize(options.Page_size)
	if err != nil {
		return 0, err
	}

	selected := 0
	if options.Default != "" {
		selected, err = choiceIndex(texts, options.Default)
		if err != nil {
			return 0, err
		}
	}

	var answer int
	err = askSurvey(&survey.Select{
		Message:  message,
		Options:  texts,
		Default:  selected,
		Help:     options.Help,
		PageSize: int(options.Page_size),
		VimMode:  options.Vim_mode,
	}, &answer)
	return int64(answer), err
}

func multi_select0(
	m *vm.VM,
	message string,
	choices *vm.List,
	options *MultiSelectOptions,
) (*vm.List, error) {
	texts, err := choiceTexts(choices)
	if err != nil {
		return nil, err
	}
	if options == nil {
		options = &MultiSelectOptions{}
	}
	err = checkPageSize(options.Page_size)
	if err != nil {
		return nil, err
	}

	var selected []int
	if options.Default != nil {
		for i := range options.Default.Len() {
			v := options.Default.Get(i)
			text, ok := v.(vm.String)
			if !ok {
				return nil, fmt.Errorf(
					"default must be a list of Str, but element %d is %v", i, vm.TypeName(v))
			}
			index, err := choiceIndex(texts, text.String())
			if err != nil {
				return nil, err
			}
			selected = append(selected, index)
		}
	}

	var answers []int
	err = askSurvey(&survey.MultiSelect{
		Message:  message,
		Options:  texts,
		Default:  selected,
		Help:     options.Help,
		PageSize: int(options.Page_size),
		VimMode:  options.Vim_mode,
	}, &answers)
	if err != nil {
		return nil, err
	}

	res := make([]vm.Value, len(answers))
	for i, answer := range answers {
		res[i] = vm.NewInt(int64(answer))
	}
	return vm.NewListWithSlice(res), nil
}

// choiceTexts returns the elements of choices, which must be one or more strings.
func choiceTexts(choices *vm.List) ([]string, error) {
	if choices.Len() == 0 {
		return nil, errors.New("choices cannot be an empty list")
	}
	texts := make([]string, choices.Len())
	for i := range texts {
		v := choices.Get(i)
		text, ok := v.(vm.String)
		if !ok {
			return nil, fmt.Errorf(
				"choices must be a list of Str, but element %d is %v", i, vm.TypeName(v))
		}
		texts[i] = text.String()
	}
	return texts, nil
}

// choiceIndex returns the index of the default choice text. Survey also looks for
// it, but its failure could not be told from one of the terminal, and it ignores an
// unknown default of a multi-select.
func choiceIndex(texts []string, text string) (int, error) {
	index := slices.Index(texts, text)
	if index < 0 {
		return 0, fmt.Errorf("default %q is not one of the choices", text)
	}
	return index, nil
}

func checkPageSize(n int64) error {
	if n < 0 {
		return fmt.Errorf("page_size cannot be negative: %d", n)
	}
	return nil
}

// askSurvey asks p at the terminal and stores the answer in resp.
func askSurvey(p survey.Prompt, resp any) error {
	err := survey.AskOne(p, resp,
		survey.WithIcons(func(icons *survey.IconSet) {
			icons.Question.Text = ""
		}),
		survey.WithShowCursor(true),
	)
	if err != nil {
		return surveyError(err)
	}
	return nil
}

// surveyError classifies an error of survey as an error.IO, because survey fails
// when the terminal does (there is none, or its input ended). io.EOF is the end of
// the input here, not the end of a stream, so it is wrapped, which core.IOError does
// not do. An interrupt (Ctrl-C at the prompt) is returned as it is: a plain error.
func surveyError(err error) error {
	if errors.Is(err, terminal.InterruptErr) {
		return err
	}
	if err == io.EOF {
		return vm.WrapError(core.IOErrorType, err, nil)
	}
	return core.IOError(err)
}
