package co_test

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/dcaiafa/bag3l/internal/btesting"
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/stretchr/testify/require"
)

// These tests run the program in a synctest bubble: sleep and the timeout of
// run_with_timeout take no real time.
func TestRunWithTimeout(t *testing.T) {
	// The function ends before the timeout. The timeout no longer applies after
	// that: main sleeps for longer than it.
	t.Run("completes_in_time", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			btesting.RunO(t, `
				import "co"
				import "time"
				co.run_with_timeout(func() {
					sleep(1)
					print("ran")
				}, 5 * time.SECOND)
				sleep(10)
				print("after")
			`, `
ran
after
`)
		})
	})

	// The timeout cancels the sleep of the function, which fails.
	t.Run("expires", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			start := time.Now()
			btesting.RunErr(t, `
				import "co"
				import "time"
				co.run_with_timeout(func() {
					sleep(10)
				}, time.SECOND)
			`, context.DeadlineExceeded)
			require.Equal(t, time.Second, time.Since(start))
		})
	})

	// nil is not rejected as an argument: calling it is what fails. The error is a
	// fault, which a try does not catch, so the program ends with it.
	t.Run("nil", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			btesting.RunErr(t, `
				import "co"
				import "time"
				try {
					co.run_with_timeout(nil, time.SECOND)
				} catch e {
					print("caught")
				}
			`, vm.ErrCannotCallNil)
		})
	})

	// What VM.Call can call is accepted, an iterator included: it is called once.
	t.Run("iterator", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			btesting.RunO(t, `
				import "co"
				import "time"
				func gen() {
					print("gen ran")
					yield 1
					print("not reached")
				}
				co.run_with_timeout(gen(), time.SECOND)
				print("after")
			`, `
gen ran
after
`)
		})
	})
}
