package debugger

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/dcaiafa/bag3l/internal/vm"
)

// This file is the rendering of values (docs/debugger.md, section 10.2): the
// summary line a debugger shows for a value, its type name and how many children
// it has. It is the pure part of the data view: what a value looks like depends on
// the value alone, plus the names of the program's functions, which the renderer
// reads from the program.
//
// # Summaries
//
//	nil, bool, int, float  the literal, as print writes it (a float with a whole
//	                       value prints like an int, as print does: the type
//	                       tells them apart); an int in hexadecimal if the format
//	                       asks for it: 0x1f, -0x1f
//	str                    quoted and escaped as a Bag3l string literal; a string
//	                       of more than 200 characters shows the first 200 and,
//	                       after the closing quote, an ellipsis and the total:
//	                       "abc"… (1234 chars). Characters are runes; an invalid
//	                       UTF-8 byte counts as one
//	list                   list(3) [1, "a", list(2)]
//	map                    map(2) {a: 1, ["b c"]: 2, [3]: nil}
//	func, closure          func name (main.b3:12), and func name (native) for a
//	                       function of Go
//	iterator               iterator (suspended at main.b3:7), iterator (not
//	                       started), iterator (running), iterator (finished);
//	                       Iterator (open) and Iterator (closed) for the native
//	                       ones
//	error                  the message, on one line
//	regex                  r`pattern`
//	box (IL stack only)    box(<summary of the content>)
//	anything else          Type(String()), on one line, such as Duration(1h0m0s)
//
// A preview shows at most previewItems elements, stops before it goes past
// previewWidth characters, and shows an element that is itself a collection as
// list(n) or map(n) alone, so a preview never descends into a collection and
// terminates for a value that contains itself. A list of n elements costs the
// first previewItems of them, not n.
//
// The message of an error thrown with a value that is not a string is the summary
// of that value, so an error on its own that was thrown with a list shows the
// preview of the list. An error that is an element or a key in a preview shows such
// a collection as list(n) or map(n) alone instead: an error and the collection it was
// thrown with can hold each other, and a preview that went into the collection
// would never end.
//
// Nothing here calls String() on a value of the VM's own collections: the String of
// a list that contains itself does not return. Values of other types are asked for
// their String and their Type with a recover, so one that panics is shown as such
// instead of taking the debugger down.

// ValueFormat says how values are rendered. It is passed down to every summary.
type ValueFormat struct {
	// Hex asks for integers in hexadecimal (DAP's value formatting option): an int
	// is 0x followed by its digits in lower case, and a negative one has the sign of
	// its value in front, as -0x1f, the way that the %#x of the language's own formats
	// writes it, and not as the bits of its two's complement. It applies to every int
	// that a summary shows: a variable, an element in the preview of a list, the value
	// of an entry of a map, the content of a box, what an error was thrown with. It
	// does not apply to what is not the value of an int: the number of elements in
	// list(3), the index in [0], and the name that a map key makes, which does not
	// depend on the format, so that a name can be found again whatever the format.
	Hex bool
}

// The limits of the rendering.
const (
	// summaryStringRunes is how many characters of a string a summary shows.
	summaryStringRunes = 200

	// previewItems and previewWidth bound the preview of a list or a map: the
	// number of elements it shows, and the number of characters of its text, which
	// it does not go past (the first element is always shown).
	previewItems = 5
	previewWidth = 80

	// previewStringRunes bounds a string inside a preview, previewItemRunes any
	// element of one, and previewEntryRunes an entry of a map (a key and a value).
	previewStringRunes = 16
	previewItemRunes   = 48
	previewEntryRunes  = 64

	// keyNameRunes bounds the text of a name that is made of a map key.
	keyNameRunes = 200

	// maxFullTextRunes bounds the full text of a string that was asked for.
	maxFullTextRunes = 1 << 20
)

// MaxChildren is the most children that Children returns, whatever count it is
// asked for (0 or less is all of them). A collection that has more is read in
// pages, and its size is in the counts of the Variable or the Scope.
const MaxChildren = 10000

// Summary returns the summary of v, per spec 10.2, as the package comment above
// describes. It is a function of the value alone, and for a function of Go it
// names the function by its Go name (the engine, which knows the program, names it
// as the program calls it). It never panics, and it terminates for a collection
// that contains itself.
func Summary(v vm.Value, f ValueFormat) string {
	return (&valueRenderer{}).Summary(v, f)
}

// TypeName returns the type of v as the language reports it (Value.Type: "Int",
// "str", "list", "Func", ...), and "nil" for nil. It never panics: a value whose
// Type panics is "?".
func TypeName(v vm.Value) (name string) {
	defer func() {
		if recover() != nil {
			name = "?"
		}
	}()
	box, ok := v.(vm.ValueRef)
	if ok && box.Ref == nil {
		// ValueRef.Type reads the cell, which the zero ValueRef does not have.
		return "&?"
	}
	return vm.TypeName(v)
}

// ChildCounts returns how many children v has, for paging: the named ones and the
// indexed ones. A list has its elements as indexed children; a map its entries,
// a closure its captures, an error its two fields, a box its content and a string
// that a summary cuts its full text as named children; any other value has none.
func ChildCounts(v vm.Value) (named, indexed int) {
	kind, ok := containerKind(v)
	if !ok {
		return 0, 0
	}
	return childCounts(v, kind)
}

// containerKind says what kind of handle v needs for its children, and false if v
// has none. It never panics: a value that cannot be asked has no children.
func containerKind(v vm.Value) (kind handleKind, ok bool) {
	defer func() {
		if recover() != nil {
			kind, ok = 0, false
		}
	}()
	switch v := v.(type) {
	case *vm.List:
		return hkList, v.Len() > 0
	case *vm.Map:
		return hkMap, v.Len() > 0
	case *vm.Closure:
		return hkClosure, len(v.DebugCaptures()) > 0
	case *vm.RuntimeError:
		return hkError, true
	case vm.ValueRef:
		return hkBox, v.Ref != nil
	// A generator (*vm.ILIterator) has no children yet: the task that expands it
	// adds its kind of handle, its case here and in childCounts and valueChildren,
	// and nothing else changes.
	case vm.String:
		s := v.String()
		// A string of up to 200 bytes cannot have more than 200 characters.
		return hkString, len(s) > summaryStringRunes && utf8.RuneCountInString(s) > summaryStringRunes
	}
	return 0, false
}

// childCounts returns the counts of the children of a value of the given kind.
func childCounts(v vm.Value, kind handleKind) (named, indexed int) {
	switch kind {
	case hkList:
		return 0, v.(*vm.List).Len()
	case hkMap:
		return v.(*vm.Map).Len(), 0
	case hkClosure:
		return len(v.(*vm.Closure).DebugCaptures()), 0
	case hkError:
		return 2, 0
	case hkErrorStack:
		return 0, len(v.(*vm.RuntimeError).Stack)
	case hkBox, hkString:
		return 1, 0
	}
	return 0, 0
}

// valueRenderer renders values. The zero value works, and names functions of Go by
// their Go name and shows no position for a generator. newValueRenderer builds one
// that knows the program. It is immutable after it is built, so any goroutine can
// use it.
type valueRenderer struct {
	// index finds the source position of an instruction, for the place a generator
	// is suspended at. It is nil in the zero renderer.
	index *ProgramIndex

	// main is the main package, whose initializer is the one that needs no package
	// in its name. It is nil in the zero renderer.
	main *vm.CompiledPackage

	// natives maps a native function to the name its package exports it under.
	natives map[*vm.NativeFn]nativeName
}

// nativeName is the name a native function goes by in a program: the name its
// package exports it under, qualified by the package unless it is in $global.
type nativeName struct {
	Text   string
	Global bool
}

// betterThan says which of two names of one function is the one to show: the
// unqualified one of $global, and otherwise the first in alphabetical order, so that
// the choice does not depend on the order of a map.
func (n nativeName) betterThan(o nativeName) bool {
	if n.Global != o.Global {
		return n.Global
	}
	return n.Text < o.Text
}

// newValueRenderer builds the renderer of a program: it finds the name that each
// native function of the builtin packages is exported under. index may be nil.
func newValueRenderer(prog *vm.Program, index *ProgramIndex) *valueRenderer {
	r := &valueRenderer{index: index, natives: make(map[*vm.NativeFn]nativeName)}
	if prog == nil {
		return r
	}
	if len(prog.Packages) > 0 {
		r.main = prog.MainPackage()
	}
	for _, pkg := range prog.Packages {
		if pkg == nil || !pkg.Builtin {
			continue
		}
		for name, literal := range pkg.Symbols {
			if literal < 0 || literal >= len(pkg.Literals) {
				continue
			}
			native, ok := pkg.Literals[literal].(*vm.NativeFn)
			if !ok || native == nil {
				continue
			}
			candidate := nativeName{Text: name, Global: pkg.Name == indexGlobalPackage}
			if !candidate.Global {
				candidate.Text = lastElement(pkg.Name) + "." + name
			}
			old, exists := r.natives[native]
			if !exists || candidate.betterThan(old) {
				r.natives[native] = candidate
			}
		}
	}
	return r
}

// lastElement returns the last element of a package path: "hex" for
// "encoding/hex", which is the name a program qualifies its functions with.
func lastElement(path string) string {
	i := strings.LastIndexByte(path, '/')
	return path[i+1:]
}

// Summary renders v. See the package-level Summary.
func (r *valueRenderer) Summary(v vm.Value, f ValueFormat) string {
	return r.render(v, f, false)
}

// summaryInPreview renders v where it is an element or a key in the preview of a
// collection. It is Summary, except that an error shows the value it was thrown
// with as an element of a preview is shown: a collection is its size alone. An
// error that showed it in full would open that collection, which can be the one
// that holds the error, and a preview never descends into a collection.
func (r *valueRenderer) summaryInPreview(v vm.Value, f ValueFormat) string {
	return r.render(v, f, true)
}

// render is Summary and summaryInPreview: it renders v, or says that it cannot be
// rendered, and never panics.
func (r *valueRenderer) render(v vm.Value, f ValueFormat, inPreview bool) (s string) {
	defer func() {
		p := recover()
		if p != nil {
			s = "<unprintable value: " + panicText(p) + ">"
		}
	}()
	return r.summary(v, f, 0, inPreview)
}

// summary renders v. depth counts the boxes it is inside, which only a malformed
// value nests. inPreview says that v is an element or a key in a preview, which
// only an error is rendered differently for (see summaryInPreview).
func (r *valueRenderer) summary(v vm.Value, f ValueFormat, depth int, inPreview bool) string {
	switch v := v.(type) {
	case nil:
		return "nil"
	case vm.Bool:
		return strconv.FormatBool(v.Bool())
	case vm.Int:
		return formatInt(v, f)
	case vm.Float:
		return v.String()
	case vm.String:
		return stringSummary(v.String())
	case *vm.List:
		return r.listSummary(v, f)
	case *vm.Map:
		return r.mapSummary(v, f)
	case *vm.Closure:
		return r.funcSummary(v.DebugFn())
	case *vm.Fn:
		return r.funcSummary(v)
	case *vm.NativeFn:
		return "func " + r.NativeName(v) + " (native)"
	case *vm.RuntimeError:
		return limitedText(r.errorMessage(v, f, inPreview))
	case *vm.Regex:
		return regexSummary(v)
	case *vm.ILIterator:
		return r.generatorSummary(v)
	case *vm.NativeIterator:
		if v.IsClosed() {
			return "Iterator (closed)"
		}
		return "Iterator (open)"
	case vm.ValueRef:
		return r.boxSummary(v, f, depth, inPreview)
	}
	return objectSummary(v)
}

// objectSummary renders a value of a type that the debugger does not know, a native
// object: its type, and its String in parentheses, cut like a string if it is long.
// The type is in the summary, as well as in the Variable, so that an object in the
// preview of a list is told from the others: a duration and a number can both be
// written 3.
func objectSummary(v vm.Value) string {
	text := limitedText(safeString(v))
	typ := TypeName(v)
	if typ == "" {
		return text
	}
	return typ + "(" + text + ")"
}

// formatInt renders an integer, in decimal or, if the format asks for it, in
// hexadecimal (ValueFormat.Hex): the digits of the magnitude after 0x, with the sign of
// the value in front. The magnitude of the smallest int is taken as an unsigned number,
// which can hold it.
func formatInt(i vm.Int, f ValueFormat) string {
	n := i.Int64()
	if !f.Hex {
		return strconv.FormatInt(n, 10)
	}
	if n < 0 {
		return "-0x" + strconv.FormatUint(-uint64(n), 16)
	}
	return "0x" + strconv.FormatUint(uint64(n), 16)
}

// stringSummary quotes s as a Bag3l string literal and, if it has more than
// summaryStringRunes characters, cuts it there and says how long it is.
func stringSummary(s string) string {
	quoted, cut := quoteLimit(s, summaryStringRunes)
	if !cut {
		return quoted
	}
	return quoted + cutNote(s)
}

// cutNote is what follows a cut string: an ellipsis and the number of characters
// that the whole string has.
func cutNote(whole string) string {
	return "… (" + strconv.Itoa(utf8.RuneCountInString(whole)) + " chars)"
}

// regexSummary writes the pattern of a regular expression in the form of the
// literal that makes one, cut like a string if it is long.
func regexSummary(re *vm.Regex) string {
	pattern := re.String()
	text, cut := plainLimit(pattern, summaryStringRunes)
	s := "r`" + text + "`"
	if cut {
		s += cutNote(pattern)
	}
	return s
}

// errorMessage returns the message of an error as Message does, without asking a
// thrown value for its String: the String of a collection that contains itself
// does not return, and an error can carry any value. A thrown value that is not a
// string is rendered as a summary is, or, if the error is in a preview (inPreview),
// as an element of the preview is: an error and the collection it was thrown with can
// hold each other, so the preview of one would otherwise hold the preview of the
// other without end.
func (r *valueRenderer) errorMessage(e *vm.RuntimeError, f ValueFormat, inPreview bool) string {
	switch {
	case e.Err != nil:
		return e.Err.Error()
	case e.ErrValue == nil:
		return "<no message>"
	}
	thrown, ok := e.ErrValue.(vm.String)
	if ok {
		return thrown.String()
	}
	if inPreview {
		return r.previewItem(e.ErrValue, f)
	}
	return r.Summary(e.ErrValue, f)
}

// funcSummary renders a function of Bag3l: its name as the user knows it and
// where it is declared.
func (r *valueRenderer) funcSummary(fn *vm.Fn) string {
	if fn == nil {
		return "func ?"
	}
	s := "func " + r.FrameName(fn)
	pos := fn.DebugInfo().DeclPos
	if pos.Line > 0 {
		s += " (" + pos.File + ":" + strconv.Itoa(pos.Line) + ")"
	}
	return s
}

// generatorSummary renders a generator by its type and its state.
func (r *valueRenderer) generatorSummary(it *vm.ILIterator) string {
	info := it.DebugInfo()
	if info.State != vm.ILIteratorSuspended {
		return "iterator (" + info.State.String() + ")"
	}
	// The generator continues after the yield it is suspended at, and the
	// instruction before is the yield.
	if r.index != nil {
		loc, ok := r.index.LocationOf(info.Fn, info.SavedIP-1)
		if ok && loc.Line > 0 {
			return "iterator (suspended at " + loc.File + ":" + strconv.Itoa(loc.Line) + ")"
		}
	}
	return "iterator (suspended)"
}

// boxSummary renders a box of the IL stack: box(content).
func (r *valueRenderer) boxSummary(box vm.ValueRef, f ValueFormat, depth int, inPreview bool) string {
	if box.Ref == nil {
		return "box(<no cell>)"
	}
	if depth >= 3 {
		return "box(…)"
	}
	return "box(" + r.summary(*box.Ref, f, depth+1, inPreview) + ")"
}

// listSummary renders a list: its length and a preview of its first elements.
func (r *valueRenderer) listSummary(l *vm.List, f ValueFormat) string {
	n := l.Len()
	head := "list(" + strconv.Itoa(n) + ")"
	if n == 0 {
		return head
	}
	var p preview
	for i := 0; i < n && p.Fits(); i++ {
		if !p.Add(r.previewItem(l.Get(i), f)) {
			break
		}
	}
	return head + " [" + p.Text(n) + "]"
}

// mapSummary renders a map: its size and a preview of its first entries, in the
// order they were inserted.
func (r *valueRenderer) mapSummary(m *vm.Map, f ValueFormat) string {
	n := m.Len()
	head := "map(" + strconv.Itoa(n) + ")"
	if n == 0 {
		return head
	}
	var p preview
	m.ForEach(func(k, v vm.Value) bool {
		if !p.Fits() {
			return false
		}
		return p.Add(cutRunes(r.keyName(k)+": "+r.previewItem(v, f), previewEntryRunes))
	})
	return head + " {" + p.Text(n) + "}"
}

// preview accumulates the elements of the preview of a collection, within its
// bounds.
type preview struct {
	text  strings.Builder
	width int
	shown int
}

// Fits reports whether another element may be added: the count has not been
// reached.
func (p *preview) Fits() bool {
	return p.shown < previewItems
}

// Add appends an element, unless it would take the text past previewWidth. The
// first element is always added. It reports whether the element was added, which
// is whether to go on.
func (p *preview) Add(item string) bool {
	w := utf8.RuneCountInString(item)
	if p.shown > 0 {
		if p.width+2+w > previewWidth {
			return false
		}
		p.text.WriteString(", ")
		p.width += 2
	}
	p.text.WriteString(item)
	p.width += w
	p.shown++
	return true
}

// Text returns the preview, with an ellipsis if the collection had more than the
// preview shows (total is the number of elements it has).
func (p *preview) Text(total int) string {
	if p.shown >= total {
		return p.text.String()
	}
	return p.text.String() + ", …"
}

// previewItem renders an element of a collection for a preview: a short form, in
// which a collection is only its size, and so is the one an error was thrown with.
func (r *valueRenderer) previewItem(v vm.Value, f ValueFormat) string {
	var s string
	switch v := v.(type) {
	case vm.String:
		quoted, cut := quoteLimit(v.String(), previewStringRunes)
		if cut {
			quoted += "…"
		}
		s = quoted
	case *vm.List:
		return "list(" + strconv.Itoa(v.Len()) + ")"
	case *vm.Map:
		return "map(" + strconv.Itoa(v.Len()) + ")"
	default:
		s = r.summaryInPreview(v, f)
	}
	return cutRunes(s, previewItemRunes)
}

// keyName returns the name of the entry of a map with the key k, which is also how
// a preview writes the key: a string that is an identifier is itself, any other
// string is quoted in brackets (["a b"]), and any other key is its summary in
// brackets ([3]); a key that is an error shows what it was thrown with as an
// element of a preview does. A float with a whole value gets a ".0", so that [1.0]
// and [1] are not one name for two keys. The name does not depend on the
// ValueFormat, so that a name that was given out can be found again whatever
// format asks for it.
func (r *valueRenderer) keyName(k vm.Value) string {
	switch k := k.(type) {
	case vm.String:
		s := k.String()
		if isIdentifier(s) {
			return s
		}
		quoted, cut := quoteLimit(s, keyNameRunes)
		if cut {
			quoted += "…"
		}
		return "[" + quoted + "]"
	case vm.Float:
		return "[" + floatKeyText(k) + "]"
	}
	return "[" + cutRunes(r.summaryInPreview(k, ValueFormat{}), keyNameRunes) + "]"
}

// floatKeyText writes a float as print does, with ".0" added when that would be
// a whole number, so that it cannot be mistaken for an int.
func floatKeyText(f vm.Float) string {
	s := f.String()
	if strings.IndexFunc(s, func(r rune) bool { return !unicode.IsDigit(r) && r != '-' }) < 0 {
		return s + ".0"
	}
	return s
}

// safeString returns v.String(), or says that it panicked.
func safeString(v vm.Value) (s string) {
	defer func() {
		p := recover()
		if p != nil {
			s = "<String() panicked: " + panicText(p) + ">"
		}
	}()
	return v.String()
}

// panicText describes a recovered panic value without being able to panic itself.
func panicText(p any) (s string) {
	defer func() {
		if recover() != nil {
			s = "<unprintable panic>"
		}
	}()
	return cutRunes(fmt.Sprint(p), 100)
}

// limitedText renders text that is not a string literal (an error message, the
// String of an object) on one line, cut like a string if it is long.
func limitedText(s string) string {
	text, cut := plainLimit(s, summaryStringRunes)
	if !cut {
		return text
	}
	return text + cutNote(s)
}

// cutRunes returns s cut to n characters, with an ellipsis if it was cut.
func cutRunes(s string, n int) string {
	if len(s) <= n {
		return s
	}
	i := 0
	for count := range s {
		if i == n {
			return s[:count] + "…"
		}
		i++
	}
	return s
}

// Quoting.
//
// A Bag3l string literal (lexer.lox, STRING) holds any character but a quote, a
// backslash, a carriage return and a line feed, and has the escapes \n \r \t \"
// \\ and \xHH, where HH are two hexadecimal digits and the escape is one byte.
// There is no escape for a character by its code point, so a character that is
// not printable is written as the \xHH of each byte of its UTF-8 encoding, and a
// byte that is not valid UTF-8 as its own \xHH: the literal then makes the same
// bytes as the string it was made from.

// quoteString returns s as a Bag3l string literal, whatever its length.
func quoteString(s string) string {
	quoted, _ := quoteLimit(s, -1)
	return quoted
}

// quoteLimit returns s as a Bag3l string literal, cut after limit characters (a
// negative limit is no limit), and whether it was cut. What it does not do is count
// the characters that it leaves out: a caller that wants the total asks for it
// (cutNote), and one that does not, a preview, does not pay for it.
func quoteLimit(s string, limit int) (quoted string, cut bool) {
	var b strings.Builder
	b.Grow(min(len(s), 256) + 2)
	b.WriteByte('"')
	count := 0
	for i := 0; i < len(s); {
		if limit >= 0 && count == limit {
			cut = true
			break
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		writeEscaped(&b, r, s[i:i+size], true)
		i += size
		count++
	}
	b.WriteByte('"')
	return b.String(), cut
}

// plainLimit is quoteLimit for text that is shown as it is: a message, a pattern.
// It writes no quotes, and leaves quotes and backslashes alone, but a character that
// a terminal or a line of output could not hold is escaped the same way.
func plainLimit(s string, limit int) (text string, cut bool) {
	var b strings.Builder
	b.Grow(min(len(s), 256))
	count := 0
	for i := 0; i < len(s); {
		if limit >= 0 && count == limit {
			cut = true
			break
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		writeEscaped(&b, r, s[i:i+size], false)
		i += size
		count++
	}
	return b.String(), cut
}

// writeEscaped writes the character r, whose bytes are raw, as it appears inside
// a string literal. A quote and a backslash are escaped only if quoting.
func writeEscaped(b *strings.Builder, r rune, raw string, quoting bool) {
	switch {
	case r == utf8.RuneError && len(raw) == 1:
		writeHexByte(b, raw[0])
	case r == '"' && quoting:
		b.WriteString(`\"`)
	case r == '\\' && quoting:
		b.WriteString(`\\`)
	case r == '\n':
		b.WriteString(`\n`)
	case r == '\r':
		b.WriteString(`\r`)
	case r == '\t':
		b.WriteString(`\t`)
	case unicode.IsPrint(r):
		b.WriteString(raw)
	default:
		for i := 0; i < len(raw); i++ {
			writeHexByte(b, raw[i])
		}
	}
}

func writeHexByte(b *strings.Builder, c byte) {
	const digits = "0123456789abcdef"
	b.WriteString(`\x`)
	b.WriteByte(digits[c>>4])
	b.WriteByte(digits[c&15])
}
