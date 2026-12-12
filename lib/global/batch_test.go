package global_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
)

func TestBatch(t *testing.T) {
	btesting.RunSubO(t, "basic", `
		print(list.into(batch(range(5), 2)))
	`, `[[0 1] [2 3] [4]]`)

	// A size below 1 is a fault, and iter is closed.
	for _, n := range []string{"-1", "0"} {
		t.Run("size_"+n, func(t *testing.T) {
			out := btesting.RunFault(t, `
				var it = [1, 2] | iterate
				func f() {
					defer func() {
						print(f"iter_closed={harness.is_iter_closed(it)}")
					}()
					print(list.into(batch(it, `+n+`)))
				}
				try {
					f()
				} catch e {
					print("caught")
				}
			`, "batch: n must be at least 1, got "+n)
			if out != "iter_closed=true" {
				t.Fatalf("unexpected output: %q", out)
			}
		})
	}
}
