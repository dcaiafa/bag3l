package buf

import _p0 "github.com/dcaiafa/bag3l/internal/export"
import _p1 "github.com/dcaiafa/bag3l/internal/stub"
import _p2 "github.com/dcaiafa/bag3l/internal/vm"

func _Buffer(vm *_p2.VM, args []_p2.Value, nret int) ([]_p2.Value, error) {
	var err error
	_ = err
	if len(args) == 0 {
		var _a0 _p2.String = _p2.NewString("")
		{
			_ta0 := (_a0).String()
			_r0, err := Buffer0(vm, _ta0)
			if err != nil {
				return nil, err
			}
			return []_p2.Value{_r0}, nil
		}
	}
	switch _a0 := args[0].(type) {
	case _p2.String:
		if len(args) > 1 {
			return nil, _p1.ErrTooManyArgs
		}
		{
			_ta0 := (_a0).String()
			_r0, err := Buffer0(vm, _ta0)
			if err != nil {
				return nil, err
			}
			return []_p2.Value{_r0}, nil
		}
	default:
		return nil, _p1.InvalidArg(args, 0)
	}
}
func _cap(vm *_p2.VM, args []_p2.Value, nret int) ([]_p2.Value, error) {
	var err error
	_ = err
	if len(args) < 1 {
		return nil, _p1.ErrInsufficientArgs
	}
	switch _a0 := args[0].(type) {
	case *Buffer:
		if len(args) > 1 {
			return nil, _p1.ErrTooManyArgs
		}
		{
			_ta0 := _a0
			_r0, err := cap0(vm, _ta0)
			if err != nil {
				return nil, err
			}
			return []_p2.Value{_p2.NewInt(_r0)}, nil
		}
	default:
		return nil, _p1.InvalidArg(args, 0)
	}
}
func _len(vm *_p2.VM, args []_p2.Value, nret int) ([]_p2.Value, error) {
	var err error
	_ = err
	if len(args) < 1 {
		return nil, _p1.ErrInsufficientArgs
	}
	switch _a0 := args[0].(type) {
	case *Buffer:
		if len(args) > 1 {
			return nil, _p1.ErrTooManyArgs
		}
		{
			_ta0 := _a0
			_r0, err := len0(vm, _ta0)
			if err != nil {
				return nil, err
			}
			return []_p2.Value{_p2.NewInt(_r0)}, nil
		}
	default:
		return nil, _p1.InvalidArg(args, 0)
	}
}
func _new(vm *_p2.VM, args []_p2.Value, nret int) ([]_p2.Value, error) {
	var err error
	_ = err
	if len(args) == 0 {
		var _a0 _p2.String = _p2.NewString("")
		{
			_ta0 := (_a0).String()
			_r0, err := new0(vm, _ta0)
			if err != nil {
				return nil, err
			}
			return []_p2.Value{_r0}, nil
		}
	}
	switch _a0 := args[0].(type) {
	case _p2.String:
		if len(args) > 1 {
			return nil, _p1.ErrTooManyArgs
		}
		{
			_ta0 := (_a0).String()
			_r0, err := new0(vm, _ta0)
			if err != nil {
				return nil, err
			}
			return []_p2.Value{_r0}, nil
		}
	default:
		return nil, _p1.InvalidArg(args, 0)
	}
}
func _read(vm *_p2.VM, args []_p2.Value, nret int) ([]_p2.Value, error) {
	var err error
	_ = err
	if len(args) < 1 {
		return nil, _p1.ErrInsufficientArgs
	}
	switch _a0 := args[0].(type) {
	case nil, _p2.Reader, _p2.Readable:
		if len(args) == 1 {
			var _a1 _p2.Int = _p2.NewInt(-1)
			{
				var _ta0 _p2.Reader
				if _a0 != nil {
					_ta0 = _p1.MustMakeReader(vm, _a0)
				}
				_ta1 := (_a1).Int64()
				_r0, err := read0(vm, _ta0, _ta1)
				if err != nil {
					return nil, err
				}
				return []_p2.Value{_p2.NewString(_r0)}, nil
			}
		}
		switch _a1 := args[1].(type) {
		case _p2.Int:
			if len(args) > 2 {
				return nil, _p1.ErrTooManyArgs
			}
			{
				var _ta0 _p2.Reader
				if _a0 != nil {
					_ta0 = _p1.MustMakeReader(vm, _a0)
				}
				_ta1 := (_a1).Int64()
				_r0, err := read0(vm, _ta0, _ta1)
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
func _read_byte(vm *_p2.VM, args []_p2.Value, nret int) ([]_p2.Value, error) {
	var err error
	_ = err
	if len(args) < 1 {
		return nil, _p1.ErrInsufficientArgs
	}
	switch _a0 := args[0].(type) {
	case *Buffer:
		if len(args) > 1 {
			return nil, _p1.ErrTooManyArgs
		}
		{
			_ta0 := _a0
			_r0, err := read_byte0(vm, _ta0)
			if err != nil {
				return nil, err
			}
			return []_p2.Value{_r0}, nil
		}
	default:
		return nil, _p1.InvalidArg(args, 0)
	}
}
func _read_from(vm *_p2.VM, args []_p2.Value, nret int) ([]_p2.Value, error) {
	var err error
	_ = err
	if len(args) < 2 {
		return nil, _p1.ErrInsufficientArgs
	}
	switch _a0 := args[0].(type) {
	case *Buffer:
		switch _a1 := args[1].(type) {
		case nil, _p2.Reader, _p2.Readable:
			if len(args) > 2 {
				return nil, _p1.ErrTooManyArgs
			}
			{
				_ta0 := _a0
				var _ta1 _p2.Reader
				if _a1 != nil {
					_ta1 = _p1.MustMakeReader(vm, _a1)
				}
				err := read_from0(vm, _ta0, _ta1)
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
func _read_rune(vm *_p2.VM, args []_p2.Value, nret int) ([]_p2.Value, error) {
	var err error
	_ = err
	if len(args) < 1 {
		return nil, _p1.ErrInsufficientArgs
	}
	switch _a0 := args[0].(type) {
	case *Buffer:
		if len(args) > 1 {
			return nil, _p1.ErrTooManyArgs
		}
		{
			_ta0 := _a0
			_r0, _r1, err := read_rune0(vm, _ta0)
			if err != nil {
				return nil, err
			}
			return []_p2.Value{_r0, _r1}, nil
		}
	default:
		return nil, _p1.InvalidArg(args, 0)
	}
}
func _unread_byte(vm *_p2.VM, args []_p2.Value, nret int) ([]_p2.Value, error) {
	var err error
	_ = err
	if len(args) < 1 {
		return nil, _p1.ErrInsufficientArgs
	}
	switch _a0 := args[0].(type) {
	case *Buffer:
		if len(args) > 1 {
			return nil, _p1.ErrTooManyArgs
		}
		{
			_ta0 := _a0
			err := unread_byte0(vm, _ta0)
			if err != nil {
				return nil, err
			}
			return []_p2.Value{}, nil
		}
	default:
		return nil, _p1.InvalidArg(args, 0)
	}
}

var BufferType = _p2.NewType("buf.Buffer")

func init() {
	BufferType.SetConstructor(_Buffer)
}

var Exports = _p0.Exports{
	{N: "cap", T: _p0.Func, F: _cap},
	{N: "len", T: _p0.Func, F: _len},
	{N: "new", T: _p0.Func, F: _new},
	{N: "read", T: _p0.Func, F: _read},
	{N: "read_byte", T: _p0.Func, F: _read_byte},
	{N: "read_from", T: _p0.Func, F: _read_from},
	{N: "read_rune", T: _p0.Func, F: _read_rune},
	{N: "unread_byte", T: _p0.Func, F: _unread_byte},
	{N: "Buffer", T: _p0.Value, V: BufferType},
}
