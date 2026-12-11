package vm

// tryCatch is an entry of frame.tryCatches: one catch clause of a try statement
// that is active in the frame. A statement pushes one entry for each of its
// clauses (OpBeginTry for a catch-all, OpBeginTryOf for a typed clause), the last
// clause first, so the entries of a statement are contiguous, the first clause is
// on top and they share their base.
type tryCatch struct {
	// CatchAddr is the address of the handler of the clause.
	CatchAddr int

	// typ is the type of the errors that the clause catches, nil for a catch-all.
	typ *ErrorType

	// base is len(frame.tryCatches) before the statement pushed its first entry:
	// the index where its entries start.
	base int
}

func newTryCatch(catchAddr int, typ *ErrorType, base int) tryCatch {
	return tryCatch{CatchAddr: catchAddr, typ: typ, base: base}
}

// Base returns the index in frame.tryCatches where the entries of the try
// statement of this entry start.
func (tc tryCatch) Base() int {
	return tc.base
}

// Catches reports whether the clause catches err, a recoverable error: a catch-all
// does, and a typed clause does when the type of the error is its type or
// descends from it.
func (tc tryCatch) Catches(err *RuntimeError) bool {
	return tc.typ == nil || err.ErrType().IsA(tc.typ)
}

// findCatch returns the entry of f.tryCatches[:n] that catches err, and the base
// of its try statement. ok is false when none does. It does not change the frame.
//
// It looks at the try statements from the innermost, the one on top of
// f.tryCatches[:n]. Within a statement the clauses are tested in source order,
// which is from the top of its entries down, and the first that catches err wins.
// A statement with no such clause is passed over: the search goes on with the
// entries below it, which is what the unwinder does when it leaves it.
//
// resume and DebugWillCatch both use it, so that what the debugger predicts is
// what the interpreter does.
func findCatch(f *frame, n int, err *RuntimeError) (tc tryCatch, base int, ok bool) {
	for n > 0 {
		base = f.tryCatches[n-1].Base()
		for i := n - 1; i >= base; i-- {
			if f.tryCatches[i].Catches(err) {
				return f.tryCatches[i], base, true
			}
		}
		n = base
	}
	return tryCatch{}, 0, false
}

// findImplicitCatch returns the innermost entry of f.tryCatches[:n] whose handler
// the compiler synthesized (Fn.isImplicitCatch: the try statement of the rewrite of
// a for loop, which closes the iterator and throws the error again), and the base
// of its try statement. ok is false when there is none. It does not change the
// frame.
//
// It is how a fault is offered to the frame: no clause of the program ever sees a
// fault, and this one is not a clause of the program. resume enters the entry as it
// enters one that caught an error, so that the try statements of the program above
// it are left without being entered. An implicit entry is never stale: a loop is
// left through its OpEndTry, which drops the entries that a break or a continue in
// its body left on top before it removes its own, or through its handler.
func findImplicitCatch(f *frame, n int) (tc tryCatch, base int, ok bool) {
	for i := n - 1; i >= 0; i-- {
		if f.fn.isImplicitCatch(f.tryCatches[i].CatchAddr) {
			return f.tryCatches[i], f.tryCatches[i].Base(), true
		}
	}
	return tryCatch{}, 0, false
}

// tryDepth returns the number of try statements that have entries in tryCatches:
// a statement with several clauses counts once.
func tryDepth(tryCatches []tryCatch) int {
	depth := 0
	for n := len(tryCatches); n > 0; n = tryCatches[n-1].Base() {
		depth++
	}
	return depth
}
