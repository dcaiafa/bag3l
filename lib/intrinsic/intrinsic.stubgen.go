package intrinsic

import _p0 "github.com/dcaiafa/bag3l/internal/export"
import _p1 "github.com/dcaiafa/bag3l/internal/stub"
import _p2 "github.com/dcaiafa/bag3l/internal/vm"

func _close_iter(vm *_p2.VM, args []_p2.Value, nret int) ([]_p2.Value, error) {
	var err error
	_ = err
	if len(args) < 2 {
		return nil, _p1.ErrInsufficientArgs
	}
	switch _a0 := args[0].(type) {
	case _p2.Iterator:
		switch _a1 := args[1].(type) {
		case nil, _p2.Value:
			if len(args) > 2 {
				return nil, _p1.ErrTooManyArgs
			}
			{
				_ta0 := _a0
				var _ta1 _p2.Value
				if _a1 != nil {
					_ta1 = _a1
				}
				err := close_iter0(vm, _ta0, _ta1)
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
func _concat(vm *_p2.VM, args []_p2.Value, nret int) ([]_p2.Value, error) {
	var err error
	_ = err
	var _a0 []_p2.Value = args[0:]
	{
		_ta0 := _a0
		_r0, err := concat0(vm, _ta0)
		if err != nil {
			return nil, err
		}
		return []_p2.Value{_p2.NewString(_r0)}, nil
	}
}
func _format(vm *_p2.VM, args []_p2.Value, nret int) ([]_p2.Value, error) {
	var err error
	_ = err
	if len(args) < 2 {
		return nil, _p1.ErrInsufficientArgs
	}
	switch _a0 := args[0].(type) {
	case nil, _p2.Value:
		switch _a1 := args[1].(type) {
		case _p2.String:
			if len(args) > 2 {
				return nil, _p1.ErrTooManyArgs
			}
			{
				var _ta0 _p2.Value
				if _a0 != nil {
					_ta0 = _a0
				}
				_ta1 := (_a1).String()
				_r0, err := format0(vm, _ta0, _ta1)
				if err != nil {
					return nil, err
				}
				return []_p2.Value{_p2.NewString(_r0)}, nil
			}
		default:
			return nil, _p1.InvalidArg(args, 1)
		}
	default:
		return nil, _p1.InvalidArg(args, 0)
	}
}
func _home(vm *_p2.VM, args []_p2.Value, nret int) ([]_p2.Value, error) {
	var err error
	_ = err
	if len(args) > 0 {
		return nil, _p1.ErrTooManyArgs
	}
	{
		_r0, err := home0(vm)
		if err != nil {
			return nil, err
		}
		return []_p2.Value{_p2.NewString(_r0)}, nil
	}
}

var Exports = _p0.Exports{
	{N: "close_iter", T: _p0.Func, F: _close_iter},
	{N: "concat", T: _p0.Func, F: _concat},
	{N: "format", T: _p0.Func, F: _format},
	{N: "home", T: _p0.Func, F: _home},
}
