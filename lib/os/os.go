package os

//go:generate go run ../../internal/stub/stubgen os.stubgen

import (
	"os"

	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/dcaiafa/bag3l/lib/core"
)

func home_dir0(m *vm.VM) (string, error) {
	dir, err := os.UserHomeDir()
	if err != nil {
		return "", core.IOError(err)
	}
	return dir, nil
}

func get_workdir0(m *vm.VM) (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", core.IOError(err)
	}
	return dir, nil
}

func set_workdir0(m *vm.VM, dir string) error {
	err := os.Chdir(dir)
	if err != nil {
		return core.IOError(err)
	}
	return nil
}
