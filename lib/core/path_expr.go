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
	fn  vm.Callable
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
	return evalPathOp(v, e.ops)
}

func evalPathOp(v vm.Value, ops []pathOp) (vm.Value, error) {
	if len(ops) == 0 {
		return v, nil
	}

	indexable, ok := v.(vm.Indexable)
	if !ok {
		return nil, nil
	}

	var err error
	var child vm.Value
	if ops[0].member.String() != "" {
		child, _, err = indexable.Index(ops[0].member)
		if err != nil {
			return nil, nil
		}
	} else {
		child, _, err = indexable.Index(ops[0].index)
		if err != nil {
			return nil, nil
		}
	}

	return evalPathOp(child, ops[1:])
}

// ParsePathExpr parses a path expression that can have a qualifier, which is
// the text after a ',' as in ".age,d". The expression is a function or a string
// that names a path. The qualifier is returned as it is written, for the caller
// to check, and is empty when there is none.
func ParsePathExpr(v vm.Value) (*PathExpr, string, error) {
	return parsePathExpr(v, true)
}

// ParseUnqualifiedPathExpr parses a path expression that takes no qualifier: a
// function, or a string that names a path and has no unescaped ','.
func ParseUnqualifiedPathExpr(v vm.Value) (*PathExpr, error) {
	expr, _, err := parsePathExpr(v, false)
	return expr, err
}

func parsePathExpr(v vm.Value, allowQualifier bool) (*PathExpr, string, error) {
	callable, ok := v.(vm.Callable)
	if ok {
		return &PathExpr{fn: callable}, "", nil
	}

	exprValue, ok := v.(vm.String)
	if !ok {
		return nil, "", fmt.Errorf(
			"path expression must be a string or a function")
	}

	expr := exprValue.String()

	var ops []pathOp
	var qualifier string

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
			if !allowQualifier {
				return nil, "", fmt.Errorf(
					"path expression cannot have a ',': a qualifier is only valid in sort")
			}
			qualifier = expr[1:]
			break
		} else {
			terms := "'.' or '['"
			if allowQualifier {
				terms = "'.', ',' or '['"
			}
			return nil, "", fmt.Errorf("path expression term must start with %s", terms)
		}
	}

	return &PathExpr{ops: ops}, qualifier, nil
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
