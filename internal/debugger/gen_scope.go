package debugger

import (
	"context"
	"errors"
	"fmt"

	"github.com/dcaiafa/bag3l/internal/vm"
)

// This file is the scope that a generator is for the handles that belong to it
// (specs/debugger.md, section 12.2). The children of a generator are in gen_values.go.
//
// # Which scope
//
// The frame of a generator that is suspended is on no call stack: the VM gives it a
// stack of its own, and no frame id names it. A handle cannot say "the frame at index i
// of coroutine c" for its variables, which is how the handle of a frame's scope says it.
// So the handle of a generator, and every handle of what is reached from its locals (a
// list that a local holds, the elements of that list), carries the generator
// (handleEntry.Gen). SetChildExpr evaluates an expression for such a handle in the scope
// of the generator, which has the variables that the data view shows as its children,
// and not in the scope of the frame that the generator was found in.
//
// # Which state
//
// A handle also carries the state the generator was in when the handle was given out:
// how many times it had been resumed, and what state it was in. What a handle says of the
// variables of a generator (their names, which of them there are, which slot of its stack
// each is) is true of that state only. Evaluations run in a stop, and one of them can
// resume the generator, to the same yield again as a loop does, or close it, so by the time
// that a client writes through a handle that it got earlier the generator can be somewhere
// else, or be finished. Check says whether it has changed. What writes the variables of a
// generator (SetChild on its children, and the evaluation of SetChildExpr in its scope)
// refuses with ErrGeneratorChanged if it has, and writes nothing. Reads are not refused:
// they show the generator as it is. Asking for the variable again gives a new handle, for
// the generator as it is (sameEntry), which writes.
//
// The evaluation of the engine follows the same rule for what it copied out of a
// generator's slots: it does not write the copies back if the expression resumed it
// (evalTarget.resumed).

// ErrGeneratorChanged is returned by SetChild and SetChildExpr for a handle that
// belongs to a generator that has changed since the handle was given out: it has been
// resumed, so it is suspended at another yield, or at the same one again, or it has
// finished or been closed. Nothing was written. An expression that was to be evaluated
// in its scope was not, unless it was that expression that changed the generator. Ask for
// the variable again (Scopes, Children): the new handle is for the generator as it is.
var ErrGeneratorChanged = errors.New("debugger: the generator has changed since the handle was given out")

// genScope identifies a generator and the state it was in. It is comparable, and sameEntry
// compares entries by it, so that a generator that has changed is not the one that an old
// handle stands for.
type genScope struct {
	// Iter is the generator, or nil for none.
	Iter *vm.ILIterator

	// Resumes and State are what the generator said of itself (ILIteratorInfo). Resumes
	// counts every resume, so a generator that is suspended at the same yield again has
	// another count, and State tells a generator that was closed, which changes it and
	// not the count.
	Resumes uint64
	State   vm.ILIteratorState
}

// genScopeOf returns the generator scope of a handle for the value v: that of v itself if
// it is a generator, in the state it is in now, and otherwise inherited, which is that of
// the handle it was reached from.
func genScopeOf(v vm.Value, inherited genScope) genScope {
	it, ok := v.(*vm.ILIterator)
	if !ok || it == nil {
		return inherited
	}
	info := it.DebugInfo()
	return genScope{Iter: it, Resumes: info.Resumes, State: info.State}
}

// childGen returns the generator scope of the child entry of the handle whose entry is at
// parentIndex of the table (an index that is not one has no scope to give).
func (t *handleTable) childGen(parentIndex int, entry handleEntry) genScope {
	var inherited genScope
	if parentIndex >= 0 && parentIndex < len(t.entries) {
		inherited = t.entries[parentIndex].Gen
	}
	return genScopeOf(entry.Value, inherited)
}

// Check returns nil if the generator is as it was when the scope was taken, and an error
// that satisfies errors.Is(err, ErrGeneratorChanged) if it is not. A scope of no generator
// is not as it was.
func (g genScope) Check() error {
	if g.Iter == nil {
		return fmt.Errorf("%w: the handle belongs to no generator", ErrGeneratorChanged)
	}
	now := g.Iter.DebugInfo()
	if now.Resumes == g.Resumes && now.State == g.State {
		return nil
	}
	return fmt.Errorf("%w (it was %s at resume %d, and is %s at resume %d)",
		ErrGeneratorChanged, g.State, g.Resumes, now.State, now.Resumes)
}

// suspendedFrame returns the frame of a generator that is suspended, and its description,
// which is what the data view and an expression see of it. The ip is that of the yield
// that the generator is suspended at, and not the saved one, which is the instruction
// after it: when the yield is the last statement of a block, as it is in a loop, that
// instruction is outside the block, and the variables that the block declares would not be
// in scope there. It is what the instruction of a frame that is not the innermost is: the
// one that it is running. ErrNotSuspended (vm) is the error for any other state.
func suspendedFrame(it *vm.ILIterator) (vm.DebugFrame, vm.DebugFrameInfo, error) {
	df, err := it.DebugFrame()
	if err != nil {
		return vm.DebugFrame{}, vm.DebugFrameInfo{}, err
	}
	info, err := df.Info()
	if err != nil {
		return vm.DebugFrame{}, vm.DebugFrameInfo{}, err
	}
	info.IP--
	return df, info, nil
}

// evalForHandle evaluates expr, an expression, in the scope that the children of a handle
// are in: that of the generator that the handle belongs to, if it belongs to one, and that
// of its frame otherwise. It is the evaluation of SetChildExpr, and runs in a stop. A
// generator that has changed since the handle was given out is not the scope that the
// handle was for: the expression is not evaluated (ErrGeneratorChanged).
func (e *Engine) evalForHandle(ctx context.Context, entry handleEntry, expr string) (vm.Value, error) {
	if entry.Gen.Iter == nil {
		value, _, err := e.evalInStop(ctx, entry.Frame, expr, evalExpression, 0)
		return value, err
	}

	err := entry.Gen.Check()
	if err != nil {
		return nil, err
	}
	target, err := e.evalTargetOfGenerator(entry.Gen.Iter)
	if err != nil {
		return nil, err
	}
	value, _, err := e.evalIn(ctx, target, expr, evalExpression, 0)
	return value, err
}
