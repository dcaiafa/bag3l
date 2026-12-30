package co

import _p0 "github.com/dcaiafa/bag3l/internal/export"
import _p1 "github.com/dcaiafa/bag3l/internal/stub"
import _p2 "github.com/dcaiafa/bag3l/internal/vm"
import _p3 "github.com/dcaiafa/bag3l/lib/time"

func _run_with_timeout(vm *_p2.VM, args []_p2.Value, nret int) ([]_p2.Value, error) {
	var err error
	_ = err
	if len(args) < 2 {
		return nil, _p1.ErrInsufficientArgs
	}
	switch _a0 := args[0].(type) {
	case nil, _p2.Value:
		switch _a1 := args[1].(type) {
		case _p3.Duration:
			if len(args) > 2 {
				return nil, _p1.ErrTooManyArgs
			}
			{
				var _ta0 _p2.Value
				if _a0 != nil {
					_ta0 = _a0
				}
				_ta1 := _a1
				err := run_with_timeout0(vm, _ta0, _ta1)
				if err != nil {
					return nil, err
				}
				return []_p2.Value{}, nil
			}
		default:
			return nil, _p1.InvalidArg(args, 1)
		}
	default:
		return nil, _p1.InvalidArg(args, 0)
	}
}
func _start(vm *_p2.VM, args []_p2.Value, nret int) ([]_p2.Value, error) {
	var err error
	_ = err
	if len(args) < 1 {
		return nil, _p1.ErrInsufficientArgs
	}
	_a0 := args[0]
	switch {
	case _p2.IsCallable(_a0):
		if len(args) > 1 {
			return nil, _p1.ErrTooManyArgs
		}
		{
			_ta0 := _a0
			err := start0(vm, _ta0)
			if err != nil {
				return nil, err
			}
			return []_p2.Value{}, nil
		}
	default:
		return nil, _p1.InvalidArg(args, 0)
	}
}

var Exports = _p0.Exports{
	{N: "run_with_timeout", T: _p0.Func, F: _run_with_timeout},
	{N: "start", T: _p0.Func, F: _start},
}
