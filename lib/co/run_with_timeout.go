package co

import (
	"context"

	"github.com/dcaiafa/bag3l/internal/vm"
	libtime "github.com/dcaiafa/bag3l/lib/time"
)

func run_with_timeout0(m *vm.VM, fn vm.Value, timeout libtime.Duration) error {
	ctx, cancel := context.WithTimeout(m.Context(), timeout.Duration())
	defer cancel()

	m.PushContext(ctx)
	defer m.PopContext()

	_, err := m.Call(fn, nil, 0)
	if err != nil {
		return err
	}

	return nil
}
