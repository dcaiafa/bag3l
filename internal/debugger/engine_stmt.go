package debugger

import (
	"slices"
	"sync"

	"github.com/dcaiafa/bag3l/internal/vm"
)

// stmtStarts answers "is this ip the start of a statement?" for the engine, from
// the position table of a function ((*vm.Fn).Locations). The stop at entry needs
// it: it stops at the first statement start the program reaches.
//
// It is a stopgap. The program index (ProgramIndex, task T2.2) knows the
// statement starts of every function, sorted, and replaces this: when it lands,
// isStart is the one method to reimplement on top of it, and nothing else in the
// engine needs to change.
//
// The table of a function is built the first time the function is asked about,
// and kept: Locations returns a copy, which is too much to pay at every
// instruction of the search. It is safe for concurrent use.
type stmtStarts struct {
	mu     sync.Mutex
	starts map[*vm.Fn][]int // The ips of the statement starts, sorted.
}

// isStart reports whether the instruction at ip of fn is the first of a
// statement. Patching an OpBreak over the instruction does not change the
// answer, since the position table is not touched. fn may be nil, which is not a
// statement start.
func (s *stmtStarts) isStart(fn *vm.Fn, ip int) bool {
	if fn == nil {
		return false
	}
	s.mu.Lock()
	ips, ok := s.starts[fn]
	if !ok {
		ips = stmtStartIPs(fn)
		if s.starts == nil {
			s.starts = make(map[*vm.Fn][]int)
		}
		s.starts[fn] = ips
	}
	s.mu.Unlock()

	_, found := slices.BinarySearch(ips, ip)
	return found
}

// stmtStartIPs returns the ips of the statement starts of fn, sorted. An entry of
// the position table with Stmt set covers exactly one instruction, its own.
func stmtStartIPs(fn *vm.Fn) []int {
	var ips []int
	for _, loc := range fn.Locations() {
		if loc.Stmt {
			ips = append(ips, loc.IP)
		}
	}
	return ips
}
