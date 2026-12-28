// Package accum is the bag3l package of accumulators: the Accum that a reducer
// sets up, and the functions that reduce and mapreduce use to drive it.
package accum

import (
	"errors"
	"fmt"

	"github.com/dcaiafa/bag3l/internal/stub"
	"github.com/dcaiafa/bag3l/internal/vm"
)

//go:generate go run ../../internal/stub/stubgen accum.stubgen

// ErrNotSetUp is the error of Add and Result on an accumulator that was not set
// up, and the one that Start wraps when a reducer returns without setting up
// its accumulator. It is a plain error, so a fault: a try does not catch it.
var ErrNotSetUp = errors.New("accumulator is not set up")

// ErrAlreadySetUp is the error of Setup on an accumulator that is already set
// up. It is a plain error, so a fault: a try does not catch it.
var ErrAlreadySetUp = errors.New("accumulator is already set up")

// Accum is the accumulator that a reducer sets up and that reduce and
// mapreduce drive. Values are added to it one at a time, and it gives a result
// on request; asking for the result does not end the accumulation. It is a
// vm.Value with no traits: neither iterable nor callable.
type Accum struct {
	add    func(m *vm.VM, v vm.Value) error
	result func(m *vm.VM) (vm.Value, error)
}

func (a *Accum) String() string    { return "<accum>" }
func (a *Accum) Type() *vm.Type    { return AccumType }
func (a *Accum) Traits() vm.Traits { return vm.TraitNone }

// New returns a blank accumulator: one that is not set up.
func New() *Accum {
	return &Accum{}
}

// Setup gives a its functions. It fails if a is already set up.
//
// add and result are called with the VM of the caller of Add and Result. They
// must not be nil: a nil one is a bug of the Go caller, and Setup panics.
func (a *Accum) Setup(
	add func(m *vm.VM, v vm.Value) error,
	result func(m *vm.VM) (vm.Value, error),
) error {
	if add == nil || result == nil {
		panic("accum: Setup with a nil function")
	}
	if a.isSetUp() {
		return ErrAlreadySetUp
	}
	a.add = add
	a.result = result
	return nil
}

// Add passes v to the accumulator, nil included. It fails if a is not set up,
// and returns the error of the function that Setup gave a unchanged.
func (a *Accum) Add(m *vm.VM, v vm.Value) error {
	if !a.isSetUp() {
		return ErrNotSetUp
	}
	return a.add(m, v)
}

// Result returns the result of the values added so far. More values can be
// added afterwards, and the result asked again. It fails if a is not set up,
// and returns the error of the function that Setup gave a unchanged.
func (a *Accum) Result(m *vm.VM) (vm.Value, error) {
	if !a.isSetUp() {
		return nil, ErrNotSetUp
	}
	return a.result(m)
}

func (a *Accum) isSetUp() bool {
	return a.add != nil
}

// Start returns a new accumulator set up by reducer. It fails if reducer
// returns without setting it up.
//
// The reducer is called once, with the new accumulator, and what it returns is
// ignored: the accumulator is always the one that Start created.
func Start(m *vm.VM, reducer vm.Callable) (*Accum, error) {
	acc := New()
	_, err := m.Call(reducer, []vm.Value{acc}, 0)
	if err != nil {
		return nil, err
	}
	if !acc.isSetUp() {
		return nil, fmt.Errorf(
			"reducer returned without setting up its accumulator: %w", ErrNotSetUp)
	}
	return acc, nil
}

// newReducer returns a reducer written in Go: a callable that takes one
// accumulator, calls setup on it and returns it. A call with anything but one
// accumulator fails with the argument errors of a stub function declared as
// func(acc Accum) Accum.
//
// setup runs once for each accumulator that the reducer is called with, and
// not once for the reducer: a reducer can set up any number of accumulators,
// and they share nothing.
func newReducer(setup func(m *vm.VM, acc *Accum) error) vm.Callable {
	return vm.NewNativeFn(func(m *vm.VM, args []vm.Value, nret int) ([]vm.Value, error) {
		if len(args) < 1 {
			return nil, stub.ErrInsufficientArgs
		}
		acc, ok := args[0].(*Accum)
		if !ok {
			return nil, stub.InvalidArg(args, 0)
		}
		if len(args) > 1 {
			return nil, stub.ErrTooManyArgs
		}
		err := setup(m, acc)
		if err != nil {
			return nil, err
		}
		return []vm.Value{acc}, nil
	})
}

// Accum0 is the constructor of the type Accum.
func Accum0(m *vm.VM) (*Accum, error) {
	return New(), nil
}

func new0(m *vm.VM) (*Accum, error) {
	return Accum0(m)
}

// setup0 implements accum.setup(acc, on_add, on_result). What on_add returns is
// ignored, so it is called for no results, and on_result is called for one.
func setup0(
	m *vm.VM,
	acc *Accum,
	onAdd vm.Callable,
	onResult vm.Callable,
) (*Accum, error) {
	err := acc.Setup(
		func(m *vm.VM, v vm.Value) error {
			_, err := m.Call(onAdd, []vm.Value{v}, 0)
			return err
		},
		func(m *vm.VM) (vm.Value, error) {
			res, err := m.Call(onResult, nil, 1)
			if err != nil {
				return nil, err
			}
			return res[0], nil
		},
	)
	if err != nil {
		return nil, err
	}
	return acc, nil
}

func add0(m *vm.VM, acc *Accum, v vm.Value) error {
	return acc.Add(m, v)
}

func result0(m *vm.VM, acc *Accum) (vm.Value, error) {
	return acc.Result(m)
}
