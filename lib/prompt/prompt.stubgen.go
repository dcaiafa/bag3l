package prompt

import _p0 "github.com/dcaiafa/bag3l/internal/export"
import _p1 "github.com/dcaiafa/bag3l/internal/stub"
import _p2 "github.com/dcaiafa/bag3l/internal/vm"

type MultiSelectOptions struct {
	Default   *_p2.List
	Help      string
	Page_size int64
	Vim_mode  bool
}

func (m *MultiSelectOptions) FromMap(v *_p2.Map) error {
	var err error
	_ = err
	v.ForEach(func(k, v _p2.Value) bool {
		n, ok := k.(_p2.String)
		if !ok {
			err = _p1.ErrMapKeyMustBeStr
			return false
		}
		switch n.String() {
		case "default":
			cv, ok := v.(*_p2.List)
			if !ok {
				err = _p1.ErrInvalidFieldType
				return false
			}
			tv := cv
			m.Default = tv
		case "help":
			cv, ok := v.(_p2.String)
			if !ok {
				err = _p1.ErrInvalidFieldType
				return false
			}
			tv := (cv).String()
			m.Help = tv
		case "page_size":
			cv, ok := v.(_p2.Int)
			if !ok {
				err = _p1.ErrInvalidFieldType
				return false
			}
			tv := (cv).Int64()
			m.Page_size = tv
		case "vim_mode":
			cv, ok := v.(_p2.Bool)
			if !ok {
				err = _p1.ErrInvalidFieldType
				return false
			}
			tv := (cv).Bool()
			m.Vim_mode = tv
		default:
			err = _p1.StructDoesNotHaveField("MultiSelectOptions", n.String())
			return false
		}
		return true
	})
	if err != nil {
		return err
	}
	return nil
}

type SelectOptions struct {
	Default   string
	Help      string
	Page_size int64
	Vim_mode  bool
}

func (m *SelectOptions) FromMap(v *_p2.Map) error {
	var err error
	_ = err
	v.ForEach(func(k, v _p2.Value) bool {
		n, ok := k.(_p2.String)
		if !ok {
			err = _p1.ErrMapKeyMustBeStr
			return false
		}
		switch n.String() {
		case "default":
			cv, ok := v.(_p2.String)
			if !ok {
				err = _p1.ErrInvalidFieldType
				return false
			}
			tv := (cv).String()
			m.Default = tv
		case "help":
			cv, ok := v.(_p2.String)
			if !ok {
				err = _p1.ErrInvalidFieldType
				return false
			}
			tv := (cv).String()
			m.Help = tv
		case "page_size":
			cv, ok := v.(_p2.Int)
			if !ok {
				err = _p1.ErrInvalidFieldType
				return false
			}
			tv := (cv).Int64()
			m.Page_size = tv
		case "vim_mode":
			cv, ok := v.(_p2.Bool)
			if !ok {
				err = _p1.ErrInvalidFieldType
				return false
			}
			tv := (cv).Bool()
			m.Vim_mode = tv
		default:
			err = _p1.StructDoesNotHaveField("SelectOptions", n.String())
			return false
		}
		return true
	})
	if err != nil {
		return err
	}
	return nil
}
func _ask(vm *_p2.VM, args []_p2.Value, nret int) ([]_p2.Value, error) {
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
			_r0, err := ask0(vm, _ta0)
			if err != nil {
				return nil, err
			}
			return []_p2.Value{_p2.NewString(_r0)}, nil
		}
	default:
		return nil, _p1.InvalidArg(args, 0)
	}
}
func _confirm(vm *_p2.VM, args []_p2.Value, nret int) ([]_p2.Value, error) {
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
			_r0, err := confirm0(vm, _ta0)
			if err != nil {
				return nil, err
			}
			return []_p2.Value{_p2.NewBool(_r0)}, nil
		}
	default:
		return nil, _p1.InvalidArg(args, 0)
	}
}
func _multi_select(vm *_p2.VM, args []_p2.Value, nret int) ([]_p2.Value, error) {
	var err error
	_ = err
	if len(args) < 2 {
		return nil, _p1.ErrInsufficientArgs
	}
	switch _a0 := args[0].(type) {
	case _p2.String:
		switch _a1 := args[1].(type) {
		case *_p2.List:
			if len(args) == 2 {
				var _a2 *_p2.Map = nil
				{
					_ta0 := (_a0).String()
					_ta1 := _a1
					var _ta2 *MultiSelectOptions
					if _a2 != nil {
						_ta2 = new(MultiSelectOptions)
						err = _ta2.FromMap(_a2)
						if err != nil {
							return nil, _p1.InvalidArgErr(args, 2, err)
						}
					}
					_r0, err := multi_select0(vm, _ta0, _ta1, _ta2)
					if err != nil {
						return nil, err
					}
					return []_p2.Value{_r0}, nil
				}
			}
			switch _a2 := args[2].(type) {
			case *_p2.Map:
				if len(args) > 3 {
					return nil, _p1.ErrTooManyArgs
				}
				{
					_ta0 := (_a0).String()
					_ta1 := _a1
					var _ta2 *MultiSelectOptions
					if _a2 != nil {
						_ta2 = new(MultiSelectOptions)
						err = _ta2.FromMap(_a2)
						if err != nil {
							return nil, _p1.InvalidArgErr(args, 3, err)
						}
					}
					_r0, err := multi_select0(vm, _ta0, _ta1, _ta2)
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
func _select(vm *_p2.VM, args []_p2.Value, nret int) ([]_p2.Value, error) {
	var err error
	_ = err
	if len(args) < 2 {
		return nil, _p1.ErrInsufficientArgs
	}
	switch _a0 := args[0].(type) {
	case _p2.String:
		switch _a1 := args[1].(type) {
		case *_p2.List:
			if len(args) == 2 {
				var _a2 *_p2.Map = nil
				{
					_ta0 := (_a0).String()
					_ta1 := _a1
					var _ta2 *SelectOptions
					if _a2 != nil {
						_ta2 = new(SelectOptions)
						err = _ta2.FromMap(_a2)
						if err != nil {
							return nil, _p1.InvalidArgErr(args, 2, err)
						}
					}
					_r0, err := select0(vm, _ta0, _ta1, _ta2)
					if err != nil {
						return nil, err
					}
					return []_p2.Value{_p2.NewInt(_r0)}, nil
				}
			}
			switch _a2 := args[2].(type) {
			case *_p2.Map:
				if len(args) > 3 {
					return nil, _p1.ErrTooManyArgs
				}
				{
					_ta0 := (_a0).String()
					_ta1 := _a1
					var _ta2 *SelectOptions
					if _a2 != nil {
						_ta2 = new(SelectOptions)
						err = _ta2.FromMap(_a2)
						if err != nil {
							return nil, _p1.InvalidArgErr(args, 3, err)
						}
					}
					_r0, err := select0(vm, _ta0, _ta1, _ta2)
					if err != nil {
						return nil, err
					}
					return []_p2.Value{_p2.NewInt(_r0)}, nil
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

var Exports = _p0.Exports{
	{N: "ask", T: _p0.Func, F: _ask},
	{N: "confirm", T: _p0.Func, F: _confirm},
	{N: "multi_select", T: _p0.Func, F: _multi_select},
	{N: "select", T: _p0.Func, F: _select},
}
