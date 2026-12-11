package vm_test

import (
	"math"
	"strings"
	"testing"

	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/stretchr/testify/require"
)

// The largest value of each field of an address.
const (
	maxAddrPkg = 1<<vm.AddrPkgBits - 1
	maxAddrFn  = 1<<vm.AddrFnBits - 1
	maxAddrIP  = 1<<vm.AddrIPBits - 1
)

func TestAddrFieldWidths(t *testing.T) {
	// The layout of specs/debugger.md section 13.3: 16 bits of package, 24 of
	// function, 24 of ip.
	require.Equal(t, 16, vm.AddrPkgBits)
	require.Equal(t, 24, vm.AddrFnBits)
	require.Equal(t, 24, vm.AddrIPBits)
}

func TestEncodeDecodeAddr(t *testing.T) {
	tests := []struct {
		name          string
		pkg, fn, ip   int
		wantAddr      uint64
		wantFormatted string
	}{
		{"zero", 0, 0, 0, 0x0000000000000000, "0x0000000000000000"},
		{"ip", 0, 0, 1, 0x0000000000000001, "0x0000000000000001"},
		{"function", 0, 1, 0, 0x0000000001000000, "0x0000000001000000"},
		{"package", 1, 0, 0, 0x0001000000000000, "0x0001000000000000"},
		{"each field", 1, 2, 3, 0x0001000002000003, "0x0001000002000003"},
		{"max ip", 0, 0, maxAddrIP, 0x0000000000ffffff, "0x0000000000ffffff"},
		{"max function", 0, maxAddrFn, 0, 0x0000ffffff000000, "0x0000ffffff000000"},
		{"max package", maxAddrPkg, 0, 0, 0xffff000000000000, "0xffff000000000000"},
		{"max function and ip", 0, maxAddrFn, maxAddrIP, 0x0000ffffffffffff, "0x0000ffffffffffff"},
		{"max package and ip", maxAddrPkg, 0, maxAddrIP, 0xffff000000ffffff, "0xffff000000ffffff"},
		{"max package and function", maxAddrPkg, maxAddrFn, 0, 0xffffffffff000000, "0xffffffffff000000"},
		{"everything", maxAddrPkg, maxAddrFn, maxAddrIP, 0xffffffffffffffff, "0xffffffffffffffff"},
		{"letters", 0xabc, 0xdef012, 0x345678, 0x0abcdef012345678, "0x0abcdef012345678"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			addr, err := vm.EncodeAddr(tc.pkg, tc.fn, tc.ip)
			require.NoError(t, err)
			require.Equal(t, tc.wantAddr, addr)

			pkg, fn, ip := vm.DecodeAddr(addr)
			require.Equal(t, [3]int{tc.pkg, tc.fn, tc.ip}, [3]int{pkg, fn, ip})

			text := vm.FormatAddr(addr)
			require.Equal(t, tc.wantFormatted, text)
			parsed, err := vm.ParseAddr(text)
			require.NoError(t, err)
			require.Equal(t, addr, parsed)
		})
	}
}

// One address unit is one instruction: the addresses of a function's
// instructions are consecutive, and adding an offset to one gives the other.
func TestAddrUnitIsOneInstruction(t *testing.T) {
	base, err := vm.EncodeAddr(3, 7, 10)
	require.NoError(t, err)
	for off := 0; off < 5; off++ {
		want, err := vm.EncodeAddr(3, 7, 10+off)
		require.NoError(t, err)
		require.Equal(t, want, base+uint64(off))
	}
	_, _, ip := vm.DecodeAddr(base - 1)
	require.Equal(t, 9, ip)
}

func TestEncodeAddrErrors(t *testing.T) {
	tests := []struct {
		name        string
		pkg, fn, ip int
		wantField   string
	}{
		{"negative package", -1, 0, 0, "package"},
		{"negative function", 0, -1, 0, "function"},
		{"negative ip", 0, 0, -1, "ip"},
		{"package too large", maxAddrPkg + 1, 0, 0, "package"},
		{"function too large", 0, maxAddrFn + 1, 0, "function"},
		{"ip too large", 0, 0, maxAddrIP + 1, "ip"},
		{"huge package", math.MaxInt, 0, 0, "package"},
		{"huge function", 0, math.MaxInt, 0, "function"},
		{"huge ip", 0, 0, math.MaxInt, "ip"},
		{"very negative", math.MinInt, math.MinInt, math.MinInt, "package"},
		{"a field that fits does not help one that does not", 0, maxAddrFn, maxAddrIP + 1, "ip"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			addr, err := vm.EncodeAddr(tc.pkg, tc.fn, tc.ip)
			require.Error(t, err)
			require.Contains(t, err.Error(), tc.wantField)
			require.Zero(t, addr)
		})
	}
}

// Every 64-bit value is an address.
func TestDecodeAddrTakesAnyValue(t *testing.T) {
	for _, addr := range []uint64{0, 1, math.MaxUint64, 1 << 63, 0x8000000000000001, 0x00ff00ff00ff00ff} {
		pkg, fn, ip := vm.DecodeAddr(addr)
		require.LessOrEqual(t, pkg, maxAddrPkg)
		require.LessOrEqual(t, fn, maxAddrFn)
		require.LessOrEqual(t, ip, maxAddrIP)
		again, err := vm.EncodeAddr(pkg, fn, ip)
		require.NoError(t, err)
		require.Equal(t, addr, again)
	}
}

func TestFormatAddrShape(t *testing.T) {
	for _, addr := range []uint64{0, 1, 0xabcdef, 0xdeadbeefcafef00d, math.MaxUint64} {
		text := vm.FormatAddr(addr)
		require.Len(t, text, 18)
		require.True(t, strings.HasPrefix(text, "0x"), text)
		require.Equal(t, strings.ToLower(text), text)
		for _, c := range text[2:] {
			require.True(t, '0' <= c && c <= '9' || 'a' <= c && c <= 'f', "%q in %s", c, text)
		}
	}
	require.Equal(t, "0xdeadbeefcafef00d", vm.FormatAddr(0xdeadbeefcafef00d))
}

func TestParseAddr(t *testing.T) {
	valid := map[string]uint64{
		"0x0":                0,
		"0x00":               0,
		"0x1":                1,
		"0x000000000000001f": 0x1f,
		"0xdeadbeef":         0xdeadbeef,
		"0xDEADBEEF":         0xdeadbeef,
		"0xDeadBeef":         0xdeadbeef,
		"0X1f":               0x1f,
		"0xffffffffffffffff": math.MaxUint64,
		"0x0000000000000000": 0,
	}
	for text, want := range valid {
		got, err := vm.ParseAddr(text)
		require.NoError(t, err, text)
		require.Equal(t, want, got, text)
	}

	invalid := []struct{ text, why string }{
		{"", "empty"},
		{"0", "no prefix"},
		{"0x", "no digits"},
		{"0X", "no digits"},
		{"1234", "no prefix: DAP would read it as decimal"},
		{"deadbeef", "no prefix"},
		{"x1234", "no zero"},
		{"00x12", "prefix not at the start"},
		{"0b101", "other base"},
		{"0o17", "other base"},
		{"0xg", "not hex"},
		{"0x12g4", "not hex"},
		{"0x 12", "space"},
		{"0x12 ", "trailing space"},
		{" 0x12", "leading space"},
		{"0x12\n", "newline"},
		{"0x-1", "sign"},
		{"0x+1", "sign"},
		{"-0x1", "sign"},
		{"0x1_0", "underscore"},
		{"0x0x1", "second prefix"},
		{"0x1.0", "point"},
		{"0xé", "not ascii"},
		{"0x" + strings.Repeat("0", 17), "more than 16 digits, even if the value fits"},
		{"0x1" + strings.Repeat("0", 16), "more than 16 digits"},
		{"0x" + strings.Repeat("f", 40), "far more than 16 digits"},
	}
	for _, tc := range invalid {
		_, err := vm.ParseAddr(tc.text)
		require.Error(t, err, "%q: %s", tc.text, tc.why)
	}
}

// An address survives being formatted and parsed, and a package, function and ip
// that fit survive being encoded and decoded.
func FuzzAddr(f *testing.F) {
	f.Add(0, 0, 0, uint64(0))
	f.Add(maxAddrPkg, maxAddrFn, maxAddrIP, uint64(math.MaxUint64))
	f.Add(maxAddrPkg+1, 0, 0, uint64(1))
	f.Add(0, maxAddrFn+1, 0, uint64(1<<63))
	f.Add(0, 0, maxAddrIP+1, uint64(0xdeadbeefcafef00d))
	f.Add(-1, 5, 7, uint64(0x0001000002000003))
	f.Add(math.MaxInt, math.MinInt, math.MaxInt, uint64(12345))

	f.Fuzz(func(t *testing.T, pkg, fn, ip int, raw uint64) {
		addr, err := vm.EncodeAddr(pkg, fn, ip)
		fits := 0 <= pkg && pkg <= maxAddrPkg &&
			0 <= fn && fn <= maxAddrFn &&
			0 <= ip && ip <= maxAddrIP
		if !fits {
			require.Error(t, err)
			require.Zero(t, addr)
		} else {
			require.NoError(t, err)
			gotPkg, gotFn, gotIP := vm.DecodeAddr(addr)
			require.Equal(t, [3]int{pkg, fn, ip}, [3]int{gotPkg, gotFn, gotIP})
		}

		// Any 64 bits are an address, which formats and parses back, and which
		// decodes into fields that encode into it.
		for _, a := range []uint64{addr, raw} {
			text := vm.FormatAddr(a)
			require.Len(t, text, 18)
			require.Equal(t, strings.ToLower(text), text)
			parsed, err := vm.ParseAddr(text)
			require.NoError(t, err)
			require.Equal(t, a, parsed)

			p, fnIndex, i := vm.DecodeAddr(a)
			again, err := vm.EncodeAddr(p, fnIndex, i)
			require.NoError(t, err)
			require.Equal(t, a, again)
		}
	})
}

// Whatever text ParseAddr accepts is an address in the format of the protocol:
// its prefix, then at most 16 hex digits.
func FuzzParseAddr(f *testing.F) {
	for _, seed := range []string{
		"", "0x", "0x0", "0X1F", "0xffffffffffffffff", "0x10000000000000000", "1234",
		"0x-1", "0x1_0", "0xé", " 0x1", "0x" + strings.Repeat("0", 17),
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, text string) {
		addr, err := vm.ParseAddr(text)
		if err != nil {
			return
		}
		require.True(t, strings.HasPrefix(text, "0x") || strings.HasPrefix(text, "0X"), "%q", text)
		digits := text[2:]
		require.NotEmpty(t, digits, "%q", text)
		require.LessOrEqual(t, len(digits), 16, "%q", text)
		require.Equal(t, strings.ToLower(digits), strings.ToLower(vm.FormatAddr(addr)[2:])[16-len(digits):],
			"%q", text)

		again, err := vm.ParseAddr(vm.FormatAddr(addr))
		require.NoError(t, err)
		require.Equal(t, addr, again)
	})
}

// builtFn defines a function of the emitter's package with n instructions, n at
// least 2, which are valid code: the prologue, no-ops and a return. It returns the
// literal index of the function.
func builtFn(e *vm.Emitter, name string, n int) int {
	idx := e.NewFn(name)
	e.PushFn(idx)
	e.Emit(noPos, vm.OpInitCallFrame, 0, 0)
	for i := 0; i < n-2; i++ {
		e.Emit(noPos, vm.OpNop, 0, 0)
	}
	e.Emit(noPos, vm.OpRet, 0, 0)
	e.PopFn()
	return idx
}

// A program of two packages built by hand, whose Index fields are wrong on
// purpose: the package index of an address is the position of the package in
// Program.Packages, and CompiledPackage.Index is not that for every package (it
// is 0 for every builtin one).
func TestAddrOfAndFnAtUsePackagePosition(t *testing.T) {
	ea := vm.NewEmitter()
	a1 := builtFn(ea, "a1", 3)
	a2 := builtFn(ea, "a2", 4)
	aText := ea.AddLiteral(vm.NewString("not a function"))
	pkgA := ea.ToCompiledPackage()
	pkgA.Name = "a"
	pkgA.Index = 5 // Wrong: the position is 0.

	eb := vm.NewEmitter()
	b1 := builtFn(eb, "b1", 2)
	pkgB := eb.ToCompiledPackage()
	pkgB.Name = "b"
	pkgB.Index = 0 // Wrong: the position is 1.

	prog := &vm.Program{Packages: []*vm.CompiledPackage{pkgA, pkgB}}

	fnOf := func(pkg *vm.CompiledPackage, idx int) *vm.Fn { return pkg.Literals[idx].(*vm.Fn) }
	sites := []struct {
		pkgPos  int
		fnIndex int
		fn      *vm.Fn
	}{
		{0, a1, fnOf(pkgA, a1)},
		{0, a2, fnOf(pkgA, a2)},
		{1, b1, fnOf(pkgB, b1)},
	}
	for _, s := range sites {
		n := len(s.fn.Instrs())
		require.GreaterOrEqual(t, n, 2)
		for ip := 0; ip < n; ip++ {
			addr, err := prog.AddrOf(s.fn, ip)
			require.NoError(t, err)

			pkg, fn, gotIP := vm.DecodeAddr(addr)
			require.Equal(t, s.pkgPos, pkg, "the position of the package, not its Index")
			require.Equal(t, s.fnIndex, fn)
			require.Equal(t, ip, gotIP)

			got, gotIP, err := prog.FnAt(addr)
			require.NoError(t, err)
			require.Same(t, s.fn, got)
			require.Equal(t, ip, gotIP)
		}

		// The ip one past the last instruction is not an instruction.
		_, err := prog.AddrOf(s.fn, n)
		require.Error(t, err)
		_, err = prog.AddrOf(s.fn, -1)
		require.Error(t, err)
		past, err := vm.EncodeAddr(s.pkgPos, s.fnIndex, n)
		require.NoError(t, err)
		_, _, err = prog.FnAt(past)
		require.Error(t, err)
	}

	t.Run("a function that is not part of the program", func(t *testing.T) {
		other := vm.NewEmitter()
		idx := builtFn(other, "other", 3)
		stranger := other.ToCompiledPackage().Literals[idx].(*vm.Fn)
		_, err := prog.AddrOf(stranger, 0)
		require.Error(t, err)

		_, err = prog.AddrOf(nil, 0)
		require.Error(t, err)
		var none *vm.Program
		_, err = none.AddrOf(sites[0].fn, 0)
		require.Error(t, err)
		_, _, err = none.FnAt(0)
		require.Error(t, err)
	})

	t.Run("an address that refers to nothing", func(t *testing.T) {
		encode := func(pkg, fn, ip int) uint64 {
			addr, err := vm.EncodeAddr(pkg, fn, ip)
			require.NoError(t, err)
			return addr
		}
		for name, addr := range map[string]uint64{
			"unknown package":         encode(2, a1, 0),
			"far package":             encode(maxAddrPkg, 0, 0),
			"literal past the end":    encode(0, len(pkgA.Literals), 0),
			"far literal":             encode(0, maxAddrFn, 0),
			"literal is not a Fn":     encode(0, aText, 0),
			"literal is a name":       encode(0, a1-1, 0),
			"ip past the instruction": encode(0, a1, maxAddrIP),
			"all ones":                math.MaxUint64,
		} {
			fn, ip, err := prog.FnAt(addr)
			require.Error(t, err, name)
			require.Nil(t, fn, name)
			require.Zero(t, ip, name)
		}
	})
}
