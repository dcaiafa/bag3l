package intrinsic

import (
	"strings"

	"github.com/dcaiafa/bag3l/internal/vm"
)

// concat0 is $concat, which an f-string is rewritten to: it joins the text of
// its arguments (<nil> for a nil one).
func concat0(m *vm.VM, args []vm.Value) (string, error) {
	str := strings.Builder{}

	for _, arg := range args {
		text, err := m.ToText(arg)
		if err != nil {
			return "", err
		}
		str.WriteString(text)
	}

	return str.String(), nil
}
