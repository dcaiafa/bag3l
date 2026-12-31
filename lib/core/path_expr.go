package core

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/dcaiafa/bag3l/internal/vm"
)

type pathOp struct {
	index  vm.Int
	member vm.String
}

type PathExpr struct {
	fn  vm.Value
	ops []pathOp
}

func (e *PathExpr) Eval(m *vm.VM, v vm.Value) (vm.Value, error) {
	if e.fn != nil {
		res, err := m.Call(e.fn, []vm.Value{v}, 1)
		if err != nil {
			return nil, err
		}
		return res[0], nil
	}
	return evalPathOp(m, v, e.ops)
}

// evalPathOp returns the value that ops lead to from v, which is nil when they
// lead nowhere.
func evalPathOp(m *vm.VM, v vm.Value, ops []pathOp) (vm.Value, error) {
	if len(ops) == 0 {
		return v, nil
	}

	if !vm.IsIndexable(v) {
		return nil, nil
	}

	var key vm.Value = ops[0].index
	if ops[0].member.String() != "" {
		key = ops[0].member
	}

	child, err := m.Index(v, key, true)
	if err != nil {
		// The index of a type of a program runs code of the program, which can
		// raise any error, a stack overflow included: none of them may be taken
		// for a missing key, which has is there to say and Index asks first. The
		// index of any other type fails only for a key that the value cannot
		// give, so the path leads nowhere.
		_, ofProgramType := v.(*vm.Object)
		if ofProgramType {
			return nil, err
		}
		return nil, nil
	}

	return evalPathOp(m, child, ops[1:])
}

func ParsePathExpr(v vm.Value) (*PathExpr, string, error) {
	if vm.IsCallable(v) {
		return &PathExpr{fn: v}, "", nil
	}

	exprValue, ok := v.(vm.String)
	if !ok {
		return nil, "", fmt.Errorf(
			"path expression must be a string or a function")
	}

	expr := exprValue.String()

	var ops []pathOp
	var extra string

	if len(expr) == 0 || expr[0] != '.' {
		return nil, "", fmt.Errorf("expression must start with '.'")
	}

	for len(expr) > 0 {
		if expr[0] == '[' {
			expr = expr[1:]
			var indexStr string
			var err error
			indexStr, expr, err = parsePathExprComponent(expr)
			if err != nil {
				return nil, "", err
			}
			if len(expr) == 0 || expr[0] != ']' {
				return nil, "", fmt.Errorf("missing ]")
			}
			expr = expr[1:]
			index, err := strconv.ParseInt(indexStr, 10, 64)
			if err != nil {
				return nil, "", fmt.Errorf("invalid array index")
			}
			ops = append(ops, pathOp{index: vm.NewInt(index)})
		} else if expr[0] == '.' {
			expr = expr[1:]
			var member string
			var err error
			member, expr, err = parsePathExprComponent(expr)
			if err != nil {
				return nil, "", err
			}
			if len(member) == 0 {
				if len(ops) == 0 {
					continue
				} else {
					return nil, "", fmt.Errorf("member cannot be empty")
				}
			}
			ops = append(ops, pathOp{member: vm.NewString(member)})
		} else if expr[0] == ',' {
			extra = expr[1:]
			break
		} else {
			return nil, "", fmt.Errorf("path expression term must start with '.', ',' or '['")
		}
	}

	return &PathExpr{ops: ops}, extra, nil
}

func parsePathExprComponent(expr string) (string, string, error) {
	buf := strings.Builder{}

Loop:
	for len(expr) > 0 {
		if expr[0] == '\\' {
			if len(expr) < 2 {
				return "", "", fmt.Errorf("invalid escape sequence")
			}
			switch expr[1] {
			case '\\', '.', ',', '[', ']':
				buf.WriteByte(expr[1])
			default:
				return "", "", fmt.Errorf("invalid escape sequence")
			}
			expr = expr[2:]
			continue
		}

		switch expr[0] {
		case '[', ']', '.', ',':
			break Loop
		}

		buf.WriteByte(expr[0])
		expr = expr[1:]
	}

	return buf.String(), expr, nil
}
