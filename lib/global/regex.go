package global

import (
	"fmt"
	"regexp"

	"github.com/dcaiafa/bag3l/internal/vm"
)

func regex0(m *vm.VM, s string) (*vm.Regex, error) {
	return compileRegex("regex", s)
}

// compileRegex compiles the pattern s for the builtin called name, which starts
// the message of the fault for a pattern that is not valid.
func compileRegex(name, s string) (*vm.Regex, error) {
	re, err := regexp.Compile(s)
	if err != nil {
		return nil, fmt.Errorf("%s: invalid pattern: %w", name, err)
	}

	return vm.NewRegex(re), nil
}
