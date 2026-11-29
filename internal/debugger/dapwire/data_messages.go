package dapwire

// The data breakpoints of spec 9.5 use the standard requests of DAP (dataBreakpointInfo,
// setDataBreakpoints) and its breakpoint event. What DAP has no place for is what a stop at
// one of them is about, the old and the new value of each location that changed: the
// stopped event can carry a line of text, and a client that shows more than that asks
// bag3l/status, whose body has the changes of the stop that the program is in
// (StatusBody.DataChanges).

// DataValue is the value that a watched location had at an instant, as the debuggee
// renders it (spec 10.2).
type DataValue struct {
	// Absent says that the location had no value then: an entry of a map that was not
	// there, or was deleted, and an index that is past the end of a list. Value and Type
	// are empty.
	Absent bool `json:"absent,omitempty"`

	// Value is the summary of the value, which is one line, and Type its type name.
	Value string `json:"value,omitempty"`
	Type  string `json:"type,omitempty"`
}

// DataChange is one change that a stop at a data breakpoint reports: a location that the
// program changed, and the value it had before the instruction that did it and the value
// it has now.
type DataChange struct {
	// ID is the id of the data breakpoint, the one that the response to setDataBreakpoints
	// and hitBreakpointIds of the stopped event have.
	ID int `json:"id"`

	// Description is what the breakpoint watches: the name of the variable, or the text of
	// the element or the entry (xs[2], cfg.retries). It is text of the program or of the
	// user, which the debuggee cuts at a few hundred characters.
	Description string `json:"description"`

	// Old and New are the values before and after.
	Old DataValue `json:"old"`
	New DataValue `json:"new"`
}
