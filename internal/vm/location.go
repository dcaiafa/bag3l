package vm

// Location is an entry of a function's position table (Fn.locations). From ip
// onward, up to the next entry, instructions are attributed to the given source
// position.
//
// The table is sorted by ip and the first entry of a non-empty function is at
// ip 0. An entry with stmt set covers exactly one instruction, its own: the
// instruction after it always has an entry of its own. The entry that covers an
// ip therefore says whether that ip is a statement start.
type Location struct {
	ip       int
	filename int // literal index
	lineNum  int
	col      int // 1-based byte offset; recorded for statement starts only
	fn       int // literal index of the function's name
	stmt     bool
}

// LocationInfo is an exported copy of a position table entry. See
// (*Fn).Locations.
type LocationInfo struct {
	// IP is the index of the first instruction the entry covers.
	IP int

	// File is the source file name exactly as the compiler saw it. It is empty
	// for instructions the compiler synthesized.
	File string

	// Line is 1-based. It is 0 for instructions the compiler synthesized.
	Line int

	// Col is a 1-based byte offset. It is set only when Stmt is true.
	Col int

	// Stmt is true when IP is the first instruction of a statement. Line and Col
	// then locate the statement, which is not necessarily where the instruction
	// itself came from.
	Stmt bool
}

func (l *Location) info(pkg *CompiledPackage) LocationInfo {
	return LocationInfo{
		IP:   l.ip,
		File: pkg.Literals[l.filename].(String).String(),
		Line: l.lineNum,
		Col:  l.col,
		Stmt: l.stmt,
	}
}

// Locations returns a copy of the function's position table, sorted by IP.
//
// Each entry covers the instructions from its IP up to the IP of the next entry
// (or the end of the function). An entry with Stmt set covers exactly one
// instruction, so the entry covering any IP reports whether that IP is a
// statement start. A function with no instructions has no entries.
func (f *Fn) Locations() []LocationInfo {
	infos := make([]LocationInfo, len(f.locations))
	for i := range f.locations {
		infos[i] = f.locations[i].info(f.pkg)
	}
	return infos
}
