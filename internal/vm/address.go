package vm

import (
	"fmt"
	"strconv"
)

// This file holds the 64-bit instruction addresses of the debugger protocol
// (specs/debugger.md, section 13.3, "Instruction addresses"): the value that a
// memoryReference or an instructionPointerReference holds, and the functions that
// turn it into a function and an ip and back.
//
// An address is
//
//	bits 63..48  the package index
//	bits 47..24  the function's literal index within the package
//	bits 23..0   the ip
//
// One address unit is one instruction, so addresses of the same function can be
// added to and subtracted from, as the offsets of the protocol do.

const (
	// AddrPkgBits, AddrFnBits and AddrIPBits are the widths of the fields of an
	// address. The function field is 24 bits wide as the literal index of OpNewIter
	// is.
	AddrPkgBits = 16
	AddrFnBits  = 24
	AddrIPBits  = 24

	addrMaxPkg = 1<<AddrPkgBits - 1
	addrMaxFn  = 1<<AddrFnBits - 1
	addrMaxIP  = 1<<AddrIPBits - 1

	// addrDigits is the number of hex digits of a formatted address.
	addrDigits = 16
)

// The fields fill the 64 bits exactly. Either array has a negative length, which
// does not compile, if the widths stop adding up to 64.
var (
	_ [64 - (AddrPkgBits + AddrFnBits + AddrIPBits)]struct{}
	_ [(AddrPkgBits + AddrFnBits + AddrIPBits) - 64]struct{}
)

// EncodeAddr packs a package index, a function literal index and an ip into an
// address. It fails if a field is negative or does not fit its bits: 16 for the
// package, 24 for the function and 24 for the ip.
func EncodeAddr(pkg, fn, ip int) (uint64, error) {
	if pkg < 0 || pkg > addrMaxPkg {
		return 0, fmt.Errorf("package index %d does not fit in an address (0 to %d)", pkg, addrMaxPkg)
	}
	if fn < 0 || fn > addrMaxFn {
		return 0, fmt.Errorf("function index %d does not fit in an address (0 to %d)", fn, addrMaxFn)
	}
	if ip < 0 || ip > addrMaxIP {
		return 0, fmt.Errorf("ip %d does not fit in an address (0 to %d)", ip, addrMaxIP)
	}
	return uint64(pkg)<<(AddrFnBits+AddrIPBits) | uint64(fn)<<AddrIPBits | uint64(ip), nil
}

// DecodeAddr unpacks an address into its package index, function literal index
// and ip. Every 64-bit value is an address, so there is no error: whether it
// refers to anything is for Program.FnAt to say.
func DecodeAddr(addr uint64) (pkg, fn, ip int) {
	ip = int(addr & addrMaxIP)
	fn = int(addr >> AddrIPBits & addrMaxFn)
	pkg = int(addr >> (AddrFnBits + AddrIPBits))
	return pkg, fn, ip
}

// FormatAddr formats an address as the protocol writes it: "0x" and 16 lowercase
// hex digits. The prefix matters: DAP reads an address without it as decimal.
func FormatAddr(addr uint64) string {
	return fmt.Sprintf("0x%0*x", addrDigits, addr)
}

// ParseAddr is the inverse of FormatAddr. The text must start with "0x" or "0X",
// followed by one to 16 hex digits, in either case, and nothing else: not a sign,
// not a space, not an underscore.
func ParseAddr(s string) (uint64, error) {
	if len(s) < 2 || s[0] != '0' || (s[1] != 'x' && s[1] != 'X') {
		return 0, fmt.Errorf("invalid address %q: it must start with 0x", s)
	}
	digits := s[2:]
	if len(digits) == 0 {
		return 0, fmt.Errorf("invalid address %q: there are no digits after 0x", s)
	}
	if len(digits) > addrDigits {
		return 0, fmt.Errorf("invalid address %q: more than %d digits", s, addrDigits)
	}
	for i := 0; i < len(digits); i++ {
		c := digits[i]
		isHex := '0' <= c && c <= '9' || 'a' <= c && c <= 'f' || 'A' <= c && c <= 'F'
		if !isHex {
			return 0, fmt.Errorf("invalid address %q: %q is not a hex digit", s, c)
		}
	}
	addr, err := strconv.ParseUint(digits, 16, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid address %q: %w", s, err)
	}
	return addr, nil
}

// AddrOf returns the address of the instruction at ip of fn. The package index in
// it is the position of fn's package in p.Packages, which is the one reliable
// index: CompiledPackage.Index is 0 for every builtin package. The function index
// is fn's index in its package's Literals.
//
// It fails if fn is not a function of the program, or if ip is not the ip of an
// instruction, which is to say outside [0, number of instructions). The ip one
// past the last instruction is not addressable: an address that FnAt or AddrOf
// returns is always an instruction that can be patched (Fn.PatchBreak).
func (p *Program) AddrOf(fn *Fn, ip int) (uint64, error) {
	if p == nil || fn == nil {
		return 0, fmt.Errorf("no function")
	}

	pkgIndex := -1
	for i, pkg := range p.Packages {
		if pkg == fn.Pkg() {
			pkgIndex = i
			break
		}
	}
	if pkgIndex < 0 {
		return 0, fmt.Errorf("the function is not part of the program")
	}

	fnIndex := -1
	for i, lit := range fn.Pkg().Literals {
		f, ok := lit.(*Fn)
		if ok && f == fn {
			fnIndex = i
			break
		}
	}
	if fnIndex < 0 {
		return 0, fmt.Errorf("the function is not a literal of its package")
	}

	n := len(fn.Instrs())
	if ip < 0 || ip >= n {
		return 0, fmt.Errorf("ip %d is outside the function, which has %d instructions", ip, n)
	}
	return EncodeAddr(pkgIndex, fnIndex, ip)
}

// FnAt is the inverse of AddrOf: the function and the ip that addr refers to. It
// fails if the package index is not a package of the program, if the function
// index is not the literal of a Bag3l function (a builtin package has none), or if
// the ip is not the ip of an instruction of the function.
func (p *Program) FnAt(addr uint64) (fn *Fn, ip int, err error) {
	if p == nil {
		return nil, 0, fmt.Errorf("no program")
	}
	pkgIndex, fnIndex, ip := DecodeAddr(addr)

	if pkgIndex >= len(p.Packages) {
		return nil, 0, fmt.Errorf("address %s: there is no package %d, the program has %d",
			FormatAddr(addr), pkgIndex, len(p.Packages))
	}
	pkg := p.Packages[pkgIndex]
	if fnIndex >= len(pkg.Literals) {
		return nil, 0, fmt.Errorf("address %s: package %s has no literal %d",
			FormatAddr(addr), pkg.Name, fnIndex)
	}
	fn, ok := pkg.Literals[fnIndex].(*Fn)
	if !ok || fn == nil {
		return nil, 0, fmt.Errorf("address %s: literal %d of package %s is not a function",
			FormatAddr(addr), fnIndex, pkg.Name)
	}
	n := len(fn.Instrs())
	if ip >= n {
		return nil, 0, fmt.Errorf("address %s: ip %d is outside the function, which has %d instructions",
			FormatAddr(addr), ip, n)
	}
	return fn, ip, nil
}
