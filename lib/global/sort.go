package global

import (
	"errors"
	"fmt"
	gosort "sort"

	"github.com/dcaiafa/bag3l/internal/stub"
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/dcaiafa/bag3l/lib/core"
)

var errSortListChanged = errors.New(
	"sort: the list was changed while it was being sorted")

type sortExpr struct {
	pathExpr *core.PathExpr
	desc     bool
}

type sorter struct {
	m     *vm.VM
	arr   *vm.List
	err   error
	less  vm.Value
	exprs []*sortExpr
}

func (s *sorter) Len() int {
	return s.arr.Len()
}

func (s *sorter) Less(i, j int) bool {
	if s.err != nil || !s.inRange(i, j) {
		return false
	}

	a := s.arr.Get(i)
	b := s.arr.Get(j)

	if len(s.exprs) > 0 {
		for i, expr := range s.exprs {
			a, err := expr.pathExpr.Eval(s.m, a)
			if err != nil {
				s.err = err
				return false
			}
			b, err := expr.pathExpr.Eval(s.m, b)
			if err != nil {
				s.err = err
				return false
			}
			if a == nil && b == nil {
				continue
			}
			if a == nil {
				return !expr.desc
			}
			if b == nil {
				return expr.desc
			}

			if i < len(s.exprs)-1 {
				areEq, err := core.EvalCmpOp(s.m, vm.OpEq, a, b)
				if err != nil {
					s.err = err
					return false
				}
				if areEq {
					continue
				}
			}

			op := vm.OpLT
			if expr.desc {
				op = vm.OpGT
			}
			res, err := core.EvalCmpOp(s.m, op, a, b)
			if err != nil {
				s.err = err
				return false
			}
			if res || i == len(s.exprs)-1 {
				return res
			}

			// Keys are a tie as well when neither goes before the other, which ==
			// does not say for a type that has an order and no eq.
			res, err = core.EvalCmpOp(s.m, op, b, a)
			if err != nil {
				s.err = err
				return false
			}
			if res {
				return false
			}
		}
		// Neither value has a key by the last path expression, and they are a tie
		// by the others.
		return false
	}

	if s.less != nil {
		res, err := s.m.Call(s.less, []vm.Value{a, b}, 1)
		if err != nil {
			s.err = err
			return false
		}
		isLess, ok := res[0].(vm.Bool)
		if !ok {
			s.err = fmt.Errorf(
				"sort: the comparison function must return a Bool, but returned %v",
				vm.TypeName(res[0]))
			return false
		}
		return isLess.Bool()
	}

	if a == nil {
		return b != nil
	}
	if b == nil {
		return false
	}

	res, err := core.EvalCmpOp(s.m, vm.OpLT, a, b)
	if err != nil {
		s.err = err
		return false
	}

	return res
}

func (s *sorter) Swap(i, j int) {
	if !s.inRange(i, j) {
		return
	}

	t := s.arr.Get(i)
	s.arr.Put(i, s.arr.Get(j))
	s.arr.Put(j, t)
}

// inRange reports whether i and j are indexes of the list. The sort was told the
// length of the list when it started. No builtin makes a list shorter, but a
// native of a Go program that embeds the VM could do it while it compares values:
// the sort then fails.
func (s *sorter) inRange(i, j int) bool {
	n := s.arr.Len()
	if i < n && j < n {
		return true
	}
	if s.err == nil {
		s.err = errSortListChanged
	}
	return false
}

// REVISIT: stubgen cannot express a variadic parameter (the path expressions)
// that shares its position with another overload (the callable); arguments
// are dispatched by hand.
func sort0(m *vm.VM, v vm.Value, args []vm.Value) (*vm.List, error) {
	arr, err := core.ListFromIter(m, v)
	if err != nil {
		return nil, err
	}

	s := &sorter{
		m:   m,
		arr: arr,
	}

	if len(args) >= 1 {
		_, isPath := args[0].(vm.String)
		switch {
		case vm.IsCallable(args[0]):
			s.less = args[0]
			if len(args) != 1 {
				return nil, stub.ErrTooManyArgs
			}

		case isPath:
			s.exprs = make([]*sortExpr, 0, len(args))
			for _, arg := range args {
				sortExpr := new(sortExpr)
				var extra string
				sortExpr.pathExpr, extra, err = core.ParsePathExpr(arg)
				if err != nil {
					return nil, err
				}
				if len(extra) != 0 {
					if extra == "d" {
						sortExpr.desc = true
					} else if extra != "a" {
						return nil, fmt.Errorf("invalid sort qualifier %q", extra)
					}
				}
				s.exprs = append(s.exprs, sortExpr)
			}
		}
	}

	gosort.Stable(s)

	if s.err != nil {
		return nil, s.err
	}

	return arr, nil
}
