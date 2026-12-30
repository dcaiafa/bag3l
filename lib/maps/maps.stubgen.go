package maps

import _p0 "github.com/dcaiafa/bag3l/internal/export"
import _p1 "github.com/dcaiafa/bag3l/internal/stub"
import _p2 "github.com/dcaiafa/bag3l/internal/vm"

func _clone(vm *_p2.VM, args []_p2.Value, nret int) ([]_p2.Value, error) {
	var err error
	_ = err
	if len(args) < 1 {
		return nil, _p1.ErrInsufficientArgs
	}
	switch _a0 := args[0].(type) {
	case *_p2.Map:
		if len(args) > 1 {
			return nil, _p1.ErrTooManyArgs
		}
		{
			_ta0 := _a0
			_r0, err := clone0(vm, _ta0)
			if err != nil {
				return nil, err
			}
			return []_p2.Value{_r0}, nil
		}
	default:
		return nil, _p1.InvalidArg(args, 0)
	}
}
func _delete(vm *_p2.VM, args []_p2.Value, nret int) ([]_p2.Value, error) {
	var err error
	_ = err
	if len(args) < 2 {
		return nil, _p1.ErrInsufficientArgs
	}
	switch _a0 := args[0].(type) {
	case *_p2.Map:
		switch _a1 := args[1].(type) {
		case _p2.Value:
			if len(args) > 2 {
				return nil, _p1.ErrTooManyArgs
			}
			{
				_ta0 := _a0
				_ta1 := _a1
				_r0, err := delete0(vm, _ta0, _ta1)
				if err != nil {
					return nil, err
				}
				return []_p2.Value{_r0}, nil
			}
		default:
			return nil, _p1.InvalidArg(args, 1)
		}
	default:
		return nil, _p1.InvalidArg(args, 0)
	}
}
func _make(vm *_p2.VM, args []_p2.Value, nret int) ([]_p2.Value, error) {
	var err error
	_ = err
	if len(args) < 1 {
		return nil, _p1.ErrInsufficientArgs
	}
	_a0 := args[0]
	switch {
	case _p2.IsIterable(_a0):
		if len(args) == 1 {
			var _a1 _p2.Value = nil
			{
				_ta0, err := _p2.MakeIterator(vm, _a0)
				if err != nil {
					return nil, err
				}
				_ta1 := _a1
				_r0, err := make0(vm, _ta0, _ta1)
				if err != nil {
					return nil, err
				}
				return []_p2.Value{_r0}, nil
			}
		}
		_a1 := args[1]
		switch {
		case _p2.IsCallable(_a1):
			if len(args) > 2 {
				return nil, _p1.ErrTooManyArgs
			}
			{
				_ta0, err := _p2.MakeIterator(vm, _a0)
				if err != nil {
					return nil, err
				}
				_ta1 := _a1
				_r0, err := make0(vm, _ta0, _ta1)
				if err != nil {
					return nil, err
				}
				return []_p2.Value{_r0}, nil
			}
		default:
			return nil, _p1.InvalidArg(args, 1)
		}
	default:
		return nil, _p1.InvalidArg(args, 0)
	}
}
func _union(vm *_p2.VM, args []_p2.Value, nret int) ([]_p2.Value, error) {
	var err error
	_ = err
	if len(args) < 2 {
		return nil, _p1.ErrInsufficientArgs
	}
	switch _a0 := args[0].(type) {
	case *_p2.Map:
		switch _a1 := args[1].(type) {
		case *_p2.Map:
			if len(args) > 2 {
				return nil, _p1.ErrTooManyArgs
			}
			{
				_ta0 := _a0
				_ta1 := _a1
				_r0, err := union0(vm, _ta0, _ta1)
				if err != nil {
					return nil, err
				}
				return []_p2.Value{_r0}, nil
			}
		default:
			switch {
			case _p2.IsCallable(_a1):
				if len(args) > 2 {
					return nil, _p1.ErrTooManyArgs
				}
				{
					_ta0 := _a0
					_ta1 := _a1
					_r0, err := union1(vm, _ta0, _ta1)
					if err != nil {
						return nil, err
					}
					return []_p2.Value{_r0}, nil
				}
			default:
				return nil, _p1.InvalidArg(args, 1)
			}
		}
	default:
		return nil, _p1.InvalidArg(args, 0)
	}
}
func _update(vm *_p2.VM, args []_p2.Value, nret int) ([]_p2.Value, error) {
	var err error
	_ = err
	if len(args) < 2 {
		return nil, _p1.ErrInsufficientArgs
	}
	switch _a0 := args[0].(type) {
	case *_p2.Map:
		switch _a1 := args[1].(type) {
		case *_p2.Map:
			if len(args) > 2 {
				return nil, _p1.ErrTooManyArgs
			}
			{
				_ta0 := _a0
				_ta1 := _a1
				_r0, err := update0(vm, _ta0, _ta1)
				if err != nil {
					return nil, err
				}
				return []_p2.Value{_r0}, nil
			}
		default:
			switch {
			case _p2.IsCallable(_a1):
				if len(args) > 2 {
					return nil, _p1.ErrTooManyArgs
				}
				{
					_ta0 := _a0
					_ta1 := _a1
					_r0, err := update1(vm, _ta0, _ta1)
					if err != nil {
						return nil, err
					}
					return []_p2.Value{_r0}, nil
				}
			default:
				return nil, _p1.InvalidArg(args, 1)
			}
		}
	default:
		return nil, _p1.InvalidArg(args, 0)
	}
}

var Exports = _p0.Exports{
	{N: "clone", T: _p0.Func, F: _clone},
	{N: "delete", T: _p0.Func, F: _delete},
	{N: "make", T: _p0.Func, F: _make},
	{N: "union", T: _p0.Func, F: _union},
	{N: "update", T: _p0.Func, F: _update},
}
