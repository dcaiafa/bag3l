package debugger_test

import (
	"errors"
	"math"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/dcaiafa/bag3l/internal/debugger"
	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/stretchr/testify/require"
)

// These tests are of the rendering of values, which is a function of the value
// alone: the summary a debugger shows (spec 10.2), the type name and the number of
// children. The summaries of the values that need a program (functions, generators,
// natives by their exported names) are checked in the tests that stop one.

// varsSummary renders v with the default format.
func varsSummary(v vm.Value) string {
	return debugger.Summary(v, debugger.ValueFormat{})
}

// varsList makes a list of the values.
func varsList(values ...vm.Value) *vm.List {
	return vm.NewListWithSlice(values)
}

// varsMap makes a map from pairs of a key and a value.
func varsMap(pairs ...vm.Value) *vm.Map {
	m := vm.NewMap()
	for i := 0; i < len(pairs); i += 2 {
		m.Put(pairs[i], pairs[i+1])
	}
	return m
}

func TestSummaryOfScalars(t *testing.T) {
	require.Equal(t, "nil", varsSummary(nil))
	require.Equal(t, "true", varsSummary(vm.NewBool(true)))
	require.Equal(t, "false", varsSummary(vm.NewBool(false)))
	require.Equal(t, "0", varsSummary(vm.NewInt(0)))
	require.Equal(t, "-42", varsSummary(vm.NewInt(-42)))
	require.Equal(t, "9223372036854775807", varsSummary(vm.NewInt(1<<63-1)))

	// Floats print as print writes them: the same text as the language's own, so a
	// float with a whole value looks like an int, which its type tells apart.
	for _, f := range []float64{1.5, 3, -2, 0.1, 1000000, 1e21, 123456789.123, 0} {
		v := vm.NewFloat(f)
		require.Equal(t, v.String(), varsSummary(v))
	}
	require.Equal(t, "3", varsSummary(vm.NewFloat(3)))
	require.Equal(t, "1e+06", varsSummary(vm.NewFloat(1000000)))
	require.Equal(t, "Float", debugger.TypeName(vm.NewFloat(3)))
}

// The hexadecimal format applies to every int that a summary shows, with the sign of the
// value in front, and to nothing that is not the value of an int.
func TestSummaryOfIntsInHex(t *testing.T) {
	hex := debugger.ValueFormat{Hex: true}
	for _, c := range []struct {
		n    int64
		want string
	}{
		{0, "0x0"},
		{10, "0xa"},
		{255, "0xff"},
		{-255, "-0xff"},
		{math.MaxInt64, "0x7fffffffffffffff"},
		{math.MinInt64, "-0x8000000000000000"},
	} {
		require.Equal(t, c.want, debugger.Summary(vm.NewInt(c.n), hex), "%d", c.n)
		require.Equal(t, strconv.FormatInt(c.n, 10), varsSummary(vm.NewInt(c.n)), "the default is decimal")
	}

	// The elements in the preview of a list, the values of the entries of a map, and
	// the content of a box.
	require.Equal(t, "list(2) [0x1, list(1)]", debugger.Summary(varsList(varsInt(1), varsList(varsInt(10))), hex))
	require.Equal(t, "list(3) [0x1, 0xa, 0xff]", debugger.Summary(varsList(varsInt(1), varsInt(10), varsInt(255)), hex))
	require.Equal(t, "map(1) {a: 0xff}", debugger.Summary(varsMap(varsStr("a"), varsInt(255)), hex))
	content := varsInt(31)
	require.Equal(t, "box(0x1f)", debugger.Summary(vm.NewValueRef(&content), hex))

	// What is not the value of an int: a count, the name that a key makes, a float, a
	// string that looks like a number, and a bool.
	long := make([]vm.Value, 11)
	for i := range long {
		long[i] = varsInt(int64(i))
	}
	require.True(t, strings.HasPrefix(debugger.Summary(varsList(long...), hex), "list(11) [0x0, 0x1, "))
	require.Equal(t, "map(1) {[255]: 0x1}", debugger.Summary(varsMap(varsInt(255), varsInt(1)), hex))
	require.Equal(t, "2.5", debugger.Summary(vm.NewFloat(2.5), hex))
	require.Equal(t, "3", debugger.Summary(vm.NewFloat(3), hex))
	require.Equal(t, `"255"`, debugger.Summary(varsStr("255"), hex))
	require.Equal(t, "true", debugger.Summary(vm.NewBool(true), hex))
	require.Equal(t, "nil", debugger.Summary(nil, hex))
}

func TestTypeNames(t *testing.T) {
	require.Equal(t, "Nil", debugger.TypeName(nil))
	require.Equal(t, "Bool", debugger.TypeName(vm.NewBool(true)))
	require.Equal(t, "Int", debugger.TypeName(vm.NewInt(1)))
	require.Equal(t, "Float", debugger.TypeName(vm.NewFloat(1)))
	require.Equal(t, "Str", debugger.TypeName(vm.NewString("s")))
	require.Equal(t, "List", debugger.TypeName(vm.NewList()))
	require.Equal(t, "Map", debugger.TypeName(vm.NewMap()))
	require.Equal(t, "Regex", debugger.TypeName(vm.NewRegex(regexp.MustCompile("a"))))
	require.Equal(t, "fault", debugger.TypeName(&vm.RuntimeError{Err: errors.New("e")}))
	require.Equal(t, "Func", debugger.TypeName(vm.NewNativeFn(varsUnexportedNative)))
	require.Equal(t, "Iter", debugger.TypeName(vm.NewIterator(nil, nil, 1)))

	// A box shows the type of its content, and the zero box, which has none, does
	// not crash it.
	content := vm.Value(vm.NewInt(1))
	require.Equal(t, "&Int", debugger.TypeName(vm.NewValueRef(&content)))
	require.Equal(t, "&?", debugger.TypeName(vm.ValueRef{}))

	// A type that panics is "?".
	require.Equal(t, "?", debugger.TypeName(&varsThing{panicType: true}))
	require.Equal(t, "thing", debugger.TypeName(&varsThing{typ: varsThingType}))
}

func TestSummaryOfStringsQuotesAndEscapes(t *testing.T) {
	cases := []struct{ in, want string }{
		{"", `""`},
		{"plain", `"plain"`},
		{`say "hi"`, `"say \"hi\""`},
		{`back\slash`, `"back\\slash"`},
		{"line\nbreak\r\tand tab", `"line\nbreak\r\tand tab"`},
		{"\x01\x1f\x7f", `"\x01\x1f\x7f"`},
		{"braces {x} $y", `"braces {x} $y"`},
		{"é ü 日本語", `"é ü 日本語"`},
		// A byte that is not UTF-8 is its own \xHH: the literal makes the same bytes.
		{"bad\xffbyte", `"bad\xffbyte"`},
		// A character that is not printable is written as the bytes of its encoding,
		// since the language has no escape by code point.
		{"zero​width", `"zero\xe2\x80\x8bwidth"`},
		{"nbsp ", `"nbsp\xc2\xa0"`},
		{" ", `"\xe2\x80\xa8"`},
	}
	for _, c := range cases {
		require.Equal(t, c.want, varsSummary(vm.NewString(c.in)), "%q", c.in)
	}
}

func TestSummaryOfStringsTruncation(t *testing.T) {
	// 200 characters are shown whole, and 201 are cut at 200, with the length that
	// the string has after the closing quote.
	exact := strings.Repeat("x", 200)
	require.Equal(t, `"`+exact+`"`, varsSummary(vm.NewString(exact)))

	over := strings.Repeat("x", 201)
	require.Equal(t, `"`+exact+`"… (201 chars)`, varsSummary(vm.NewString(over)))

	long := strings.Repeat("ab", 5000)
	require.Equal(t, `"`+strings.Repeat("ab", 100)+`"… (10000 chars)`, varsSummary(vm.NewString(long)))

	// Characters are counted, not bytes: 150 two-byte characters are 300 bytes and
	// fit, and 300 of them are cut after 200 characters, never in the middle of one.
	fits := strings.Repeat("é", 150)
	require.Equal(t, `"`+fits+`"`, varsSummary(vm.NewString(fits)))
	multi := strings.Repeat("é", 300)
	require.Equal(t, `"`+strings.Repeat("é", 200)+`"… (300 chars)`, varsSummary(vm.NewString(multi)))

	// Four-byte characters too, mixed with ASCII.
	mixed := strings.Repeat("a😀", 150)
	got := varsSummary(vm.NewString(mixed))
	require.Equal(t, `"`+strings.Repeat("a😀", 100)+`"… (300 chars)`, got)

	// The count is of the characters of the string, and an escape is one character:
	// 200 quotes are 200 characters that take 400 to write.
	quotes := strings.Repeat(`"`, 210)
	require.Equal(t, `"`+strings.Repeat(`\"`, 200)+`"… (210 chars)`, varsSummary(vm.NewString(quotes)))

	// Each byte that is not UTF-8 is a character.
	bad := strings.Repeat("\xff", 205)
	require.Equal(t, `"`+strings.Repeat(`\xff`, 200)+`"… (205 chars)`, varsSummary(vm.NewString(bad)))

	// A string that was cut has a child: its full text.
	named, indexed := debugger.ChildCounts(vm.NewString(over))
	require.Equal(t, 1, named)
	require.Zero(t, indexed)
	named, indexed = debugger.ChildCounts(vm.NewString(exact))
	require.Zero(t, named)
	require.Zero(t, indexed)
}

func TestSummaryOfLists(t *testing.T) {
	require.Equal(t, "list(0)", varsSummary(vm.NewList()))
	require.Equal(t, "list(1) [7]", varsSummary(varsList(varsInt(7))))
	require.Equal(t, `list(3) [1, "two", nil]`, varsSummary(varsList(varsInt(1), varsStr("two"), nil)))

	// A preview shows five elements, and says that there are more.
	ten := varsList()
	for i := range 10 {
		ten.Add(vm.NewInt(int64(i)))
	}
	require.Equal(t, "list(10) [0, 1, 2, 3, 4, …]", varsSummary(ten))
	five := varsList(varsInt(0), varsInt(1), varsInt(2), varsInt(3), varsInt(4))
	require.Equal(t, "list(5) [0, 1, 2, 3, 4]", varsSummary(five))

	// A collection inside a preview is its size alone.
	nested := varsList(varsList(varsInt(1), varsInt(2)), varsMap(varsStr("k"), varsInt(1)), varsList())
	require.Equal(t, "list(3) [list(2), map(1), list(0)]", varsSummary(nested))

	// A string in a preview is cut short, with an ellipsis after the quote.
	short := varsList(varsStr(strings.Repeat("s", 40)))
	require.Equal(t, `list(1) ["`+strings.Repeat("s", 16)+`"…]`, varsSummary(short))

	// The preview does not go past a width: elements that would take it past go
	// unshown, though there is room for five of them.
	wide := varsList()
	for range 10 {
		wide.Add(vm.NewString(strings.Repeat("w", 16)))
	}
	got := varsSummary(wide)
	require.Equal(t, "list(10) [", got[:10])
	body := strings.TrimSuffix(strings.TrimPrefix(got, "list(10) ["), "]")
	require.LessOrEqual(t, len([]rune(body)), 80+len(", …"), got)
	require.Less(t, strings.Count(body, `"w`), 5, "the width stops it before five: %s", got)
	require.True(t, strings.HasSuffix(body, ", …"), got)
}

func TestSummaryOfMaps(t *testing.T) {
	require.Equal(t, "map(0)", varsSummary(vm.NewMap()))
	m := varsMap(
		varsStr("a"), varsInt(1),
		varsStr("b c"), varsStr("x"),
		varsInt(3), vm.NewBool(true),
	)
	// Insertion order; a string key that is an identifier is itself, any other is
	// quoted in brackets, and any other key is its summary in brackets.
	require.Equal(t, `map(3) {a: 1, ["b c"]: "x", [3]: true}`, varsSummary(m))

	// Overwriting an entry keeps its place; a new entry goes last.
	m.Put(varsStr("a"), varsInt(2))
	m.Put(varsStr("z"), nil)
	require.Equal(t, `map(4) {a: 2, ["b c"]: "x", [3]: true, z: nil}`, varsSummary(m))

	// A key that is long does not make a long preview.
	longKey := varsMap(varsStr(strings.Repeat("k", 300)), varsInt(1), varsStr("other"), varsInt(2))
	got := varsSummary(longKey)
	require.Equal(t, "map(2) {", got[:8])
	require.LessOrEqual(t, len([]rune(got)), len("map(2) {}")+80+len(", …"), got)

	// More keys than the preview shows.
	big := vm.NewMap()
	for i := range 8 {
		big.Put(vm.NewInt(int64(i)), vm.NewInt(int64(i*i)))
	}
	require.Equal(t, "map(8) {[0]: 0, [1]: 1, [2]: 4, [3]: 9, [4]: 16, …}", varsSummary(big))

	// Keys of other types, and a float key that is a whole number, which is not
	// the same key as the int.
	odd := varsMap(
		vm.NewFloat(1.5), varsInt(1),
		vm.NewFloat(1), varsInt(2),
		varsInt(1), varsInt(3),
		vm.NewBool(false), varsInt(4),
	)
	require.Equal(t, "map(4) {[1.5]: 1, [1.0]: 2, [1]: 3, [false]: 4}", varsSummary(odd))
}

// A value that contains itself has a summary, and the summary is bounded: a preview
// shows a collection only by its size, so it never descends.
func TestSummaryOfCyclicValues(t *testing.T) {
	self := varsList()
	self.Add(self)
	require.Equal(t, "list(1) [list(1)]", varsSummary(self))

	a, b := varsList(), varsList()
	a.Add(b)
	b.Add(a)
	require.Equal(t, "list(1) [list(1)]", varsSummary(a))

	m := vm.NewMap()
	m.Put(varsStr("self"), m)
	m.Put(varsStr("list"), self)
	require.Equal(t, "map(2) {self: map(2), list: list(1)}", varsSummary(m))

	// A key that is a collection is its summary, and is not expanded either.
	k := vm.NewMap()
	k.Put(self, self)
	require.Equal(t, "map(1) {[list(1) [list(1)]]: list(1)}", varsSummary(k))

	// The data of an error that contains itself does not hang the summary of the
	// error, which is its message.
	err := vm.NewError(nil, "detail", self)
	require.Equal(t, "detail", varsSummary(err))
}

func TestSummaryOfErrorsRegexAndBoxes(t *testing.T) {
	require.Equal(t, "boom", varsSummary(&vm.RuntimeError{Err: errors.New("boom")}))
	require.Equal(t, "thrown text", varsSummary(vm.NewError(nil, "thrown text", nil)))
	require.Equal(t, "<no message>", varsSummary(&vm.RuntimeError{}))
	// An error that a type created has the message of the type, not "<no message>".
	parse := vm.NewErrorType("", "failed to parse", nil)
	require.Equal(t, "failed to parse: string is empty", varsSummary(vm.NewError(parse, "string is empty", nil)))
	require.Equal(t, "failed to parse", varsSummary(vm.NewError(parse, "", nil)))
	// The message is on one line, however many the error says, and is cut like a
	// string; the stack that the error prints is not part of it.
	multi := &vm.RuntimeError{Err: errors.New("first\nsecond"), Stack: []vm.FrameInfo{{Filename: "f.b3", Line: 1, Func: "main"}}}
	require.Equal(t, `first\nsecond`, varsSummary(multi))
	long := &vm.RuntimeError{Err: errors.New(strings.Repeat("e", 300))}
	require.Equal(t, strings.Repeat("e", 200)+"… (300 chars)", varsSummary(long))
	named, indexed := debugger.ChildCounts(long)
	require.Equal(t, 2, named, "the message and the stack")
	require.Zero(t, indexed)

	// An error type is a leaf, rendered as its String (it has no children: see
	// TestChildCounts).
	require.Equal(t, `error.new("failed to parse")`, varsSummary(parse))
	require.Equal(t, "error.Error", varsSummary(vm.RootErrorType))
	require.Equal(t, "Type", debugger.TypeName(parse))

	require.Equal(t, "r`a+b`", varsSummary(vm.NewRegex(regexp.MustCompile("a+b"))))
	require.Equal(t, "r`line\\nbreak`", varsSummary(vm.NewRegex(regexp.MustCompile("line\nbreak"))))
	require.Equal(t, "r`"+strings.Repeat("a", 200)+"`… (250 chars)",
		varsSummary(vm.NewRegex(regexp.MustCompile(strings.Repeat("a", 250)))))

	content := vm.Value(varsList(varsInt(1)))
	require.Equal(t, "box(list(1) [1])", varsSummary(vm.NewValueRef(&content)))
	require.Equal(t, "box(<no cell>)", varsSummary(vm.ValueRef{}))
	named, _ = debugger.ChildCounts(vm.NewValueRef(&content))
	require.Equal(t, 1, named)
	named, _ = debugger.ChildCounts(vm.ValueRef{})
	require.Zero(t, named)
}

func TestSummaryOfFunctionsAndIterators(t *testing.T) {
	// Without a program, a function of Go is named by its Go name.
	require.Equal(t, "func debugger_test.varsUnexportedNative (native)",
		varsSummary(vm.NewNativeFn(varsUnexportedNative)))

	open := vm.NewIterator(func(*vm.VM, []vm.Value, int) ([]vm.Value, error) { return nil, nil }, nil, 1)
	require.Equal(t, "Iterator (open)", varsSummary(open))
	require.NoError(t, open.Close(nil))
	require.Equal(t, "Iterator (closed)", varsSummary(open))
}

// A value of a type the debugger does not know is shown by its type and its String,
// and a String that panics or is huge does not hurt it.
func TestSummaryOfNativeObjects(t *testing.T) {
	require.Equal(t, "thing(<thing 7>)", varsSummary(&varsThing{str: "<thing 7>", typ: varsThingType}))
	require.Equal(t, `thing(line\nbreak)`, varsSummary(&varsThing{str: "line\nbreak", typ: varsThingType}))
	require.Equal(t, "plain", varsSummary(&varsThing{str: "plain"}), "a value that has no type is its String")

	got := varsSummary(&varsThing{typ: varsThingType, panicString: true})
	require.Equal(t, "thing(<String() panicked: boom>)", got)
	require.Equal(t, "?(x)", varsSummary(&varsThing{str: "x", panicType: true}))

	huge := varsSummary(&varsThing{typ: varsBigType, str: strings.Repeat("h", 100000)})
	require.Equal(t, "big("+strings.Repeat("h", 200)+"… (100000 chars))", huge)

	// One bad element does not spoil the preview of the list that has it.
	list := varsList(varsInt(1), &varsThing{typ: varsShortType, panicString: true}, varsInt(3))
	require.Equal(t, "list(3) [1, t(<String() panicked: boom>), 3]", varsSummary(list))

	// A value that cannot be asked at all is shown as such, and has no children.
	var broken *vm.List
	require.Contains(t, varsSummary(broken), "unprintable")
	named, indexed := debugger.ChildCounts(broken)
	require.Zero(t, named)
	require.Zero(t, indexed)
}

func TestChildCounts(t *testing.T) {
	cases := []struct {
		name           string
		v              vm.Value
		named, indexed int
	}{
		{"nil", nil, 0, 0},
		{"bool", vm.NewBool(true), 0, 0},
		{"int", vm.NewInt(1), 0, 0},
		{"float", vm.NewFloat(1), 0, 0},
		{"string", vm.NewString("short"), 0, 0},
		{"empty list", vm.NewList(), 0, 0},
		{"list", varsList(varsInt(1), varsInt(2), varsInt(3)), 0, 3},
		{"empty map", vm.NewMap(), 0, 0},
		{"map", varsMap(varsStr("a"), varsInt(1), varsStr("b"), varsInt(2)), 2, 0},
		// message and stack; a recoverable error has a type as well, and one with data
		// has the data.
		{"error", &vm.RuntimeError{Err: errors.New("e")}, 2, 0},
		{"error with a type", vm.NewError(nil, "e", nil), 3, 0},
		{"error with data", vm.NewError(nil, "e", vm.NewInt(1)), 4, 0},
		{"error type", vm.RootErrorType, 0, 0},
		{"regex", vm.NewRegex(regexp.MustCompile("a")), 0, 0},
		{"native", &varsThing{str: "t"}, 0, 0},
	}
	for _, c := range cases {
		named, indexed := debugger.ChildCounts(c.v)
		require.Equal(t, c.named, named, c.name)
		require.Equal(t, c.indexed, indexed, c.name)
	}
}

// The types of the varsThing and varsCounted values.
var (
	varsThingType    = vm.NewType("thing")
	varsBigType      = vm.NewType("big")
	varsShortType    = vm.NewType("t")
	varsNamelessType = vm.NewType("")
	varsCountedType  = vm.NewType("counted")
)

// varsThing is a value of a type the debugger does not know, which can be made to
// misbehave.
type varsThing struct {
	str         string
	typ         *vm.Type // nil is varsNamelessType
	panicString bool
	panicType   bool
}

func (t *varsThing) String() string {
	if t.panicString {
		panic("boom")
	}
	return t.str
}

func (t *varsThing) Type() *vm.Type {
	if t.panicType {
		panic("no type")
	}
	if t.typ == nil {
		return varsNamelessType
	}
	return t.typ
}

func (t *varsThing) Traits() vm.Traits { return vm.TraitNone }

// varsCounted is a value of a type the debugger does not know that counts the
// times it is rendered, which says how much of a collection was read.
type varsCounted struct {
	n     *atomic.Int64
	index int
}

func (c *varsCounted) String() string {
	c.n.Add(1)
	return "item"
}

func (c *varsCounted) Type() *vm.Type { return varsCountedType }

func (c *varsCounted) Traits() vm.Traits { return vm.TraitNone }
