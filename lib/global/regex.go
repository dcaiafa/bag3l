package global

import (
	"errors"
	"regexp"

	"github.com/dcaiafa/bag3l/internal/vm"
)

var errRegexUsage = errors.New(
	`invalid usage. Expected regex(string)`)

func regex0(m *vm.VM, s string) (*vm.Regex, error) {
	re, err := regexp.Compile(s)
	if err != nil {
		return nil, errRegexUsage
	}

	return vm.NewRegex(re), nil
}
