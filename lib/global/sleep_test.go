package global_test

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/dcaiafa/bag3l/internal/btesting"
	"github.com/stretchr/testify/require"
)

// These tests run the program in a synctest bubble: sleep takes no real time,
// and the clock of the bubble tells how long it slept.
func TestSleep(t *testing.T) {
	t.Run("duration", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			start := time.Now()
			btesting.RunO(t, `
				import "time"
				sleep(2 * time.SECOND)
				print("done")
			`, `done`)
			require.Equal(t, 2*time.Second, time.Since(start))
		})
	})

	// An Int is a number of seconds.
	t.Run("int", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			start := time.Now()
			btesting.RunO(t, `
				sleep(3)
				print("done")
			`, `done`)
			require.Equal(t, 3*time.Second, time.Since(start))
		})
	})

	// The context of the VM cancels the sleep, which fails with the error of
	// the context: here the timeout of run_with_timeout expires.
	t.Run("canceled", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			btesting.RunErr(t, `
				import "co"
				import "time"
				co.run_with_timeout(func() {
					sleep(10)
				}, time.SECOND)
			`, context.DeadlineExceeded)
		})
	})

	// That error is an error.Timeout, with the message of the context. A typed clause
	// tells it from the other types.
	t.Run("canceled_is_a_timeout", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			btesting.RunO(t, `
				import "co"
				import "time"
				try {
					co.run_with_timeout(func() {
						sleep(10)
					}, time.SECOND)
				} catch e of error.Timeout {
					print("timeout", e.message)
				} catch e {
					print("other", e.message)
				}
			`, `timeout context deadline exceeded`)
		})
	})
}
