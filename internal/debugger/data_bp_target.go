package debugger

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/dcaiafa/bag3l/internal/ast"
	"github.com/dcaiafa/bag3l/internal/compiler"
	"github.com/dcaiafa/bag3l/internal/parser"
	"github.com/dcaiafa/bag3l/internal/token"
	"github.com/dcaiafa/bag3l/internal/vm"
)

// This file finds the location that a client wants to watch (specs/debugger.md, 9.5 and
// 13.3, dataBreakpointInfo), from either of the two things a client has: a variable of the
// data view, named by the handle of its container and its name (WatchTargetOfChild), and
// the text of an lvalue, evaluated in a frame (WatchTargetOfExpr). Both run in a stop,
// and say when the location cannot be watched (NotWatchableError).
//
// # From a variable
//
// The handle says what the container is, and the container what the child is:
//
//   - a scope of a frame: a parameter or a local is in a frame, or in a box if a closure
//     captured it (the slot holds the box); a capture, and a variable of the function that
//     a generator body or a defer is part of, are boxes; a global is a slot of its
//     package. The scope builders say which (varDesc.Watch). The rest of what a scope
//     lists, the extra arguments, the pseudo-variables, the arguments of a native function,
//     the slots of the IL stack and the registers, are not variables of the program, and
//     are refused;
//   - a list: an element; a map: an entry, found by the name that the data view gives it;
//     a closure: one of its captures, which is a box. The elements of $ret are refused;
//   - anything else is refused: the payload of a value of a type that the program
//     created, for one, cannot be assigned, though what is inside it can be watched
//     as a child of its own container. The children of a generator, locals included, are not
//     locations of the program: the generator's frame is on no call stack, and its
//     variables are written through its stack, which the generator moves when it runs.
//
// # From an lvalue
//
// The text is an expression that names a location (the lvalue of a set command): a name,
// `container[index]` or `container.member`. It is compiled as an expression first, so
// that a mistake is reported as the compiler says it; then the name is looked up the way
// an expression looks it up (the compiler's resolver, so that a variable of the frame, a
// capture and a global are what the expression would reach), and the container and the
// index of an element are evaluated, once each, with the side effects an expression has.
// The container is the value, which for a list or a map is the object itself, so the
// watchpoint holds that object, and not the variable that held it.

// watchSrcKind says where the variable that a scope lists is, for a watchpoint.
type watchSrcKind int

const (
	// srcNone is a variable that is not a location a watchpoint can have: the zero
	// value, which every variable has that a scope builder does not describe.
	srcNone watchSrcKind = iota

	// srcVar is a parameter or a local of the frame: Origin says which.
	srcVar

	// srcCapture is a capture of the frame: Index is the capture's.
	srcCapture

	// srcGlobal is a global of Pkg, which Index is the number of.
	srcGlobal
)

// watchSrc is what a scope builder says of where a variable is, so that a watchpoint can
// be made for it without finding the variable again by name.
type watchSrc struct {
	Kind   watchSrcKind
	Origin vm.VarOrigin
	Pkg    *vm.CompiledPackage
	Index  int
}

// newWatchTarget makes the target of a location. The epoch is that of the stop the call
// is made in, so that a location in a frame is told from a later one.
func (e *Engine) newWatchTarget(loc watchLoc, kind WatchKind, desc, scope string) WatchTarget {
	e.mu.Lock()
	epoch := e.watchEpoch
	e.mu.Unlock()
	return WatchTarget{loc: loc, epoch: epoch, kind: kind, desc: desc, scope: scope}
}

// WatchTargetOfChild finds the location of the child of a handle that is called name, which
// is the Name of a Variable that Children returned for it: the variable of a scope, an
// element of a list, an entry of a map or a capture of a closure. It is dataBreakpointInfo
// for a variables reference and a name.
//
// It is valid only while the program is stopped, as the other methods of the data view
// (frames.go), with the errors of those. A name that the handle has no child of is
// ErrNoSuchChild. A location that cannot be watched is a *NotWatchableError, which
// matches ErrNotWatchable, and says why: a function or an import is not a variable, the
// children of a generator and the slots of the IL stack and the registers are not locations
// of the program, the payload of a value of a type that the program created cannot be
// assigned, and an element of $ret is read-only.
func (e *Engine) WatchTargetOfChild(h Handle, name string) (WatchTarget, error) {
	var target WatchTarget
	var ferr error
	err := e.inStop(func() {
		target, ferr = e.watchTargetOfChild(h, name)
	})
	if err != nil {
		return WatchTarget{}, err
	}
	if ferr != nil {
		return WatchTarget{}, ferr
	}
	return target, nil
}

// watchTargetOfChild is WatchTargetOfChild for code that is in a stop already.
func (e *Engine) watchTargetOfChild(h Handle, name string) (WatchTarget, error) {
	entry, err := e.handles.Lookup(int(h))
	if err != nil {
		return WatchTarget{}, err
	}
	switch entry.Kind {
	case hkScope:
		return e.watchTargetOfScopeVar(entry, name)
	case hkList:
		return e.watchTargetOfListChild(entry, name)
	case hkMap:
		return e.watchTargetOfMapChild(entry, name)
	case hkClosure:
		return e.watchTargetOfClosureChild(entry, name)
	case hkGenerator:
		return WatchTarget{}, notWatchable(
			"%s belongs to a generator, whose variables are not locations that can be watched", name)
	case hkBox:
		return WatchTarget{}, notWatchable("%s is a slot of the IL stack, not a variable of the program", name)
	case hkError, hkErrorStack:
		return WatchTarget{}, notWatchable("%s is a field of an error, which cannot be assigned", name)
	case hkString:
		return WatchTarget{}, notWatchable("%s is part of a string, which is immutable", name)
	case hkObject:
		return WatchTarget{}, notWatchable(
			"%s belongs to a %s and cannot be assigned", name, TypeName(entry.Value))
	}
	return WatchTarget{}, fmt.Errorf("%w: %d is a frame id, not a variables reference", ErrInvalidHandle, int(h))
}

// watchTargetOfScopeVar finds the location of a variable of a scope of a frame.
func (e *Engine) watchTargetOfScopeVar(entry handleEntry, name string) (WatchTarget, error) {
	src, err := e.scopeSource(entry)
	if err != nil {
		return WatchTarget{}, err
	}
	i, ok := src.Find(name)
	if !ok {
		return WatchTarget{}, fmt.Errorf("%w: %q in the %s scope", ErrNoSuchChild, name, entry.Scope)
	}
	d := src.At(i)

	switch d.Watch.Kind {
	case srcVar:
		df, info, err := e.frameInStop(entry.Frame)
		if err != nil {
			return WatchTarget{}, err
		}
		return e.frameVarTarget(entry.Frame, df, info, d.Watch.Origin, d.Name)
	case srcCapture:
		df, info, err := e.frameInStop(entry.Frame)
		if err != nil {
			return WatchTarget{}, err
		}
		return e.captureTarget(df, info, d.Watch.Index, d.Name)
	case srcGlobal:
		return e.globalTarget(d.Watch.Pkg, d.Watch.Index, d.Name)
	}
	return WatchTarget{}, notWatchable("%s: %s", d.Name, whyNotWatchable(d.Kind))
}

// whyNotWatchable says why a variable of a scope that has no source for a watchpoint is
// not a location of the program.
func whyNotWatchable(kind VariableKind) string {
	switch kind {
	case KindExtraArg:
		return "an argument beyond the parameters has no name in the program"
	case KindNativeArg:
		return "an argument of a native function is not a variable of the program"
	case KindSlot:
		return "a slot of the IL stack is not a variable of the program"
	case KindRegister:
		return "a register is not a variable of the program"
	case KindParam, KindLocal:
		return "a pseudo-variable of the debugger is not a variable of the program"
	}
	return "it is not a variable of the program"
}

// frameVarTarget makes the target of a parameter or a local of the frame that ref is,
// which df and info describe. A variable that is in a box, which is one that a closure
// captured, is watched through the box, so it outlives the frame; any other is in the
// frame's slot, and is the frame's.
func (e *Engine) frameVarTarget(
	ref frameRef,
	df vm.DebugFrame,
	info vm.DebugFrameInfo,
	origin vm.VarOrigin,
	desc string,
) (WatchTarget, error) {
	if info.Fn == nil || info.Index < 0 {
		return WatchTarget{}, notWatchable("%s is not a variable of a frame of the program", desc)
	}
	kind, slot := WatchLocal, vm.SlotLocal
	if origin.Kind == vm.OriginParam {
		kind, slot = WatchParam, vm.SlotArg
	}
	scope := fmt.Sprintf("%v of %s", kind, e.values.FrameName(info.Fn))

	raw, err := df.Slot(slot, origin.Index)
	if err != nil {
		return WatchTarget{}, notWatchable("%s cannot be read: %v", desc, err)
	}
	box, boxed := raw.(vm.ValueRef)
	if boxed {
		return e.newWatchTarget(watchLoc{Kind: locBox, Obj: box}, kind, desc, scope), nil
	}

	co, err := e.coroutineInStop(ref.CoroutineID)
	if err != nil {
		return WatchTarget{}, err
	}
	loc := watchLoc{
		Kind:   locFrame,
		Co:     ref.CoroutineID,
		Depth:  co.NumFrames() - ref.Index,
		Fn:     info.Fn,
		Iter:   info.Iter,
		BP:     info.BP,
		Origin: origin,
	}
	return e.newWatchTarget(loc, kind, desc, scope), nil
}

// captureTarget makes the target of capture index of the frame, which is a box.
func (e *Engine) captureTarget(
	df vm.DebugFrame,
	info vm.DebugFrameInfo,
	index int,
	desc string,
) (WatchTarget, error) {
	caps, err := df.Captures()
	if err != nil {
		return WatchTarget{}, notWatchable("%s cannot be read: %v", desc, err)
	}
	if index < 0 || index >= len(caps) {
		return WatchTarget{}, notWatchable("%s is not a capture of the frame", desc)
	}
	scope := "capture of " + e.values.FrameName(info.Fn)
	return e.newWatchTarget(watchLoc{Kind: locBox, Obj: caps[index]}, WatchCapture, desc, scope), nil
}

// globalTarget makes the target of global index of the package.
func (e *Engine) globalTarget(pkg *vm.CompiledPackage, index int, desc string) (WatchTarget, error) {
	if pkg == nil {
		return WatchTarget{}, notWatchable("%s has no package", desc)
	}
	_, err := pkg.DebugGlobal(index)
	if err != nil {
		return WatchTarget{}, notWatchable("%s cannot be read: %v", desc, err)
	}
	loc := watchLoc{Kind: locGlobal, Pkg: pkg, Index: index}
	return e.newWatchTarget(loc, WatchGlobal, desc, "global of "+pkg.Name), nil
}

// watchTargetOfListChild finds the target of an element of a list, by the name that the
// data view gives it, [i].
func (e *Engine) watchTargetOfListChild(entry handleEntry, name string) (WatchTarget, error) {
	l := entry.Value.(*vm.List)
	if e.isStepReport(l) {
		return WatchTarget{}, notWatchable("%s is part of $ret, which is read-only", name)
	}
	i, ok := parseIndexName(name)
	if !ok || i < 0 || i >= l.Len() {
		return WatchTarget{}, fmt.Errorf("%w: %q", ErrNoSuchChild, name)
	}
	desc := evalIndex(entry.EvalName, i)
	if desc == "" {
		desc = name
	}
	return e.elementTarget(l, i, desc), nil
}

// elementTarget makes the target of element i of the list l, which may be past its end.
func (e *Engine) elementTarget(l *vm.List, i int, desc string) WatchTarget {
	loc := watchLoc{Kind: locElement, Obj: l, Index: i}
	return e.newWatchTarget(loc, WatchElement, desc, "element of a list")
}

// watchTargetOfMapChild finds the target of an entry of a map, by the name that the data
// view gives it. The entry is the first that has the name, as SetChild addresses it.
func (e *Engine) watchTargetOfMapChild(entry handleEntry, name string) (WatchTarget, error) {
	m := entry.Value.(*vm.Map)
	var key vm.Value
	found := false
	m.ForEach(func(k, _ vm.Value) bool {
		if e.values.keyName(k) == name {
			key, found = k, true
			return false
		}
		return true
	})
	if !found {
		return WatchTarget{}, fmt.Errorf("%w: %q", ErrNoSuchChild, name)
	}
	desc := evalKey(entry.EvalName, key)
	if desc == "" {
		desc = name
	}
	return e.entryTarget(m, key, desc)
}

// entryTarget makes the target of the entry of the map m that has the key, which the map
// may not have. A key that no lookup finds is refused: NaN is not equal to itself.
func (e *Engine) entryTarget(m *vm.Map, key vm.Value, desc string) (WatchTarget, error) {
	flt, isFloat := key.(vm.Float)
	if isFloat && math.IsNaN(flt.Float64()) {
		return WatchTarget{}, notWatchable("%s has the key NaN, which no lookup finds", desc)
	}
	if !comparableValue(key) {
		return WatchTarget{}, notWatchable("%s has a key that cannot be compared", desc)
	}
	loc := watchLoc{Kind: locEntry, Obj: m, Key: key}
	return e.newWatchTarget(loc, WatchEntry, desc, "entry of a map"), nil
}

// watchTargetOfClosureChild finds the target of a capture of a closure value, which is a
// box that the closure shares with the function that made the variable.
func (e *Engine) watchTargetOfClosureChild(entry handleEntry, name string) (WatchTarget, error) {
	c := entry.Value.(*vm.Closure)
	var infos []vm.CaptureInfo
	fn := c.DebugFn()
	if fn != nil {
		infos = fn.DebugInfo().Captures
	}
	for i, box := range c.DebugCaptures() {
		if captureName(infos, i) == name {
			loc := watchLoc{Kind: locBox, Obj: box}
			return e.newWatchTarget(loc, WatchCapture, name, "capture of a closure"), nil
		}
	}
	return WatchTarget{}, fmt.Errorf("%w: %q", ErrNoSuchChild, name)
}

// WatchTargetOfExpr finds the location that text, an lvalue, names in the scope of a frame:
// a variable, `container[index]` or `container.member`. It is dataBreakpointInfo for an
// expression and a frame, and the argument of the watch command. A frame id of 0 is no
// frame, as for Evaluate: the globals of the main package.
//
// It is an evaluation (see eval.go for what that means: valid only while the program is
// stopped, one at a time, cancelled by Pause and by a resume, with the time limit of a watch
// expression, and with the errors of Evaluate): the container and the index of an element
// are evaluated, once each, and their side effects are real. A text that does not compile
// fails as it does there, with the position in the text. A text that is not a variable, an
// element of a list or an entry of a map, a name that is a function, an import or a
// pseudo-variable, and a container that is not a list or a map (a string is immutable),
// is a *NotWatchableError. An element past the end of a list and an entry that a map does
// not have are watchable: their value is absent until they are there.
func (e *Engine) WatchTargetOfExpr(ctx context.Context, frame FrameID, text string) (WatchTarget, error) {
	var target WatchTarget
	err := e.inEvalStop(ctx, func(runCtx context.Context) error {
		ref, err := e.evalFrameRef(frame)
		if err != nil {
			return err
		}
		target, err = e.watchTargetOfText(runCtx, ref, text)
		return err
	})
	if err != nil {
		return WatchTarget{}, err
	}
	return target, nil
}

// watchTargetOfText is WatchTargetOfExpr for code that is in a stop already.
func (e *Engine) watchTargetOfText(ctx context.Context, ref frameRef, text string) (WatchTarget, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return WatchTarget{}, notWatchable("there is no expression")
	}
	scope, err := e.evalTargetInStop(ref)
	if err != nil {
		return WatchTarget{}, err
	}

	// A mistake in the text is reported as the compiler says it, in the text.
	_, err = compiler.CompileEval(scope.scope(), text)
	if err != nil {
		return WatchTarget{}, err
	}

	pseudo := make([]string, len(scope.pseudo))
	for i, d := range scope.pseudo {
		pseudo[i] = d.Name
	}
	parts := splitLvalue(text, pseudo)
	switch parts.Shape {
	case shapeName:
		return e.watchTargetOfName(scope, ref, parts.Name)
	case shapeIndex, shapeMember:
		return e.watchTargetOfElementText(ctx, ref, parts, text)
	}
	return WatchTarget{}, notWatchable("%s is not a variable, an element of a list or an entry of a map", text)
}

// watchTargetOfName finds the location of a variable that the name means in the scope.
func (e *Engine) watchTargetOfName(scope evalTarget, ref frameRef, name string) (WatchTarget, error) {
	prog, err := compiler.CompileEval(scope.scope(), name)
	if err != nil {
		return WatchTarget{}, err
	}

	// The variables of the frame that the expression uses are its captures: a name that
	// means one is exactly one capture, and the compiler says which variable it is.
	if len(prog.Captures) == 1 {
		c := prog.Captures[0]
		switch c.Kind {
		case compiler.EvalVarPseudo:
			return WatchTarget{}, notWatchable("%s is a pseudo-variable of the debugger", name)
		case compiler.EvalVarParam:
			origin := vm.VarOrigin{Kind: vm.OriginParam, Index: c.Index}
			return e.frameVarTarget(ref, scope.df, scope.info, origin, name)
		case compiler.EvalVarLocal:
			origin := vm.VarOrigin{Kind: vm.OriginLocal, Index: c.Index}
			return e.frameVarTarget(ref, scope.df, scope.info, origin, name)
		case compiler.EvalVarCapture:
			return e.captureTarget(scope.df, scope.info, c.Index, name)
		}
		return WatchTarget{}, notWatchable("%s is not a variable of the program", name)
	}

	// No capture: a global, a function, an import or a builtin, whichever the resolver
	// finds first.
	names, err := compiler.EvalNames(scope.scope())
	if err != nil {
		return WatchTarget{}, err
	}
	for _, n := range names {
		if n.Name != name {
			continue
		}
		switch n.Kind {
		case compiler.EvalNameGlobal:
			for _, g := range scope.pkg.DebugInfo().Globals {
				if g.Name == name {
					return e.globalTarget(scope.pkg, g.Index, name)
				}
			}
		case compiler.EvalNameFunction:
			return WatchTarget{}, notWatchable("%s is a function, which is not a variable", name)
		case compiler.EvalNameFileImport, compiler.EvalNamePackageImport:
			return WatchTarget{}, notWatchable("%s is an import, which is not a variable", name)
		case compiler.EvalNameBuiltin:
			return WatchTarget{}, notWatchable("%s is a builtin, which cannot be assigned", name)
		}
	}
	return WatchTarget{}, notWatchable("%s is not a variable of the program", name)
}

// watchTargetOfElementText finds the element of a list or the entry of a map that the
// text names, by evaluating its container and its index.
func (e *Engine) watchTargetOfElementText(
	ctx context.Context,
	ref frameRef,
	parts lvalueParts,
	text string,
) (WatchTarget, error) {
	container, err := e.evalWatchPart(ctx, ref, parts.Target)
	if err != nil {
		return WatchTarget{}, err
	}
	var key vm.Value
	if parts.Shape == shapeMember {
		key = vm.NewString(parts.Name)
	} else {
		key, err = e.evalWatchPart(ctx, ref, parts.Index)
		if err != nil {
			return WatchTarget{}, err
		}
	}

	switch c := container.(type) {
	case *vm.List:
		return e.watchTargetOfListText(c, key, text)
	case *vm.Map:
		return e.entryTarget(c, key, text)
	case nil:
		return WatchTarget{}, notWatchable("%s is nil, and has no elements", parts.Target)
	case vm.String:
		return WatchTarget{}, notWatchable("%s is a string, which is immutable", parts.Target)
	}
	return WatchTarget{}, notWatchable(
		"%s is a %s, which is neither a list nor a map", parts.Target, TypeName(container))
}

// watchTargetOfListText makes the target of the element of the list that the key, as the
// text says it, names. A negative index counts from the end, as it does when it is read.
func (e *Engine) watchTargetOfListText(l *vm.List, key vm.Value, text string) (WatchTarget, error) {
	if e.isStepReport(l) {
		return WatchTarget{}, notWatchable("%s is part of $ret, which is read-only", text)
	}
	k, ok := key.(vm.Int)
	if !ok {
		return WatchTarget{}, notWatchable("the index of a list is an Int, and it is a %s in %s", TypeName(key), text)
	}
	i := k.Int64()
	if i < 0 {
		i += int64(l.Len())
	}
	if i < 0 || i > math.MaxInt32 {
		return WatchTarget{}, notWatchable("the index in %s is out of range", text)
	}
	return e.elementTarget(l, int(i), text), nil
}

// evalWatchPart evaluates the container or the index of an element. A text of the
// debugger's own, `$ret`, is the engine's list and not the copy that the expression got
// (evalListCopies.shown). A compile error is told as a location that cannot be watched,
// with the text it is in: its position is in the part and not in what the user typed.
func (e *Engine) evalWatchPart(ctx context.Context, ref frameRef, text string) (vm.Value, error) {
	value, lists, err := e.evalInStop(ctx, ref, text, evalExpression, EvalTimeout)
	var compileErr *compiler.EvalError
	if errors.As(err, &compileErr) {
		return nil, notWatchable("%s: %s", text, compileErr.Error())
	}
	if err != nil {
		return nil, err
	}
	return lists.shown(value), nil
}

// lvalueShape says what the text of an lvalue is.
type lvalueShape int

const (
	// shapeOther is a text that is not a location.
	shapeOther lvalueShape = iota

	// shapeName is a name: Name.
	shapeName

	// shapeIndex is container[index]: Target and Index.
	shapeIndex

	// shapeMember is container.member: Target and Name.
	shapeMember
)

// lvalueParts is the text of an lvalue taken apart.
type lvalueParts struct {
	Shape  lvalueShape
	Name   string
	Target string
	Index  string
}

// splitLvalue takes the text of an lvalue apart: the name it is, or the container and
// the index or the member of its last step. The text is one expression that compiles, so
// the last step is the last `[...]` or `.member` that leaves a container that is an
// expression itself, which is how it is found: a `[` is tried from the right, and a
// bracket of a nested index or a string that has one is not the one that leaves an
// expression on both sides.
func splitLvalue(text string, pseudo []string) lvalueParts {
	if isNameText(text) {
		return lvalueParts{Shape: shapeName, Name: text}
	}

	if strings.HasSuffix(text, "]") {
		for i := len(text) - 2; i > 0; i-- {
			if text[i] != '[' {
				continue
			}
			target := strings.TrimSpace(text[:i])
			index := strings.TrimSpace(text[i+1 : len(text)-1])
			if target == "" || index == "" {
				continue
			}
			if parsesAsExpression(target, pseudo) && parsesAsExpression(index, pseudo) {
				return lvalueParts{Shape: shapeIndex, Target: target, Index: index}
			}
		}
		return lvalueParts{}
	}

	for i := len(text) - 1; i > 0; i-- {
		if text[i] != '.' {
			continue
		}
		member := strings.TrimSpace(text[i+1:])
		if !isIdentifier(member) || keywords[member] {
			continue
		}
		target := strings.TrimSpace(text[:i])
		if target != "" && parsesAsExpression(target, pseudo) {
			return lvalueParts{Shape: shapeMember, Target: target, Name: member}
		}
	}
	return lvalueParts{}
}

// isNameText reports whether text is a name: an identifier that is not a keyword, or a
// pseudo-variable of the debugger, `$` and an identifier.
func isNameText(text string) bool {
	if strings.HasPrefix(text, "$") {
		return isIdentifier(text[1:])
	}
	return isIdentifier(text) && !keywords[text]
}

// discardLog is the logger of a parse whose errors are not wanted.
type discardLog struct{}

func (discardLog) Failf(token.Pos, string, ...interface{})   {}
func (discardLog) Detailf(token.Pos, string, ...interface{}) {}

// parsesAsExpression reports whether text is one expression, which is what the container
// and the index of an element are. It parses only.
func parsesAsExpression(text string, pseudo []string) (ok bool) {
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	unit, err := parser.ParseEvalUnit("<watch>", []byte(text), pseudo, discardLog{})
	if err != nil || len(unit.Meta) > 0 || len(unit.Imports) > 0 || len(unit.Block) != 1 {
		return false
	}
	_, isExpr := unit.Block[0].(*ast.ExprStmt)
	return isExpr
}
