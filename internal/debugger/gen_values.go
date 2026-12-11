package debugger

import (
	"fmt"
	"strconv"

	"github.com/dcaiafa/bag3l/internal/vm"
)

// This file is the children of a generator (specs/debugger.md, section 12.2): what a Handle
// that the Variable of a generator carries stands for, and the assignment of one of them.
// The summary of a generator, iterator (suspended at main.b3:7), is in values.go; the scope
// that its handles are evaluated in, and when they are refused, in gen_scope.go.
//
// A generator (*vm.ILIterator) has these children, in this order:
//
//	state     where the generator is: "not started", "suspended at main.b3:7" ("suspended"
//	          if the position of its yield is not known), "running" or "finished". The VM
//	          does not tell a generator that ran to its end from one that failed or was
//	          closed before it, so "closed" is never shown. It is what the summary has
//	          between its parentheses
//	function  the function the user wrote, as a function is shown: func gen (main.b3:3).
//	          For the body of a generator the VM has made one, it is the function around
//	          it (frames_names.go)
//	locals    only while it is suspended, which is the one state in which the VM gives it
//	          a frame: the variables that the Locals scope of a frame at its yield would
//	          list, which are its named locals in scope there and the captures that stand
//	          for its parameters, first. They are read from the generator's own stack, and
//	          written there (SetChild)
//	defers    the number of its pending defers, as an integer; none while it is running
//
// While a generator runs, its body is a frame of the coroutine that runs it, which Frames
// names <function> (iterator), and its locals and its defers are those of that frame (the
// Locals scope and the Registers): the ip, the stack and the defers that the generator
// itself saved are stale. So as a value it has the first two children only. A generator
// that has not started has no stack yet, and one that has finished has none left (its
// defers have run): neither has locals, and both show their defers as 0.
//
// A local that has the name of one of the three children of a generator's own is shown
// with " (local)" after it, so that the names of the children are one each, and every local
// can be named when it is set: "state (local)". The children have no evaluate name, and
// neither has anything below them: there is no expression, in the scope of the frame that
// the generator is a variable of, that means the variable of a generator. (A variable that
// is set is evaluated in the scope of the generator: SetChildExpr.)
//
// The captures of the body of a generator that are variables of the functions around it,
// and not parameters of the generator, are not children: spec 12.2 lists none. An
// expression in the scope of the generator reads them all the same.

// The names of the children that a generator has of its own.
const (
	genStateName    = "state"
	genFunctionName = "function"
	genDefersName   = "defers"

	// genStateType is the Type of the state: it is not a value of the language.
	genStateType = "state"

	// genLocalSuffix goes after the name of a local that has the name of a child of its
	// generator's own.
	genLocalSuffix = " (local)"

	// genFirstLocal is the ordinal of the first local: after the state and the function.
	genFirstLocal = 2
)

// GeneratorState returns where a generator is, as the data view says it: the state of the
// ILIteratorInfo, and for a generator that is suspended the position of the yield that it
// is suspended at. It is the state child of the generator, and the text between the
// parentheses of its summary.
func (r *valueRenderer) GeneratorState(info vm.ILIteratorInfo) string {
	if info.State != vm.ILIteratorSuspended {
		return info.State.String()
	}
	// The generator continues after the yield it is suspended at, and the instruction
	// before is the yield.
	if r.index != nil {
		loc, ok := r.index.LocationOf(info.Fn, info.SavedIP-1)
		if ok && loc.Line > 0 {
			return "suspended at " + loc.File + ":" + strconv.Itoa(loc.Line)
		}
	}
	return "suspended"
}

// generatorView is a generator as the data view shows it at one moment: what it says of
// itself, and its locals, which only a generator that is suspended has.
type generatorView struct {
	Info vm.ILIteratorInfo

	// Locals are the variables of the generator, as they are shown: named as the children
	// are, and with no evaluate name.
	Locals descList
}

// newGeneratorView reads a generator. If its frame cannot be read, which only a VM that
// is not where the inspection API assumes it is gives, the view has what the generator
// says of itself, and no locals, and the error is returned.
func newGeneratorView(it *vm.ILIterator) (generatorView, error) {
	view := generatorView{Info: it.DebugInfo()}
	if view.Info.State != vm.ILIteratorSuspended {
		return view, nil
	}
	df, info, err := suspendedFrame(it)
	if err != nil {
		return view, err
	}
	frameLocals := buildFrameVars(nil, df, info).Locals
	view.Locals = make(descList, len(frameLocals))
	for i, d := range frameLocals {
		switch d.Name {
		case genStateName, genFunctionName, genDefersName:
			d.Name += genLocalSuffix
		}
		d.EvalName = ""
		view.Locals[i] = d
	}
	return view, nil
}

// HasDefers reports whether the generator has a child for its pending defers: it has not
// while it runs.
func (v generatorView) HasDefers() bool {
	return v.Info.State != vm.ILIteratorRunning
}

// Len is the number of children.
func (v generatorView) Len() int {
	n := genFirstLocal + len(v.Locals)
	if v.HasDefers() {
		n++
	}
	return n
}

// FindLocal returns the ordinal of the child that is the local called name, which is its
// position among the children.
func (v generatorView) FindLocal(name string) (ordinal int, ok bool) {
	for i := range v.Locals {
		if v.Locals[i].Name == name {
			return genFirstLocal + i, true
		}
	}
	return 0, false
}

// generatorChildCount returns the number of children of a generator, for paging. It
// never panics.
func generatorChildCount(it *vm.ILIterator) (n int) {
	defer func() {
		if recover() != nil {
			n = genFirstLocal
		}
	}()
	// A view that could not read the locals has none, and is the right count of what is
	// there: Children is the one that reports why.
	view, _ := newGeneratorView(it)
	return view.Len()
}

// generatorChildren returns a page of the children of the generator that entry stands for.
// h is its handle.
func (e *Engine) generatorChildren(h Handle, entry handleEntry, start, count int, f ValueFormat) ([]Variable, error) {
	view, err := newGeneratorView(entry.Value.(*vm.ILIterator))
	if err != nil {
		return nil, err
	}
	lo, hi := pageRange(start, count, view.Len())
	vars := make([]Variable, 0, hi-lo)
	for i := lo; i < hi; i++ {
		vars = append(vars, e.generatorChild(h, view, i, f))
	}
	return vars, nil
}

// generatorChild describes the child at ordinal i of a generator.
func (e *Engine) generatorChild(h Handle, view generatorView, i int, f ValueFormat) Variable {
	switch {
	case i == 0:
		return Variable{
			Name:     genStateName,
			Value:    e.values.GeneratorState(view.Info),
			Type:     genStateType,
			Kind:     KindField,
			ReadOnly: true,
		}
	case i == 1:
		return e.generatorFunction(h, view.Info, f)
	case i < genFirstLocal+len(view.Locals):
		return e.scopeVariable(h, i, view.Locals[i-genFirstLocal], f)
	}
	return Variable{
		Name:     genDefersName,
		Value:    strconv.Itoa(view.Info.PendingDefers),
		Type:     TypeName(vm.NewInt(0)),
		Kind:     KindField,
		ReadOnly: true,
	}
}

// generatorFunction describes the function child of a generator: the function that the
// user wrote, and not the body of it that the compiler made.
func (e *Engine) generatorFunction(h Handle, info vm.ILIteratorInfo, f ValueFormat) Variable {
	var fn vm.Value
	if info.Fn != nil {
		fn = userFn(info.Fn)
	}
	v := e.newVariable(h, 1, genFunctionName, fn, KindField, "", f)
	v.ReadOnly = true
	return v
}

// setGeneratorChild assigns a child of a generator. Only a local can be assigned, and only
// through a handle that was given out for the generator as it is: one that it has run
// since is refused with ErrGeneratorChanged, and nothing is written (gen_scope.go).
func (e *Engine) setGeneratorChild(h Handle, entry handleEntry, name string, value vm.Value, f ValueFormat) (Variable, error) {
	if name == genStateName || name == genFunctionName {
		return Variable{}, fmt.Errorf("%w: %s", ErrReadOnly, name)
	}
	err := entry.Gen.Check()
	if err != nil {
		return Variable{}, err
	}

	view, err := newGeneratorView(entry.Value.(*vm.ILIterator))
	if err != nil {
		return Variable{}, err
	}
	if name == genDefersName && view.HasDefers() {
		return Variable{}, fmt.Errorf("%w: %s", ErrReadOnly, name)
	}
	ordinal, ok := view.FindLocal(name)
	if !ok {
		return Variable{}, fmt.Errorf("%w: %q in a generator that is %s", ErrNoSuchChild, name, view.Info.State)
	}
	d := view.Locals[ordinal-genFirstLocal]
	if d.Set == nil {
		return Variable{}, fmt.Errorf("%w: %s", ErrReadOnly, name)
	}
	err = d.Set(value)
	if err != nil {
		return Variable{}, fmt.Errorf("cannot set %s: %w", name, err)
	}
	return e.scopeVariable(h, ordinal, d, f), nil
}
