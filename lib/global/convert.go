package global

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"

	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/dcaiafa/bag3l/lib/core"
)

// This file has the constructors of the types of the language, which convert a
// value or collect an iterator.

var errMapOfValues = errors.New(
	"Map: the iterator gives one value for each entry, and a key and a value " +
		"are needed")

// Bool0 is Bool(v): the truth of v in a condition.
func Bool0(m *vm.VM, v vm.Value) (bool, error) {
	return vm.CoerceToBool(v), nil
}

// Int0 is Int(v): v as an Int, without its fraction when it is a Float, and as
// written when it is a Str. A Str that writes no integer is an error.Parse. A Float
// that an Int cannot hold, and a value of another type, are faults.
func Int0(m *vm.VM, v vm.Value) (int64, error) {
	switch v := v.(type) {
	case vm.Int:
		return v.Int64(), nil

	case vm.Float:
		i, err := v.ToInt()
		if err != nil {
			return 0, err
		}
		return i.Int64(), nil

	case vm.String:
		i, err := v.ToInt()
		if err != nil {
			return 0, core.ParseError(err)
		}
		return i.Int64(), nil

	default:
		return 0, fmt.Errorf("%v is not convertible to Int", vm.TypeName(v))
	}
}

// Float0 is Float(v): v as a Float, read as written when it is a Str. A Str that
// writes no number is an error.Parse, and a value of another type is a fault.
func Float0(m *vm.VM, v vm.Value) (float64, error) {
	switch v := v.(type) {
	case vm.Float:
		return v.Float64(), nil

	case vm.Int:
		return float64(v.Int64()), nil

	case vm.String:
		f, err := strconv.ParseFloat(v.String(), 64)
		if err != nil {
			return 0, core.ParseError(err)
		}
		return f, nil

	default:
		return 0, fmt.Errorf("%v is not convertible to Float", vm.TypeName(v))
	}
}

// Str0 is Str(v): the text that print writes for v.
func Str0(m *vm.VM, v vm.Value) (string, error) {
	return vm.ToString(v), nil
}

// List0 is List(iter): a new list of the first value of each entry of iter. It
// closes iter.
func List0(m *vm.VM, iter vm.Iterator) (_ *vm.List, err error) {
	defer core.CloseIter(m, iter, &err)

	list := vm.NewList()
	for {
		entry, err := m.IterNext(iter, 1)
		if err != nil {
			return nil, err
		}
		if entry == nil {
			return list, nil
		}
		list.Add(entry[0])
	}
}

// Map0 is Map(iter): a new map of the entries of iter, each a key and a value.
// An iterator that gives one value for each entry is a fault. It closes iter.
func Map0(m *vm.VM, iter vm.Iterator) (_ *vm.Map, err error) {
	defer core.CloseIter(m, iter, &err)

	// Nothing is read from an iterator that cannot give the entries of a map.
	if iter.IterNRet() < 2 {
		return nil, errMapOfValues
	}

	mp := vm.NewMap()
	for {
		entry, err := m.IterNext(iter, 2)
		if err != nil {
			return nil, err
		}
		if entry == nil {
			return mp, nil
		}
		mp.Put(entry[0], entry[1])
	}
}

// Regex0 is Regex(s): the regex of the pattern s. A pattern that is not valid is
// a fault.
func Regex0(m *vm.VM, s string) (*vm.Regex, error) {
	re, err := regexp.Compile(s)
	if err != nil {
		return nil, fmt.Errorf("Regex: invalid pattern: %w", err)
	}

	return vm.NewRegex(re), nil
}
