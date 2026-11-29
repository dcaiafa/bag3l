package debugger

import (
	"cmp"
	"errors"
	"slices"
	"strconv"
	"strings"

	"github.com/dcaiafa/bag3l/internal/vm"
)

// This file builds the variables of each scope of a Bag3l frame (scopes.go, which
// has the scopes themselves). What each scope lists, and in what order:
//
// Locals, for a frame past the end of its prologue (FnDebugInfo.PrologueEnd):
//
//  1. (the debugger's own $ret and $error go first, when a later task adds them: see
//     pseudoVars)
//  2. for the body of a generator and the thunk of a defer, the captures that
//     stand for parameters of the function they are part of, as parameters, in the
//     order of the parameters (a parameter that the body never mentions is not
//     captured, and so is not here: its frame is gone, and the debug table cannot
//     tell where its value is)
//  3. the frame's own parameters, in the order they are declared
//  4. the arguments the caller passed beyond them, as args[N], N being the index of
//     the argument
//  5. the captures that stand for locals of the function the frame is part of, as
//     locals, in the order of their slots
//  6. the named locals in scope at the frame's ip, in the order of the debug table,
//     which is that of their declarations
//
// Name lookup at an ip is innermost first (spec 6.2): among locals whose range
// contains the ip the one with the greatest scopeStart, then parameters, then
// captures. The scope lists each name once, as that rule says: a local that hides a
// parameter or a capture of the same name takes its place, and one that hides an
// outer local of the same name takes it from it. The ip is the frame's own, so for
// a frame that is not the innermost it is the call instruction, which is inside the
// statement that is running. A local that is in scope by position but is lifted and
// has no box yet (its declaration has not run) is left out.
//
// Before the prologue has ended the innermost frame of a coroutine has not set its
// registers up, and the inspection API reports the raw arguments there (the omitted
// parameters are not padded yet, a lifted parameter is not boxed); the Locals scope
// shows none of the frame's own variables then, as spec 11.1 has it ("no usable
// variables yet"), and only the captures that stand for variables of the wrapped
// function, which are bound when the function is called. The IL Stack scope shows
// the raw slots in every case.
//
// Captures lists the captures of the frame's function that Locals does not (spec
// 10.1), in the order of the debug table. Globals lists the named globals of the
// frame's package, in index order. Neither the functions of the package, nor its
// imports, nor constants are listed: they are not variables, and are what the spec
// says is read-only (spec 10.3).
//
// IL Stack lists every slot from bp-argSlots to sp, the highest first (the top of the
// stack on top, as the mockup of spec 16.1 has it). The name of an entry is its
// index in the region, its role (arg, local or tmp) and the variable it holds when
// it has a name: "0 arg path", "1 local n", "2 local $local1", "5 tmp". A lifted
// variable's slot holds its box, which is shown as one.
//
// Registers lists ip, sp, bp, nArg, argSlots, nLocals, tryDepth, pendingDefers and
// callDepth, in that order, as read-only integers; callDepth is the number of frames
// of the coroutine's call stack (spec 8), the same for every frame of it.
//
// Arguments, the one scope of a native frame, lists arg0 to argN-1.

// varDesc describes a variable of a scope, and how to read and write it, without
// reading it: the pages of a large scope are read only for the variables in them.
type varDesc struct {
	Name     string
	Kind     VariableKind
	EvalName string

	// Role is the role of an IL stack slot: arg, local or tmp. It is empty for every
	// other variable.
	Role string

	// Get reads the variable, and Set writes it: a nil Set says that it is
	// read-only.
	Get func() (vm.Value, error)
	Set func(vm.Value) error

	// Watch says where the variable is, for a watchpoint (databp_target.go). It is the
	// zero value for a variable that is not a location of the program that can be
	// watched: the extra arguments, the pseudo-variables, the arguments of a native
	// function, the slots of the IL stack and the registers.
	Watch watchSrc
}

// varSource is the variables of a scope.
type varSource interface {
	// Len is the number of variables.
	Len() int

	// At describes variable i, which must be in range.
	At(i int) varDesc

	// Find returns the position of the variable called name.
	Find(name string) (i int, ok bool)
}

// descList is a varSource that has all its descriptors.
type descList []varDesc

func (l descList) Len() int { return len(l) }

func (l descList) At(i int) varDesc { return l[i] }

func (l descList) Find(name string) (int, bool) {
	for i := range l {
		if l[i].Name == name {
			return i, true
		}
	}
	return 0, false
}

// frameVars are the variables of a frame that its Locals and Captures scopes list,
// and the names of everything that is visible by a name at its ip, which hides a
// global of the same name.
type frameVars struct {
	Locals   descList
	Captures descList
	Shadow   map[string]bool
}

// mergedVar is a capture of a wrapper that stands for a variable of the function it
// is part of.
type mergedVar struct {
	Capture vm.CaptureInfo
	Origin  vm.VarOrigin
}

// pseudoVars returns the debugger's own variables that go at the top of the Locals
// scope of a frame: $ret, the values a step out returned (step_ret.go), and $error,
// the error a stop at a raise site is about (errbp_vars.go; spec 8 and 9.4). A stop
// has one or the other.
func (e *Engine) pseudoVars(ref frameRef) descList {
	return slices.Concat(e.stepPseudoVars(ref), e.errorPseudoVars(ref))
}

// frameVarSets builds the Locals and Captures scopes of a Bag3l frame, which share
// the decision of which captures are the wrapped function's own variables and which
// names are hidden.
func (e *Engine) frameVarSets(ref frameRef, df vm.DebugFrame, info vm.DebugFrameInfo) frameVars {
	return buildFrameVars(e.pseudoVars(ref), df, info)
}

// buildFrameVars is frameVarSets for a frame whose pseudo-variables are given. It needs
// nothing of the engine, which is what lets a generator, whose frame is on no call stack
// and has no pseudo-variable, list its locals the way a frame does (gen_values.go).
func buildFrameVars(pseudo descList, df vm.DebugFrame, info vm.DebugFrameInfo) frameVars {
	dbg := info.Fn.DebugInfo()
	ip := info.IP
	past := ip >= dbg.PrologueEnd

	// The captures of a wrapper that follow their origin to a parameter or a local
	// are the variables of the function it is part of.
	var mergedParams, mergedLocals []mergedVar
	var plain []vm.CaptureInfo
	for _, c := range dbg.Captures {
		if isWrapper(dbg.Kind) {
			origin, ok := mergedOrigin(dbg, c)
			if ok {
				m := mergedVar{Capture: c, Origin: origin}
				if origin.Kind == vm.OriginParam {
					mergedParams = append(mergedParams, m)
				} else {
					mergedLocals = append(mergedLocals, m)
				}
				continue
			}
		}
		plain = append(plain, c)
	}
	byOrigin := func(a, b mergedVar) int {
		return cmp.Or(cmp.Compare(a.Origin.Index, b.Origin.Index),
			cmp.Compare(a.Capture.Index, b.Capture.Index))
	}
	slices.SortFunc(mergedParams, byOrigin)
	slices.SortFunc(mergedLocals, byOrigin)

	// taken has the names that the frame's own parameters and locals have, which
	// hide the captures of the same name.
	taken := make(map[string]bool)
	var ownLocals, ownParams, extraArgs descList

	if past {
		// The innermost local of each name that is in scope: the one whose scope
		// starts last, and of two that start together the later declared.
		innermost := make(map[string]int)
		for i, l := range dbg.Locals {
			if ip < l.ScopeStart || ip >= l.ScopeEnd {
				continue
			}
			j, seen := innermost[l.Name]
			if !seen || l.ScopeStart >= dbg.Locals[j].ScopeStart {
				innermost[l.Name] = i
			}
		}
		for i, l := range dbg.Locals {
			j, inScope := innermost[l.Name]
			if !inScope || j != i {
				continue
			}
			taken[l.Name] = true
			origin := vm.VarOrigin{Kind: vm.OriginLocal, Index: l.Slot}
			if l.Lifted {
				_, err := df.Var(origin)
				if errors.Is(err, vm.ErrUninitialized) {
					continue
				}
			}
			ownLocals = append(ownLocals, varOfFrame(df, l.Name, KindLocal, origin))
		}

		for _, p := range dbg.Params {
			if taken[p.Name] {
				continue
			}
			taken[p.Name] = true
			origin := vm.VarOrigin{Kind: vm.OriginParam, Index: p.Index}
			ownParams = append(ownParams, varOfFrame(df, p.Name, KindParam, origin))
		}

		for i := len(dbg.Params); i < info.ArgSlots; i++ {
			extraArgs = append(extraArgs, extraArg(df, i))
		}
	}

	var mParams, mLocals descList
	for _, m := range mergedParams {
		if !taken[m.Capture.Name] {
			mParams = append(mParams, mergedDesc(df, m, KindParam))
		}
	}
	for _, m := range mergedLocals {
		if !taken[m.Capture.Name] {
			mLocals = append(mLocals, mergedDesc(df, m, KindLocal))
		}
	}

	locals := slices.Concat(pseudo, mParams, ownParams, extraArgs, mLocals, ownLocals)

	// A capture is hidden by a parameter or a local of the frame that has its name.
	captures := make(descList, 0, len(plain))
	for _, c := range plain {
		eval := evalVarName(c.Name)
		if taken[c.Name] {
			eval = ""
		}
		captures = append(captures, varDesc{
			Name:     c.Name,
			Kind:     KindCapture,
			EvalName: eval,
			Get:      func() (vm.Value, error) { return df.Capture(c.Index) },
			Set:      func(v vm.Value) error { return df.SetCapture(c.Index, v) },
			Watch:    watchSrc{Kind: srcCapture, Index: c.Index},
		})
	}

	// Every name that means a variable of the frame at this ip, which hides a
	// global of the same name.
	shadow := make(map[string]bool, len(locals)+len(captures))
	for _, v := range locals {
		shadow[v.Name] = true
	}
	for _, v := range captures {
		shadow[v.Name] = true
	}

	return frameVars{Locals: locals, Captures: captures, Shadow: shadow}
}

// mergedOrigin follows the origin of a capture of a wrapper (the body of a generator
// or the thunk of a defer) through the wrappers to the variable the user sees, by
// the rule that vm.CaptureInfo documents: while the origin is a capture and its
// function is a wrapper, take that function's capture and go up to its parent. It
// reports whether the variable that is reached is a parameter or a local, which is
// what the Locals scope presents as a variable of the function the wrapper is part
// of. A capture that is still a capture at the end of the chain is one that the
// function itself has, a variable of an enclosing function, and stays in Captures.
func mergedOrigin(fn vm.FnDebugInfo, c vm.CaptureInfo) (vm.VarOrigin, bool) {
	owner := fn.Parent
	o := c.Origin
	for range maxParentChain {
		if o.Kind != vm.OriginCapture || owner == nil {
			break
		}
		info := owner.DebugInfo()
		if !isWrapper(info.Kind) {
			break
		}
		i := slices.IndexFunc(info.Captures, func(ci vm.CaptureInfo) bool { return ci.Index == o.Index })
		if i < 0 {
			return vm.VarOrigin{}, false
		}
		o = info.Captures[i].Origin
		owner = info.Parent
	}
	return o, o.Kind == vm.OriginParam || o.Kind == vm.OriginLocal
}

// varOfFrame describes a parameter or a local of the frame, read and written as the
// inspection API does: through the box when the variable is lifted.
func varOfFrame(df vm.DebugFrame, name string, kind VariableKind, origin vm.VarOrigin) varDesc {
	return varDesc{
		Name:     name,
		Kind:     kind,
		EvalName: evalVarName(name),
		Get:      func() (vm.Value, error) { return df.Var(origin) },
		Set:      func(v vm.Value) error { return df.SetVar(origin, v) },
		Watch:    watchSrc{Kind: srcVar, Origin: origin},
	}
}

// extraArg describes the argument at index i of the frame, which the caller passed
// beyond the declared parameters. It has no name in the program, and no evaluate name.
func extraArg(df vm.DebugFrame, i int) varDesc {
	return varDesc{
		Name: "args[" + strconv.Itoa(i) + "]",
		Kind: KindExtraArg,
		Get:  func() (vm.Value, error) { return df.Slot(vm.SlotArg, i) },
		Set:  func(v vm.Value) error { return df.SetSlot(vm.SlotArg, i, v) },
	}
}

// mergedDesc describes a capture that stands for a variable of the function the
// frame is part of: it is read and written through the capture's box.
func mergedDesc(df vm.DebugFrame, m mergedVar, kind VariableKind) varDesc {
	index := m.Capture.Index
	return varDesc{
		Name:     m.Capture.Name,
		Kind:     kind,
		EvalName: evalVarName(m.Capture.Name),
		Get:      func() (vm.Value, error) { return df.Capture(index) },
		Set:      func(v vm.Value) error { return df.SetCapture(index, v) },
		Watch:    watchSrc{Kind: srcCapture, Index: index},
	}
}

// globalsSource builds the Globals scope of the package of the frame. A global is
// not shown by its name where the name means something else at the frame's ip: a
// variable of the frame that has it (shadow), or an import of the file the
// instruction is in, which hides the package's names (spec 11.1).
func (e *Engine) globalsSource(info vm.DebugFrameInfo, shadow map[string]bool) descList {
	pkg := info.Fn.Pkg()
	if pkg == nil {
		return nil
	}
	pinfo := pkg.DebugInfo()

	var imports map[string]int
	loc, ok := e.index.LocationOf(info.Fn, info.IP)
	if ok {
		imports = pinfo.FileImports[loc.File]
	}

	list := make(descList, 0, len(pinfo.Globals))
	for _, g := range pinfo.Globals {
		eval := evalVarName(g.Name)
		_, imported := imports[g.Name]
		if shadow[g.Name] || imported {
			eval = ""
		}
		index := g.Index
		list = append(list, varDesc{
			Name:     g.Name,
			Kind:     KindGlobal,
			EvalName: eval,
			Get:      func() (vm.Value, error) { return pkg.DebugGlobal(index) },
			Set:      func(v vm.Value) error { return pkg.DebugSetGlobal(index, v) },
			Watch:    watchSrc{Kind: srcGlobal, Pkg: pkg, Index: index},
		})
	}
	return list
}

// registerNames are the registers, in the order the Registers scope lists them.
var registerNames = []string{
	"ip", "sp", "bp", "nArg", "argSlots", "nLocals", "tryDepth", "pendingDefers", "callDepth",
}

// registersSource builds the Registers scope: the registers of the frame as numbers,
// and the call depth of its coroutine. None can be written.
func (e *Engine) registersSource(ref frameRef, info vm.DebugFrameInfo) varSource {
	depth := 0
	co, err := e.coroutineInStop(ref.CoroutineID)
	if err == nil {
		depth = co.NumFrames()
	}
	values := []int{
		info.IP, info.SP, info.BP, info.NArg, info.ArgSlots, info.NLocals,
		info.TryDepth, info.PendingDefers, depth,
	}
	list := make(descList, 0, len(registerNames))
	for i, name := range registerNames {
		n := int64(values[i])
		list = append(list, varDesc{
			Name: name,
			Kind: KindRegister,
			Get:  func() (vm.Value, error) { return vm.NewInt(n), nil },
		})
	}
	return list
}

// argumentsSource builds the Arguments scope of a native frame: its arguments, which
// are slots of the stack, and what the function will get when it runs.
func argumentsSource(df vm.DebugFrame, info vm.DebugFrameInfo) descList {
	list := make(descList, 0, info.ArgSlots)
	for i := 0; i < info.ArgSlots; i++ {
		list = append(list, varDesc{
			Name: "arg" + strconv.Itoa(i),
			Kind: KindNativeArg,
			Get:  func() (vm.Value, error) { return df.Slot(vm.SlotArg, i) },
			Set:  func(v vm.Value) error { return df.SetSlot(vm.SlotArg, i, v) },
		})
	}
	return list
}

// ilSize returns the number of slots of the frame's region of the operand stack:
// from the first argument, bp-argSlots, to sp.
func ilSize(info vm.DebugFrameInfo) int {
	return max(info.SP-(info.BP-info.ArgSlots), 0)
}

// ilSource is the IL Stack scope: the slots of the frame, the highest first. It is
// computed one entry at a time, so that a page of a deep stack costs the page.
type ilSource struct {
	df   vm.DebugFrame
	info vm.DebugFrameInfo
	dbg  vm.FnDebugInfo
	size int
}

func newILSource(df vm.DebugFrame, info vm.DebugFrameInfo) *ilSource {
	return &ilSource{df: df, info: info, dbg: info.Fn.DebugInfo(), size: ilSize(info)}
}

func (s *ilSource) Len() int { return s.size }

// slot returns the kind and the index among slots of that kind of the slot at
// index r of the region.
func (s *ilSource) slot(r int) (vm.SlotKind, int) {
	switch {
	case r < s.info.ArgSlots:
		return vm.SlotArg, r
	case r < s.info.ArgSlots+s.info.NLocals:
		return vm.SlotLocal, r - s.info.ArgSlots
	}
	return vm.SlotTemp, r - s.info.ArgSlots - s.info.NLocals
}

// localName names the local slot: the variable of the debug table that has it,
// the one in scope at the frame's ip if there are several, and $local<slot> for a
// slot the compiler used for a temporary of its own.
func (s *ilSource) localName(slot int) string {
	name := ""
	for _, l := range s.dbg.Locals {
		if l.Slot != slot {
			continue
		}
		if s.info.IP >= l.ScopeStart && s.info.IP < l.ScopeEnd {
			return l.Name
		}
		if name == "" {
			name = l.Name
		}
	}
	if name != "" {
		return name
	}
	return "$local" + strconv.Itoa(slot)
}

func (s *ilSource) At(i int) varDesc {
	r := s.size - 1 - i
	kind, index := s.slot(r)

	name := strconv.Itoa(r) + " " + kind.String()
	switch kind {
	case vm.SlotArg:
		for _, p := range s.dbg.Params {
			if p.Index == index {
				name += " " + p.Name
				break
			}
		}
	case vm.SlotLocal:
		name += " " + s.localName(index)
	}

	df := s.df
	return varDesc{
		Name: name,
		Kind: KindSlot,
		Role: kind.String(),
		Get:  func() (vm.Value, error) { return df.Slot(kind, index) },
		Set:  func(v vm.Value) error { return df.SetSlot(kind, index, v) },
	}
}

// Find resolves the name of an entry: its index in the region must be one of the
// frame's, and the whole name must be what the entry of that index is called.
func (s *ilSource) Find(name string) (int, bool) {
	end := strings.IndexByte(name, ' ')
	if end < 0 {
		return 0, false
	}
	r, err := strconv.Atoi(name[:end])
	if err != nil || r < 0 || r >= s.size {
		return 0, false
	}
	i := s.size - 1 - r
	if s.At(i).Name != name {
		return 0, false
	}
	return i, true
}
