package global_test

import (
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/stretchr/testify/require"
)

var errTrait = errors.New("the trait failed")

func failingStr(*vm.VM, vm.Value) (string, error) {
	return "", errTrait
}

func failingCall(*vm.VM, vm.Value, []vm.Value, int) ([]vm.Value, error) {
	return nil, errTrait
}

func failingLen(*vm.VM, vm.Value) (int, error) {
	return 0, errTrait
}

func failingHas(*vm.VM, vm.Value, vm.Value) (bool, error) {
	return false, errTrait
}

func failingIterate(*vm.VM, vm.Value) (vm.Iterator, error) {
	return nil, errTrait
}

func failingReader(*vm.VM, vm.Value) (vm.Reader, error) {
	return nil, errTrait
}

func failingClose(*vm.VM, vm.Value) error {
	return errTrait
}

func failingOp(*vm.VM, vm.Op, vm.Value, vm.Value) (vm.Value, error) {
	return nil, errTrait
}

// testReader records what is done with it. It fails with err, and ends without
// one.
type testReader struct {
	testValue
	err    error
	read   bool
	closed bool
}

func newTestReader(traits vm.Traits, err error) *testReader {
	return &testReader{testValue: *newTestValue(traits), err: err}
}

func (r *testReader) Read([]byte) (int, error) {
	r.read = true
	if r.err != nil {
		return 0, r.err
	}
	return 0, io.EOF
}

func (r *testReader) Close() error {
	r.closed = true
	return nil
}

// An error of a function of a type leaves the builtin that called it as it is,
// an iterator that the builtin was reading is closed, and a line that cannot be
// made is not written in part.
func TestTraitErrors(t *testing.T) {
	str := vm.Traits{Str: failingStr}
	op := vm.Traits{Op: failingOp}

	tests := []struct {
		name string
		// traits are those of values.v and values.w.
		traits vm.Traits
		prog   string
		out    string
	}{
		{name: "print", traits: str, prog: `print("a", values.v)`},
		{name: "print_in_list", traits: str, prog: `print("a", [values.v])`},
		{name: "print_in_map", traits: str, prog: `print("a", {k: values.v})`},
		{name: "print_iter", traits: str, prog: `print_iter(values.it)`},
		{name: "log", traits: str, prog: `log("a", values.v)`},
		{name: "probe", traits: str, prog: `probe(values.v, "a")`},
		{name: "probe_label", traits: str, prog: `probe(1, values.v)`},
		{name: "probe_iter", traits: str,
			prog: `probe_iter(values.it) | discard`},
		// The header of the table is written before the first row is read.
		{name: "print_table", traits: str, prog: `print_table(values.rows)`,
			out: "a \n"},
		{name: "str", traits: str, prog: `Str(values.v)`},
		{name: "stream", traits: str, prog: `read(stream(values.it))`},
		{name: "concat", traits: str, prog: `var s = f"a{values.v}"`},
		{name: "format", traits: str, prog: `var s = values.v%v`},

		{name: "len", traits: vm.Traits{Len: failingLen},
			prog: `len(values.v)`},
		{name: "has", traits: vm.Traits{Has: failingHas},
			prog: `has(values.v, 1)`},
		{name: "has_iterate", traits: vm.Traits{Iterate: failingIterate},
			prog: `has(values.v, 1)`},
		{name: "close", traits: vm.Traits{Close: failingClose},
			prog: `close(values.v)`},
		{name: "discard_iterate", traits: vm.Traits{Iterate: failingIterate},
			prog: `discard(values.v)`},
		{name: "discard_reader", traits: vm.Traits{Reader: failingReader},
			prog: `discard(values.v)`},
		{name: "flatten", traits: vm.Traits{Iterate: failingIterate},
			prog: `flatten(values.it) | discard`},

		{name: "deep_equal", traits: op,
			prog: `deep_equal(values.v, values.w)`},
		{name: "deep_equal_list", traits: op,
			prog: `deep_equal([values.v], [values.w])`},
		{name: "deep_equal_map", traits: op,
			prog: `deep_equal({k: values.v}, {k: values.w})`},

		{name: "sort_less_than", traits: op,
			prog: `sort([values.v, values.w])`},
		{name: "sort_path", traits: op,
			prog: `sort([values.v, values.w], ".")`},
		{name: "sort_path_equal", traits: op,
			prog: `sort([values.v, values.w], ".", ".")`},
		{name: "sort_function", traits: vm.Traits{Call: failingCall},
			prog: `sort([2, 1], values.v)`},
		{name: "path_expr_function", traits: vm.Traits{Call: failingCall},
			prog: `unique([1], values.v)`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := newTestValue(tt.traits)
			w := &testValue{typ: v.typ}
			row := vm.NewMap()
			row.Put(vm.NewString("a"), v)
			iters := map[string]vm.Iterator{
				"values.it":   newTestIter(v),
				"values.rows": newTestIter(row),
			}

			out, err := runValues(t, map[string]vm.Value{
				"v":    v,
				"w":    w,
				"it":   iters["values.it"],
				"rows": iters["values.rows"],
			}, tt.prog)
			require.ErrorIs(t, err, errTrait)
			require.Equal(t, tt.out, out)

			for name, it := range iters {
				if strings.Contains(tt.prog, name) {
					require.True(t, it.IsClosed(), "%v was not closed", name)
				}
			}
		})
	}
}

// The error that a function of a program raises keeps its type through a
// builtin, so a try catches it.
func TestTraitErrorsOfPrograms(t *testing.T) {
	// The Str of values.v calls the function that was given to values.str.
	var str vm.Value
	v := newTestValue(vm.Traits{
		Str: func(m *vm.VM, _ vm.Value) (string, error) {
			res, err := m.Call(str, nil, 1)
			if err != nil {
				return "", err
			}
			return res[0].String(), nil
		},
	})
	setStr := testFunc(func(_ *vm.VM, args []vm.Value) (vm.Value, error) {
		str = args[0]
		return nil, nil
	})

	calls := []string{
		`print(values.v)`,
		`print([values.v])`,
		`Str(values.v)`,
		`var s = f"{values.v}"`,
		`print_table([{a: values.v}])`,
		`read(stream([values.v]))`,
		`json.encode({a: [values.v]})`,
		`csv.encode([[values.v]])`,
	}

	for _, call := range calls {
		t.Run(call, func(t *testing.T) {
			out, err := runValues(t, map[string]vm.Value{"v": v, "str": setStr}, `
				var E = error.new("no text")
				values.str(func() { throw E("here") })
				try {
					`+call+`
				} catch e is E {
					print(e.message)
				}
			`)
			require.NoError(t, err)
			require.Contains(t, out, "no text: here")
		})
	}
}

// Each builtin asks the type of a value for what it needs.
func TestTraitsAreUsed(t *testing.T) {
	var closed bool
	v := newTestValue(vm.Traits{
		Str: func(*vm.VM, vm.Value) (string, error) { return "text", nil },
		Len: func(*vm.VM, vm.Value) (int, error) { return 7, nil },
		Has: func(_ *vm.VM, _, key vm.Value) (bool, error) {
			return key == vm.NewInt(1), nil
		},
		Iterate: func(*vm.VM, vm.Value) (vm.Iterator, error) {
			return newTestIter(vm.NewInt(10), vm.NewInt(20)), nil
		},
		Close: func(*vm.VM, vm.Value) error {
			closed = true
			return nil
		},
	})

	out, err := runValues(t, map[string]vm.Value{"v": v}, `
		print(values.v, [values.v], {k: values.v})
		print_iter([values.v])
		log("log", values.v)
		var p = probe(values.v, "probe")
		probe_iter([values.v], "probe_iter") | discard
		print(Str(values.v))
		print(f"<{values.v}>")
		print(values.v%5s)
		print_table([{col: values.v}])
		print(read(stream([values.v])))
		print(len(values.v))
		print(has(values.v, 1), has(values.v, 2))
		print(List(flatten([values.v, nil, 3])))
		close(values.v)
	`)
	require.NoError(t, err)
	require.Equal(t, strings.Join([]string{
		"text [text] {k: text}",
		"text",
		"log text",
		"probe text",
		"probe_iter text",
		"text",
		"<text>",
		" text",
		"col  ",
		"text ",
		"text\n",
		"7",
		"true false",
		"[10 20 3]",
		"",
	}, "\n"), out)
	require.True(t, closed)
}

// deep_equal and sort compare with the operators of the type of the values, and
// a path reads them with its index.
func TestTraitsThatCompare(t *testing.T) {
	v := newTestValue(vm.Traits{
		Str: func(_ *vm.VM, v vm.Value) (string, error) {
			return []string{"low", "high"}[v.(*testValue).rank], nil
		},
		Index: func(_ *vm.VM, v, _ vm.Value) (vm.Value, bool, error) {
			return vm.NewInt(int64(v.(*testValue).rank)), true, nil
		},
		Op: func(_ *vm.VM, op vm.Op, left, right vm.Value) (vm.Value, error) {
			switch op {
			case vm.OpEq:
				// Any two of these values are equal, whatever their ranks.
				return vm.True, nil
			case vm.OpLT:
				return vm.NewBool(
					left.(*testValue).rank < right.(*testValue).rank), nil
			}
			return nil, vm.ErrOperationNotSupported
		},
	})
	w := &testValue{typ: v.typ, rank: 1}

	out, err := runValues(t, map[string]vm.Value{"low": v, "high": w}, `
		print(deep_equal(values.low, values.high))
		print(deep_equal([values.low], [values.high]))
		print(sort([values.high, values.low]))
		print(sort([values.high, values.low], ".rank"))
	`)
	require.NoError(t, err)
	require.Equal(t, "true\ntrue\n[low high]\n[low high]\n", out)
}

// A value that cannot give what a path asks it for has no key.
func TestPathIndexError(t *testing.T) {
	v := newTestValue(vm.Traits{
		Str: func(*vm.VM, vm.Value) (string, error) { return "v", nil },
		Index: func(*vm.VM, vm.Value, vm.Value) (vm.Value, bool, error) {
			return nil, false, errTrait
		},
	})

	out, err := runValues(t, map[string]vm.Value{"v": v}, `
		print(sort([{a: 1}, values.v], ".a"))
	`)
	require.NoError(t, err)
	require.Equal(t, "[v {a: 1}]\n", out)
}

// discard closes a reader that it made from a value, also when it cannot read
// it. A value that is a reader itself is closed only after it was read.
func TestDiscardReader(t *testing.T) {
	tests := []struct {
		name   string
		err    error
		itself bool // values.v is the reader, and not what makes it.
		closed bool
	}{
		{name: "made", closed: true},
		{name: "made_fails", err: errTrait, closed: true},
		{name: "itself", itself: true, closed: true},
		{name: "itself_fails", err: errTrait, itself: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var reader *testReader
			value := newTestReader(vm.Traits{
				Reader: func(*vm.VM, vm.Value) (vm.Reader, error) {
					return reader, nil
				},
				IsReader: tt.itself,
			}, tt.err)
			reader = value
			if !tt.itself {
				reader = newTestReader(vm.Traits{}, tt.err)
			}

			_, err := runValues(t, map[string]vm.Value{"v": value},
				`discard(values.v)`)
			require.ErrorIs(t, err, tt.err)
			require.True(t, reader.read)
			require.Equal(t, tt.closed, reader.closed)
		})
	}
}

// The text of a value is made by code of the program, which can change the map
// that is being written.
func TestPrintMapThatChanges(t *testing.T) {
	// The Str of values.text(fn) calls fn.
	texts := make(map[vm.Value]vm.Value)
	typ := vm.NewType("test.Text")
	typ.SetTraits(vm.Traits{
		Str: func(m *vm.VM, v vm.Value) (string, error) {
			res, err := m.Call(texts[v], nil, 1)
			if err != nil {
				return "", err
			}
			return res[0].String(), nil
		},
	})
	text := testFunc(func(_ *vm.VM, args []vm.Value) (vm.Value, error) {
		v := &testValue{typ: typ}
		texts[v] = args[0]
		return v, nil
	})

	out, err := runValues(t, map[string]vm.Value{"text": text}, `
		var m = {a: nil, b: 2}
		m.a = values.text(func() {
			maps.delete(m, "a")
			return "x"
		})
		print([m])
		print(m)
	`)
	require.NoError(t, err)
	require.Equal(t, "[{a: x, b: 2}]\n{b: 2}\n", out)
}

// An == is code of the program, which can change what deep_equal compares.
func TestDeepEqualThatChanges(t *testing.T) {
	// The == of two of values.v calls the function values.change, which the
	// program gives, and says that they are equal.
	var change vm.Value
	v := newTestValue(vm.Traits{
		Op: func(m *vm.VM, _ vm.Op, _, _ vm.Value) (vm.Value, error) {
			_, err := m.Call(change, nil, 0)
			if err != nil {
				return nil, err
			}
			return vm.True, nil
		},
	})
	values := map[string]vm.Value{
		"v": v,
		"w": &testValue{typ: v.typ},
		"on_eq": testFunc(func(_ *vm.VM, args []vm.Value) (vm.Value, error) {
			change = args[0]
			return nil, nil
		}),
		// No builtin makes a list shorter.
		"clear": testFunc(func(_ *vm.VM, args []vm.Value) (vm.Value, error) {
			*args[0].(*vm.List) = *vm.NewList()
			return nil, nil
		}),
	}

	tests := []struct {
		name   string
		a      string
		b      string
		change string
		equal  string
	}{
		{"map_delete", `{k: values.v, l: 1}`, `{k: values.w, l: 1}`,
			`maps.delete(a, "k")
			maps.delete(b, "k")`, "true"},
		{"map_grows", `{k: values.v}`, `{k: values.w}`,
			`b.other = 1`, "false"},
		{"first_list_shrinks", `[values.v, 1]`, `[values.w, 1]`,
			`values.clear(a)`, "false"},
		{"second_list_shrinks", `[values.v, 1]`, `[values.w, 1]`,
			`values.clear(b)`, "false"},
		{"one_list_grows", `[values.v]`, `[values.w]`,
			`list.append(b, 1)`, "false"},
		{"both_lists_grow", `[values.v]`, `[values.w]`,
			`list.append(a, 1)
			list.append(b, 1)`, "true"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out, err := runValues(t, values, `
				var a = `+tt.a+`
				var b = `+tt.b+`
				values.on_eq(func() {
					`+tt.change+`
				})
				print(deep_equal(a, b))
			`)
			require.NoError(t, err)
			require.Equal(t, tt.equal+"\n", out)
		})
	}
}

// What compares the values of a sort is code of the program, which can make the
// list shorter.
func TestSortThatShrinks(t *testing.T) {
	// The < of two of values.v empties values.list.
	list := vm.NewList()
	empty := testFunc(func(_ *vm.VM, args []vm.Value) (vm.Value, error) {
		*args[0].(*vm.List) = *vm.NewList()
		return nil, nil
	})
	v := newTestValue(vm.Traits{
		Op: func(*vm.VM, vm.Op, vm.Value, vm.Value) (vm.Value, error) {
			*list = *vm.NewList()
			return vm.False, nil
		},
	})
	list.Add(v)
	list.Add(v)
	w := &testValue{typ: v.typ}
	list.Add(w)

	progs := map[string]string{
		"operator": `sort(values.list)`,
		"function": `
			var l = [3, 2, 1]
			sort(l, func(a, b) {
				values.empty(l)
				return a < b
			})
		`,
	}

	for name, prog := range progs {
		t.Run(name, func(t *testing.T) {
			_, err := runValues(t,
				map[string]vm.Value{"list": list, "empty": empty}, prog)
			require.ErrorContains(t, err,
				"sort: the list was changed while it was being sorted")
			var rerr *vm.RuntimeError
			require.ErrorAs(t, err, &rerr)
			require.False(t, rerr.Recoverable())
		})
	}
}

// A < that does not give a Bool is an error of sort, and not a crash.
func TestSortLessThanNotBool(t *testing.T) {
	v := newTestValue(vm.Traits{
		Op: func(*vm.VM, vm.Op, vm.Value, vm.Value) (vm.Value, error) {
			return vm.NewInt(1), nil
		},
	})

	_, err := runValues(t, map[string]vm.Value{"v": v},
		`sort([values.v, values.v])`)
	require.ErrorContains(t, err,
		"expected operation to return Bool; returned Int instead")
}

// A stream that cannot get the text of a value gives what it has of the lines
// before, and then the error, which it gives again to every read after that.
func TestStreamTextError(t *testing.T) {
	v := newTestValue(vm.Traits{Str: failingStr})

	type result struct {
		text string
		err  error
	}
	var results []result
	// values.read reads once from a reader, with a buffer of the given size.
	read := testFunc(func(_ *vm.VM, args []vm.Value) (vm.Value, error) {
		b := make([]byte, args[1].(vm.Int).Int64())
		n, err := args[0].(vm.Reader).Read(b)
		results = append(results, result{string(b[:n]), err})
		return nil, nil
	})

	_, err := runValues(t, map[string]vm.Value{"v": v, "read": read}, `
		var r = stream(["hello", values.v, "after"])
		values.read(r, 3)
		values.read(r, 100)
		values.read(r, 100)
		values.read(r, 100)
	`)
	require.NoError(t, err)
	require.Len(t, results, 4)
	require.Equal(t, result{text: "hel"}, results[0])
	require.Equal(t, result{text: "lo\n"}, results[1])
	for _, r := range results[2:] {
		require.Empty(t, r.text)
		require.ErrorIs(t, r.err, errTrait)
	}
}
