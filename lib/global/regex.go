package global

import (
	"fmt"
	"regexp"

	"github.com/dcaiafa/bag3l/internal/vm"
)

func regex0(m *vm.VM, s string) (*vm.Regex, error) {
	re, err := regexp.Compile(s)
	if err != nil {
		return nil, fmt.Errorf("regex: invalid pattern: %w", err)
	}

	return vm.NewRegex(re), nil
}
