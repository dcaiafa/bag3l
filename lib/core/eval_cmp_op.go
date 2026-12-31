package core

import (
	"fmt"

	"github.com/dcaiafa/bag3l/internal/vm"
)

// EvalCmpOp applies the comparison operator op to the operands and returns
// its result. It is an error if the operation fails or does not return a
// bool.
func EvalCmpOp(
	m *vm.VM,
	op vm.Op,
	operand1, operand2 vm.Value,
) (bool, error) {
	res, err := m.EvalOp(op, operand1, operand2)
	if err != nil {
		return false, err
	}
	boolRes, ok := res.(vm.Bool)
	if !ok {
		return false, fmt.Errorf(
			"expected operation to return Bool; returned %v instead",
			vm.TypeName(res))
	}
	return boolRes.Bool(), nil
}
