package global

import (
	"fmt"

	"github.com/dcaiafa/bag3l/internal/stub"
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/dcaiafa/bag3l/lib/accum"
	"github.com/dcaiafa/bag3l/lib/core"
)

// mapReduceReducers is the reducers argument of mapreduce, read once before the
// first value: the reducers in the order of the argument and, when it is a map,
// their names.
type mapReduceReducers struct {
	single bool // The argument is one reducer, not a map.
	names  []vm.Value
	fns    []vm.Callable
}

// newMapReduceReducers reads the reducers argument of mapreduce, which is a
// callable or a map whose values are all callable.
func newMapReduceReducers(reducers vm.Value) (*mapReduceReducers, error) {
	switch reducers := reducers.(type) {
	case vm.Callable:
		return &mapReduceReducers{
			single: true,
			fns:    []vm.Callable{reducers},
		}, nil

	case *vm.Map:
		r := &mapReduceReducers{}
		var err error
		reducers.ForEach(func(name, entry vm.Value) bool {
			fn, ok := entry.(vm.Callable)
			if !ok {
				err = fmt.Errorf(
					"mapreduce: reducers entry %s is not a function, got %s",
					vm.ToString(name), vm.TypeName(entry))
				return false
			}
			r.names = append(r.names, name)
			r.fns = append(r.fns, fn)
			return true
		})
		if err != nil {
			return nil, err
		}
		return r, nil

	default:
		return nil, fmt.Errorf(
			"mapreduce: reducers must be a function or a map of functions, got %s",
			vm.TypeName(reducers))
	}
}

// Start returns the accumulators of a new group: one for each reducer, started
// in the order of the reducers.
func (r *mapReduceReducers) Start(m *vm.VM) ([]*accum.Accum, error) {
	accs := make([]*accum.Accum, len(r.fns))
	for i, fn := range r.fns {
		acc, err := accum.Start(m, fn)
		if err != nil {
			return nil, err
		}
		accs[i] = acc
	}
	return accs, nil
}

// Result returns the result of a group, given its accumulators: the result of
// its accumulator when the reducers are one reducer, and a map from each name to
// the result of its accumulator, in the order of the reducers, when they are a
// map.
func (r *mapReduceReducers) Result(m *vm.VM, accs []*accum.Accum) (vm.Value, error) {
	if r.single {
		return accs[0].Result(m)
	}
	res := vm.NewMapWithCapacity(len(accs))
	for i, acc := range accs {
		v, err := acc.Result(m)
		if err != nil {
			return nil, err
		}
		res.Put(r.names[i], v)
	}
	return res, nil
}

// mapReduceGroup is a group of mapreduce: the key that its rows share and its
// accumulators, one for each reducer.
type mapReduceGroup struct {
	Key  vm.Value
	Accs []*accum.Accum
}

// mapReduce implements both forms of mapreduce. value is the value expression,
// or nil in the form that has none: the generated code rejects a nil for an Any
// parameter, so a nil value is never one that the program passed.
//
// It groups the rows of iter by key(row). The first time a key is seen it starts
// one accumulator per reducer, and every row adds value(row), or the row itself
// when there is no value expression, to the accumulators of its group. The
// results are computed after the last row, in the order the keys first appeared.
// The iterator is closed on every path, including the errors of the arguments.
func mapReduce(
	m *vm.VM,
	iter vm.Iterator,
	key vm.Value,
	value vm.Value,
	reducers vm.Value,
) (_ *vm.Map, err error) {
	iter = stub.IterOrEmpty(m, iter)
	defer core.CloseIter(m, iter, &err)

	keyExpr, err := core.ParseUnqualifiedPathExpr(key)
	if err != nil {
		return nil, fmt.Errorf("mapreduce: invalid key: %w", err)
	}
	var valueExpr *core.PathExpr
	if value != nil {
		valueExpr, err = core.ParseUnqualifiedPathExpr(value)
		if err != nil {
			return nil, fmt.Errorf("mapreduce: invalid value: %w", err)
		}
	}
	rs, err := newMapReduceReducers(reducers)
	if err != nil {
		return nil, err
	}

	// positions maps each key to the position of its group in groups, which has
	// them in the order their keys first appeared. It is a vm.Map so that keys
	// compare as the keys of any map do: a list or a map is a key by reference,
	// so a key that is a new list starts a group of its own.
	positions := vm.NewMap()
	var groups []*mapReduceGroup
	for {
		row, err := m.IterNext(iter, 1)
		if err != nil {
			return nil, err
		}
		if row == nil {
			break
		}

		k, err := keyExpr.Eval(m, row[0])
		if err != nil {
			return nil, err
		}
		var group *mapReduceGroup
		pos, ok := positions.Get(k)
		if ok {
			group = groups[pos.(vm.Int).Int64()]
		} else {
			accs, err := rs.Start(m)
			if err != nil {
				return nil, err
			}
			group = &mapReduceGroup{Key: k, Accs: accs}
			positions.Put(k, vm.NewInt(int64(len(groups))))
			groups = append(groups, group)
		}

		v := row[0]
		if valueExpr != nil {
			v, err = valueExpr.Eval(m, row[0])
			if err != nil {
				return nil, err
			}
		}
		for _, acc := range group.Accs {
			err = acc.Add(m, v)
			if err != nil {
				return nil, err
			}
		}
	}

	res := vm.NewMapWithCapacity(len(groups))
	for _, group := range groups {
		r, err := rs.Result(m, group.Accs)
		if err != nil {
			return nil, err
		}
		res.Put(group.Key, r)
	}
	return res, nil
}

// mapreduce0 implements mapreduce(iter, key, reducers).
func mapreduce0(
	m *vm.VM,
	iter vm.Iterator,
	key vm.Value,
	reducers vm.Value,
) (*vm.Map, error) {
	return mapReduce(m, iter, key, nil, reducers)
}

// mapreduce1 implements mapreduce(iter, key, value, reducers).
func mapreduce1(
	m *vm.VM,
	iter vm.Iterator,
	key vm.Value,
	value vm.Value,
	reducers vm.Value,
) (*vm.Map, error) {
	return mapReduce(m, iter, key, value, reducers)
}
