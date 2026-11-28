package debugger

import (
	"fmt"
)

// This file binds what a client asks for to the instructions of the program, with
// the program index (docs/debugger.md, sections 9.1 to 9.3). It runs before the
// table is touched, outside the safepoint: the index is immutable and reads nothing
// of the running program, so the time the program is stopped is only the time of
// the patching. A request that cannot be bound is a spec that is not verified, with a
// message, and not an error.
//
// A spec is filled in only when it is verified: a request that fails leaves no half
// of a binding behind, so "not verified" means that every field of the binding is
// zero.

// resolveSourceFile resolves the file of a source breakpoint request. scope is the
// identity of the file for a replacement: the path the file resolves to, or, if it
// does not resolve, the name as it was given. fileErr is why it does not resolve (a
// *FileNotFoundError, an *AmbiguousFileError), and is nil if it does.
func (e *Engine) resolveSourceFile(file string) (scope, resolved string, fileErr error) {
	resolved, fileErr = e.index.ResolveFile(file)
	if fileErr != nil {
		return file, "", fileErr
	}
	return resolved, resolved, nil
}

// sourceSpec binds a source breakpoint request, a line and a column, in a file that
// resolveSourceFile has resolved.
func (e *Engine) sourceSpec(
	file, scope, resolved string,
	fileErr error,
	line, col int,
) bpSpec {
	var spec bpSpec
	spec.Kind = BreakpointSource
	spec.scope = scope
	spec.ReqFile, spec.ReqLine, spec.ReqCol = file, line, col

	if fileErr != nil {
		spec.Message = fileErr.Error()
		return spec
	}
	pos, err := e.index.ResolveLine(resolved, line, col)
	if err != nil {
		spec.Message = err.Error()
		return spec
	}

	at := make([]patchSite, len(pos.Sites))
	for i, site := range pos.Sites {
		at[i] = patchSite{fn: site.Fn, ip: site.IP}
	}
	err = e.bindTo(&spec, at)
	if err != nil {
		spec.Message = err.Error()
		return spec
	}
	spec.File, spec.Line, spec.Col = pos.File, pos.Line, pos.Col
	return spec
}

// functionSpec binds a function breakpoint to the entry of the function that name
// refers to.
func (e *Engine) functionSpec(name string) bpSpec {
	var spec bpSpec
	spec.Kind = BreakpointFunction
	spec.ReqFunc = name

	ref, err := e.index.LookupFunc(name)
	if err != nil {
		spec.Message = err.Error()
		return spec
	}
	spec.ref = ref

	if ref.IsNative() {
		// Native functions are stopped at in OnNativeCall, which a later task turns
		// on. spec.ref has the callee for it.
		spec.Message = fmt.Sprintf("native function breakpoints are not supported yet (%s)",
			ref.QualifiedName())
		return spec
	}

	ip, _, err := e.index.EntryIP(ref.Fn)
	if err != nil {
		spec.Message = fmt.Sprintf("function %q: %v", name, err)
		return spec
	}
	err = e.bindTo(&spec, []patchSite{{fn: ref.Fn, ip: ip}})
	if err != nil {
		spec.Message = err.Error()
		return spec
	}
	loc, ok := e.index.LocationOf(ref.Fn, ip)
	if ok {
		spec.File, spec.Line, spec.Col = loc.File, loc.Line, loc.Col
	}
	return spec
}

// instructionSpec binds an instruction breakpoint to the instruction at addr.
func (e *Engine) instructionSpec(addr uint64) bpSpec {
	var spec bpSpec
	spec.Kind = BreakpointInstruction
	spec.ReqAddr = addr

	fn, ip, err := e.index.FnAt(addr)
	if err != nil {
		spec.Message = err.Error()
		return spec
	}
	err = e.bindTo(&spec, []patchSite{{fn: fn, ip: ip}})
	if err != nil {
		spec.Message = err.Error()
		return spec
	}
	loc, ok := e.index.LocationOf(fn, ip)
	if ok {
		spec.File, spec.Line, spec.Col = loc.File, loc.Line, loc.Col
	}
	return spec
}

// bindTo binds the spec to the sites: it makes it verified, with the sites, their
// addresses, the function that holds the first one and the address of that site. It
// changes nothing if it fails. There must be at least one site.
func (e *Engine) bindTo(spec *bpSpec, at []patchSite) error {
	sites := make([]BreakpointSite, 0, len(at))
	var qualified string
	for _, p := range at {
		addr, err := e.index.Addr(p.fn, p.ip)
		if err != nil {
			return err
		}
		if len(sites) == 0 {
			info, err := e.index.FuncAtAddr(addr)
			if err != nil {
				return err
			}
			qualified = info.QualifiedName()
		}
		sites = append(sites, BreakpointSite{Fn: p.fn, IP: p.ip, Addr: addr})
	}
	if len(sites) == 0 {
		return fmt.Errorf("%w: nothing to bind to", ErrInvalidAddress)
	}

	spec.Verified = true
	spec.Sites = sites
	spec.Func = qualified
	spec.Addr = sites[0].Addr
	return nil
}
