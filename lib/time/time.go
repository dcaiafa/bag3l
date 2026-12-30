package time

import (
	"fmt"
	"time"

	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/dcaiafa/bag3l/lib/core"
)

//go:generate go run ../../internal/stub/stubgen time.stubgen

type Time struct {
	time time.Time
}

var _ /* implements */ vm.Value = Time{}

func init() {
	TimeType.SetTraits(vm.Traits{Op: timeOp})
	DurationType.SetTraits(vm.Traits{Op: durationOp})
}

func NewTime(t time.Time) Time {
	return Time{time: t}
}

func (t Time) Time() time.Time { return t.time }

func (t Time) String() string { return t.time.String() }
func (t Time) Type() *vm.Type { return TimeType }

func (t Time) EvalOp(op vm.Op, operand vm.Value) (vm.Value, error) {
	res, err := timeOp(nil, op, t, operand)
	if err != vm.ErrOperationNotSupported {
		return res, err
	}

	switch op {
	case vm.OpEq:
		return vm.NewBool(false), nil
	case vm.OpAdd, vm.OpSub, vm.OpLT, vm.OpLE, vm.OpGT, vm.OpGE:
		return nil, fmt.Errorf(
			"invalid operation between time.Time and %v",
			vm.TypeName(operand))
	default:
		return nil, err
	}
}

// timeOp is the Op of Time. A Time on the left takes a Time for ==, - and the
// comparisons, and a Duration for +.
func timeOp(_ *vm.VM, op vm.Op, left, right vm.Value) (vm.Value, error) {
	l, ok := left.(Time)
	if !ok {
		return nil, vm.ErrOperationNotSupported
	}

	switch r := right.(type) {
	case Time:
		switch op {
		case vm.OpEq:
			return vm.NewBool(l.time.Equal(r.time)), nil
		case vm.OpSub:
			return Duration{l.time.Sub(r.time)}, nil
		case vm.OpLT:
			return vm.NewBool(l.time.Before(r.time)), nil
		case vm.OpLE:
			return vm.NewBool(l.time.Before(r.time) || l.time.Equal(r.time)), nil
		case vm.OpGT:
			return vm.NewBool(l.time.After(r.time)), nil
		case vm.OpGE:
			return vm.NewBool(l.time.After(r.time) || l.time.Equal(r.time)), nil
		}

	case Duration:
		if op == vm.OpAdd {
			return Time{l.time.Add(r.dur)}, nil
		}
	}

	return nil, vm.ErrOperationNotSupported
}

func utc0(m *vm.VM, t Time) (Time, error) {
	t.time = t.time.UTC()
	return t, nil
}

func local0(m *vm.VM, t Time) (Time, error) {
	t.time = t.time.Local()
	return t, nil
}

func in0(m *vm.VM, t Time, loc *Location) (Time, error) {
	return NewTime(t.Time().In(loc.Location)), nil
}

func in1(m *vm.VM, t Time, loc string) (Time, error) {
	cache := getLocationCache(m)
	locObj, err := cache.GetLocation(loc)
	if err != nil {
		return Time{}, err
	}
	return in0(m, t, locObj)
}

func format0(m *vm.VM, t Time, layout string) (string, error) {
	return t.time.Format(layout), nil
}

func unix0(m *vm.VM, t Time) (int64, error) {
	return t.time.Unix(), nil
}

func unix_nano0(m *vm.VM, t Time) (int64, error) {
	return t.time.UnixNano(), nil
}

func now0(m *vm.VM) (Time, error) {
	return NewTime(time.Now()), nil
}

func parse0(m *vm.VM, v string, layout string) (Time, error) {
	t, err := time.Parse(layout, v)
	if err != nil {
		return Time{}, core.ParseError(err)
	}
	return NewTime(t), nil
}

func from_unix0(m *vm.VM, sec, nano int64) (Time, error) {
	t := time.Unix(sec, nano)
	return NewTime(t), nil
}

func to_map0(m *vm.VM, t Time) (*vm.Map, error) {
	mp := vm.NewMap()
	mp.Put(vm.NewString("year"), vm.NewInt(int64(t.time.Year())))
	mp.Put(vm.NewString("month"), vm.NewInt(int64(t.time.Month())))
	mp.Put(vm.NewString("day"), vm.NewInt(int64(t.time.Day())))
	mp.Put(vm.NewString("hour"), vm.NewInt(int64(t.time.Hour())))
	mp.Put(vm.NewString("minute"), vm.NewInt(int64(t.time.Minute())))
	mp.Put(vm.NewString("second"), vm.NewInt(int64(t.time.Second())))
	mp.Put(vm.NewString("nanosecond"), vm.NewInt(int64(t.time.Nanosecond())))
	return mp, nil
}

type Duration struct {
	dur time.Duration
}

func NewDuration(dur time.Duration) Duration {
	return Duration{dur: dur}
}

func (d Duration) String() string { return d.dur.String() }
func (d Duration) Type() *vm.Type { return DurationType }

func (d Duration) EvalOp(op vm.Op, operand vm.Value) (vm.Value, error) {
	// Here == is the identity of Go, so not even a zero Int is equal to a
	// Duration.
	if op == vm.OpEq {
		return vm.NewBool(d == operand), nil
	}
	return durationLeftOp(op, d, operand)
}

func (d Duration) FallbackEvalOp(op vm.Op, left vm.Value) (vm.Value, error) {
	// For the same reason, == with a Duration on the right is not evaluated here.
	if op == vm.OpEq {
		return nil, vm.ErrOperationNotSupported
	}
	return durationRightOp(op, left, d)
}

// durationOp is the Op of Duration, which takes the Duration on either side.
func durationOp(_ *vm.VM, op vm.Op, left, right vm.Value) (vm.Value, error) {
	l, ok := left.(Duration)
	if ok {
		return durationLeftOp(op, l, right)
	}

	r, ok := right.(Duration)
	if ok {
		return durationRightOp(op, left, r)
	}

	return nil, vm.ErrOperationNotSupported
}

// durationLeftOp evaluates an operator that has a Duration as its left, or only,
// operand.
func durationLeftOp(op vm.Op, d Duration, right vm.Value) (vm.Value, error) {
	if op == vm.OpUMinus {
		return Duration{d.dur * -1}, nil
	}

	switch op {
	case vm.OpAdd, vm.OpSub, vm.OpLT, vm.OpLE,
		vm.OpGT, vm.OpGE, vm.OpEq, vm.OpMod:

		otherDur := time.Duration(0)
		switch right := right.(type) {
		case Duration:
			otherDur = right.dur
		case vm.Int:
			// Zero is a special case. It is useful to express `dur < 0` without
			// having to create a duration value for the right side.
			if right.Int64() != 0 {
				return nil, vm.ErrOperationNotSupported
			}
		default:
			return nil, vm.ErrOperationNotSupported
		}

		switch op {
		case vm.OpAdd:
			return Duration{d.dur + otherDur}, nil
		case vm.OpSub:
			return Duration{d.dur - otherDur}, nil
		case vm.OpLT:
			return vm.NewBool(d.dur < otherDur), nil
		case vm.OpLE:
			return vm.NewBool(d.dur <= otherDur), nil
		case vm.OpGT:
			return vm.NewBool(d.dur > otherDur), nil
		case vm.OpGE:
			return vm.NewBool(d.dur >= otherDur), nil
		case vm.OpEq:
			return vm.NewBool(d.dur == otherDur), nil
		case vm.OpMod:
			if otherDur == 0 {
				return nil, vm.ErrDivideByZero
			}
			return Duration{d.dur % otherDur}, nil
		}

	case vm.OpMult:
		rightInt, ok := right.(vm.Int)
		if !ok {
			return nil, vm.ErrOperationNotSupported
		}
		return Duration{d.dur * time.Duration(rightInt.Int64())}, nil

	case vm.OpDiv:
		switch right := right.(type) {
		case Duration:
			if right.dur == 0 {
				return nil, vm.ErrDivideByZero
			}
			return vm.NewInt(int64(d.dur / right.dur)), nil

		case vm.Int:
			if right.Int64() == 0 {
				return nil, vm.ErrDivideByZero
			}
			return Duration{d.dur / time.Duration(right.Int64())}, nil

		default:
			return nil, vm.ErrOperationNotSupported
		}
	}

	return nil, vm.ErrOperationNotSupported
}

// durationRightOp evaluates an operator that has a Duration as its right operand
// and a value of another type as its left one.
func durationRightOp(op vm.Op, left vm.Value, d Duration) (vm.Value, error) {
	leftInt, ok := left.(vm.Int)
	if !ok {
		return nil, vm.ErrOperationNotSupported
	}

	switch op {
	case vm.OpMult:
		return NewDuration(time.Duration(leftInt.Int64()) * d.dur), nil

	case vm.OpAdd, vm.OpSub, vm.OpLT, vm.OpLE, vm.OpGT, vm.OpGE, vm.OpEq:
		// Zero is a special case on the left too.
		if leftInt.Int64() == 0 {
			return durationLeftOp(op, NewDuration(0), d)
		}
	}
	return nil, vm.ErrOperationNotSupported
}

func (d Duration) Duration() time.Duration {
	return d.dur
}

func truncate0(m *vm.VM, d Duration, mod Duration) (Duration, error) {
	v := d.dur.Truncate(mod.dur)
	return NewDuration(v), nil
}

type Location struct {
	Location *time.Location
}

func (l *Location) String() string { return l.Location.String() }
func (l *Location) Type() *vm.Type { return LocationType }

func fixed_zone0(m *vm.VM, name string, offset int64) (*Location, error) {
	return &Location{
		Location: time.FixedZone(name, int(offset)),
	}, nil
}

type locationCache struct {
	locations map[string]*Location
}

const locationCacheUserDataKey = "locationCache"

func getLocationCache(m *vm.VM) *locationCache {
	cache, ok := m.GetUserData(locationCacheUserDataKey).(*locationCache)
	if !ok {
		cache = &locationCache{
			locations: make(map[string]*Location),
		}
		m.SetUserData(locationCacheUserDataKey, cache)
	}
	return cache
}

func (c *locationCache) GetLocation(name string) (*Location, error) {
	loc := c.locations[name]
	if loc != nil {
		return loc, nil
	}

	timeLocation, err := time.LoadLocation(name)
	if err != nil {
		return nil, err
	}

	location := &Location{
		Location: timeLocation,
	}

	c.locations[name] = location

	return location, nil
}

func load_location0(m *vm.VM, name string) (*Location, error) {
	loc, err := getLocationCache(m).GetLocation(name)
	if err != nil {
		return nil, err
	}
	return loc, nil
}
