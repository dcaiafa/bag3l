package global

import (
	"context"
	"time"

	"github.com/dcaiafa/bag3l/internal/vm"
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
// fails with the error of the context.
func sleepFor(m *vm.VM, dur time.Duration) error {
	timer := time.NewTimer(dur)
	defer timer.Stop()

	var err error
	m.Block(func(ctx context.Context) {
		select {
		case <-timer.C:
		case <-ctx.Done():
			err = ctx.Err()
		}
	})

	return err
}
