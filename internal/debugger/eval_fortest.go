package debugger

import (
	"context"

	"github.com/dcaiafa/bag3l/internal/vm"
)

// EvaluateInGeneratorForTest evaluates text, an expression, in the scope of the frame
// of the generator it, which must be suspended, and returns its value. No frame id
// names the frame of a suspended generator, since it is on no call stack, so this is
// the only way to evaluate in one: it is for the tests of the binding of an
// evaluation, in other packages, and not part of the engine's API for other users.
//
// It must be called from a function that WhileStopped is running, and it is not an
// evaluation of the engine's as Evaluate is: it has no time limit, is not one of the
// evaluations that run one at a time, and Pause does not cancel it.
func (e *Engine) EvaluateInGeneratorForTest(
	ctx context.Context,
	it *vm.ILIterator,
	text string,
) (vm.Value, error) {
	target, err := e.evalTargetOfGenerator(it)
	if err != nil {
		return nil, err
	}
	value, _, err := e.evalIn(ctx, target, text, evalExpression, 0)
	return value, err
}
