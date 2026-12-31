package global

import (
	"slices"

	"github.com/dcaiafa/bag3l/internal/stub"
	"github.com/dcaiafa/bag3l/internal/vm"
	libio "github.com/dcaiafa/bag3l/lib/io"
)

// probe0 implements probe(v, labels...): it logs labels followed by v to
// stderr, and returns v.
func probe0(m *vm.VM, v vm.Value, labels []vm.Value) (vm.Value, error) {
	err := basePrint(m, libio.Stderr(m), probeLine(labels, []vm.Value{v}))
	if err != nil {
		return nil, err
	}
	return v, nil
}

// probe_iter0 implements probe_iter(iter, labels...): it returns an iterator
// with the entries of iter that logs labels followed by each entry to stderr
// as the entry goes through.
func probe_iter0(m *vm.VM, iter vm.Iterator, labels []vm.Value) (vm.Iterator, error) {
	iter = stub.IterOrEmpty(m, iter)
	p := &probeIter{
		inIter: iter,
		// labels is a slice of the VM's stack, which is reused once this
		// returns.
		labels: slices.Clone(labels),
	}
	return vm.NewIterator(p.Next, p.Close, iter.IterNRet()), nil
}

// probeLine returns the values that probe logs: labels followed by values.
func probeLine(labels []vm.Value, values []vm.Value) []vm.Value {
	line := make([]vm.Value, 0, len(labels)+len(values))
	line = append(line, labels...)
	return append(line, values...)
}

type probeIter struct {
	inIter vm.Iterator
	labels []vm.Value
}

func (i *probeIter) Next(m *vm.VM, args []vm.Value, nret int) ([]vm.Value, error) {
	v, err := m.IterNext(i.inIter, i.inIter.IterNRet())
	if err != nil {
		return nil, vm.CleanupError(err, i.Close(m))
	}
	if v == nil {
		i.Close(m)
		return nil, nil
	}
	err = basePrint(m, libio.Stderr(m), probeLine(i.labels, v))
	if err != nil {
		return nil, vm.CleanupError(err, i.Close(m))
	}
	return v, nil
}

func (i *probeIter) Close(m *vm.VM) error {
	return m.IterClose(i.inIter)
}
