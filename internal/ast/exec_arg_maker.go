package ast

import "fmt"

type execArgMaker struct {
	partial Expr
	expand  bool
	args    []*ArrayElement
}

func (t *execArgMaker) Reserve(n int) {
	t.args = make([]*ArrayElement, 0, n)
}

func (t *execArgMaker) AddArg(arg Expr) error {
	_, isSep := arg.(*ExecWS)
	if !isSep && arg != nil {
		var expandExpr *ExecExpand
		var expand bool
		if expandExpr, expand = arg.(*ExecExpand); expand {
			arg = expandExpr.Expr
		}

		if t.partial == nil {
			t.partial = arg
			t.expand = expand
		} else {
			if expand || t.expand {
				return fmt.Errorf("cannot expand complex argument")
			}
			t.partial = &BinaryExpr{
				Left:  t.partial,
				Right: arg,
				Op:    BinOpPlus,
			}
		}
	} else if t.partial != nil {
		elem := &ArrayElement{
			Val:    t.partial,
			Expand: t.expand,
		}
		t.args = append(t.args, elem)
		t.partial = nil
	}
	return nil
}

func (t *execArgMaker) ArrayLiteral() *ArrayLiteral {
	return &ArrayLiteral{
		Block: &ArrayElementBlock{
			Elements: t.args,
		},
	}
}
