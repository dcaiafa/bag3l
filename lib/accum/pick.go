package accum

import (
	"fmt"

	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/dcaiafa/bag3l/lib/core"
)

// pick0 implements accum.pick(expr, reducer). It parses expr now, so that a
// bad expression fails here and not at the first value. The reducer that it
// returns starts an accumulator of reducer for each accumulator it is called
// with, and adds expr(v) to it for each value v that is added.
func pick0(m *vm.VM, exprValue vm.Value, reducer vm.Callable) (vm.Callable, error) {
	expr, err := core.ParseUnqualifiedPathExpr(exprValue)
	if err != nil {
		return nil, fmt.Errorf("accum.pick: invalid expression: %w", err)
	}

	return newReducer(func(m *vm.VM, acc *Accum) error {
		inner, err := Start(m, reducer)
		if err != nil {
			return err
		}
		return acc.Setup(
			func(m *vm.VM, v vm.Value) error {
				picked, err := expr.Eval(m, v)
				if err != nil {
					return err
				}
				return inner.Add(m, picked)
			},
			inner.Result,
		)
	}), nil
}
