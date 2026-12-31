package global

import _p0 "github.com/dcaiafa/bag3l/internal/export"
import _p1 "github.com/dcaiafa/bag3l/internal/stub"
import _p2 "github.com/dcaiafa/bag3l/internal/vm"
import _p3 "github.com/dcaiafa/bag3l/lib/accum"
import _p4 "github.com/dcaiafa/bag3l/lib/time"

type PrintTableOptions struct {
	Alignright bool
	Minwidth   int64
	Padding    int64
	Padchar    int64
}

func (m *PrintTableOptions) FromMap(v *_p2.Map) error {
	var err error
	_ = err
	v.ForEach(func(k, v _p2.Value) bool {
		n, ok := k.(_p2.String)
		if !ok {
			err = _p1.ErrMapKeyMustBeStr
			return false
		}
		switch n.String() {
		case "alignright":
			cv, ok := v.(_p2.Bool)
			if !ok {
				err = _p1.ErrInvalidFieldType
				return false
			}
			tv := (cv).Bool()
			m.Alignright = tv
		case "minwidth":
			cv, ok := v.(_p2.Int)
			if !ok {
				err = _p1.ErrInvalidFieldType
				return false
			}
			tv := (cv).Int64()
			m.Minwidth = tv
		case "padding":
			cv, ok := v.(_p2.Int)
			if !ok {
				err = _p1.ErrInvalidFieldType
				return false
			}
			tv := (cv).Int64()
			m.Padding = tv
		case "padchar":
			cv, ok := v.(_p2.Int)
			if !ok {
				err = _p1.ErrInvalidFieldType
				return false
			}
			tv := (cv).Int64()
			m.Padchar = tv
		default:
			err = _p1.StructDoesNotHaveField("PrintTableOptions", n.String())
			return false
		}
		return true
	})
	if err != nil {
		return err
	}
	return nil
}
func _Bool(vm *_p2.VM, args []_p2.Value, nret int) ([]_p2.Value, error) {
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
			_r0, err := Bool0(vm, _ta0)
			if err != nil {
				return nil, err
			}
			return []_p2.Value{_p2.NewBool(_r0)}, nil
		}
	default:
		return nil, _p1.InvalidArg(args, 0)
	}
}
func _Float(vm *_p2.VM, args []_p2.Value, nret int) ([]_p2.Value, error) {
	var err error
	_ = err
	if len(args) < 1 {
		return nil, _p1.ErrInsufficientArgs
	}
	switch _a0 := args[0].(type) {
	case _p2.Value:
		if len(args) > 1 {
			return nil, _p1.ErrTooManyArgs
		}
		{
			_ta0 := _a0
			_r0, err := Float0(vm, _ta0)
			if err != nil {
				return nil, err
			}
			return []_p2.Value{_p2.NewFloat(_r0)}, nil
		}
	default:
		return nil, _p1.InvalidArg(args, 0)
	}
}
func _Int(vm *_p2.VM, args []_p2.Value, nret int) ([]_p2.Value, error) {
	var err error
	_ = err
	if len(args) < 1 {
		return nil, _p1.ErrInsufficientArgs
	}
	switch _a0 := args[0].(type) {
	case _p2.Value:
		if len(args) > 1 {
			return nil, _p1.ErrTooManyArgs
		}
		{
			_ta0 := _a0
			_r0, err := Int0(vm, _ta0)
			if err != nil {
				return nil, err
			}
			return []_p2.Value{_p2.NewInt(_r0)}, nil
		}
	default:
		return nil, _p1.InvalidArg(args, 0)
	}
}
func _List(vm *_p2.VM, args []_p2.Value, nret int) ([]_p2.Value, error) {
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
			_r0, err := List0(vm, _ta0)
			if err != nil {
				return nil, err
			}
			return []_p2.Value{_r0}, nil
		}
	default:
		return nil, _p1.InvalidArg(args, 0)
	}
}
func _Map(vm *_p2.VM, args []_p2.Value, nret int) ([]_p2.Value, error) {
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
			_r0, err := Map0(vm, _ta0)
			if err != nil {
				return nil, err
			}
			return []_p2.Value{_r0}, nil
		}
	default:
		return nil, _p1.InvalidArg(args, 0)
	}
}
func _Regex(vm *_p2.VM, args []_p2.Value, nret int) ([]_p2.Value, error) {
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
			_r0, err := Regex0(vm, _ta0)
			if err != nil {
				return nil, err
			}
			return []_p2.Value{_r0}, nil
		}
	default:
		return nil, _p1.InvalidArg(args, 0)
	}
}
func _Str(vm *_p2.VM, args []_p2.Value, nret int) ([]_p2.Value, error) {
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
			_r0, err := Str0(vm, _ta0)
			if err != nil {
				return nil, err
			}
			return []_p2.Value{_p2.NewString(_r0)}, nil
		}
	default:
		return nil, _p1.InvalidArg(args, 0)
	}
}
func _Type(vm *_p2.VM, args []_p2.Value, nret int) ([]_p2.Value, error) {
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
				var _ta1 *_p2.Map
				if _a1 != nil {
					_ta1 = _a1.(*_p2.Map)
				}
				_r0, err := Type0(vm, _ta0, _ta1)
				if err != nil {
					return nil, err
				}
				return []_p2.Value{_r0}, nil
			}
		}
		switch _a1 := args[1].(type) {
		case nil, *_p2.Map:
			if len(args) > 2 {
				return nil, _p1.ErrTooManyArgs
			}
			{
				_ta0 := (_a0).String()
				var _ta1 *_p2.Map
				if _a1 != nil {
					_ta1 = _a1.(*_p2.Map)
				}
				_r0, err := Type0(vm, _ta0, _ta1)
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
func _args(vm *_p2.VM, args []_p2.Value, nret int) ([]_p2.Value, error) {
	var err error
	_ = err
	if len(args) > 0 {
		return nil, _p1.ErrTooManyArgs
	}
	{
		_r0, err := args0(vm)
		if err != nil {
			return nil, err
		}
		return []_p2.Value{_r0}, nil
	}
}
func _avg(vm *_p2.VM, args []_p2.Value, nret int) ([]_p2.Value, error) {
	var err error
	_ = err
	if len(args) < 1 {
		return nil, _p1.ErrInsufficientArgs
	}
	switch _a0 := args[0].(type) {
	case *_p3.Accum:
		if len(args) > 1 {
			return nil, _p1.ErrTooManyArgs
		}
		{
			_ta0 := _a0
			_r0, err := avg0(vm, _ta0)
			if err != nil {
				return nil, err
			}
			return []_p2.Value{_r0}, nil
		}
	case _p2.Float:
		var _a1 []_p2.Value = args[1:]
		{
			_ta0 := (_a0).Float64()
			_ta1 := _a1
			_r0, err := avg3(vm, _ta0, _ta1)
			if err != nil {
				return nil, err
			}
			return []_p2.Value{_r0}, nil
		}
	case _p2.Int:
		var _a1 []_p2.Value = args[1:]
		{
			_ta0 := (_a0).Int64()
			_ta1 := _a1
			_r0, err := avg2(vm, _ta0, _ta1)
			if err != nil {
				return nil, err
			}
			return []_p2.Value{_r0}, nil
		}
	default:
		switch {
		case _a0 == nil || _p2.IsIterable(_a0):
			if len(args) > 1 {
				return nil, _p1.ErrTooManyArgs
			}
			{
				var _ta0 _p2.Iterator
				if _a0 != nil {
					_ta0, err = _p2.MakeIterator(vm, _a0)
					if err != nil {
						return nil, err
					}
				}
				_r0, err := avg1(vm, _ta0)
				if err != nil {
					return nil, err
				}
				return []_p2.Value{_r0}, nil
			}
		default:
			return nil, _p1.InvalidArg(args, 0)
		}
	}
}
func _batch(vm *_p2.VM, args []_p2.Value, nret int) ([]_p2.Value, error) {
	var err error
	_ = err
	if len(args) < 2 {
		return nil, _p1.ErrInsufficientArgs
	}
	_a0 := args[0]
	switch {
	case _p2.IsIterable(_a0):
		switch _a1 := args[1].(type) {
		case _p2.Int:
			if len(args) > 2 {
				return nil, _p1.ErrTooManyArgs
			}
			{
				_ta0, err := _p2.MakeIterator(vm, _a0)
				if err != nil {
					return nil, err
				}
				_ta1 := (_a1).Int64()
				_r0, err := batch0(vm, _ta0, _ta1)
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
func _close(vm *_p2.VM, args []_p2.Value, nret int) ([]_p2.Value, error) {
	var err error
	_ = err
	if len(args) < 1 {
		return nil, _p1.ErrInsufficientArgs
	}
	switch _a0 := args[0].(type) {
	case _p2.Value:
		if len(args) > 1 {
			return nil, _p1.ErrTooManyArgs
		}
		{
			_ta0 := _a0
			err := close0(vm, _ta0)
			if err != nil {
				return nil, err
			}
			return []_p2.Value{}, nil
		}
	default:
		return nil, _p1.InvalidArg(args, 0)
	}
}
func _collect(vm *_p2.VM, args []_p2.Value, nret int) ([]_p2.Value, error) {
	var err error
	_ = err
	if len(args) < 1 {
		return nil, _p1.ErrInsufficientArgs
	}
	switch _a0 := args[0].(type) {
	case *_p3.Accum:
		if len(args) > 1 {
			return nil, _p1.ErrTooManyArgs
		}
		{
			_ta0 := _a0
			_r0, err := collect0(vm, _ta0)
			if err != nil {
				return nil, err
			}
			return []_p2.Value{_r0}, nil
		}
	default:
		return nil, _p1.InvalidArg(args, 0)
	}
}
func _count(vm *_p2.VM, args []_p2.Value, nret int) ([]_p2.Value, error) {
	var err error
	_ = err
	if len(args) < 1 {
		return nil, _p1.ErrInsufficientArgs
	}
	switch _a0 := args[0].(type) {
	case *_p3.Accum:
		if len(args) > 1 {
			return nil, _p1.ErrTooManyArgs
		}
		{
			_ta0 := _a0
			_r0, err := count0(vm, _ta0)
			if err != nil {
				return nil, err
			}
			return []_p2.Value{_r0}, nil
		}
	default:
		switch {
		case _a0 == nil || _p2.IsIterable(_a0):
			if len(args) > 1 {
				return nil, _p1.ErrTooManyArgs
			}
			{
				var _ta0 _p2.Iterator
				if _a0 != nil {
					_ta0, err = _p2.MakeIterator(vm, _a0)
					if err != nil {
						return nil, err
					}
				}
				_r0, err := count1(vm, _ta0)
				if err != nil {
					return nil, err
				}
				return []_p2.Value{_p2.NewInt(_r0)}, nil
			}
		default:
			return nil, _p1.InvalidArg(args, 0)
		}
	}
}
func _deep_equal(vm *_p2.VM, args []_p2.Value, nret int) ([]_p2.Value, error) {
	var err error
	_ = err
	if len(args) < 2 {
		return nil, _p1.ErrInsufficientArgs
	}
	switch _a0 := args[0].(type) {
	case _p2.Value:
		switch _a1 := args[1].(type) {
		case _p2.Value:
			if len(args) > 2 {
				return nil, _p1.ErrTooManyArgs
			}
			{
				_ta0 := _a0
				_ta1 := _a1
				_r0, err := deep_equal0(vm, _ta0, _ta1)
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
func _discard(vm *_p2.VM, args []_p2.Value, nret int) ([]_p2.Value, error) {
	var err error
	_ = err
	if len(args) < 1 {
		return nil, _p1.ErrInsufficientArgs
	}
	switch _a0 := args[0].(type) {
	case _p2.Value:
		if len(args) > 1 {
			return nil, _p1.ErrTooManyArgs
		}
		{
			_ta0 := _a0
			err := discard0(vm, _ta0)
			if err != nil {
				return nil, err
			}
			return []_p2.Value{}, nil
		}
	default:
		return nil, _p1.InvalidArg(args, 0)
	}
}
func _do(vm *_p2.VM, args []_p2.Value, nret int) ([]_p2.Value, error) {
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
				err = do0(vm, _ta0, _ta1)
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
func _dont_close(vm *_p2.VM, args []_p2.Value, nret int) ([]_p2.Value, error) {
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
			_r0, err := dont_close0(vm, _ta0)
			if err != nil {
				return nil, err
			}
			return []_p2.Value{_r0}, nil
		}
	default:
		return nil, _p1.InvalidArg(args, 0)
	}
}
func _enumerate(vm *_p2.VM, args []_p2.Value, nret int) ([]_p2.Value, error) {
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
			_r0, err := enumerate0(vm, _ta0)
			if err != nil {
				return nil, err
			}
			return []_p2.Value{_r0}, nil
		}
	default:
		return nil, _p1.InvalidArg(args, 0)
	}
}
func _env(vm *_p2.VM, args []_p2.Value, nret int) ([]_p2.Value, error) {
	var err error
	_ = err
	if len(args) == 0 {
		var _a0 _p2.String = _p2.NewString("")
		{
			_ta0 := (_a0).String()
			_r0, err := env0(vm, _ta0)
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
			_r0, err := env0(vm, _ta0)
			if err != nil {
				return nil, err
			}
			return []_p2.Value{_r0}, nil
		}
	default:
		return nil, _p1.InvalidArg(args, 0)
	}
}
func _filter(vm *_p2.VM, args []_p2.Value, nret int) ([]_p2.Value, error) {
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
				_r0, err := filter0(vm, _ta0, _ta1)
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
func _first(vm *_p2.VM, args []_p2.Value, nret int) ([]_p2.Value, error) {
	var err error
	_ = err
	if len(args) < 1 {
		return nil, _p1.ErrInsufficientArgs
	}
	_a0 := args[0]
	switch {
	case _a0 == nil || _p2.IsIterable(_a0):
		if len(args) > 1 {
			return nil, _p1.ErrTooManyArgs
		}
		{
			var _ta0 _p2.Iterator
			if _a0 != nil {
				_ta0, err = _p2.MakeIterator(vm, _a0)
				if err != nil {
					return nil, err
				}
			}
			_rs, err := first0(vm, nret, _ta0)
			if err != nil {
				return nil, err
			}
			return _rs, nil
		}
	default:
		return nil, _p1.InvalidArg(args, 0)
	}
}
func _flatten(vm *_p2.VM, args []_p2.Value, nret int) ([]_p2.Value, error) {
	var err error
	_ = err
	if len(args) < 1 {
		return nil, _p1.ErrInsufficientArgs
	}
	_a0 := args[0]
	switch {
	case _a0 == nil || _p2.IsIterable(_a0):
		if len(args) > 1 {
			return nil, _p1.ErrTooManyArgs
		}
		{
			var _ta0 _p2.Iterator
			if _a0 != nil {
				_ta0, err = _p2.MakeIterator(vm, _a0)
				if err != nil {
					return nil, err
				}
			}
			_r0, err := flatten0(vm, _ta0)
			if err != nil {
				return nil, err
			}
			return []_p2.Value{_r0}, nil
		}
	default:
		return nil, _p1.InvalidArg(args, 0)
	}
}
func _has(vm *_p2.VM, args []_p2.Value, nret int) ([]_p2.Value, error) {
	var err error
	_ = err
	if len(args) < 2 {
		return nil, _p1.ErrInsufficientArgs
	}
	switch _a0 := args[0].(type) {
	case nil, _p2.Value:
		switch _a1 := args[1].(type) {
		case nil, _p2.Value:
			if len(args) > 2 {
				return nil, _p1.ErrTooManyArgs
			}
			{
				var _ta0 _p2.Value
				if _a0 != nil {
					_ta0 = _a0
				}
				var _ta1 _p2.Value
				if _a1 != nil {
					_ta1 = _a1
				}
				_r0, err := has0(vm, _ta0, _ta1)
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
func _hist(vm *_p2.VM, args []_p2.Value, nret int) ([]_p2.Value, error) {
	var err error
	_ = err
	if len(args) < 1 {
		return nil, _p1.ErrInsufficientArgs
	}
	switch _a0 := args[0].(type) {
	case *_p3.Accum:
		if len(args) > 1 {
			return nil, _p1.ErrTooManyArgs
		}
		{
			_ta0 := _a0
			_r0, err := hist0(vm, _ta0)
			if err != nil {
				return nil, err
			}
			return []_p2.Value{_r0}, nil
		}
	default:
		switch {
		case _a0 == nil || _p2.IsIterable(_a0):
			if len(args) > 1 {
				return nil, _p1.ErrTooManyArgs
			}
			{
				var _ta0 _p2.Iterator
				if _a0 != nil {
					_ta0, err = _p2.MakeIterator(vm, _a0)
					if err != nil {
						return nil, err
					}
				}
				_r0, err := hist1(vm, _ta0)
				if err != nil {
					return nil, err
				}
				return []_p2.Value{_r0}, nil
			}
		default:
			return nil, _p1.InvalidArg(args, 0)
		}
	}
}
func _in(vm *_p2.VM, args []_p2.Value, nret int) ([]_p2.Value, error) {
	var err error
	_ = err
	if len(args) < 1 {
		return nil, _p1.ErrInsufficientArgs
	}
	switch _a0 := args[0].(type) {
	case nil, _p2.Value:
		var _a1 []_p2.Value = args[1:]
		{
			var _ta0 _p2.Value
			if _a0 != nil {
				_ta0 = _a0
			}
			_ta1 := _a1
			_r0, err := in0(vm, _ta0, _ta1)
			if err != nil {
				return nil, err
			}
			return []_p2.Value{_p2.NewBool(_r0)}, nil
		}
	default:
		return nil, _p1.InvalidArg(args, 0)
	}
}
func _iterate(vm *_p2.VM, args []_p2.Value, nret int) ([]_p2.Value, error) {
	var err error
	_ = err
	if len(args) < 1 {
		return nil, _p1.ErrInsufficientArgs
	}
	_a0 := args[0]
	switch {
	case _a0 == nil || _p2.IsIterable(_a0):
		if len(args) > 1 {
			return nil, _p1.ErrTooManyArgs
		}
		{
			var _ta0 _p2.Iterator
			if _a0 != nil {
				_ta0, err = _p2.MakeIterator(vm, _a0)
				if err != nil {
					return nil, err
				}
			}
			_r0, err := iterate0(vm, _ta0)
			if err != nil {
				return nil, err
			}
			return []_p2.Value{_r0}, nil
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
	case nil, _p2.Value:
		if len(args) > 1 {
			return nil, _p1.ErrTooManyArgs
		}
		{
			var _ta0 _p2.Value
			if _a0 != nil {
				_ta0 = _a0
			}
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
func _log(vm *_p2.VM, args []_p2.Value, nret int) ([]_p2.Value, error) {
	var err error
	_ = err
	var _a0 []_p2.Value = args[0:]
	{
		_ta0 := _a0
		err := log0(vm, _ta0)
		if err != nil {
			return nil, err
		}
		return []_p2.Value{}, nil
	}
}
func _map(vm *_p2.VM, args []_p2.Value, nret int) ([]_p2.Value, error) {
	var err error
	_ = err
	if len(args) < 2 {
		return nil, _p1.ErrInsufficientArgs
	}
	_a0 := args[0]
	switch {
	case _a0 == nil || _p2.IsIterable(_a0):
		_a1 := args[1]
		switch {
		case _p2.IsCallable(_a1):
			if len(args) > 2 {
				return nil, _p1.ErrTooManyArgs
			}
			{
				var _ta0 _p2.Iterator
				if _a0 != nil {
					_ta0, err = _p2.MakeIterator(vm, _a0)
					if err != nil {
						return nil, err
					}
				}
				_ta1 := _a1
				_r0, err := map0(vm, _ta0, _ta1)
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
func _mapreduce(vm *_p2.VM, args []_p2.Value, nret int) ([]_p2.Value, error) {
	var err error
	_ = err
	if len(args) < 3 {
		return nil, _p1.ErrInsufficientArgs
	}
	_a0 := args[0]
	switch {
	case _a0 == nil || _p2.IsIterable(_a0):
		switch _a1 := args[1].(type) {
		case _p2.Value:
			switch _a2 := args[2].(type) {
			case _p2.Value:
				if len(args) == 3 {
					{
						var _ta0 _p2.Iterator
						if _a0 != nil {
							_ta0, err = _p2.MakeIterator(vm, _a0)
							if err != nil {
								return nil, err
							}
						}
						_ta1 := _a1
						_ta2 := _a2
						_r0, err := mapreduce0(vm, _ta0, _ta1, _ta2)
						if err != nil {
							return nil, err
						}
						return []_p2.Value{_r0}, nil
					}
				}
				switch _a3 := args[3].(type) {
				case _p2.Value:
					if len(args) > 4 {
						return nil, _p1.ErrTooManyArgs
					}
					{
						var _ta0 _p2.Iterator
						if _a0 != nil {
							_ta0, err = _p2.MakeIterator(vm, _a0)
							if err != nil {
								return nil, err
							}
						}
						_ta1 := _a1
						_ta2 := _a2
						_ta3 := _a3
						_r0, err := mapreduce1(vm, _ta0, _ta1, _ta2, _ta3)
						if err != nil {
							return nil, err
						}
						return []_p2.Value{_r0}, nil
					}
				default:
					return nil, _p1.InvalidArg(args, 3)
				}
			default:
				return nil, _p1.InvalidArg(args, 2)
			}
		default:
			return nil, _p1.InvalidArg(args, 1)
		}
	default:
		return nil, _p1.InvalidArg(args, 0)
	}
}
func _max(vm *_p2.VM, args []_p2.Value, nret int) ([]_p2.Value, error) {
	var err error
	_ = err
	if len(args) < 1 {
		return nil, _p1.ErrInsufficientArgs
	}
	switch _a0 := args[0].(type) {
	case *_p3.Accum:
		if len(args) > 1 {
			return nil, _p1.ErrTooManyArgs
		}
		{
			_ta0 := _a0
			_r0, err := max0(vm, _ta0)
			if err != nil {
				return nil, err
			}
			return []_p2.Value{_r0}, nil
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
				_r0, err := max1(vm, _ta0)
				if err != nil {
					return nil, err
				}
				return []_p2.Value{_r0}, nil
			}
		default:
			var _a1 []_p2.Value = args[1:]
			{
				var _ta0 _p2.Value
				if _a0 != nil {
					_ta0 = _a0
				}
				_ta1 := _a1
				_r0, err := max2(vm, _ta0, _ta1)
				if err != nil {
					return nil, err
				}
				return []_p2.Value{_r0}, nil
			}
		}
	}
}
func _min(vm *_p2.VM, args []_p2.Value, nret int) ([]_p2.Value, error) {
	var err error
	_ = err
	if len(args) < 1 {
		return nil, _p1.ErrInsufficientArgs
	}
	switch _a0 := args[0].(type) {
	case *_p3.Accum:
		if len(args) > 1 {
			return nil, _p1.ErrTooManyArgs
		}
		{
			_ta0 := _a0
			_r0, err := min0(vm, _ta0)
			if err != nil {
				return nil, err
			}
			return []_p2.Value{_r0}, nil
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
				_r0, err := min1(vm, _ta0)
				if err != nil {
					return nil, err
				}
				return []_p2.Value{_r0}, nil
			}
		default:
			var _a1 []_p2.Value = args[1:]
			{
				var _ta0 _p2.Value
				if _a0 != nil {
					_ta0 = _a0
				}
				_ta1 := _a1
				_r0, err := min2(vm, _ta0, _ta1)
				if err != nil {
					return nil, err
				}
				return []_p2.Value{_r0}, nil
			}
		}
	}
}
func _mod(vm *_p2.VM, args []_p2.Value, nret int) ([]_p2.Value, error) {
	var err error
	_ = err
	if len(args) < 2 {
		return nil, _p1.ErrInsufficientArgs
	}
	switch _a0 := args[0].(type) {
	case nil, _p2.Value:
		switch _a1 := args[1].(type) {
		case nil, _p2.Value:
			if len(args) > 2 {
				return nil, _p1.ErrTooManyArgs
			}
			{
				var _ta0 _p2.Value
				if _a0 != nil {
					_ta0 = _a0
				}
				var _ta1 _p2.Value
				if _a1 != nil {
					_ta1 = _a1
				}
				_r0, err := mod0(vm, _ta0, _ta1)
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
func _narg(vm *_p2.VM, args []_p2.Value, nret int) ([]_p2.Value, error) {
	var err error
	_ = err
	if len(args) > 0 {
		return nil, _p1.ErrTooManyArgs
	}
	{
		_r0, err := narg0(vm)
		if err != nil {
			return nil, err
		}
		return []_p2.Value{_p2.NewInt(_r0)}, nil
	}
}
func _next(vm *_p2.VM, args []_p2.Value, nret int) ([]_p2.Value, error) {
	var err error
	_ = err
	if len(args) < 1 {
		return nil, _p1.ErrInsufficientArgs
	}
	switch _a0 := args[0].(type) {
	case _p2.Iterator:
		if len(args) > 1 {
			return nil, _p1.ErrTooManyArgs
		}
		{
			_ta0 := _a0
			_rs, err := next0(vm, nret, _ta0)
			if err != nil {
				return nil, err
			}
			return _rs, nil
		}
	default:
		return nil, _p1.InvalidArg(args, 0)
	}
}
func _print(vm *_p2.VM, args []_p2.Value, nret int) ([]_p2.Value, error) {
	var err error
	_ = err
	var _a0 []_p2.Value = args[0:]
	{
		_ta0 := _a0
		err := print0(vm, _ta0)
		if err != nil {
			return nil, err
		}
		return []_p2.Value{}, nil
	}
}
func _print_iter(vm *_p2.VM, args []_p2.Value, nret int) ([]_p2.Value, error) {
	var err error
	_ = err
	if len(args) < 1 {
		return nil, _p1.ErrInsufficientArgs
	}
	_a0 := args[0]
	switch {
	case _a0 == nil || _p2.IsIterable(_a0):
		if len(args) > 1 {
			return nil, _p1.ErrTooManyArgs
		}
		{
			var _ta0 _p2.Iterator
			if _a0 != nil {
				_ta0, err = _p2.MakeIterator(vm, _a0)
				if err != nil {
					return nil, err
				}
			}
			err := print_iter0(vm, _ta0)
			if err != nil {
				return nil, err
			}
			return []_p2.Value{}, nil
		}
	default:
		return nil, _p1.InvalidArg(args, 0)
	}
}
func _print_table(vm *_p2.VM, args []_p2.Value, nret int) ([]_p2.Value, error) {
	var err error
	_ = err
	if len(args) < 1 {
		return nil, _p1.ErrInsufficientArgs
	}
	_a0 := args[0]
	switch {
	case _p2.IsIterable(_a0):
		if len(args) == 1 {
			var _a1 *_p2.Map = nil
			{
				_ta0, err := _p2.MakeIterator(vm, _a0)
				if err != nil {
					return nil, err
				}
				var _ta1 *PrintTableOptions
				if _a1 != nil {
					_ta1 = new(PrintTableOptions)
					err = _ta1.FromMap(_a1)
					if err != nil {
						return nil, _p1.InvalidArgErr(args, 1, err)
					}
				}
				err = print_table0(vm, _ta0, _ta1)
				if err != nil {
					return nil, err
				}
				return []_p2.Value{}, nil
			}
		}
		switch _a1 := args[1].(type) {
		case *_p2.Map:
			if len(args) > 2 {
				return nil, _p1.ErrTooManyArgs
			}
			{
				_ta0, err := _p2.MakeIterator(vm, _a0)
				if err != nil {
					return nil, err
				}
				var _ta1 *PrintTableOptions
				if _a1 != nil {
					_ta1 = new(PrintTableOptions)
					err = _ta1.FromMap(_a1)
					if err != nil {
						return nil, _p1.InvalidArgErr(args, 2, err)
					}
				}
				err = print_table0(vm, _ta0, _ta1)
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
func _probe(vm *_p2.VM, args []_p2.Value, nret int) ([]_p2.Value, error) {
	var err error
	_ = err
	if len(args) < 1 {
		return nil, _p1.ErrInsufficientArgs
	}
	switch _a0 := args[0].(type) {
	case nil, _p2.Value:
		var _a1 []_p2.Value = args[1:]
		{
			var _ta0 _p2.Value
			if _a0 != nil {
				_ta0 = _a0
			}
			_ta1 := _a1
			_r0, err := probe0(vm, _ta0, _ta1)
			if err != nil {
				return nil, err
			}
			return []_p2.Value{_r0}, nil
		}
	default:
		return nil, _p1.InvalidArg(args, 0)
	}
}
func _probe_iter(vm *_p2.VM, args []_p2.Value, nret int) ([]_p2.Value, error) {
	var err error
	_ = err
	if len(args) < 1 {
		return nil, _p1.ErrInsufficientArgs
	}
	_a0 := args[0]
	switch {
	case _a0 == nil || _p2.IsIterable(_a0):
		var _a1 []_p2.Value = args[1:]
		{
			var _ta0 _p2.Iterator
			if _a0 != nil {
				_ta0, err = _p2.MakeIterator(vm, _a0)
				if err != nil {
					return nil, err
				}
			}
			_ta1 := _a1
			_r0, err := probe_iter0(vm, _ta0, _ta1)
			if err != nil {
				return nil, err
			}
			return []_p2.Value{_r0}, nil
		}
	default:
		return nil, _p1.InvalidArg(args, 0)
	}
}
func _range(vm *_p2.VM, args []_p2.Value, nret int) ([]_p2.Value, error) {
	var err error
	_ = err
	if len(args) < 1 {
		return nil, _p1.ErrInsufficientArgs
	}
	switch _a0 := args[0].(type) {
	case _p2.Int:
		if len(args) == 1 {
			{
				_ta0 := (_a0).Int64()
				_r0, err := range0(vm, _ta0)
				if err != nil {
					return nil, err
				}
				return []_p2.Value{_r0}, nil
			}
		}
		switch _a1 := args[1].(type) {
		case _p2.Int:
			if len(args) == 2 {
				{
					_ta0 := (_a0).Int64()
					_ta1 := (_a1).Int64()
					_r0, err := range1(vm, _ta0, _ta1)
					if err != nil {
						return nil, err
					}
					return []_p2.Value{_r0}, nil
				}
			}
			switch _a2 := args[2].(type) {
			case _p2.Int:
				if len(args) > 3 {
					return nil, _p1.ErrTooManyArgs
				}
				{
					_ta0 := (_a0).Int64()
					_ta1 := (_a1).Int64()
					_ta2 := (_a2).Int64()
					_r0, err := range2(vm, _ta0, _ta1, _ta2)
					if err != nil {
						return nil, err
					}
					return []_p2.Value{_r0}, nil
				}
			default:
				return nil, _p1.InvalidArg(args, 2)
			}
		default:
			return nil, _p1.InvalidArg(args, 1)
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
	_a0 := args[0]
	switch {
	case _a0 == nil || _p2.IsReadable(_a0):
		if len(args) == 1 {
			var _a1 _p2.Int = _p2.NewInt(-1)
			{
				var _ta0 _p2.Reader
				if _a0 != nil {
					_ta0, err = _p2.MakeReader(vm, _a0)
					if err != nil {
						return nil, err
					}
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
					_ta0, err = _p2.MakeReader(vm, _a0)
					if err != nil {
						return nil, err
					}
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
func _reduce(vm *_p2.VM, args []_p2.Value, nret int) ([]_p2.Value, error) {
	var err error
	_ = err
	if len(args) < 2 {
		return nil, _p1.ErrInsufficientArgs
	}
	_a0 := args[0]
	switch {
	case _a0 == nil || _p2.IsIterable(_a0):
		_a1 := args[1]
		switch {
		case _p2.IsCallable(_a1):
			if len(args) > 2 {
				return nil, _p1.ErrTooManyArgs
			}
			{
				var _ta0 _p2.Iterator
				if _a0 != nil {
					_ta0, err = _p2.MakeIterator(vm, _a0)
					if err != nil {
						return nil, err
					}
				}
				_ta1 := _a1
				_r0, err := reduce0(vm, _ta0, _ta1)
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
func _sha1(vm *_p2.VM, args []_p2.Value, nret int) ([]_p2.Value, error) {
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
			_r0, err := sha10(vm, _ta0)
			if err != nil {
				return nil, err
			}
			return []_p2.Value{_p2.NewString(_r0)}, nil
		}
	default:
		return nil, _p1.InvalidArg(args, 0)
	}
}
func _shuffle(vm *_p2.VM, args []_p2.Value, nret int) ([]_p2.Value, error) {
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
			_r0, err := shuffle0(vm, _ta0)
			if err != nil {
				return nil, err
			}
			return []_p2.Value{_r0}, nil
		}
	default:
		return nil, _p1.InvalidArg(args, 0)
	}
}
func _skip(vm *_p2.VM, args []_p2.Value, nret int) ([]_p2.Value, error) {
	var err error
	_ = err
	if len(args) < 2 {
		return nil, _p1.ErrInsufficientArgs
	}
	_a0 := args[0]
	switch {
	case _a0 == nil || _p2.IsIterable(_a0):
		switch _a1 := args[1].(type) {
		case _p2.Int:
			if len(args) > 2 {
				return nil, _p1.ErrTooManyArgs
			}
			{
				var _ta0 _p2.Iterator
				if _a0 != nil {
					_ta0, err = _p2.MakeIterator(vm, _a0)
					if err != nil {
						return nil, err
					}
				}
				_ta1 := (_a1).Int64()
				_r0, err := skip0(vm, _ta0, _ta1)
				if err != nil {
					return nil, err
				}
				return []_p2.Value{_r0}, nil
			}
		default:
			return nil, _p1.InvalidArg(args, 1)
		}
	case _p2.IsReadable(_a0):
		switch _a1 := args[1].(type) {
		case _p2.Int:
			if len(args) > 2 {
				return nil, _p1.ErrTooManyArgs
			}
			{
				_ta0, err := _p2.MakeReader(vm, _a0)
				if err != nil {
					return nil, err
				}
				_ta1 := (_a1).Int64()
				_r0, err := skip1(vm, _ta0, _ta1)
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
func _skip_until(vm *_p2.VM, args []_p2.Value, nret int) ([]_p2.Value, error) {
	var err error
	_ = err
	if len(args) < 2 {
		return nil, _p1.ErrInsufficientArgs
	}
	_a0 := args[0]
	switch {
	case _a0 == nil || _p2.IsIterable(_a0):
		_a1 := args[1]
		switch {
		case _p2.IsCallable(_a1):
			if len(args) > 2 {
				return nil, _p1.ErrTooManyArgs
			}
			{
				var _ta0 _p2.Iterator
				if _a0 != nil {
					_ta0, err = _p2.MakeIterator(vm, _a0)
					if err != nil {
						return nil, err
					}
				}
				_ta1 := _a1
				_r0, err := skip_until0(vm, _ta0, _ta1)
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
func _skip_while(vm *_p2.VM, args []_p2.Value, nret int) ([]_p2.Value, error) {
	var err error
	_ = err
	if len(args) < 2 {
		return nil, _p1.ErrInsufficientArgs
	}
	_a0 := args[0]
	switch {
	case _a0 == nil || _p2.IsIterable(_a0):
		_a1 := args[1]
		switch {
		case _p2.IsCallable(_a1):
			if len(args) > 2 {
				return nil, _p1.ErrTooManyArgs
			}
			{
				var _ta0 _p2.Iterator
				if _a0 != nil {
					_ta0, err = _p2.MakeIterator(vm, _a0)
					if err != nil {
						return nil, err
					}
				}
				_ta1 := _a1
				_r0, err := skip_while0(vm, _ta0, _ta1)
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
func _sleep(vm *_p2.VM, args []_p2.Value, nret int) ([]_p2.Value, error) {
	var err error
	_ = err
	if len(args) < 1 {
		return nil, _p1.ErrInsufficientArgs
	}
	switch _a0 := args[0].(type) {
	case _p4.Duration:
		if len(args) > 1 {
			return nil, _p1.ErrTooManyArgs
		}
		{
			_ta0 := _a0
			err := sleep0(vm, _ta0)
			if err != nil {
				return nil, err
			}
			return []_p2.Value{}, nil
		}
	case _p2.Int:
		if len(args) > 1 {
			return nil, _p1.ErrTooManyArgs
		}
		{
			_ta0 := (_a0).Int64()
			err := sleep1(vm, _ta0)
			if err != nil {
				return nil, err
			}
			return []_p2.Value{}, nil
		}
	default:
		return nil, _p1.InvalidArg(args, 0)
	}
}
func _sort(vm *_p2.VM, args []_p2.Value, nret int) ([]_p2.Value, error) {
	var err error
	_ = err
	if len(args) < 1 {
		return nil, _p1.ErrInsufficientArgs
	}
	switch _a0 := args[0].(type) {
	case nil, _p2.Value:
		var _a1 []_p2.Value = args[1:]
		{
			var _ta0 _p2.Value
			if _a0 != nil {
				_ta0 = _a0
			}
			_ta1 := _a1
			_r0, err := sort0(vm, _ta0, _ta1)
			if err != nil {
				return nil, err
			}
			return []_p2.Value{_r0}, nil
		}
	default:
		return nil, _p1.InvalidArg(args, 0)
	}
}
func _stream(vm *_p2.VM, args []_p2.Value, nret int) ([]_p2.Value, error) {
	var err error
	_ = err
	if len(args) < 1 {
		return nil, _p1.ErrInsufficientArgs
	}
	_a0 := args[0]
	switch {
	case _a0 == nil || _p2.IsIterable(_a0):
		if len(args) > 1 {
			return nil, _p1.ErrTooManyArgs
		}
		{
			var _ta0 _p2.Iterator
			if _a0 != nil {
				_ta0, err = _p2.MakeIterator(vm, _a0)
				if err != nil {
					return nil, err
				}
			}
			_r0, err := stream0(vm, _ta0)
			if err != nil {
				return nil, err
			}
			return []_p2.Value{_r0}, nil
		}
	default:
		return nil, _p1.InvalidArg(args, 0)
	}
}
func _sum(vm *_p2.VM, args []_p2.Value, nret int) ([]_p2.Value, error) {
	var err error
	_ = err
	if len(args) < 1 {
		return nil, _p1.ErrInsufficientArgs
	}
	switch _a0 := args[0].(type) {
	case *_p3.Accum:
		if len(args) > 1 {
			return nil, _p1.ErrTooManyArgs
		}
		{
			_ta0 := _a0
			_r0, err := sum0(vm, _ta0)
			if err != nil {
				return nil, err
			}
			return []_p2.Value{_r0}, nil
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
				_r0, err := sum1(vm, _ta0)
				if err != nil {
					return nil, err
				}
				return []_p2.Value{_r0}, nil
			}
		default:
			var _a1 []_p2.Value = args[1:]
			{
				var _ta0 _p2.Value
				if _a0 != nil {
					_ta0 = _a0
				}
				_ta1 := _a1
				_r0, err := sum2(vm, _ta0, _ta1)
				if err != nil {
					return nil, err
				}
				return []_p2.Value{_r0}, nil
			}
		}
	}
}
func _take(vm *_p2.VM, args []_p2.Value, nret int) ([]_p2.Value, error) {
	var err error
	_ = err
	if len(args) < 2 {
		return nil, _p1.ErrInsufficientArgs
	}
	_a0 := args[0]
	switch {
	case _a0 == nil || _p2.IsIterable(_a0):
		switch _a1 := args[1].(type) {
		case _p2.Int:
			if len(args) > 2 {
				return nil, _p1.ErrTooManyArgs
			}
			{
				var _ta0 _p2.Iterator
				if _a0 != nil {
					_ta0, err = _p2.MakeIterator(vm, _a0)
					if err != nil {
						return nil, err
					}
				}
				_ta1 := (_a1).Int64()
				_r0, err := take0(vm, _ta0, _ta1)
				if err != nil {
					return nil, err
				}
				return []_p2.Value{_r0}, nil
			}
		default:
			return nil, _p1.InvalidArg(args, 1)
		}
	case _p2.IsReadable(_a0):
		switch _a1 := args[1].(type) {
		case _p2.Int:
			if len(args) > 2 {
				return nil, _p1.ErrTooManyArgs
			}
			{
				_ta0, err := _p2.MakeReader(vm, _a0)
				if err != nil {
					return nil, err
				}
				_ta1 := (_a1).Int64()
				_r0, err := take1(vm, _ta0, _ta1)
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
func _take_until(vm *_p2.VM, args []_p2.Value, nret int) ([]_p2.Value, error) {
	var err error
	_ = err
	if len(args) < 2 {
		return nil, _p1.ErrInsufficientArgs
	}
	_a0 := args[0]
	switch {
	case _a0 == nil || _p2.IsIterable(_a0):
		_a1 := args[1]
		switch {
		case _p2.IsCallable(_a1):
			if len(args) > 2 {
				return nil, _p1.ErrTooManyArgs
			}
			{
				var _ta0 _p2.Iterator
				if _a0 != nil {
					_ta0, err = _p2.MakeIterator(vm, _a0)
					if err != nil {
						return nil, err
					}
				}
				_ta1 := _a1
				_r0, err := take_until0(vm, _ta0, _ta1)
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
func _take_while(vm *_p2.VM, args []_p2.Value, nret int) ([]_p2.Value, error) {
	var err error
	_ = err
	if len(args) < 2 {
		return nil, _p1.ErrInsufficientArgs
	}
	_a0 := args[0]
	switch {
	case _a0 == nil || _p2.IsIterable(_a0):
		_a1 := args[1]
		switch {
		case _p2.IsCallable(_a1):
			if len(args) == 2 {
				var _a2 _p2.Bool = _p2.NewBool(false)
				{
					var _ta0 _p2.Iterator
					if _a0 != nil {
						_ta0, err = _p2.MakeIterator(vm, _a0)
						if err != nil {
							return nil, err
						}
					}
					_ta1 := _a1
					_ta2 := (_a2).Bool()
					_r0, err := take_while0(vm, _ta0, _ta1, _ta2)
					if err != nil {
						return nil, err
					}
					return []_p2.Value{_r0}, nil
				}
			}
			switch _a2 := args[2].(type) {
			case _p2.Bool:
				if len(args) > 3 {
					return nil, _p1.ErrTooManyArgs
				}
				{
					var _ta0 _p2.Iterator
					if _a0 != nil {
						_ta0, err = _p2.MakeIterator(vm, _a0)
						if err != nil {
							return nil, err
						}
					}
					_ta1 := _a1
					_ta2 := (_a2).Bool()
					_r0, err := take_while0(vm, _ta0, _ta1, _ta2)
					if err != nil {
						return nil, err
					}
					return []_p2.Value{_r0}, nil
				}
			default:
				return nil, _p1.InvalidArg(args, 2)
			}
		default:
			return nil, _p1.InvalidArg(args, 1)
		}
	default:
		return nil, _p1.InvalidArg(args, 0)
	}
}
func _type_of(vm *_p2.VM, args []_p2.Value, nret int) ([]_p2.Value, error) {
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
			_r0, err := type_of0(vm, _ta0)
			if err != nil {
				return nil, err
			}
			return []_p2.Value{_r0}, nil
		}
	default:
		return nil, _p1.InvalidArg(args, 0)
	}
}
func _unique(vm *_p2.VM, args []_p2.Value, nret int) ([]_p2.Value, error) {
	var err error
	_ = err
	if len(args) < 1 {
		return nil, _p1.ErrInsufficientArgs
	}
	_a0 := args[0]
	switch {
	case _a0 == nil || _p2.IsIterable(_a0):
		if len(args) == 1 {
			var _a1 _p2.Value = nil
			{
				var _ta0 _p2.Iterator
				if _a0 != nil {
					_ta0, err = _p2.MakeIterator(vm, _a0)
					if err != nil {
						return nil, err
					}
				}
				var _ta1 _p2.Value
				if _a1 != nil {
					_ta1 = _a1
				}
				_r0, err := unique0(vm, _ta0, _ta1)
				if err != nil {
					return nil, err
				}
				return []_p2.Value{_r0}, nil
			}
		}
		switch _a1 := args[1].(type) {
		case nil, _p2.Value:
			if len(args) > 2 {
				return nil, _p1.ErrTooManyArgs
			}
			{
				var _ta0 _p2.Iterator
				if _a0 != nil {
					_ta0, err = _p2.MakeIterator(vm, _a0)
					if err != nil {
						return nil, err
					}
				}
				var _ta1 _p2.Value
				if _a1 != nil {
					_ta1 = _a1
				}
				_r0, err := unique0(vm, _ta0, _ta1)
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
func _unwrap(vm *_p2.VM, args []_p2.Value, nret int) ([]_p2.Value, error) {
	var err error
	_ = err
	if len(args) < 1 {
		return nil, _p1.ErrInsufficientArgs
	}
	switch _a0 := args[0].(type) {
	case _p2.Value:
		if len(args) > 1 {
			return nil, _p1.ErrTooManyArgs
		}
		{
			_ta0 := _a0
			_r0, err := unwrap0(vm, _ta0)
			if err != nil {
				return nil, err
			}
			return []_p2.Value{_r0}, nil
		}
	default:
		return nil, _p1.InvalidArg(args, 0)
	}
}

func init() {
	_p2.BoolType.SetConstructor(_Bool)
	_p2.FloatType.SetConstructor(_Float)
	_p2.IntType.SetConstructor(_Int)
	_p2.ListType.SetConstructor(_List)
	_p2.MapType.SetConstructor(_Map)
	_p2.RegexType.SetConstructor(_Regex)
	_p2.StrType.SetConstructor(_Str)
	_p2.TypeType.SetConstructor(_Type)
}

var Exports = _p0.Exports{
	{N: "args", T: _p0.Func, F: _args},
	{N: "avg", T: _p0.Func, F: _avg},
	{N: "batch", T: _p0.Func, F: _batch},
	{N: "close", T: _p0.Func, F: _close},
	{N: "collect", T: _p0.Func, F: _collect},
	{N: "count", T: _p0.Func, F: _count},
	{N: "deep_equal", T: _p0.Func, F: _deep_equal},
	{N: "discard", T: _p0.Func, F: _discard},
	{N: "do", T: _p0.Func, F: _do},
	{N: "dont_close", T: _p0.Func, F: _dont_close},
	{N: "enumerate", T: _p0.Func, F: _enumerate},
	{N: "env", T: _p0.Func, F: _env},
	{N: "filter", T: _p0.Func, F: _filter},
	{N: "first", T: _p0.Func, F: _first},
	{N: "flatten", T: _p0.Func, F: _flatten},
	{N: "has", T: _p0.Func, F: _has},
	{N: "hist", T: _p0.Func, F: _hist},
	{N: "in", T: _p0.Func, F: _in},
	{N: "iterate", T: _p0.Func, F: _iterate},
	{N: "len", T: _p0.Func, F: _len},
	{N: "log", T: _p0.Func, F: _log},
	{N: "map", T: _p0.Func, F: _map},
	{N: "mapreduce", T: _p0.Func, F: _mapreduce},
	{N: "max", T: _p0.Func, F: _max},
	{N: "min", T: _p0.Func, F: _min},
	{N: "mod", T: _p0.Func, F: _mod},
	{N: "narg", T: _p0.Func, F: _narg},
	{N: "next", T: _p0.Func, F: _next},
	{N: "print", T: _p0.Func, F: _print},
	{N: "print_iter", T: _p0.Func, F: _print_iter},
	{N: "print_table", T: _p0.Func, F: _print_table},
	{N: "probe", T: _p0.Func, F: _probe},
	{N: "probe_iter", T: _p0.Func, F: _probe_iter},
	{N: "range", T: _p0.Func, F: _range},
	{N: "read", T: _p0.Func, F: _read},
	{N: "reduce", T: _p0.Func, F: _reduce},
	{N: "sha1", T: _p0.Func, F: _sha1},
	{N: "shuffle", T: _p0.Func, F: _shuffle},
	{N: "skip", T: _p0.Func, F: _skip},
	{N: "skip_until", T: _p0.Func, F: _skip_until},
	{N: "skip_while", T: _p0.Func, F: _skip_while},
	{N: "sleep", T: _p0.Func, F: _sleep},
	{N: "sort", T: _p0.Func, F: _sort},
	{N: "stream", T: _p0.Func, F: _stream},
	{N: "sum", T: _p0.Func, F: _sum},
	{N: "take", T: _p0.Func, F: _take},
	{N: "take_until", T: _p0.Func, F: _take_until},
	{N: "take_while", T: _p0.Func, F: _take_while},
	{N: "type_of", T: _p0.Func, F: _type_of},
	{N: "unique", T: _p0.Func, F: _unique},
	{N: "unwrap", T: _p0.Func, F: _unwrap},
	{N: "Bool", T: _p0.Value, V: _p2.BoolType},
	{N: "Callable", T: _p0.Value, V: _p2.CallableType},
	{N: "Float", T: _p0.Value, V: _p2.FloatType},
	{N: "Func", T: _p0.Value, V: _p2.FuncType},
	{N: "Int", T: _p0.Value, V: _p2.IntType},
	{N: "Iter", T: _p0.Value, V: _p2.IterType},
	{N: "Iterable", T: _p0.Value, V: _p2.IterableType},
	{N: "List", T: _p0.Value, V: _p2.ListType},
	{N: "Map", T: _p0.Value, V: _p2.MapType},
	{N: "Nil", T: _p0.Value, V: _p2.NilType},
	{N: "Reader", T: _p0.Value, V: _p2.ReaderType},
	{N: "Regex", T: _p0.Value, V: _p2.RegexType},
	{N: "Str", T: _p0.Value, V: _p2.StrType},
	{N: "Type", T: _p0.Value, V: _p2.TypeType},
	{N: "Writer", T: _p0.Value, V: _p2.WriterType},
}
