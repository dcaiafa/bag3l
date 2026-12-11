package debugger

import (
	"fmt"

	"github.com/dcaiafa/bag3l/internal/vm"
)

// Addr returns the address of the instruction at ip of fn (specs/debugger.md,
// section 13.3). It is vm.Program.AddrOf, from tables built once instead of by
// scanning: the package index is the position of fn's package in
// vm.Program.Packages, and the function index is fn's index in the package's
// Literals.
//
// It fails, as AddrOf does, if fn is not a function of the program, which is an
// error matching ErrNotInProgram; if ip is not the ip of an instruction of fn,
// that is outside [0, number of instructions), since the ip one past the last is
// not addressable; and if a field does not fit its bits of the address (65535
// packages, 16777215 literals or instructions). The last two match
// ErrInvalidAddress.
func (ix *ProgramIndex) Addr(fn *vm.Fn, ip int) (uint64, error) {
	rec := ix.byFn[fn]
	if rec == nil {
		return 0, ErrNotInProgram
	}
	if ip < 0 || ip >= rec.Info.NumInstrs {
		return 0, fmt.Errorf("%w: ip %d is outside the function, which has %d instructions",
			ErrInvalidAddress, ip, rec.Info.NumInstrs)
	}
	addr, err := vm.EncodeAddr(rec.Info.PackageIndex, rec.Info.Literal, ip)
	if err != nil {
		return 0, fmt.Errorf("%w: %w", ErrInvalidAddress, err)
	}
	return addr, nil
}

// FnAt is the inverse of Addr: the function and the ip that an address refers
// to, as vm.Program.FnAt finds them, without copying the function's code. It
// fails, with an error matching ErrInvalidAddress, if the package index is not
// the position of a package of the program, if the function index is not the
// literal of a function of Bag3l (a builtin package has none), or if the ip is
// not the ip of an instruction of the function.
func (ix *ProgramIndex) FnAt(addr uint64) (fn *vm.Fn, ip int, err error) {
	rec, ip, err := ix.lookupAddr(addr)
	if err != nil {
		return nil, 0, err
	}
	return rec.Fn, ip, nil
}

// lookupAddr resolves an address to the function it is in and the ip.
func (ix *ProgramIndex) lookupAddr(addr uint64) (rec *indexFn, ip int, err error) {
	pkgIndex, fnIndex, ip := vm.DecodeAddr(addr)

	if pkgIndex >= len(ix.pkgs) || ix.pkgs[pkgIndex].Pkg == nil {
		return nil, 0, fmt.Errorf("%w: %s: there is no package %d, the program has %d",
			ErrInvalidAddress, vm.FormatAddr(addr), pkgIndex, len(ix.pkgs))
	}
	pkg := &ix.pkgs[pkgIndex]

	if fnIndex >= len(pkg.Fns) {
		return nil, 0, fmt.Errorf("%w: %s: package %s has no literal %d",
			ErrInvalidAddress, vm.FormatAddr(addr), pkg.Pkg.Name, fnIndex)
	}
	rec = pkg.Fns[fnIndex]
	if rec == nil {
		return nil, 0, fmt.Errorf("%w: %s: literal %d of package %s is not a function",
			ErrInvalidAddress, vm.FormatAddr(addr), fnIndex, pkg.Pkg.Name)
	}
	if ip >= rec.Info.NumInstrs {
		return nil, 0, fmt.Errorf("%w: %s: ip %d is outside the function, which has %d instructions",
			ErrInvalidAddress, vm.FormatAddr(addr), ip, rec.Info.NumInstrs)
	}
	return rec, ip, nil
}
