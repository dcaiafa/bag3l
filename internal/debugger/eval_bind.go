package debugger

import (
	"errors"
	"fmt"

	"github.com/dcaiafa/bag3l/internal/compiler"
	"github.com/dcaiafa/bag3l/internal/vm"
)

// This file is the part of an evaluation that touches the frame: the scope an
// expression is compiled in, and the binding of the variables it names to the closure
// that it compiled to (specs/debugger.md, section 11.2, steps 1 and 2). The rest of the
// evaluation, and its rules, are in eval.go.

// evalTarget is the frame an expression is evaluated in, as code that is in a stop sees
// it.
type evalTarget struct {
	// df and info are the frame, when it is a frame of Bag3l code: the handle of the
	// inspection API, which finds the frame anew on every call, and its description.
	// info.Fn is nil when there is no variable to see, which is for no frame and for
	// a native frame.
	df   vm.DebugFrame
	info vm.DebugFrameInfo

	// pkg is the package the expression is compiled in: the frame's, and the main
	// package when there is no frame to say.
	pkg *vm.CompiledPackage

	// pseudo are the pseudo-variables that exist for the frame: those that the Locals
	// scope lists at its top.
	pseudo descList

	// iter is the generator whose frame df is, for the scope of a generator that is
	// suspended: its frame is on no call stack, so no frame id names it. before is what
	// the generator was when the target was made. The expression can resume it, and
	// then the slots that were copied in are not those it has now (resumed).
	iter   *vm.ILIterator
	before vm.ILIteratorInfo
}

// evalTargetInStop finds the frame of an evaluation. It runs in a stop. A frame of
// native code has arguments and no variable a name can mean, so it is the scope of the
// program, as is no frame (spec 11.1), with the pseudo-variable of the error that a
// native function raised, which the frame has (err_bp_vars.go).
func (e *Engine) evalTargetInStop(ref frameRef) (evalTarget, error) {
	main := e.prog.MainPackage()
	if ref.none() {
		return evalTarget{pkg: main}, nil
	}

	df, info, err := e.frameInStop(ref)
	if err != nil {
		return evalTarget{}, err
	}
	if info.Fn == nil {
		return evalTarget{pkg: main, pseudo: e.pseudoVars(ref)}, nil
	}
	return evalTarget{
		df:     df,
		info:   info,
		pkg:    info.Fn.Pkg(),
		pseudo: e.pseudoVars(ref),
	}, nil
}

// evalTargetOfGenerator is the scope of a generator that is suspended: the frame that
// the inspection API gives it, with its slots on its own stack and its parameters in
// captures (spec 11.2 step 2), at the yield it is suspended at (suspendedFrame). No frame
// id names such a frame: SetChildExpr reaches it through the handle of a generator
// (evalForHandle). It has no frame of a call stack, so no pseudo-variable.
func (e *Engine) evalTargetOfGenerator(it *vm.ILIterator) (evalTarget, error) {
	before := it.DebugInfo()
	df, info, err := suspendedFrame(it)
	if err != nil {
		return evalTarget{}, err
	}
	return evalTarget{
		df:     df,
		info:   info,
		pkg:    info.Fn.Pkg(),
		iter:   it,
		before: before,
	}, nil
}

// resumed reports whether the generator that is the scope has run since the target was
// made: it is not suspended any more (it finished, or the expression closed it), or it
// was resumed. The count of its resumes says that also when it is suspended at the same
// yield again, as a generator that yields in a loop is after every resume, and the saved
// ip does not.
func (t evalTarget) resumed() bool {
	if t.iter == nil {
		return false
	}
	now := t.iter.DebugInfo()
	return now.State != vm.ILIteratorSuspended || now.Resumes != t.before.Resumes
}

// scope returns the scope that compiler.CompileEval compiles in.
func (t evalTarget) scope() compiler.EvalScope {
	sc := compiler.EvalScope{Pkg: t.pkg}
	if t.info.Fn != nil {
		sc.Fn = t.info.Fn
		sc.IP = t.info.IP
	}
	for _, d := range t.pseudo {
		sc.Pseudo = append(sc.Pseudo, d.Name)
	}
	return sc
}

// bind makes the closure that runs a compiled expression: capture i of the closure is
// the variable prog.Captures[i], bound as spec 11.2 step 2 says.
//
//   - A pseudo-variable is a box of its own that holds its value, which the compiler
//     does not let an expression assign. One whose value is a list ($ret) is read-only
//     as well, its elements too, and the compiler does not know: the box holds a shallow
//     copy of the list, made for this evaluation, so that what the expression writes
//     to its elements is lost with the copy and does not reach the engine's own list.
//   - A capture of the frame, and a parameter or a local that is lifted, are bound to the
//     box that the frame has, so the expression and the program share the variable, and
//     a closure that the expression makes and that outlives it still does.
//   - Any other parameter or local is copied in: it is read into a box of its own, which
//     the returned copies write back to the variable after the evaluation.
//
// A lifted parameter or local that holds no box is bound as one that is not lifted: its
// declaration has not run (and Var then says so), or the prologue has not boxed the
// argument yet, which Var reads as the argument it still is. Nothing has been changed
// when it fails.
func (t evalTarget) bind(prog *compiler.EvalProgram) (*vm.Closure, *evalCopies, error) {
	boxes := make([]vm.ValueRef, len(prog.Captures))
	var copies evalCopies
	var frameCaps []vm.ValueRef

	for i, c := range prog.Captures {
		switch c.Kind {
		case compiler.EvalVarPseudo:
			found, ok := t.pseudo.Find(c.Name)
			if !ok {
				return nil, nil, fmt.Errorf("debugger: no pseudo-variable %s in the frame", c.Name)
			}
			v, err := t.pseudo.At(found).Get()
			if err != nil {
				return nil, nil, fmt.Errorf("cannot read %s: %w", c.Name, err)
			}
			list, isList := v.(*vm.List)
			if isList {
				given := copyList(list)
				copies.lists = append(copies.lists, evalListCopy{own: list, given: given})
				v = given
			}
			boxes[i] = vm.NewValueRef(&v)

		case compiler.EvalVarCapture:
			if frameCaps == nil {
				var err error
				frameCaps, err = t.df.Captures()
				if err != nil {
					return nil, nil, fmt.Errorf("cannot read the captures of the frame: %w", err)
				}
			}
			if c.Index < 0 || c.Index >= len(frameCaps) {
				return nil, nil, fmt.Errorf("cannot read %s: %w: %d (the frame has %d)",
					c.Name, vm.ErrNoSuchCapture, c.Index, len(frameCaps))
			}
			boxes[i] = frameCaps[c.Index]

		case compiler.EvalVarParam, compiler.EvalVarLocal:
			box, copied, err := t.bindVariable(c)
			if err != nil {
				return nil, nil, err
			}
			boxes[i] = box
			if copied != nil {
				copies.vars = append(copies.vars, *copied)
			}

		default:
			return nil, nil, fmt.Errorf("debugger: cannot bind %s, a variable of kind %v", c.Name, c.Kind)
		}
	}
	return vm.NewClosure(prog.Fn, boxes), &copies, nil
}

// bindVariable binds a parameter or a local of the frame. It returns the box, and, for a
// variable that is copied in, the copy to write back.
func (t evalTarget) bindVariable(c compiler.EvalCapture) (vm.ValueRef, *evalCopy, error) {
	slot, origin := vm.SlotLocal, vm.VarOrigin{Kind: vm.OriginLocal, Index: c.Index}
	if c.Kind == compiler.EvalVarParam {
		slot, origin = vm.SlotArg, vm.VarOrigin{Kind: vm.OriginParam, Index: c.Index}
	}

	if c.Lifted {
		raw, err := t.df.Slot(slot, c.Index)
		if err != nil {
			return vm.ValueRef{}, nil, fmt.Errorf("cannot read %s: %w", c.Name, err)
		}
		box, isBox := raw.(vm.ValueRef)
		if isBox {
			return box, nil, nil
		}
	}

	v, err := t.df.Var(origin)
	if err != nil {
		return vm.ValueRef{}, nil, fmt.Errorf("cannot read %s: %w", c.Name, err)
	}
	box := vm.NewValueRef(&v)
	return box, &evalCopy{name: c.Name, origin: origin, box: box}, nil
}

// evalCopy is a variable of the frame that was copied into a box for an evaluation.
type evalCopy struct {
	name   string
	origin vm.VarOrigin
	box    vm.ValueRef
}

// evalCopies are what an evaluation was given in place of what the frame and the engine
// have: the copies that bind made.
type evalCopies struct {
	// vars are the variables of the frame that were copied in, to be copied out.
	vars []evalCopy

	// lists are the lists of pseudo-variables that the expression got a copy of.
	lists evalListCopies
}

// writeBack stores what each box holds in its variable, found again in the frame, which
// is what the program sees from now on. It stores all of them, also those that the
// expression did not change, and returns the failures of the ones it could not store,
// which are not expected: the world is stopped, so the frame is where it was.
func (c *evalCopies) writeBack(df vm.DebugFrame) error {
	var errs []error
	for _, cp := range c.vars {
		err := df.SetVar(cp.origin, *cp.box.Ref)
		if err != nil {
			errs = append(errs, fmt.Errorf("cannot write %s back: %w", cp.name, err))
		}
	}
	return errors.Join(errs...)
}

// evalListCopy is the copy of the list of a pseudo-variable that an expression was
// given: own is the engine's list, which the data view shows and which is read-only, and
// given is what the expression got instead.
type evalListCopy struct {
	own   *vm.List
	given *vm.List
}

// evalListCopies are the copies of the lists of the pseudo-variables that an expression
// got.
type evalListCopies []evalListCopy

// shown returns the value that a client is shown for v, the value of an expression: v,
// but for a list that is a copy that the expression got, which is the engine's list that
// it is a copy of. An expression whose value is $ret gives $ret, which the Locals scope
// shows as well, and so its elements are as read-only here as they are there. The
// program is given the copy, as is any other value that the expression keeps.
func (c evalListCopies) shown(v vm.Value) vm.Value {
	list, isList := v.(*vm.List)
	if !isList {
		return v
	}
	for _, cp := range c {
		if cp.given == list {
			return cp.own
		}
	}
	return v
}

// copyList returns a new list that has the elements of l: the values are shared, a
// collection that an element holds is the same one.
func copyList(l *vm.List) *vm.List {
	values := make([]vm.Value, l.Len())
	for i := range values {
		values[i] = l.Get(i)
	}
	return vm.NewListWithSlice(values)
}
