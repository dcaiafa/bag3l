package symbol

import (
	"github.com/dcaiafa/bag3l/internal/vm"
)

// TODO: rename file: package.go => import.go

type Import struct {
	baseSymbol
	baseNonLiftable

	Package *vm.CompiledPackage

	index   int
	symbols map[string]Symbol
}

var _ Symbol = (*Import)(nil)

func NewImport(pkg *vm.CompiledPackage, pkgIndex int) *Import {
	return &Import{
		Package: pkg,
		index:   pkgIndex,
		symbols: make(map[string]Symbol),
	}
}

// Index is the index of the imported package in the importing package's
// dependency list (vm.CompiledPackage.Deps).
func (i *Import) Index() int {
	return i.index
}

// GetSymbol returns the function, constant, type or variable of the package called
// name, or nil if it has none. The symbol is read-only.
func (i *Import) GetSymbol(name string) Symbol {
	sym := i.symbols[name]
	if sym != nil {
		return sym
	}

	sym = i.newSymbol(name)
	if sym == nil {
		return nil
	}
	sym.SetName(name)
	sym.SetReadOnly(true)
	i.symbols[name] = sym
	return sym
}

// newSymbol makes the symbol of name. It returns an untyped nil if the package does
// not declare it.
func (i *Import) newSymbol(name string) Symbol {
	ndx, ok := i.Package.Symbols[name]
	if ok {
		return &LiteralSymbol{PackageIdx: i.index, LiteralIdx: ndx}
	}
	ndx, ok = i.Package.Globals[name]
	if ok {
		return &ImportedVarSymbol{PackageIdx: i.index, GlobalNdx: ndx}
	}
	return nil
}
