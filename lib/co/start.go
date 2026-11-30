package co

import "github.com/dcaiafa/bag3l/internal/vm"

func start0(m *vm.VM, fn vm.Callable) error {
	err := m.StartCoroutine(fn)
	if err != nil {
		return err
	}

	return nil
}
