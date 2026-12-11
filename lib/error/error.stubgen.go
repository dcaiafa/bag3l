package error

import _p0 "github.com/dcaiafa/bag3l/internal/export"
import _p1 "github.com/dcaiafa/bag3l/internal/stub"
import _p2 "github.com/dcaiafa/bag3l/internal/vm"
import _p3 "github.com/dcaiafa/bag3l/lib/core"

func _is(vm *_p2.VM, args []_p2.Value, nret int) ([]_p2.Value, error) {
	var err error
	_ = err
	if len(args) < 2 {
		return nil, _p1.ErrInsufficientArgs
	}
	switch _a0 := args[0].(type) {
	case nil, _p2.Value:
		switch _a1 := args[1].(type) {
		case *_p2.ErrorType:
			if len(args) > 2 {
				return nil, _p1.ErrTooManyArgs
			}
			{
				var _ta0 _p2.Value
				if _a0 != nil {
					_ta0 = _a0
				}
				_ta1 := _a1
				_r0, err := is0(vm, _ta0, _ta1)
				if err != nil {
					return nil, err
				}
				return []_p2.Value{_p2.NewBool(_r0)}, nil
			}
		default:
			return nil, _p1.InvalidArg(args, 1)
		}
	default:
		return nil, _p1.InvalidArg(args, 0)
	}
}
func _new(vm *_p2.VM, args []_p2.Value, nret int) ([]_p2.Value, error) {
	var err error
	_ = err
	if len(args) < 1 {
		return nil, _p1.ErrInsufficientArgs
	}
	switch _a0 := args[0].(type) {
	case _p2.String:
		if len(args) == 1 {
			var _a1 _p2.Value = nil
			{
				_ta0 := (_a0).String()
				var _ta1 *_p2.ErrorType
				if _a1 != nil {
					_ta1 = _a1.(*_p2.ErrorType)
				}
				_r0, err := new0(vm, _ta0, _ta1)
				if err != nil {
					return nil, err
				}
				return []_p2.Value{_r0}, nil
			}
		}
		switch _a1 := args[1].(type) {
		case nil, *_p2.ErrorType:
			if len(args) > 2 {
				return nil, _p1.ErrTooManyArgs
			}
			{
				_ta0 := (_a0).String()
				var _ta1 *_p2.ErrorType
				if _a1 != nil {
					_ta1 = _a1.(*_p2.ErrorType)
				}
				_r0, err := new0(vm, _ta0, _ta1)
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

var Exports = _p0.Exports{
	{N: "is", T: _p0.Func, F: _is},
	{N: "new", T: _p0.Func, F: _new},
	{N: "Error", T: _p0.Value, V: _p2.RootErrorType},
	{N: "Exec", T: _p0.Value, V: _p3.ExecErrorType},
	{N: "IO", T: _p0.Value, V: _p3.IOErrorType},
	{N: "NotFound", T: _p0.Value, V: _p3.NotFoundErrorType},
	{N: "Parse", T: _p0.Value, V: _p3.ParseErrorType},
	{N: "Timeout", T: _p0.Value, V: _p3.TimeoutErrorType},
}
