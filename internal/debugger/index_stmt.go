package debugger

import (
	"fmt"

	"github.com/dcaiafa/bag3l/internal/vm"
)

// StmtSite is an instruction that starts a statement: where a source breakpoint
// stops.
type StmtSite struct {
	Fn *vm.Fn
	IP int
}

// StmtPos is a position in a source file where statements start, with every
// instruction that starts one there.
//
// There can be several sites. A `for` header starts a statement where the loop is
// entered and again where `continue` lands after each iteration, two ips at one
// position, so a breakpoint on it has to stop at both. The same position can in
// principle also be a statement start in more than one function.
type StmtPos struct {
	// File is the recorded path of the file.
	File string

	// Line is 1-based and Col is the 1-based byte offset in the line of the
	// first byte of the statement. Col is 0 for a statement whose position has no
	// column, which the compiler does not make.
	Line, Col int

	// Sites are the instructions that start a statement here: at least one,
	// ordered by package, literal index of the function, and ip.
	Sites []StmtSite
}

// ResolveLine binds a source breakpoint at file:line, or file:line:col, to the
// statement it is for (specs/debugger.md, section 9.1).
//
// The file is resolved as ResolveFile does, and its errors are returned as they
// are. A line below 1, or a negative column, is an error matching
// ErrInvalidPosition: it is not clamped, so that a client's mistake is reported
// and not moved to the first statement of the file. Column 0 means no column.
//
// The statement is found like this:
//
//   - With no column, it is the statement start on the line with the smallest
//     column. With a column, it is the statement start on the line with the
//     smallest column that is at or after the given one. So in
//     `xs | filter(func(x) { return x > 2 })` a column inside the lambda, before
//     its `return`, binds to the statement of its body, which starts in another
//     function, and not to the pipeline, which starts at the beginning of the
//     line.
//   - If there is none on the line, because the line has no statement or the
//     column is past the last one, it is the first statement start on the next
//     line of the file that has one, at its smallest column. The position that is
//     returned is the one that was bound, so the caller can report the
//     adjustment: it differs from the one asked for.
//   - If nothing follows in the file, the error is a *NoStatementError, which
//     matches ErrNoStatement.
//
// The position that was bound has every statement start there as a site: a `for`
// header is reached at two ips, and a breakpoint on it must stop at both. A
// column in the middle of a statement is not inside it: binding goes by the
// column where statements start, so one inside `return x > 2` is past the start
// of that statement and binds to the next one.
func (ix *ProgramIndex) ResolveLine(file string, line, col int) (StmtPos, error) {
	p, err := ix.paths.Resolve(file)
	if err != nil {
		return StmtPos{}, err
	}
	if line < 1 || col < 0 {
		return StmtPos{}, indexInvalidPosition(line, col)
	}

	i := p.FirstAtOrAfter(line, col)
	if i == len(p.Starts) {
		return StmtPos{}, &NoStatementError{File: p.Path, Line: line, Col: col}
	}
	return ix.stmtPosAt(p, i), nil
}

// LineCandidates lists the positions where statements start in the lines from
// startLine to endLine of a file, both included: the candidates of a
// breakpointLocations request. There is one entry for each distinct (line,
// column), sorted by line and column, with its sites as ResolveLine reports them.
// A line that holds a `for` header and its body has two entries, and the entry of
// the header has two sites.
//
// The file is resolved as ResolveFile does. A startLine below 1 is taken as 1,
// since a range of lines is a filter and not a position. A range that is empty
// (endLine before startLine), or that has no statement, gives a nil slice and no
// error.
func (ix *ProgramIndex) LineCandidates(file string, startLine, endLine int) ([]StmtPos, error) {
	p, err := ix.paths.Resolve(file)
	if err != nil {
		return nil, err
	}

	startLine = max(startLine, 1)
	if endLine < startLine {
		return nil, nil
	}

	var candidates []StmtPos
	i := p.FirstAtOrAfter(startLine, 0)
	for i < len(p.Starts) && p.Starts[i].Line <= endLine {
		pos := ix.stmtPosAt(p, i)
		candidates = append(candidates, pos)
		i += len(pos.Sites)
	}
	return candidates, nil
}

// LocationOf returns the source position of the instruction at ip of fn. It
// reads the position table the way a stack trace does: the entry that covers ip
// is the last one at or before it, and the instruction is a statement start when
// that entry says so, which it can only for the one instruction it covers. The
// table is cached, so the cost is a map lookup and a binary search, and nothing
// is allocated.
//
// The result is that entry of the position table (vm.LocationInfo): IP is where
// the entry starts, which is ip itself for a statement start. File is the
// recorded path and Line is 1-based. Col is the 1-based byte column and is set
// only when Stmt is true. An instruction the compiler synthesized has an empty
// File and Line 0.
//
// ok is false when there is no entry for ip: the function has none, or ip is
// before the first, or ip is not the ip of an instruction of the function, or fn
// is nil or not part of the program.
func (ix *ProgramIndex) LocationOf(fn *vm.Fn, ip int) (loc vm.LocationInfo, ok bool) {
	rec := ix.byFn[fn]
	if rec == nil {
		return vm.LocationInfo{}, false
	}
	return rec.LocationAt(ip)
}

// PlaceOf returns the source position to show for the instruction at ip of fn, which
// is where a frame stopped there is: what LocationOf finds, except for an instruction
// the compiler synthesized, which has no position of its own (the code after the call
// of `next` in a `for`, the end of a `defer` thunk). It is placed at the nearest
// position of the function before it, which is the construct it was made for: the
// `for` line, the `defer` line.
//
// It differs from LocationOf only for those instructions, and in what it returns for
// them: the position is that of an earlier entry, so Stmt is false and Col is 0 (only
// the first instruction of a statement has a column). ok is false when LocationOf's is,
// and when the function has no position at or before ip, which is the case of the whole
// of $init and $main.
func (ix *ProgramIndex) PlaceOf(fn *vm.Fn, ip int) (loc vm.LocationInfo, ok bool) {
	rec := ix.byFn[fn]
	if rec == nil {
		return vm.LocationInfo{}, false
	}
	return rec.PlaceAt(ip)
}

// stmtPosAt returns the position of the statement start at index i of the file's
// starts, with all the starts at that position, which are the ones that follow.
func (ix *ProgramIndex) stmtPosAt(p *indexPath, i int) StmtPos {
	first := p.Starts[i]
	pos := StmtPos{File: p.Path, Line: first.Line, Col: first.Col}
	for j := i; j < len(p.Starts); j++ {
		s := p.Starts[j]
		if s.Line != first.Line || s.Col != first.Col {
			break
		}
		pos.Sites = append(pos.Sites, StmtSite{Fn: s.Fn.Fn, IP: s.IP})
	}
	return pos
}

// indexInvalidPosition is the error for a line below 1 or a negative column.
func indexInvalidPosition(line, col int) error {
	return fmt.Errorf("%w: line %d, column %d (a line is 1 or more, a column 0 or more)",
		ErrInvalidPosition, line, col)
}
