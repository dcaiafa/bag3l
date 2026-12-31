package intrinsic

import (
	"fmt"

	"github.com/dcaiafa/bag3l/internal/vm"
)

// format0 is $format, which a format expression (3.1415%.2f) is rewritten to.
// v is nilable: a nil is formatted as <nil>.
func format0(m *vm.VM, v vm.Value, f string) (string, error) {
	var vany any
	switch v := v.(type) {
	case vm.Int:
		vany = v.Int64()
	case vm.Float:
		vany = v.Float64()
	case vm.Bool:
		vany = v.Bool()
	default:
		text, err := m.ToText(v)
		if err != nil {
			return "", err
		}
		vany = text
	}

	return fmt.Sprintf(f, vany), nil
}
