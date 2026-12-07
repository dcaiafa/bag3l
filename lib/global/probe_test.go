package global_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
	"github.com/dcaiafa/bag3l/internal/stub"
)

func TestProbe(t *testing.T) {
	btesting.RunSubErr(t, "no_args", `probe()`, stub.ErrInsufficientArgs)

	runSubLog(t, "value", `
		var x = probe(42)
		print(x)
	`, `
42
42
`)

	runSubLog(t, "with_labels", `
		var x = probe("hello", "debug:", 1)
		print(x)
	`, `
debug: 1 hello
hello
`)

	runSubLog(t, "nil", `
		var x = probe(nil)
		print(x)
	`, `
<nil>
<nil>
`)

	// An iterator is logged as a value and returned unconsumed: see probe_iter.
	runSubLog(t, "iterator", `
		var r = range(3) | probe("it:") | list.into
		print(r)
	`, `
it: <Iterator>
[0 1 2]
`)
}

func TestProbeIter(t *testing.T) {
	btesting.RunSubErr(t, "no_args", `probe_iter()`, stub.ErrInsufficientArgs)
	btesting.RunSubErr(t, "not_iterable", `probe_iter(42)`, nil)

	// Each entry is logged as it goes through, not before the pipeline runs.
	runSubLog(t, "iterator", `
		for v in range(3) | probe_iter {
			print("got", v)
		}
	`, `
0
got 0
1
got 1
2
got 2
`)

	runSubLog(t, "with_labels", `
		var r = range(2) | probe_iter("in:") | map(&v -> v * 2) | list.into
		print(r)
	`, `
in: 0
in: 1
[0 2]
`)

	// The values of a multi-value entry are logged on one line, and passed on.
	runSubLog(t, "multi_ret", `
		for i, v in enumerate(["a", "b"]) | probe_iter("e:") {
			print(i, v)
		}
	`, `
e: 0 a
0 a
e: 1 b
1 b
`)

	runSubLog(t, "list", `
		print([1, 2] | probe_iter | list.into)
	`, `
1
2
[1 2]
`)

	// nil is an empty iterator, as it is for every function that iterates.
	runSubLog(t, "nil", `
		print(nil | probe_iter | list.into)
	`, `[]`)

	// Closing the probe closes its source.
	runSubLog(t, "close", `
		var it = [1, 2, 3] | iterate
		print(it | probe_iter | take(1) | list.into)
		print(f"iter_closed={harness.is_iter_closed(it)}")
	`, `
1
[1]
iter_closed=true
`)
}
