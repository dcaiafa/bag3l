package global

import (
	"context"
	"time"

	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/dcaiafa/bag3l/lib/core"
	btime "github.com/dcaiafa/bag3l/lib/time"
)

func sleep0(m *vm.VM, d btime.Duration) error {
	return sleepFor(m, d.Duration())
}

// sleep1 sleeps for a number of seconds.
func sleep1(m *vm.VM, secs int64) error {
	return sleepFor(m, time.Duration(secs)*time.Second)
}

// sleepFor blocks for dur, or until the context of the VM is canceled, which
// fails with the error of the context: an error.Timeout when its deadline passed
// (core.ContextError).
func sleepFor(m *vm.VM, dur time.Duration) error {
	timer := time.NewTimer(dur)
	defer timer.Stop()

	var err error
	m.Block(func(ctx context.Context) {
		select {
		case <-timer.C:
		case <-ctx.Done():
			err = core.ContextError(ctx.Err())
		}
	})

	return err
}
