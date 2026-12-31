package stubtest

import _p0 "github.com/dcaiafa/bag3l/internal/export"
import _p1 "github.com/dcaiafa/bag3l/internal/stub"
import _p2 "github.com/dcaiafa/bag3l/internal/vm"

func _Token(vm *_p2.VM, args []_p2.Value, nret int) ([]_p2.Value, error) {
	var err error
	_ = err
	if len(args) == 0 {
		{
			_r0, err := Token0(vm)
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
			_r0, err := Token1(vm, _ta0)
			if err != nil {
				return nil, err
			}
			return []_p2.Value{_r0}, nil
		}
	default:
		return nil, _p1.InvalidArg(args, 0)
	}
}
func _callables(vm *_p2.VM, args []_p2.Value, nret int) ([]_p2.Value, error) {
	var err error
	_ = err
	var _a0 []_p2.Value = args[0:]
	{
		_ta0 := make([]_p2.Value, len(_a0))
		for i := range _a0 {
			if !_p2.IsCallable(_a0[i]) {
				return nil, _p1.InvalidArg(args, 0)
			}
			_ta0[i] = _a0[i]
		}
		_r0, err := callables0(vm, _ta0)
		if err != nil {
			return nil, err
		}
		return []_p2.Value{_r0}, nil
	}
}
func _default_reader(vm *_p2.VM, args []_p2.Value, nret int) ([]_p2.Value, error) {
	var err error
	_ = err
	if len(args) == 0 {
		var _a0 _p2.Value = nil
		{
			_ta0, err := _p2.MakeReader(vm, _a0)
			if err != nil {
				return nil, err
			}
			_r0, err := default_reader0(vm, _ta0)
			if err != nil {
				return nil, err
			}
			return []_p2.Value{_r0}, nil
		}
	}
	_a0 := args[0]
	switch {
	case _p2.IsReadable(_a0):
		if len(args) > 1 {
			return nil, _p1.ErrTooManyArgs
		}
		{
			_ta0, err := _p2.MakeReader(vm, _a0)
			if err != nil {
				return nil, err
			}
			_r0, err := default_reader0(vm, _ta0)
			if err != nil {
				return nil, err
			}
			return []_p2.Value{_r0}, nil
		}
	default:
		return nil, _p1.InvalidArg(args, 0)
	}
}
func _echo_callable(vm *_p2.VM, args []_p2.Value, nret int) ([]_p2.Value, error) {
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
			_r0, err := echo_callable0(vm, _ta0)
			if err != nil {
				return nil, err
			}
			return []_p2.Value{_r0}, nil
		}
	default:
		return nil, _p1.InvalidArg(args, 0)
	}
}
func _echo_iter(vm *_p2.VM, args []_p2.Value, nret int) ([]_p2.Value, error) {
	var err error
	_ = err
	if len(args) < 1 {
		return nil, _p1.ErrInsufficientArgs
	}
	_a0 := args[0]
	switch {
	case _p2.IsIterable(_a0):
		if len(args) > 1 {
			return nil, _p1.ErrTooManyArgs
		}
		{
			_ta0, err := _p2.MakeIterator(vm, _a0)
			if err != nil {
				return nil, err
			}
			_r0, err := echo_iter0(vm, _ta0)
			if err != nil {
				return nil, err
			}
			return []_p2.Value{_r0}, nil
		}
	default:
		return nil, _p1.InvalidArg(args, 0)
	}
}
func _echo_reader(vm *_p2.VM, args []_p2.Value, nret int) ([]_p2.Value, error) {
	var err error
	_ = err
	if len(args) < 1 {
		return nil, _p1.ErrInsufficientArgs
	}
	_a0 := args[0]
	switch {
	case _p2.IsReadable(_a0):
		if len(args) > 1 {
			return nil, _p1.ErrTooManyArgs
		}
		{
			_ta0, err := _p2.MakeReader(vm, _a0)
			if err != nil {
				return nil, err
			}
			_r0, err := echo_reader0(vm, _ta0)
			if err != nil {
				return nil, err
			}
			return []_p2.Value{_r0}, nil
		}
	default:
		return nil, _p1.InvalidArg(args, 0)
	}
}
func _echo_writer(vm *_p2.VM, args []_p2.Value, nret int) ([]_p2.Value, error) {
	var err error
	_ = err
	if len(args) < 1 {
		return nil, _p1.ErrInsufficientArgs
	}
	_a0 := args[0]
	switch {
	case _p2.IsWritable(_a0):
		if len(args) > 1 {
			return nil, _p1.ErrTooManyArgs
		}
		{
			_ta0, err := _p2.MakeWriter(vm, _a0)
			if err != nil {
				return nil, err
			}
			_r0, err := echo_writer0(vm, _ta0)
			if err != nil {
				return nil, err
			}
			return []_p2.Value{_r0}, nil
		}
	default:
		return nil, _p1.InvalidArg(args, 0)
	}
}
func _either(vm *_p2.VM, args []_p2.Value, nret int) ([]_p2.Value, error) {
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
			_r0, err := either1(vm, _ta0)
			if err != nil {
				return nil, err
			}
			return []_p2.Value{_p2.NewString(_r0)}, nil
		}
	case _a0 != nil:
		if len(args) > 1 {
			return nil, _p1.ErrTooManyArgs
		}
		{
			_ta0 := _a0
			_r0, err := either0(vm, _ta0)
			if err != nil {
				return nil, err
			}
			return []_p2.Value{_p2.NewString(_r0)}, nil
		}
	default:
		return nil, _p1.InvalidArg(args, 0)
	}
}
func _kind(vm *_p2.VM, args []_p2.Value, nret int) ([]_p2.Value, error) {
	var err error
	_ = err
	if len(args) < 1 {
		return nil, _p1.ErrInsufficientArgs
	}
	switch _a0 := args[0].(type) {
	case *Token:
		if len(args) > 1 {
			return nil, _p1.ErrTooManyArgs
		}
		{
			_ta0 := _a0
			_r0, err := kind5(vm, _ta0)
			if err != nil {
				return nil, err
			}
			return []_p2.Value{_p2.NewString(_r0)}, nil
		}
	default:
		switch {
		case _p2.IsCallable(_a0):
			if len(args) > 1 {
				return nil, _p1.ErrTooManyArgs
			}
			{
				_ta0 := _a0
				_r0, err := kind4(vm, _ta0)
				if err != nil {
					return nil, err
				}
				return []_p2.Value{_p2.NewString(_r0)}, nil
			}
		case _p2.IsWritable(_a0):
			if len(args) > 1 {
				return nil, _p1.ErrTooManyArgs
			}
			{
				_ta0, err := _p2.MakeWriter(vm, _a0)
				if err != nil {
					return nil, err
				}
				_r0, err := kind3(vm, _ta0)
				if err != nil {
					return nil, err
				}
				return []_p2.Value{_p2.NewString(_r0)}, nil
			}
		case _p2.IsIterable(_a0):
			if len(args) > 1 {
				return nil, _p1.ErrTooManyArgs
			}
			{
				_ta0, err := _p2.MakeIterator(vm, _a0)
				if err != nil {
					return nil, err
				}
				_r0, err := kind2(vm, _ta0)
				if err != nil {
					return nil, err
				}
				return []_p2.Value{_p2.NewString(_r0)}, nil
			}
		case _p2.IsReadable(_a0):
			if len(args) > 1 {
				return nil, _p1.ErrTooManyArgs
			}
			{
				_ta0, err := _p2.MakeReader(vm, _a0)
				if err != nil {
					return nil, err
				}
				_r0, err := kind1(vm, _ta0)
				if err != nil {
					return nil, err
				}
				return []_p2.Value{_p2.NewString(_r0)}, nil
			}
		default:
			if len(args) > 1 {
				return nil, _p1.ErrTooManyArgs
			}
			{
				var _ta0 _p2.Value
				if _a0 != nil {
					_ta0 = _a0
				}
				_r0, err := kind0(vm, _ta0)
				if err != nil {
					return nil, err
				}
				return []_p2.Value{_p2.NewString(_r0)}, nil
			}
		}
	}
}
func _maybe_reader(vm *_p2.VM, args []_p2.Value, nret int) ([]_p2.Value, error) {
	var err error
	_ = err
	if len(args) < 1 {
		return nil, _p1.ErrInsufficientArgs
	}
	_a0 := args[0]
	switch {
	case _a0 == nil || _p2.IsReadable(_a0):
		if len(args) > 1 {
			return nil, _p1.ErrTooManyArgs
		}
		{
			var _ta0 _p2.Reader
			if _a0 != nil {
				_ta0, err = _p2.MakeReader(vm, _a0)
				if err != nil {
					return nil, err
				}
			}
			_r0, err := maybe_reader0(vm, _ta0)
			if err != nil {
				return nil, err
			}
			return []_p2.Value{_r0}, nil
		}
	default:
		return nil, _p1.InvalidArg(args, 0)
	}
}
func _pair(vm *_p2.VM, args []_p2.Value, nret int) ([]_p2.Value, error) {
	var err error
	_ = err
	if len(args) < 2 {
		return nil, _p1.ErrInsufficientArgs
	}
	_a0 := args[0]
	switch {
	case _p2.IsIterable(_a0):
		_a1 := args[1]
		switch {
		case _p2.IsReadable(_a1):
			if len(args) > 2 {
				return nil, _p1.ErrTooManyArgs
			}
			{
				_ta0, err := _p2.MakeIterator(vm, _a0)
				if err != nil {
					return nil, err
				}
				_ta1, err := _p2.MakeReader(vm, _a1)
				if err != nil {
					return nil, err
				}
				_r0, err := pair0(vm, _ta0, _ta1)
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
func _rank(vm *_p2.VM, args []_p2.Value, nret int) ([]_p2.Value, error) {
	var err error
	_ = err
	if len(args) < 1 {
		return nil, _p1.ErrInsufficientArgs
	}
	switch _a0 := args[0].(type) {
	case *Token:
		if len(args) > 1 {
			return nil, _p1.ErrTooManyArgs
		}
		{
			_ta0 := _a0
			_r0, err := rank0(vm, _ta0)
			if err != nil {
				return nil, err
			}
			return []_p2.Value{_p2.NewString(_r0)}, nil
		}
	default:
		switch {
		case _p2.IsIterable(_a0):
			if len(args) > 1 {
				return nil, _p1.ErrTooManyArgs
			}
			{
				_ta0, err := _p2.MakeIterator(vm, _a0)
				if err != nil {
					return nil, err
				}
				_r0, err := rank1(vm, _ta0)
				if err != nil {
					return nil, err
				}
				return []_p2.Value{_p2.NewString(_r0)}, nil
			}
		default:
			var _a1 []_p2.Value = args[1:]
			{
				var _ta0 _p2.Value
				if _a0 != nil {
					_ta0 = _a0
				}
				_ta1 := _a1
				_r0, err := rank2(vm, _ta0, _ta1)
				if err != nil {
					return nil, err
				}
				return []_p2.Value{_p2.NewString(_r0)}, nil
			}
		}
	}
}
func _readers(vm *_p2.VM, args []_p2.Value, nret int) ([]_p2.Value, error) {
	var err error
	_ = err
	var _a0 []_p2.Value = args[0:]
	{
		_ta0 := make([]_p2.Reader, len(_a0))
		for i := range _a0 {
			if !_p2.IsReadable(_a0[i]) {
				return nil, _p1.InvalidArg(args, 0)
			}
			_ta0[i], err = _p2.MakeReader(vm, _a0[i])
			if err != nil {
				return nil, err
			}
		}
		_r0, err := readers0(vm, _ta0)
		if err != nil {
			return nil, err
		}
		return []_p2.Value{_r0}, nil
	}
}
func _refuse(vm *_p2.VM, args []_p2.Value, nret int) ([]_p2.Value, error) {
	var err error
	_ = err
	if len(args) < 1 {
		return nil, _p1.ErrInsufficientArgs
	}
	_a0 := args[0]
	switch {
	case _p2.IsIterable(_a0):
		if len(args) > 1 {
			return nil, _p1.ErrTooManyArgs
		}
		{
			_ta0, err := _p2.MakeIterator(vm, _a0)
			if err != nil {
				return nil, err
			}
			err = refuse0(vm, _ta0)
			if err != nil {
				return nil, err
			}
			return []_p2.Value{}, nil
		}
	default:
		return nil, _p1.InvalidArg(args, 0)
	}
}
func _repeat(vm *_p2.VM, args []_p2.Value, nret int) ([]_p2.Value, error) {
	var err error
	_ = err
	if len(args) < 1 {
		return nil, _p1.ErrInsufficientArgs
	}
	switch _a0 := args[0].(type) {
	case _p2.String:
		if len(args) > 1 {
			return nil, _p1.ErrTooManyArgs
		}
		{
			_ta0 := (_a0).String()
			_rs, err := repeat0(vm, nret, _ta0)
			if err != nil {
				return nil, err
			}
			return _rs, nil
		}
	default:
		return nil, _p1.InvalidArg(args, 0)
	}
}
func _shape(vm *_p2.VM, args []_p2.Value, nret int) ([]_p2.Value, error) {
	var err error
	_ = err
	if len(args) < 1 {
		return nil, _p1.ErrInsufficientArgs
	}
	switch _a0 := args[0].(type) {
	case _p2.Int:
		if len(args) > 1 {
			return nil, _p1.ErrTooManyArgs
		}
		{
			_ta0 := (_a0).Int64()
			_r0, err := shape0(vm, _ta0)
			if err != nil {
				return nil, err
			}
			return []_p2.Value{_p2.NewInt(_r0)}, nil
		}
	case _p2.String:
		if len(args) > 1 {
			return nil, _p1.ErrTooManyArgs
		}
		{
			_ta0 := (_a0).String()
			_rs, err := shape1(vm, nret, _ta0)
			if err != nil {
				return nil, err
			}
			return _rs, nil
		}
	default:
		return nil, _p1.InvalidArg(args, 0)
	}
}
func _source(vm *_p2.VM, args []_p2.Value, nret int) ([]_p2.Value, error) {
	var err error
	_ = err
	if len(args) < 1 {
		return nil, _p1.ErrInsufficientArgs
	}
	_a0 := args[0]
	switch {
	case _p2.IsIterable(_a0):
		if len(args) > 1 {
			return nil, _p1.ErrTooManyArgs
		}
		{
			_ta0, err := _p2.MakeIterator(vm, _a0)
			if err != nil {
				return nil, err
			}
			_r0, err := source1(vm, _ta0)
			if err != nil {
				return nil, err
			}
			return []_p2.Value{_p2.NewString(_r0)}, nil
		}
	case _a0 == nil || _p2.IsReadable(_a0):
		if len(args) > 1 {
			return nil, _p1.ErrTooManyArgs
		}
		{
			var _ta0 _p2.Reader
			if _a0 != nil {
				_ta0, err = _p2.MakeReader(vm, _a0)
				if err != nil {
					return nil, err
				}
			}
			_r0, err := source0(vm, _ta0)
			if err != nil {
				return nil, err
			}
			return []_p2.Value{_p2.NewString(_r0)}, nil
		}
	default:
		return nil, _p1.InvalidArg(args, 0)
	}
}
func _three(vm *_p2.VM, args []_p2.Value, nret int) ([]_p2.Value, error) {
	var err error
	_ = err
	if len(args) > 0 {
		return nil, _p1.ErrTooManyArgs
	}
	{
		_rs, err := three0(vm, nret)
		if err != nil {
			return nil, err
		}
		return _rs, nil
	}
}
func _type(vm *_p2.VM, args []_p2.Value, nret int) ([]_p2.Value, error) {
	var err error
	_ = err
	if len(args) < 1 {
		return nil, _p1.ErrInsufficientArgs
	}
	switch _a0 := args[0].(type) {
	case nil, _p2.Value:
		if len(args) > 1 {
			return nil, _p1.ErrTooManyArgs
		}
		{
			var _ta0 _p2.Value
			if _a0 != nil {
				_ta0 = _a0
			}
			_r0, err := type0(vm, _ta0)
			if err != nil {
				return nil, err
			}
			return []_p2.Value{_r0}, nil
		}
	default:
		return nil, _p1.InvalidArg(args, 0)
	}
}
func _upper(vm *_p2.VM, args []_p2.Value, nret int) ([]_p2.Value, error) {
	var err error
	_ = err
	if len(args) < 1 {
		return nil, _p1.ErrInsufficientArgs
	}
	switch _a0 := args[0].(type) {
	case _p2.String:
		if len(args) > 1 {
			return nil, _p1.ErrTooManyArgs
		}
		{
			_ta0 := (_a0).String()
			_r0, err := upper0(vm, _ta0)
			if err != nil {
				return nil, err
			}
			return []_p2.Value{_p2.NewString(_r0)}, nil
		}
	default:
		return nil, _p1.InvalidArg(args, 0)
	}
}

var TokenType = _p2.NewType("stubtest.Token")

func init() {
	TokenType.SetConstructor(_Token)
}

var Exports = _p0.Exports{
	{N: "callables", T: _p0.Func, F: _callables},
	{N: "default_reader", T: _p0.Func, F: _default_reader},
	{N: "echo_callable", T: _p0.Func, F: _echo_callable},
	{N: "echo_iter", T: _p0.Func, F: _echo_iter},
	{N: "echo_reader", T: _p0.Func, F: _echo_reader},
	{N: "echo_writer", T: _p0.Func, F: _echo_writer},
	{N: "either", T: _p0.Func, F: _either},
	{N: "kind", T: _p0.Func, F: _kind},
	{N: "maybe_reader", T: _p0.Func, F: _maybe_reader},
	{N: "pair", T: _p0.Func, F: _pair},
	{N: "rank", T: _p0.Func, F: _rank},
	{N: "readers", T: _p0.Func, F: _readers},
	{N: "refuse", T: _p0.Func, F: _refuse},
	{N: "repeat", T: _p0.Func, F: _repeat},
	{N: "shape", T: _p0.Func, F: _shape},
	{N: "source", T: _p0.Func, F: _source},
	{N: "three", T: _p0.Func, F: _three},
	{N: "type", T: _p0.Func, F: _type},
	{N: "upper", T: _p0.Func, F: _upper},
	{N: "Token", T: _p0.Value, V: TokenType},
}
