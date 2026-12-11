package global

import (
	"fmt"
	"io"

	"github.com/dcaiafa/bag3l/internal/stub"
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/dcaiafa/bag3l/lib/core"
	libio "github.com/dcaiafa/bag3l/lib/io"
)

// print0 implements print(args...).
func print0(m *vm.VM, args []vm.Value) error {
	return basePrint(libio.Stdout(m), args)
}

// print_iter0 implements print_iter(iter): it prints one line per entry of
// iter, with the values of a multi-value entry separated by spaces.
func print_iter0(m *vm.VM, iter vm.Iterator) (err error) {
	iter = stub.IterOrEmpty(m, iter)
	defer core.CloseIter(m, iter, &err)
	out := libio.Stdout(m)
	for {
		v, err := m.IterNext(iter, iter.IterNRet())
		if err != nil {
			return err
		}
		if v == nil {
			return nil
		}
		_, err = fmt.Fprintln(out, valuesToInterface(v)...)
		if err != nil {
			return err
		}
	}
}

// basePrint writes args to out separated by spaces and followed by a newline.
func basePrint(out io.Writer, args []vm.Value) error {
	_, err := fmt.Fprintln(out, valuesToInterface(args)...)
	return err
}

func valuesToInterface(values []vm.Value) []any {
	ivalues := make([]any, len(values))
	for i, v := range values {
		switch v := v.(type) {
		case vm.Int:
			ivalues[i] = v.Int64()
		case vm.Float:
			ivalues[i] = v.Float64()
		case vm.String:
			ivalues[i] = v.String()
		default:
			ivalues[i] = v
		}
	}
	return ivalues
}
