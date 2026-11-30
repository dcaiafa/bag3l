package debugger

import (
	"cmp"
	"fmt"
	"slices"
	"sort"
	"sync"
	"sync/atomic"

	"github.com/dcaiafa/bag3l/internal/vm"
)

// This file is the breakpoint table: the engine's record of every breakpoint, and
// of the instructions it has patched an OpBreak into. The types a caller sees and
// the operations on the engine are in breakpoints.go; this is the state behind
// them, and the only code that calls vm.Fn.PatchBreak and RestoreInstr.
//
// # Patching
//
// A site, an instruction of a function, is patched if and only if at least one
// ENABLED breakpoint is bound to it. The patch is shared: the first breakpoint
// that binds to a site patches it and records the instruction it replaced, and
// the last one to let go of it, by being disabled or deleted, puts that
// instruction back. So a breakpoint costs the program nothing while it is
// disabled, several breakpoints on one site hold one patch (vm.Fn.PatchBreak
// panics for a site that is patched already), and a table with no enabled
// breakpoint leaves every instruction as the compiler emitted it.
//
// # Locking
//
// The table has a lock of its own, a leaf of the engine's lock order: the
// engine's mu may be held when it is taken, and nothing is called with it held
// but the cheap and non-waiting vm.Fn.PatchBreak and RestoreInstr.
//
// The hook that the interpreter calls at a patched site (OnBreak) reads the table
// on the VM's goroutine, and the callers that list breakpoints read it from any
// goroutine, so reads take the read lock. Everything that changes the table or
// the program's bytecode (Replace, Add, Delete, Clear, SetEnabled, Seal) must
// run while the world is stopped, which is to say in a function of
// Engine.AtSafepoint (Seal, when the program has exited and nothing runs), and
// takes the write lock: patching an instruction that a coroutine could be about to
// execute is exactly what a safepoint prevents. The table cannot check that; the
// engine is the only caller.
//
// What a reader gets out of the table is immutable. The breakpoints that are
// bound to a site are a slice that is replaced, never changed in place, so the
// slice that Lookup returns stays what it was when OnBreak looks at it after the
// lock is gone, whatever the next safepoint does. The hit count of a breakpoint
// is an atomic, which is the one thing OnBreak writes.

// bpSpec is a breakpoint before it has an id: what was asked for, and what it
// binds to. The resolution of a request makes one (breakpoints_resolve.go), and
// the table stores it. The embedded Breakpoint has the request and the binding
// set, and not the ID, Enabled and HitCount, which belong to the table.
type bpSpec struct {
	Breakpoint

	// scope is where the identity of the breakpoint is looked for when a set of
	// breakpoints is replaced: the resolved path of the file of a source
	// breakpoint or, when the file does not resolve, its name as it was asked for.
	// The other kinds have no scope: it is empty.
	scope string

	// ref is what the name of a function breakpoint resolved to. The breakpoints on
	// native functions are registered by the callee it holds (native_bp.go).
	ref FuncRef

	// wp is what a data breakpoint watches and the value it last saw (data_bp_table.go).
	// It is nil for every other kind.
	wp *watchpoint
}

// bpKey is the identity of a breakpoint inside its kind and scope: what the
// client asked for, and not where it ended up. Which fields count depends on the
// kind.
type bpKey struct {
	line, col int
	name      string
	addr      uint64
	loc       watchLoc
}

// key returns the identity of the breakpoint the spec describes.
func (s *bpSpec) key() bpKey {
	switch s.Kind {
	case BreakpointSource:
		return bpKey{line: s.ReqLine, col: s.ReqCol}
	case BreakpointFunction:
		return bpKey{name: s.ReqFunc}
	case BreakpointData:
		return bpKey{loc: s.wp.Target.loc}
	default:
		return bpKey{addr: s.ReqAddr}
	}
}

// breakpoint is a breakpoint of the table. Its identity, its request and its
// binding never change once it exists, except for the spelling of the file in the
// request (Rerequest), and only the table changes the rest of it: the enabled
// flag. The hit count is the exception, since OnBreak counts on the VM's goroutine.
type breakpoint struct {
	id      BreakpointID
	spec    bpSpec
	enabled bool
	hits    atomic.Int64
}

// newBreakpoint returns an enabled breakpoint for the spec, with the given id.
func newBreakpoint(id BreakpointID, spec bpSpec) *breakpoint {
	return &breakpoint{id: id, spec: spec, enabled: true}
}

// ID returns the breakpoint's id.
func (b *breakpoint) ID() BreakpointID { return b.id }

// Kind returns the breakpoint's kind.
func (b *breakpoint) Kind() BreakpointKind { return b.spec.Kind }

// Scope returns the scope of the breakpoint's identity (see bpSpec).
func (b *breakpoint) Scope() string { return b.spec.scope }

// Key returns the identity of the breakpoint inside its kind and scope.
func (b *breakpoint) Key() bpKey { return b.spec.key() }

// Enabled reports whether the breakpoint is enabled.
func (b *breakpoint) Enabled() bool { return b.enabled }

// SetEnabled changes the enabled flag. It does not patch: the table does.
func (b *breakpoint) SetEnabled(enabled bool) { b.enabled = enabled }

// Sites returns the instructions the breakpoint is bound to. The slice is the
// breakpoint's own, and must not be changed.
func (b *breakpoint) Sites() []BreakpointSite { return b.spec.Sites }

// RecordHit counts a hit. It is safe to call concurrently with the readers of the
// table, which is what OnBreak does.
func (b *breakpoint) RecordHit() { b.hits.Add(1) }

// Rerequest records the spelling of the file in a later request for the same
// breakpoint: a client that sends its breakpoints again, in another form of the
// path, finds its own spelling in the result. Nothing else about a breakpoint
// depends on the request once it is bound.
func (b *breakpoint) Rerequest(s *bpSpec) { b.spec.ReqFile = s.ReqFile }

// Snapshot returns the breakpoint as a value for a caller, which owns it: it
// shares nothing with the table.
func (b *breakpoint) Snapshot() Breakpoint {
	snap := b.spec.Breakpoint
	snap.ID = b.id
	snap.Enabled = b.enabled
	snap.HitCount = int(b.hits.Load())
	snap.Sites = slices.Clone(snap.Sites)
	return snap
}

// patchedSite is a site that holds an OpBreak: the instruction it replaced, and
// the enabled breakpoints bound to it, in the order of their ids. There is one for
// each site that has at least one.
type patchedSite struct {
	orig vm.Instr
	bps  []*breakpoint
}

// newPatchedSite returns the record of a site that was just patched, which replaced
// the instruction orig, with no breakpoint bound to it yet.
func newPatchedSite(orig vm.Instr) *patchedSite {
	return &patchedSite{orig: orig}
}

// Original returns the instruction that the patch replaced.
func (p *patchedSite) Original() vm.Instr { return p.orig }

// Breakpoints returns the enabled breakpoints bound to the site, in the order of
// their ids. The slice is immutable: Bind and Unbind replace it.
func (p *patchedSite) Breakpoints() []*breakpoint { return p.bps }

// Bind adds b to the breakpoints of the site, if it is not there already. It makes a
// new slice: the one it replaces may be held by a reader.
func (p *patchedSite) Bind(b *breakpoint) {
	if !slices.Contains(p.bps, b) {
		p.bps = withBreakpoint(p.bps, b)
	}
}

// Unbind removes b from the breakpoints of the site, and reports whether none is
// left, which is when the site has to be unpatched. It makes a new slice, as Bind
// does.
func (p *patchedSite) Unbind(b *breakpoint) (empty bool) {
	p.bps = withoutBreakpoint(p.bps, b)
	return len(p.bps) == 0
}

// breakpointTable is the table of breakpoints and of patched sites. Create it with
// newBreakpointTable. See the comment at the top of this file.
type breakpointTable struct {
	mu sync.RWMutex

	// last is the id of the breakpoint that was created last: ids start at 1, and
	// are never reused.
	last BreakpointID

	// byID holds every breakpoint, enabled or not, verified or not.
	byID map[BreakpointID]*breakpoint

	// sites holds the patched sites. A site is here if and only if an enabled
	// breakpoint is bound to it, and the program can still run (see Seal).
	sites map[patchSite]*patchedSite

	// native holds the native functions that enabled breakpoints are bound to, which
	// have no instruction to patch, and keeps the VM's native call hook on while there
	// are any (native_bp.go).
	native *nativeSites

	// watches holds the enabled data breakpoints, which have no instruction to patch
	// either: the engine keeps the debug trap set while there are any (data_bp_table.go).
	watches watchSites

	// sealed is set when the program has exited: nothing runs any more, so nothing
	// is patched, now or later.
	sealed bool
}

// newBreakpointTable returns an empty table. setNativeHook is what turns the VM's native
// call hook on and off, VM.SetNativeCallHook.
func newBreakpointTable(setNativeHook func(on bool)) *breakpointTable {
	return &breakpointTable{
		byID:   make(map[BreakpointID]*breakpoint),
		sites:  make(map[patchSite]*patchedSite),
		native: newNativeSites(setNativeHook),
	}
}

// Lookup returns what OnBreak needs at a site: the instruction that the patch
// replaced, and the enabled breakpoints bound to the site, in the order of their
// ids. ok is false if the site is not patched. The slice is immutable.
func (t *breakpointTable) Lookup(site patchSite) (orig vm.Instr, bps []*breakpoint, ok bool) {
	t.mu.RLock()
	ps := t.sites[site]
	if ps != nil {
		orig, bps, ok = ps.Original(), ps.Breakpoints(), true
	}
	t.mu.RUnlock()
	return orig, bps, ok
}

// Original returns the instruction that the patch at a site replaced. ok is false
// if the site is not patched.
func (t *breakpointTable) Original(site patchSite) (orig vm.Instr, ok bool) {
	t.mu.RLock()
	defer t.mu.RUnlock()
	ps := t.sites[site]
	if ps == nil {
		return vm.Instr{}, false
	}
	return ps.Original(), true
}

// NumPatched returns the number of patched sites.
func (t *breakpointTable) NumPatched() int {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return len(t.sites)
}

// Get returns the breakpoint with the given id.
func (t *breakpointTable) Get(id BreakpointID) (Breakpoint, bool) {
	t.mu.RLock()
	defer t.mu.RUnlock()
	b := t.byID[id]
	if b == nil {
		return Breakpoint{}, false
	}
	return b.Snapshot(), true
}

// List returns every breakpoint, sorted by id.
func (t *breakpointTable) List() []Breakpoint {
	t.mu.RLock()
	defer t.mu.RUnlock()
	all := make([]Breakpoint, 0, len(t.byID))
	for _, b := range t.byID {
		all = append(all, b.Snapshot())
	}
	slices.SortFunc(all, func(a, b Breakpoint) int { return cmp.Compare(a.ID, b.ID) })
	return all
}

// Replace makes specs the breakpoints of the given kind and scope, and returns
// them, in the order of specs. The breakpoints that exist already for the kind and
// scope are matched with the specs by identity (bpSpec.key): a spec whose key an
// unmatched existing breakpoint has keeps that breakpoint, with its id, its
// enabled flag and its hit count, and the rest get new ones; an existing
// breakpoint that no spec matches is deleted. A key that appears twice in specs
// matches the first of the existing breakpoints that have it, then the next, and
// then makes new ones. The binding of a kept breakpoint is its own, which the same
// request always produces, except for a data breakpoint, whose binding depends on the
// stop that it was asked for in: one that could not be followed takes the binding of the
// spec when that can (rebindWatchLocked). The world must be stopped.
func (t *breakpointTable) Replace(kind BreakpointKind, scope string, specs []bpSpec) []Breakpoint {
	t.mu.Lock()
	defer t.mu.Unlock()

	var old []*breakpoint
	for _, b := range t.byID {
		if b.Kind() == kind && b.Scope() == scope {
			old = append(old, b)
		}
	}
	slices.SortFunc(old, func(a, b *breakpoint) int { return cmp.Compare(a.ID(), b.ID()) })
	kept := make([]bool, len(old))

	// New breakpoints are bound before the ones that go are let go of, so that a
	// site that both have is never unpatched and patched again.
	result := make([]*breakpoint, len(specs))
	for i := range specs {
		spec := &specs[i]
		key := spec.key()
		match := -1
		for j, b := range old {
			if !kept[j] && b.Key() == key {
				match = j
				break
			}
		}
		if match >= 0 {
			kept[match] = true
			old[match].Rerequest(spec)
			t.rebindWatchLocked(old[match], spec)
			result[i] = old[match]
			continue
		}
		result[i] = t.createLocked(*spec)
	}
	for j, b := range old {
		if !kept[j] {
			t.removeLocked(b)
		}
	}

	snaps := make([]Breakpoint, len(result))
	for i, b := range result {
		snaps[i] = b.Snapshot()
	}
	return snaps
}

// Add creates a breakpoint for the spec, always a new one, and returns it. The
// world must be stopped.
func (t *breakpointTable) Add(spec bpSpec) Breakpoint {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.createLocked(spec).Snapshot()
}

// Delete deletes the breakpoints with the given ids, all or none: if any of them
// does not exist the error says which (it matches ErrNoSuchBreakpoint), and
// nothing is deleted. An id that is listed twice is deleted once. The world must
// be stopped.
func (t *breakpointTable) Delete(ids []BreakpointID) error {
	t.mu.Lock()
	defer t.mu.Unlock()

	var missing []BreakpointID
	for _, id := range ids {
		if t.byID[id] == nil && !slices.Contains(missing, id) {
			missing = append(missing, id)
		}
	}
	if len(missing) > 0 {
		return noSuchBreakpoints(missing)
	}
	for _, id := range ids {
		b := t.byID[id]
		if b != nil { // Not deleted already, by an earlier duplicate.
			t.removeLocked(b)
		}
	}
	return nil
}

// Clear deletes every breakpoint, and with them every patch: no instruction of the
// program is left changed. The world must be stopped.
func (t *breakpointTable) Clear() {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, b := range t.byID {
		t.removeLocked(b)
	}
}

// SetEnabled enables or disables a breakpoint: enabling patches the sites that
// nothing has patched, disabling puts back the instructions of the sites that no
// other enabled breakpoint is bound to. It fails with ErrNoSuchBreakpoint for an
// id that does not exist. The world must be stopped.
func (t *breakpointTable) SetEnabled(id BreakpointID, enabled bool) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	b := t.byID[id]
	if b == nil {
		return noSuchBreakpoints([]BreakpointID{id})
	}
	if b.Enabled() == enabled {
		return nil
	}
	b.SetEnabled(enabled)
	if enabled {
		t.bindLocked(b)
	} else {
		t.unbindLocked(b)
	}
	return nil
}

// Seal is for when the program has exited (OnExit calls it before it sends Exited).
// It puts back every instruction that is patched, forgets the native functions (which
// turns the VM's native call hook off), and from then on nothing is
// patched: the table goes on recording
// breakpoints, so that they can be listed, but they have no effect on a program
// that cannot run. An OpBreak left in the bytecode of a program that another VM
// might run, with no debugger or another one, would be a bug, and the engine
// serves one run. The world must be stopped, which it is: nothing runs.
func (t *breakpointTable) Seal() {
	t.mu.Lock()
	defer t.mu.Unlock()
	for site, ps := range t.sites {
		site.fn.RestoreInstr(site.ip, ps.Original())
	}
	clear(t.sites)
	t.native.Clear()
	t.watches.Clear()
	t.sealed = true
}

// createLocked adds a new, enabled breakpoint for the spec and binds it. t.mu must
// be held for writing.
func (t *breakpointTable) createLocked(spec bpSpec) *breakpoint {
	t.last++
	b := newBreakpoint(t.last, spec)
	t.byID[b.id] = b
	t.bindLocked(b)
	return b
}

// removeLocked deletes a breakpoint, letting go of its sites. t.mu must be held for
// writing.
func (t *breakpointTable) removeLocked(b *breakpoint) {
	if b.Enabled() {
		t.unbindLocked(b)
	}
	delete(t.byID, b.ID())
}

// bindLocked ties an enabled breakpoint to its sites: a site that nothing has
// patched is patched now, with the instruction it replaced recorded. After the
// program has exited nothing is patched, and the breakpoint is only recorded.
// t.mu must be held for writing.
func (t *breakpointTable) bindLocked(b *breakpoint) {
	t.bindNativeLocked(b)
	t.bindWatchLocked(b)
	for _, s := range b.Sites() {
		site := patchSite{fn: s.Fn, ip: s.IP}
		ps := t.sites[site]
		if ps == nil {
			if t.sealed {
				continue
			}
			ps = newPatchedSite(s.Fn.PatchBreak(s.IP))
			t.sites[site] = ps
		}
		ps.Bind(b)
	}
}

// unbindLocked is the reverse of bindLocked: the sites that no other enabled
// breakpoint is bound to get their instruction back. t.mu must be held for
// writing.
func (t *breakpointTable) unbindLocked(b *breakpoint) {
	t.unbindNativeLocked(b)
	t.unbindWatchLocked(b)
	for _, s := range b.Sites() {
		site := patchSite{fn: s.Fn, ip: s.IP}
		ps := t.sites[site]
		if ps == nil {
			continue
		}
		if ps.Unbind(b) {
			s.Fn.RestoreInstr(s.IP, ps.Original())
			delete(t.sites, site)
		}
	}
}

// withBreakpoint returns bps with b added, in the order of ids. It returns a new
// slice: the one it is given may be held by a reader.
func withBreakpoint(bps []*breakpoint, b *breakpoint) []*breakpoint {
	i := sort.Search(len(bps), func(i int) bool { return bps[i].ID() > b.ID() })
	out := make([]*breakpoint, 0, len(bps)+1)
	out = append(out, bps[:i]...)
	out = append(out, b)
	out = append(out, bps[i:]...)
	return out
}

// withoutBreakpoint returns bps without b, as a new slice, which is nil if none is
// left.
func withoutBreakpoint(bps []*breakpoint, b *breakpoint) []*breakpoint {
	var out []*breakpoint
	for _, other := range bps {
		if other != b {
			out = append(out, other)
		}
	}
	return out
}

// noSuchBreakpoints is the error for ids that are not breakpoints.
func noSuchBreakpoints(ids []BreakpointID) error {
	if len(ids) == 1 {
		return fmt.Errorf("%w: %d", ErrNoSuchBreakpoint, ids[0])
	}
	return fmt.Errorf("%w: %v", ErrNoSuchBreakpoint, ids)
}
