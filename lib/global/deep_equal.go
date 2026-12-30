package global

import (
	"reflect"

	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/dcaiafa/bag3l/lib/core"
)

func deep_equal0(m *vm.VM, a, b vm.Value) (bool, error) {
	ctx := &deepEqualContext{
		m:        m,
		visiting: make(map[vm.Value]bool),
	}

	return ctx.Equal(a, b)
}

type deepEqualContext struct {
	m        *vm.VM
	visiting map[vm.Value]bool
}

func (e *deepEqualContext) Equal(a, b vm.Value) (bool, error) {
	if a == b {
		return true, nil
	}

	if reflect.TypeOf(a) != reflect.TypeOf(b) {
		return false, nil
	}

	switch a := a.(type) {
	case *vm.List:
		return e.arrayEqual(a, b.(*vm.List))

	case *vm.Map:
		return e.mapEqual(a, b.(*vm.Map))

	default:
		return core.EvalCmpOp(e.m, vm.OpEq, a, b)
	}
}

func (e *deepEqualContext) arrayEqual(a, b *vm.List) (bool, error) {
	if a.Len() != b.Len() {
		return false, nil
	}

	if e.visiting[a] {
		// Cycle detected.
		return false, nil
	}

	e.visiting[a] = true
	defer delete(e.visiting, a)

	// An == can change the two lists, so their lengths are asked again for each
	// element.
	for i := 0; i < a.Len() && i < b.Len(); i++ {
		va := a.Get(i)
		vb := b.Get(i)

		equal, err := e.Equal(va, vb)
		if err != nil || !equal {
			return false, err
		}
	}

	return a.Len() == b.Len(), nil
}

func (e *deepEqualContext) mapEqual(a, b *vm.Map) (bool, error) {
	if a.Len() != b.Len() {
		return false, nil
	}

	if e.visiting[a] {
		// Cycle detected.
		return false, nil
	}

	e.visiting[a] = true
	defer delete(e.visiting, a)

	isEqual := true
	var err error
	// An == can delete the entry that is being compared, and ForEach cannot go on
	// from an entry that was deleted.
	a.Clone().ForEach(func(k, va vm.Value) bool {
		vb, ok := b.Get(k)
		if !ok {
			isEqual = false
			return false
		}
		isEqual, err = e.Equal(va, vb)
		return isEqual && err == nil
	})
	if err != nil {
		return false, err
	}

	return isEqual && a.Len() == b.Len(), nil
}
