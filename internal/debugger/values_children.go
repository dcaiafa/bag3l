package debugger

import (
	"fmt"
	"math"
	"slices"
	"strconv"

	"github.com/dcaiafa/bag3l/internal/vm"
)

// This file is the children of values: what a Handle that a Variable carries
// stands for, one level at a time (Children), and the assignment of one of them
// (SetChild). The kinds are those of handles.go, and Children documents what each
// has.

// valueChildren returns a page of the children of the collection that entry stands
// for. h is its handle.
func (e *Engine) valueChildren(h Handle, entry handleEntry, start, count int, f ValueFormat) ([]Variable, error) {
	switch entry.Kind {
	case hkList:
		return e.listChildren(h, entry, start, count, f), nil
	case hkMap:
		return e.mapChildren(h, entry, start, count, f), nil
	case hkClosure:
		return e.closureChildren(h, entry, start, count, f), nil
	case hkError:
		return e.errorChildren(h, entry, start, count, f), nil
	case hkErrorStack:
		return errorStackChildren(entry, start, count), nil
	case hkBox:
		return e.boxChildren(h, entry, start, count, f), nil
	case hkString:
		return stringChildren(entry, start, count), nil
	case hkGenerator:
		return e.generatorChildren(h, entry, start, count, f)
	case hkObject:
		return e.objectChildren(h, entry, start, count, f), nil
	}
	return nil, fmt.Errorf("%w: %d is a frame id, not a variables reference", ErrInvalidHandle, int(h))
}

// pageOf returns the part of vars that a request for a page of a collection of that
// size asks for.
func pageOf(vars []Variable, start, count int) []Variable {
	lo, hi := pageRange(start, count, len(vars))
	return vars[lo:hi]
}

// indexName is the name of element i of a list: [i].
func indexName(i int) string {
	return "[" + strconv.Itoa(i) + "]"
}

// parseIndexName returns the index that a name of the form [i] says.
func parseIndexName(name string) (int, bool) {
	n := len(name)
	if n < 3 || name[0] != '[' || name[n-1] != ']' {
		return 0, false
	}
	i, err := strconv.Atoi(name[1 : n-1])
	return i, err == nil
}

// elementVariable describes element i of the list that entry stands for.
func (e *Engine) elementVariable(h Handle, entry handleEntry, i int, v vm.Value, f ValueFormat) Variable {
	return e.newVariable(h, i, indexName(i), v, KindElement, evalIndex(entry.EvalName, i), f)
}

// listChildren returns a page of the elements of a list, reading only the page. The
// elements of $ret are read-only.
func (e *Engine) listChildren(h Handle, entry handleEntry, start, count int, f ValueFormat) []Variable {
	l := entry.Value.(*vm.List)
	readOnly := e.isStepReport(l)
	lo, hi := pageRange(start, count, l.Len())
	vars := make([]Variable, 0, hi-lo)
	for i := lo; i < hi; i++ {
		v := e.elementVariable(h, entry, i, l.Get(i), f)
		v.ReadOnly = readOnly
		vars = append(vars, v)
	}
	return vars
}

// entryVariable describes the entry of a map that is at position ordinal, in
// insertion order, with the key k.
func (e *Engine) entryVariable(h Handle, entry handleEntry, ordinal int, k, v vm.Value, f ValueFormat) Variable {
	return e.newVariable(h, ordinal, e.values.keyName(k), v, KindEntry, evalKey(entry.EvalName, k), f)
}

// mapChildren returns a page of the entries of a map, in the order they were
// inserted. The map has no way to start in the middle, so the page costs the
// entries up to its end.
func (e *Engine) mapChildren(h Handle, entry handleEntry, start, count int, f ValueFormat) []Variable {
	m := entry.Value.(*vm.Map)
	lo, hi := pageRange(start, count, m.Len())
	vars := make([]Variable, 0, hi-lo)
	i := 0
	m.ForEach(func(k, v vm.Value) bool {
		if i >= hi {
			return false
		}
		if i >= lo {
			vars = append(vars, e.entryVariable(h, entry, i, k, v, f))
		}
		i++
		return true
	})
	return vars
}

// closureChildren returns a page of the captures of a closure, by the names the
// function's debug table gives them. They are read-only.
func (e *Engine) closureChildren(h Handle, entry handleEntry, start, count int, f ValueFormat) []Variable {
	c := entry.Value.(*vm.Closure)
	caps := c.DebugCaptures()
	var infos []vm.CaptureInfo
	fn := c.DebugFn()
	if fn != nil {
		infos = fn.DebugInfo().Captures
	}

	lo, hi := pageRange(start, count, len(caps))
	vars := make([]Variable, 0, hi-lo)
	for i := lo; i < hi; i++ {
		var v Variable
		name := captureName(infos, i)
		content, err := caps[i].DebugGet()
		if err != nil {
			v = Variable{Name: name, Value: "<unavailable: " + limitedText(err.Error()) + ">"}
		} else {
			v = e.newVariable(h, i, name, content, KindCapture, "", f)
		}
		v.Kind = KindCapture
		v.ReadOnly = true
		vars = append(vars, v)
	}
	return vars
}

// captureName returns the name of capture i of a function: the one the debug table
// gives it, or capture<i> for one it does not describe.
func captureName(infos []vm.CaptureInfo, i int) string {
	for _, ci := range infos {
		if ci.Index == i {
			return ci.Name
		}
	}
	return "capture" + strconv.Itoa(i)
}

// The ordinals of the children of an error in the handle table, which do not depend
// on which of them the error has.
const (
	errorMessageOrdinal = iota
	errorDataOrdinal
	errorStackOrdinal
)

// errorChildNames returns the names of the children of an error, in order: message,
// data if it carries any, and stack. The first two are the fields of the error in the
// language (RuntimeError.Index), and stack is the debugger's own.
func errorChildNames(re *vm.RuntimeError) []string {
	names := []string{"message"}
	if re.Data() != nil {
		names = append(names, "data")
	}
	return append(names, "stack")
}

// errorChildren returns a page of the fields of an error: message, data if it carries
// any, and stack, the raise-site stack. They are read-only.
func (e *Engine) errorChildren(h Handle, entry handleEntry, start, count int, f ValueFormat) []Variable {
	re := entry.Value.(*vm.RuntimeError)

	field := func(ordinal int, name string, v vm.Value) Variable {
		child := e.newVariable(h, ordinal, name, v, KindField, evalField(entry.EvalName, name), f)
		child.ReadOnly = true
		return child
	}

	vars := []Variable{field(errorMessageOrdinal, "message", vm.NewString(re.Message()))}
	if re.Data() != nil {
		vars = append(vars, field(errorDataOrdinal, "data", re.Data()))
	}

	n := len(re.Stack)
	stack := Variable{
		Name:         "stack",
		Value:        "stack(" + strconv.Itoa(n) + ")",
		Type:         "stack",
		IndexedCount: n,
		Kind:         KindField,
		ReadOnly:     true,
	}
	if n > 0 {
		stack.Handle = e.handles.Child(h, errorStackOrdinal, handleEntry{Kind: hkErrorStack, Value: re})
	}
	return pageOf(append(vars, stack), start, count)
}

// errorStackChildren returns a page of the frames of the raise-site stack of an
// error, innermost first, as the runtime prints them. They are read-only.
func errorStackChildren(entry handleEntry, start, count int) []Variable {
	re := entry.Value.(*vm.RuntimeError)
	lo, hi := pageRange(start, count, len(re.Stack))
	vars := make([]Variable, 0, hi-lo)
	for i := lo; i < hi; i++ {
		vars = append(vars, Variable{
			Name:     indexName(i),
			Value:    limitedText(re.Stack[i].String()),
			Type:     "frame",
			Kind:     KindElement,
			ReadOnly: true,
		})
	}
	return vars
}

// boxChildren returns the content of a box of the IL stack: the one child, value.
func (e *Engine) boxChildren(h Handle, entry handleEntry, start, count int, f ValueFormat) []Variable {
	box := entry.Value.(vm.ValueRef)
	content, err := box.DebugGet()
	var v Variable
	if err != nil {
		v = Variable{Name: "value", Value: "<unavailable: " + limitedText(err.Error()) + ">", Kind: KindField}
	} else {
		v = e.newVariable(h, 0, "value", content, KindField, "", f)
	}
	return pageOf([]Variable{v}, start, count)
}

// stringChildren returns the full text of a string that a summary cut: the one
// child, full, which is quoted like the summary and cut only at maxFullTextRunes.
func stringChildren(entry handleEntry, start, count int) []Variable {
	s := entry.Value.(vm.String).String()
	text, cut := quoteLimit(s, maxFullTextRunes)
	if cut {
		text += cutNote(s)
	}
	return pageOf([]Variable{{
		Name:     "full",
		Value:    text,
		Type:     vm.StrType.String(),
		Kind:     KindField,
		ReadOnly: true,
	}}, start, count)
}

// payloadName is the name of the one child of a value of a type that the program
// created.
const payloadName = "payload"

// objectChildren returns the children of a value of a type that the program created:
// the one child, payload. It is read-only, since a value holds the same payload for as
// long as it lives. It has no evaluate name: unwrap gives the payload, but the program
// can hide that name.
func (e *Engine) objectChildren(h Handle, entry handleEntry, start, count int, f ValueFormat) []Variable {
	obj := entry.Value.(*vm.Object)
	v := e.newVariable(h, 0, payloadName, obj.Payload(), KindField, "", f)
	v.ReadOnly = true
	return pageOf([]Variable{v}, start, count)
}

// setValueChild assigns a child of a collection.
func (e *Engine) setValueChild(h Handle, entry handleEntry, name string, value vm.Value, f ValueFormat) (Variable, error) {
	switch entry.Kind {
	case hkList:
		return e.setListChild(h, entry, name, value, f)
	case hkMap:
		return e.setMapChild(h, entry, name, value, f)
	case hkBox:
		return e.setBoxChild(h, entry, name, value, f)
	case hkString:
		return setStringChild(entry, name, value)
	case hkGenerator:
		return e.setGeneratorChild(h, entry, name, value, f)
	case hkClosure, hkError, hkErrorStack, hkObject:
		if hasReadOnlyChild(entry, name) {
			return Variable{}, fmt.Errorf("%w: %s", ErrReadOnly, name)
		}
		return Variable{}, fmt.Errorf("%w: %q", ErrNoSuchChild, name)
	}
	return Variable{}, fmt.Errorf("%w: %d is a frame id, not a variables reference", ErrInvalidHandle, int(h))
}

// hasReadOnlyChild reports whether a closure, an error, the stack of an error or a
// value of a type that the program created has a child called name, which are all
// read-only.
func hasReadOnlyChild(entry handleEntry, name string) bool {
	switch entry.Kind {
	case hkClosure:
		c := entry.Value.(*vm.Closure)
		var infos []vm.CaptureInfo
		fn := c.DebugFn()
		if fn != nil {
			infos = fn.DebugInfo().Captures
		}
		for i := range c.DebugCaptures() {
			if captureName(infos, i) == name {
				return true
			}
		}
	case hkError:
		return slices.Contains(errorChildNames(entry.Value.(*vm.RuntimeError)), name)
	case hkErrorStack:
		i, ok := parseIndexName(name)
		return ok && i >= 0 && i < len(entry.Value.(*vm.RuntimeError).Stack)
	case hkObject:
		return name == payloadName
	}
	return false
}

// setListChild assigns an element of a list through SetIndex, so the list's own rules
// apply: the index is the one the name says, and the list refuses one that is out of
// range. The elements of $ret are read-only.
func (e *Engine) setListChild(h Handle, entry handleEntry, name string, value vm.Value, f ValueFormat) (Variable, error) {
	l := entry.Value.(*vm.List)
	i, ok := parseIndexName(name)
	if !ok {
		return Variable{}, fmt.Errorf("%w: %q", ErrNoSuchChild, name)
	}
	if e.isStepReport(l) {
		return Variable{}, fmt.Errorf("%w: %s", ErrReadOnly, name)
	}
	err := l.SetIndex(vm.NewInt(int64(i)), value)
	if err != nil {
		return Variable{}, fmt.Errorf("%w: %w", ErrNotAssignable, err)
	}
	return e.elementVariable(h, entry, i, l.Get(i), f), nil
}

// setMapChild assigns an entry of a map through SetIndex. The entry is the first
// that has the name: two keys that are written the same (two different lists of
// one length and contents, say) cannot be told apart, and the first is addressed.
// An entry whose key is NaN is refused: the key is not equal to itself, so SetIndex
// would not find the entry, and would add another one.
func (e *Engine) setMapChild(h Handle, entry handleEntry, name string, value vm.Value, f ValueFormat) (Variable, error) {
	m := entry.Value.(*vm.Map)
	var key vm.Value
	ordinal := -1
	i := 0
	m.ForEach(func(k, v vm.Value) bool {
		if e.values.keyName(k) == name {
			key, ordinal = k, i
			return false
		}
		i++
		return true
	})
	if ordinal < 0 {
		return Variable{}, fmt.Errorf("%w: %q", ErrNoSuchChild, name)
	}
	flt, isFloat := key.(vm.Float)
	if isFloat && math.IsNaN(flt.Float64()) {
		return Variable{}, fmt.Errorf("%w: the key is NaN, which no lookup finds", ErrNotAssignable)
	}

	err := m.SetIndex(key, value)
	if err != nil {
		return Variable{}, fmt.Errorf("%w: %w", ErrNotAssignable, err)
	}
	current, _ := m.Get(key)
	return e.entryVariable(h, entry, ordinal, key, current, f), nil
}

// setBoxChild assigns the content of a box of the IL stack, which every closure that
// shares the variable and the frame that owns it see.
func (e *Engine) setBoxChild(h Handle, entry handleEntry, name string, value vm.Value, f ValueFormat) (Variable, error) {
	box := entry.Value.(vm.ValueRef)
	if name != "value" {
		return Variable{}, fmt.Errorf("%w: %q", ErrNoSuchChild, name)
	}
	err := box.DebugSet(value)
	if err != nil {
		return Variable{}, fmt.Errorf("%w: %w", ErrNotAssignable, err)
	}
	return e.boxChildren(h, entry, 0, 0, f)[0], nil
}

// setStringChild refuses to assign to a string: its full text is read-only, and an
// element of a string is assigned as the program would assign it, which the VM
// refuses because a string can only be read.
func setStringChild(entry handleEntry, name string, value vm.Value) (Variable, error) {
	if name == "full" {
		return Variable{}, fmt.Errorf("%w: %s", ErrReadOnly, name)
	}
	i, ok := parseIndexName(name)
	if !ok {
		return Variable{}, fmt.Errorf("%w: %q", ErrNoSuchChild, name)
	}
	// The refusal runs no code, so it needs no VM.
	var noVM *vm.VM
	err := noVM.SetIndex(entry.Value, vm.NewInt(int64(i)), value)
	if err != nil {
		return Variable{}, fmt.Errorf("%w: %w", ErrNotAssignable, err)
	}
	return Variable{}, fmt.Errorf("%w: strings are immutable", ErrNotAssignable)
}
