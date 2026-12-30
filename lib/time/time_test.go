package time_test

import (
	"fmt"
	"testing"
	gotime "time"

	"github.com/dcaiafa/bag3l/internal/btesting"
	"github.com/dcaiafa/bag3l/internal/vm"
	libtime "github.com/dcaiafa/bag3l/lib/time"
	"github.com/stretchr/testify/require"
)

func TestTimeDuration(t *testing.T) {
	btesting.RunSubO(t, "nanosecond", `10 * time.NANOSECOND | print`, `10ns`)
	btesting.RunSubO(t, "microsecond", `10 * time.MICROSECOND | print`, `10µs`)
	btesting.RunSubO(t, "millisecond", `10 * time.MILLISECOND | print`, `10ms`)
	btesting.RunSubO(t, "second", `10 * time.SECOND | print`, `10s`)
	btesting.RunSubO(t, "minute", `10 * time.MINUTE | print`, `10m0s`)
	btesting.RunSubO(t, "hour", `10 * time.HOUR | print`, `10h0m0s`)

	btesting.RunSubO(t, "eq1", `print(10 * time.MINUTE == 600 * time.SECOND)`, `true`)
	btesting.RunSubO(t, "eq2", `print(10 * time.MINUTE == 601 * time.SECOND)`, `false`)
	btesting.RunSubO(t, "ne1", `print(10 * time.MINUTE != 600 * time.SECOND)`, `false`)
	btesting.RunSubO(t, "ne2", `print(10 * time.MINUTE != 601 * time.SECOND)`, `true`)

	btesting.RunSubO(t, "add", `print(1 * time.SECOND + 100 * time.MILLISECOND)`, `1.1s`)
	btesting.RunSubErr(t, "add_err", `print(1 * time.SECOND + 1)`, vm.ErrOperationNotSupported)

	btesting.RunSubO(t, "sub", `print(1 * time.SECOND - 100 * time.MILLISECOND)`, `900ms`)
	btesting.RunSubO(t, "mul", `print(1 * time.SECOND * 2)`, `2s`)
	btesting.RunSubErr(t, "mul_err", `print(1 * time.SECOND * 2 * time.SECOND)`, vm.ErrOperationNotSupported)
	btesting.RunSubO(t, "div_int", `print(1 * time.SECOND / 2)`, `500ms`)
	btesting.RunSubO(t, "div_dur", `print(1 * time.SECOND / (200 * time.MILLISECOND))`, `5`)
	btesting.RunSubErr(t, "div_dur0_err", `print(1 * time.SECOND / (0 * time.MILLISECOND))`, vm.ErrDivideByZero)
	btesting.RunSubErr(t, "div_int0_err", `print(1 * time.SECOND / 0)`, vm.ErrDivideByZero)
	btesting.RunSubErr(t, "div_err", `print(1 * time.SECOND / "hi")`, vm.ErrOperationNotSupported)
	btesting.RunSubO(t, "mod", `print(mod(250 * time.MILLISECOND, (200 * time.MILLISECOND)))`, `50ms`)
	btesting.RunSubErr(t, "mod_div0_err", `print(mod(250 * time.MILLISECOND, (0 * time.MILLISECOND)))`, nil)

	btesting.RunSubO(t, "lt1", `print(250 * time.MILLISECOND < 200 * time.MILLISECOND)`, `false`)
	btesting.RunSubO(t, "lt2", `print(200 * time.MILLISECOND < 250 * time.MILLISECOND)`, `true`)
	btesting.RunSubO(t, "lt3", `print(200 * time.MILLISECOND < 200 * time.MILLISECOND)`, `false`)
	btesting.RunSubO(t, "le1", `print(250 * time.MILLISECOND <= 200 * time.MILLISECOND)`, `false`)
	btesting.RunSubO(t, "le2", `print(200 * time.MILLISECOND <= 250 * time.MILLISECOND)`, `true`)
	btesting.RunSubO(t, "le3", `print(200 * time.MILLISECOND <= 200 * time.MILLISECOND)`, `true`)
	btesting.RunSubO(t, "gt1", `print(250 * time.MILLISECOND > 200 * time.MILLISECOND)`, `true`)
	btesting.RunSubO(t, "gt2", `print(200 * time.MILLISECOND > 250 * time.MILLISECOND)`, `false`)
	btesting.RunSubO(t, "gt3", `print(200 * time.MILLISECOND > 200 * time.MILLISECOND)`, `false`)
	btesting.RunSubO(t, "ge1", `print(250 * time.MILLISECOND >= 200 * time.MILLISECOND)`, `true`)
	btesting.RunSubO(t, "ge2", `print(200 * time.MILLISECOND >= 250 * time.MILLISECOND)`, `false`)
	btesting.RunSubO(t, "ge3", `print(200 * time.MILLISECOND >= 200 * time.MILLISECOND)`, `true`)
	btesting.RunSubO(t, "uminus", `print(-(200 * time.MILLISECOND))`, `-200ms`)
}

// The left operand is a number, so the Duration on the right evaluates the operation.
func TestTimeDurationOnTheRight(t *testing.T) {
	btesting.RunSubO(t, "mul", `print(2 * time.SECOND)`, `2s`)
	btesting.RunSubO(t, "add_zero", `print(0 + time.SECOND)`, `1s`)
	btesting.RunSubO(t, "sub_zero", `print(0 - time.SECOND)`, `-1s`)

	btesting.RunSubO(t, "zero_and_positive", `
		var d = time.SECOND
		print(0 < d, 0 <= d, 0 > d, 0 >= d)
	`, `true true false false`)
	btesting.RunSubO(t, "zero_and_negative", `
		var d = -time.SECOND
		print(0 < d, 0 <= d, 0 > d, 0 >= d)
	`, `false false true true`)
	btesting.RunSubO(t, "zero_and_zero", `
		var d = 0 * time.SECOND
		print(0 < d, 0 <= d, 0 > d, 0 >= d)
	`, `false true false true`)

	// Only zero stands for a duration.
	btesting.RunSubErr(t, "add_err", `print(1 + time.SECOND)`, vm.ErrOperationNotSupported)
	btesting.RunSubErr(t, "sub_err", `print(1 - time.SECOND)`, vm.ErrOperationNotSupported)
	btesting.RunSubErr(t, "lt_err", `print(1 < time.SECOND)`, vm.ErrOperationNotSupported)

	// A number divided by a duration has no meaning, zero included.
	btesting.RunSubErr(t, "div_err", `print(10 / time.SECOND)`, vm.ErrOperationNotSupported)
	btesting.RunSubErr(t, "div_zero_err", `print(0 / time.SECOND)`, vm.ErrOperationNotSupported)
	btesting.RunSubErr(t, "mul_float_err", `print(1.5 * time.SECOND)`, vm.ErrOperationNotSupported)
}

func TestTimeTruncate(t *testing.T) {
	btesting.RunSubO(t, "val", `1999 * time.MILLISECOND | time.truncate(10 * time.MILLISECOND) | print`, `1.99s`)
	btesting.RunSubO(t, "val2", `2999 * time.MILLISECOND | time.truncate(1 * time.SECOND) | print`, `2s`)
	btesting.RunSubErr(t, "val_usage_err2", `1999 * time.MILLISECOND | time.truncate(1000) | print`, nil)
}

// A time that does not match the layout is an error.Parse, with the message of
// the time package.
func TestTimeParseError(t *testing.T) {
	btesting.RunSubO(t, "invalid", `
		try {
			time.parse("x")
		} catch e is error.Parse {
			print(e.message)
		}
	`, `parsing time "x" as "2006-01-02T15:04:05Z07:00": cannot parse "x" as "2006"`)
}

// opCase names an expression by its operator and its operands, a unary one with
// no right operand.
type opCase struct {
	left  string
	op    vm.Op
	right string
}

var opEpoch = gotime.Unix(0, 0).UTC()

var opOperands = map[string]vm.Value{
	"sec":   libtime.NewDuration(gotime.Second),
	"d0":    libtime.NewDuration(0),
	"epoch": libtime.NewTime(opEpoch),
	"later": libtime.NewTime(opEpoch.Add(gotime.Second)),
	"zero":  vm.NewInt(0),
	"two":   vm.NewInt(2),
	"fzero": vm.NewFloat(0),
	"text":  vm.NewString("a"),
	"nil":   nil,
}

var binaryOps = []vm.Op{
	vm.OpAdd, vm.OpSub, vm.OpMult, vm.OpDiv, vm.OpMod,
	vm.OpLT, vm.OpLE, vm.OpGT, vm.OpGE, vm.OpEq, vm.OpNE,
}

// requireOp tries the Op of typ with every operator and every pair of operands
// of which one is in own. A case that is in neither values nor failures has to
// be refused.
func requireOp(
	t *testing.T,
	typ *vm.Type,
	own []string,
	values map[opCase]vm.Value,
	failures map[opCase]error,
) {
	t.Helper()
	op := typ.Traits().Op
	tried := make(map[opCase]bool)

	try := func(c opCase) {
		if tried[c] {
			return
		}
		tried[c] = true

		name := fmt.Sprintf("%v_%v_%v", c.left, c.op, c.right)
		t.Run(name, func(t *testing.T) {
			var right vm.Value
			if c.right != "" {
				right = opOperands[c.right]
			}
			got, err := op(nil, c.op, opOperands[c.left], right)

			want, ok := values[c]
			if ok {
				require.NoError(t, err)
				require.Equal(t, want, got)
				return
			}
			wantErr, ok := failures[c]
			if !ok {
				wantErr = vm.ErrOperationNotSupported
			}
			// The error itself, and not one that wraps it.
			require.True(t, err == wantErr, "got %v, %v", got, err)
		})
	}

	for _, ownName := range own {
		try(opCase{left: ownName, op: vm.OpUMinus})
		for other := range opOperands {
			for _, code := range binaryOps {
				try(opCase{ownName, code, other})
				try(opCase{other, code, ownName})
			}
		}
	}

	// A misspelled case would otherwise pass unnoticed.
	for c := range values {
		require.True(t, tried[c], "%v is not tried", c)
	}
	for c := range failures {
		require.True(t, tried[c], "%v is not tried", c)
	}
}

func TestDurationOp(t *testing.T) {
	sec := libtime.NewDuration(gotime.Second)
	d0 := libtime.NewDuration(0)

	values := map[opCase]vm.Value{
		{"sec", vm.OpUMinus, ""}: libtime.NewDuration(-gotime.Second),
		{"d0", vm.OpUMinus, ""}:  d0,

		{"sec", vm.OpAdd, "sec"}:  libtime.NewDuration(2 * gotime.Second),
		{"sec", vm.OpAdd, "d0"}:   sec,
		{"d0", vm.OpAdd, "sec"}:   sec,
		{"d0", vm.OpAdd, "d0"}:    d0,
		{"sec", vm.OpAdd, "zero"}: sec,
		{"d0", vm.OpAdd, "zero"}:  d0,
		{"zero", vm.OpAdd, "sec"}: sec,
		{"zero", vm.OpAdd, "d0"}:  d0,

		{"sec", vm.OpSub, "sec"}:  d0,
		{"sec", vm.OpSub, "d0"}:   sec,
		{"d0", vm.OpSub, "sec"}:   libtime.NewDuration(-gotime.Second),
		{"d0", vm.OpSub, "d0"}:    d0,
		{"sec", vm.OpSub, "zero"}: sec,
		{"d0", vm.OpSub, "zero"}:  d0,
		{"zero", vm.OpSub, "sec"}: libtime.NewDuration(-gotime.Second),
		{"zero", vm.OpSub, "d0"}:  d0,

		{"sec", vm.OpMult, "two"}:  libtime.NewDuration(2 * gotime.Second),
		{"d0", vm.OpMult, "two"}:   d0,
		{"sec", vm.OpMult, "zero"}: d0,
		{"d0", vm.OpMult, "zero"}:  d0,
		{"two", vm.OpMult, "sec"}:  libtime.NewDuration(2 * gotime.Second),
		{"two", vm.OpMult, "d0"}:   d0,
		{"zero", vm.OpMult, "sec"}: d0,
		{"zero", vm.OpMult, "d0"}:  d0,

		{"sec", vm.OpDiv, "sec"}: vm.NewInt(1),
		{"d0", vm.OpDiv, "sec"}:  vm.NewInt(0),
		{"sec", vm.OpDiv, "two"}: libtime.NewDuration(500 * gotime.Millisecond),
		{"d0", vm.OpDiv, "two"}:  d0,

		{"sec", vm.OpMod, "sec"}: d0,
		{"d0", vm.OpMod, "sec"}:  d0,

		{"sec", vm.OpLT, "sec"}:  vm.False,
		{"sec", vm.OpLT, "d0"}:   vm.False,
		{"d0", vm.OpLT, "sec"}:   vm.True,
		{"d0", vm.OpLT, "d0"}:    vm.False,
		{"sec", vm.OpLT, "zero"}: vm.False,
		{"d0", vm.OpLT, "zero"}:  vm.False,
		{"zero", vm.OpLT, "sec"}: vm.True,
		{"zero", vm.OpLT, "d0"}:  vm.False,

		{"sec", vm.OpLE, "sec"}:  vm.True,
		{"sec", vm.OpLE, "d0"}:   vm.False,
		{"d0", vm.OpLE, "sec"}:   vm.True,
		{"d0", vm.OpLE, "d0"}:    vm.True,
		{"sec", vm.OpLE, "zero"}: vm.False,
		{"d0", vm.OpLE, "zero"}:  vm.True,
		{"zero", vm.OpLE, "sec"}: vm.True,
		{"zero", vm.OpLE, "d0"}:  vm.True,

		{"sec", vm.OpGT, "sec"}:  vm.False,
		{"sec", vm.OpGT, "d0"}:   vm.True,
		{"d0", vm.OpGT, "sec"}:   vm.False,
		{"d0", vm.OpGT, "d0"}:    vm.False,
		{"sec", vm.OpGT, "zero"}: vm.True,
		{"d0", vm.OpGT, "zero"}:  vm.False,
		{"zero", vm.OpGT, "sec"}: vm.False,
		{"zero", vm.OpGT, "d0"}:  vm.False,

		{"sec", vm.OpGE, "sec"}:  vm.True,
		{"sec", vm.OpGE, "d0"}:   vm.True,
		{"d0", vm.OpGE, "sec"}:   vm.False,
		{"d0", vm.OpGE, "d0"}:    vm.True,
		{"sec", vm.OpGE, "zero"}: vm.True,
		{"d0", vm.OpGE, "zero"}:  vm.True,
		{"zero", vm.OpGE, "sec"}: vm.False,
		{"zero", vm.OpGE, "d0"}:  vm.True,

		{"sec", vm.OpEq, "sec"}:  vm.True,
		{"sec", vm.OpEq, "d0"}:   vm.False,
		{"d0", vm.OpEq, "sec"}:   vm.False,
		{"d0", vm.OpEq, "d0"}:    vm.True,
		{"sec", vm.OpEq, "zero"}: vm.False,
		{"d0", vm.OpEq, "zero"}:  vm.True,
		{"zero", vm.OpEq, "sec"}: vm.False,
		{"zero", vm.OpEq, "d0"}:  vm.True,
	}

	failures := map[opCase]error{
		{"sec", vm.OpDiv, "d0"}:   vm.ErrDivideByZero,
		{"d0", vm.OpDiv, "d0"}:    vm.ErrDivideByZero,
		{"sec", vm.OpDiv, "zero"}: vm.ErrDivideByZero,
		{"d0", vm.OpDiv, "zero"}:  vm.ErrDivideByZero,
		{"sec", vm.OpMod, "d0"}:   vm.ErrDivideByZero,
		{"d0", vm.OpMod, "d0"}:    vm.ErrDivideByZero,
		{"sec", vm.OpMod, "zero"}: vm.ErrDivideByZero,
		{"d0", vm.OpMod, "zero"}:  vm.ErrDivideByZero,
	}

	requireOp(t, libtime.DurationType, []string{"sec", "d0"}, values, failures)
}

func TestTimeOp(t *testing.T) {
	epoch := libtime.NewTime(opEpoch)
	later := libtime.NewTime(opEpoch.Add(gotime.Second))
	sec := libtime.NewDuration(gotime.Second)

	values := map[opCase]vm.Value{
		{"epoch", vm.OpAdd, "sec"}: later,
		{"epoch", vm.OpAdd, "d0"}:  epoch,
		{"later", vm.OpAdd, "sec"}: libtime.NewTime(opEpoch.Add(2 * gotime.Second)),
		{"later", vm.OpAdd, "d0"}:  later,

		{"epoch", vm.OpSub, "epoch"}: libtime.NewDuration(0),
		{"later", vm.OpSub, "later"}: libtime.NewDuration(0),
		{"later", vm.OpSub, "epoch"}: sec,
		{"epoch", vm.OpSub, "later"}: libtime.NewDuration(-gotime.Second),

		{"epoch", vm.OpEq, "epoch"}: vm.True,
		{"later", vm.OpEq, "later"}: vm.True,
		{"epoch", vm.OpEq, "later"}: vm.False,
		{"later", vm.OpEq, "epoch"}: vm.False,

		{"epoch", vm.OpLT, "epoch"}: vm.False,
		{"later", vm.OpLT, "later"}: vm.False,
		{"epoch", vm.OpLT, "later"}: vm.True,
		{"later", vm.OpLT, "epoch"}: vm.False,

		{"epoch", vm.OpLE, "epoch"}: vm.True,
		{"later", vm.OpLE, "later"}: vm.True,
		{"epoch", vm.OpLE, "later"}: vm.True,
		{"later", vm.OpLE, "epoch"}: vm.False,

		{"epoch", vm.OpGT, "epoch"}: vm.False,
		{"later", vm.OpGT, "later"}: vm.False,
		{"epoch", vm.OpGT, "later"}: vm.False,
		{"later", vm.OpGT, "epoch"}: vm.True,

		{"epoch", vm.OpGE, "epoch"}: vm.True,
		{"later", vm.OpGE, "later"}: vm.True,
		{"epoch", vm.OpGE, "later"}: vm.False,
		{"later", vm.OpGE, "epoch"}: vm.True,
	}

	requireOp(t, libtime.TimeType, []string{"epoch", "later"}, values, nil)
}
