package cmdlang_test

import (
	"math"
	"strconv"
	"testing"

	"github.com/dcaiafa/bag3l/internal/debugger/cmdlang"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseLocation(t *testing.T) {
	tests := []struct {
		text string
		want cmdlang.Location
	}{
		// N
		{"1", cmdlang.Location{Kind: cmdlang.LocLine, Raw: "1", Line: 1}},
		{"42", cmdlang.Location{Kind: cmdlang.LocLine, Raw: "42", Line: 42}},
		{"007", cmdlang.Location{Kind: cmdlang.LocLine, Raw: "007", Line: 7}},
		{"  12  ", cmdlang.Location{Kind: cmdlang.LocLine, Raw: "12", Line: 12}},

		// +N, -N
		{"+3", cmdlang.Location{Kind: cmdlang.LocOffset, Raw: "+3", Offset: 3}},
		{"-3", cmdlang.Location{Kind: cmdlang.LocOffset, Raw: "-3", Offset: -3}},
		{"+0", cmdlang.Location{Kind: cmdlang.LocOffset, Raw: "+0", Offset: 0}},
		{"-0", cmdlang.Location{Kind: cmdlang.LocOffset, Raw: "-0", Offset: 0}},
		{"+120", cmdlang.Location{Kind: cmdlang.LocOffset, Raw: "+120", Offset: 120}},

		// FILE:N, FILE:N:C
		{"wc.b3:11", cmdlang.Location{
			Kind: cmdlang.LocFileLine, Raw: "wc.b3:11", File: "wc.b3", Line: 11}},
		{"wc.b3:11:5", cmdlang.Location{
			Kind: cmdlang.LocFileLine, Raw: "wc.b3:11:5", File: "wc.b3", Line: 11, Col: 5}},
		{"examples/wc.b3:11", cmdlang.Location{
			Kind: cmdlang.LocFileLine, Raw: "examples/wc.b3:11",
			File: "examples/wc.b3", Line: 11}},
		{"/abs/dir/my-prog.v2.b3:3:1", cmdlang.Location{
			Kind: cmdlang.LocFileLine, Raw: "/abs/dir/my-prog.v2.b3:3:1",
			File: "/abs/dir/my-prog.v2.b3", Line: 3, Col: 1}},
		{"util/wc.b3:7", cmdlang.Location{
			Kind: cmdlang.LocFileLine, Raw: "util/wc.b3:7", File: "util/wc.b3", Line: 7}},
		{"<inline>:3", cmdlang.Location{
			Kind: cmdlang.LocFileLine, Raw: "<inline>:3", File: "<inline>", Line: 3}},
		{"wc:3", cmdlang.Location{
			Kind: cmdlang.LocFileLine, Raw: "wc:3", File: "wc", Line: 3}},
		{"my file.b3:3", cmdlang.Location{
			Kind: cmdlang.LocFileLine, Raw: "my file.b3:3", File: "my file.b3", Line: 3}},
		{"a:1:2:3", cmdlang.Location{
			Kind: cmdlang.LocFileLine, Raw: "a:1:2:3", File: "a:1", Line: 2, Col: 3}},
		{"C:\\src\\wc.b3:9", cmdlang.Location{
			Kind: cmdlang.LocFileLine, Raw: "C:\\src\\wc.b3:9", File: "C:\\src\\wc.b3", Line: 9}},
		// A file name made of digits is still a file when it has a line.
		{"123:4", cmdlang.Location{
			Kind: cmdlang.LocFileLine, Raw: "123:4", File: "123", Line: 4}},

		// FUNC, PKG.FUNC
		{"count", cmdlang.Location{Kind: cmdlang.LocFunc, Raw: "count", Func: "count"}},
		{"_helper2", cmdlang.Location{Kind: cmdlang.LocFunc, Raw: "_helper2", Func: "_helper2"}},
		{"str.split", cmdlang.Location{
			Kind: cmdlang.LocFunc, Raw: "str.split", Func: "str.split"}},
		{"path/filepath.join", cmdlang.Location{
			Kind: cmdlang.LocFunc, Raw: "path/filepath.join", Func: "path/filepath.join"}},
		{"github.com/x/y-z.f", cmdlang.Location{
			Kind: cmdlang.LocFunc, Raw: "github.com/x/y-z.f", Func: "github.com/x/y-z.f"}},
		{"main.$init", cmdlang.Location{
			Kind: cmdlang.LocFunc, Raw: "main.$init", Func: "main.$init"}},
		// With no ":N", a name with a dot is a function, not a file.
		{"wc.b3", cmdlang.Location{Kind: cmdlang.LocFunc, Raw: "wc.b3", Func: "wc.b3"}},

		// *ADDR
		{"*0x10", cmdlang.Location{Kind: cmdlang.LocAddr, Raw: "*0x10", Addr: 0x10}},
		{"*0X1F", cmdlang.Location{Kind: cmdlang.LocAddr, Raw: "*0X1F", Addr: 0x1f}},
		{"*0x0000000100000003", cmdlang.Location{
			Kind: cmdlang.LocAddr, Raw: "*0x0000000100000003", Addr: 0x100000003}},
		{"*0xffffffffffffffff", cmdlang.Location{
			Kind: cmdlang.LocAddr, Raw: "*0xffffffffffffffff", Addr: math.MaxUint64}},
		{"*0xABCDEF", cmdlang.Location{Kind: cmdlang.LocAddr, Raw: "*0xABCDEF", Addr: 0xabcdef}},
		{"*10", cmdlang.Location{Kind: cmdlang.LocAddr, Raw: "*10", Addr: 0x10}},
		{"*dead", cmdlang.Location{Kind: cmdlang.LocAddr, Raw: "*dead", Addr: 0xdead}},
		{"*0", cmdlang.Location{Kind: cmdlang.LocAddr, Raw: "*0", Addr: 0}},
		{"*count+12", cmdlang.Location{
			Kind: cmdlang.LocAddr, Raw: "*count+12", AddrFunc: "count", AddrIP: 12}},
		{"*count+0", cmdlang.Location{
			Kind: cmdlang.LocAddr, Raw: "*count+0", AddrFunc: "count", AddrIP: 0}},
		{"*str.split+3", cmdlang.Location{
			Kind: cmdlang.LocAddr, Raw: "*str.split+3", AddrFunc: "str.split", AddrIP: 3}},
		{"*path/filepath.join+7", cmdlang.Location{
			Kind: cmdlang.LocAddr, Raw: "*path/filepath.join+7",
			AddrFunc: "path/filepath.join", AddrIP: 7}},
		{"*add+4", cmdlang.Location{
			Kind: cmdlang.LocAddr, Raw: "*add+4", AddrFunc: "add", AddrIP: 4}},
	}
	for _, tc := range tests {
		t.Run(tc.text, func(t *testing.T) {
			got, err := cmdlang.ParseLocation(tc.text)
			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestParseLocationErrors(t *testing.T) {
	tests := []struct {
		text string
		want string
	}{
		{"", "empty location"},
		{"   ", "empty location"},
		{"0", "line number must be at least 1"},
		{"99999999999999999999", "too large"},
		{"+", `invalid relative line "+"`},
		{"-", `invalid relative line "-"`},
		{"+x", `invalid relative line "+x"`},
		{"-3x", `invalid relative line "-3x"`},
		{"+-3", `invalid relative line "+-3"`},
		{"+ 3", `invalid relative line "+ 3"`},
		{":3", "missing file name"},
		{" :3", "missing file name"},
		{"a.b3:", "expected FILE:N or FILE:N:C"},
		{"a.b3:x", "expected FILE:N or FILE:N:C"},
		{"a.b3:3x", "expected FILE:N or FILE:N:C"},
		{"a.b3:3:", "expected FILE:N or FILE:N:C"},
		{"a.b3:0", "line number must be at least 1"},
		{"a.b3:3:0", "column must be at least 1"},
		{"a.b3:99999999999999999999", "too large"},
		{"a.b3:-3", "expected FILE:N or FILE:N:C"},
		{"foo bar", `invalid location "foo bar"`},
		{"1foo", `invalid location "1foo"`},
		{".foo", `invalid location ".foo"`},
		{"foo.", `invalid location "foo."`},
		{"foo..bar", `invalid location "foo..bar"`},
		{"/foo.bar", `invalid location "/foo.bar"`},
		{"foo-bar", `invalid location "foo-bar"`},
		{"0x10", "an address is written *0x10"},
		{"0X10", "an address is written *0X10"},
		{"*", `missing address after "*"`},
		{"*0x", "no hex digits"},
		{"*0X", "no hex digits"},
		{"*0xg", `invalid address "*0xg"`},
		{"*xyz", `invalid address "*xyz"`},
		{"*0x10000000000000000", "does not fit in 64 bits"},
		{"*-1", `invalid address "*-1"`},
		{"*count+", `invalid instruction offset ""`},
		{"*count+x", `invalid instruction offset "x"`},
		{"*count+-1", `invalid instruction offset "-1"`},
		{"*count+99999999999999999999", "too large"},
		{"*+4", `invalid address "*+4"`},
		{"*0x10+4", `invalid address "*0x10+4"`},
		{"*a b+4", `invalid address "*a b+4"`},
	}
	for _, tc := range tests {
		t.Run(tc.text, func(t *testing.T) {
			got, err := cmdlang.ParseLocation(tc.text)
			require.Error(t, err)
			assert.Contains(t, err.Error(), tc.want)
			assert.Equal(t, cmdlang.Location{}, got)
		})
	}
}

// TestLocationKindMatchesFields checks that ParseLocation fills the fields
// that go with the kind and leaves the others zero.
func TestLocationKindMatchesFields(t *testing.T) {
	for _, text := range []string{"3", "+3", "a.b3:3", "a.b3:3:4", "f", "p.f", "*0x10", "*f+3"} {
		loc, err := cmdlang.ParseLocation(text)
		require.NoError(t, err, text)
		assert.Equal(t, text, loc.Raw)

		switch loc.Kind {
		case cmdlang.LocLine:
			assert.NotZero(t, loc.Line, text)
			assert.Zero(t, loc.Col+loc.Offset+len(loc.File)+len(loc.Func)+len(loc.AddrFunc)+int(loc.Addr), text)
		case cmdlang.LocOffset:
			assert.NotZero(t, loc.Offset, text)
			assert.Zero(t, loc.Line+loc.Col+len(loc.File)+len(loc.Func)+len(loc.AddrFunc)+int(loc.Addr), text)
		case cmdlang.LocFileLine:
			assert.NotEmpty(t, loc.File, text)
			assert.NotZero(t, loc.Line, text)
			assert.Zero(t, loc.Offset+len(loc.Func)+len(loc.AddrFunc)+int(loc.Addr), text)
		case cmdlang.LocFunc:
			assert.NotEmpty(t, loc.Func, text)
			assert.Zero(t, loc.Line+loc.Col+loc.Offset+len(loc.File)+len(loc.AddrFunc)+int(loc.Addr), text)
		case cmdlang.LocAddr:
			assert.Zero(t, loc.Line+loc.Col+loc.Offset+len(loc.File)+len(loc.Func), text)
		default:
			t.Errorf("%q: unexpected kind %v", text, loc.Kind)
		}
	}
}

func TestLocKindString(t *testing.T) {
	assert.Equal(t, "line", cmdlang.LocLine.String())
	assert.Equal(t, "offset", cmdlang.LocOffset.String())
	assert.Equal(t, "file:line", cmdlang.LocFileLine.String())
	assert.Equal(t, "func", cmdlang.LocFunc.String())
	assert.Equal(t, "addr", cmdlang.LocAddr.String())
	assert.Equal(t, "LocKind(0)", cmdlang.LocKind(0).String())
}

// TestAddressFormatOfSpec13 checks the address format of spec 13.3, "0x"
// followed by 16 lowercase hex digits, parses to its three fields' packing.
func TestAddressFormatOfSpec13(t *testing.T) {
	pkg, fn, ip := uint64(2), uint64(7), uint64(0x1a)
	addr := pkg<<48 | fn<<24 | ip
	text := "*0x" + leftPad(strconv.FormatUint(addr, 16), 16)

	loc, err := cmdlang.ParseLocation(text)
	require.NoError(t, err)
	assert.Equal(t, cmdlang.LocAddr, loc.Kind)
	assert.Equal(t, addr, loc.Addr)
}

func leftPad(s string, n int) string {
	for len(s) < n {
		s = "0" + s
	}
	return s
}
