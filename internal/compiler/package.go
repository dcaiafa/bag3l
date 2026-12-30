package compiler

import (
	"path/filepath"
	"strings"

	"github.com/dcaiafa/bag3l/internal/ast"
	"github.com/dcaiafa/bag3l/internal/errlogger"
	"github.com/dcaiafa/bag3l/internal/fs"
	"github.com/dcaiafa/bag3l/internal/parser"
	"github.com/dcaiafa/bag3l/internal/scope"
	"github.com/dcaiafa/bag3l/internal/symbol"
	"github.com/dcaiafa/bag3l/internal/vm"
)

type packageGetter interface {
	getPackage(pkgName string) (*vm.CompiledPackage, error)
	getAllDeps() []*vm.CompiledPackage
}

type packageCompiler struct {
	ModuleRoot    string
	ModuleName    string
	PackageName   string
	PackageGetter packageGetter
	PackagePath   string
	ProgramPath   string

	ErrLogger *errlogger.ErrLoggerWrapper
	FS        fs.FS

	// RetainSources keeps the text of the source files in the debug table of the
	// package (vm.SourceInfo). Their hashes are recorded either way.
	RetainSources bool

	packageAST *ast.Package
	deps       []*vm.CompiledPackage
	sources    []sourceFile
}

// sourceFile is a source file of the package that was read and parsed.
type sourceFile struct {
	// path is the name the file was read and parsed under, which is the file name
	// in the positions of its AST.
	path string

	// data is what was read from the file.
	data []byte

	// unit is the AST of the file.
	unit *ast.Unit
}

func (c *packageCompiler) parse() error {
	var unitPaths []string

	if c.ProgramPath != "" {
		unitPaths = append(unitPaths, c.ProgramPath)
	} else {
		allFIs, err := c.FS.List(c.PackagePath)
		if err != nil {
			return err
		}
		unitPaths = make([]string, 0, len(allFIs))
		for _, unitFI := range allFIs {
			if unitFI.IsDir {
				continue
			}
			ext := filepath.Ext(unitFI.Name)
			if unitFI.IsDir || (ext != ".b3") {
				continue
			}
			unitPath := filepath.Join(c.PackagePath, unitFI.Name)
			unitPaths = append(unitPaths, unitPath)
		}
	}

	c.packageAST = new(ast.Package)
	for _, unitPath := range unitPaths {
		unitData, err := c.FS.Read(unitPath)
		if err != nil {
			return err
		}

		/*
			unit, err := parser2.ParseUnit(
				unitPath, string(unitData), false, c.ErrLogger)
			if err != nil {
				return err
			}
		*/

		unit, err := parser.ParseUnit(unitPath, unitData, c.ErrLogger)
		if err != nil {
			return err
		}

		c.packageAST.Units = append(c.packageAST.Units, unit)
		c.sources = append(c.sources, sourceFile{
			path: unitPath,
			data: unitData,
			unit: unit,
		})
	}

	return nil
}

func (c *packageCompiler) processImports() error {
	deps := make(map[string]*vm.CompiledPackage)

	// Every (non-builtin) package depends on the global builtin package.
	// TODO: at least make a const for "$global".
	globalBuiltin, err := c.PackageGetter.getPackage("$global")
	if err != nil {
		return err
	}
	deps["$global"] = globalBuiltin

	for _, unit := range c.packageAST.Units {
		unit := unit.(*ast.Unit)
		for _, imp := range unit.Imports {
			if strings.HasPrefix(imp.Package, "//") {
				imp.ExpandedPackage = c.ModuleName + "/" + imp.Package[2:]
			} else {
				imp.ExpandedPackage = imp.Package
			}
			if _, ok := deps[imp.ExpandedPackage]; !ok {
				pkg, err := c.PackageGetter.getPackage(imp.ExpandedPackage)
				if err != nil {
					return err
				}
				deps[imp.ExpandedPackage] = pkg
			}
		}
	}

	if c.ProgramPath != "" {
		allImports := c.PackageGetter.getAllDeps()
		c.deps = make([]*vm.CompiledPackage, 0, len(allImports)+1)
		// Reserve a spot for the root package.
		// The root package must be on index 0.
		c.deps = append(c.deps, nil)
		c.deps = append(c.deps, allImports...)
	} else {
		c.deps = make([]*vm.CompiledPackage, 0, len(deps)+1)
		// Reserve a spot for the root package.
		// The root package must be on index 0.
		c.deps = append(c.deps, nil)
		for _, pkg := range deps {
			c.deps = append(c.deps, pkg)
		}
	}

	return nil
}

var passes = []ast.Pass{
	ast.Rewrite,
	ast.CreateGlobals,
	ast.Check,
	ast.Emit,
}

func (c *packageCompiler) Compile() (*vm.CompiledPackage, error) {
	err := c.parse()
	if err != nil {
		return nil, err
	}

	err = c.processImports()
	if err != nil {
		return nil, err
	}

	if c.ProgramPath != "" {
		c.packageAST.IsMain = true
	}

	ctx := ast.NewContext(c.ErrLogger, c.deps)

	for _, pass := range passes {
		c.packageAST.RunPass(ctx, pass)
		// TODO: errlogger should just indicate that an error happened.
		// Then we return a generic "errors happened".
		if c.ErrLogger.Error() != nil {
			return nil, c.ErrLogger.Error()
		}
	}

	pkg := ctx.Emitter().ToCompiledPackage()
	pkg.Name = c.PackageName
	pkg.Metadata = c.packageAST.Metadata()

	if c.ProgramPath != "" {
		mainFunc := c.packageAST.Scope().GetSymbol("$main").(*symbol.LiteralSymbol)
		pkg.MainFnNdx = mainFunc.LiteralIdx
	}

	pkg.Deps = c.deps
	pkg.Deps[0] = pkg

	// TODO: ugly
	pkg.Symbols = make(map[string]int)
	pkg.Globals = make(map[string]int)
	c.packageAST.Scope().(*scope.SimpleScope).ForEachSymbol(func(sym symbol.Symbol) {
		switch sym := sym.(type) {
		case *symbol.LiteralSymbol:
			pkg.Symbols[sym.Name()] = sym.LiteralIdx
		case *symbol.GlobalVarSymbol:
			pkg.Globals[sym.Name()] = sym.GlobalNdx
		}
	})

	c.describePackage(ctx.Emitter())

	return pkg, nil
}

// describePackage records the debug table of the package (vm.PkgDebugInfo), but
// for its functions, which the table takes from pkg.Symbols.
//
// It must run after the passes, when the scopes hold every name of the package.
func (c *packageCompiler) describePackage(emitter *vm.Emitter) {
	for _, src := range c.sources {
		emitter.AddSource(src.path, src.data, c.RetainSources)
	}

	// The package scope holds the globals and, in the main package, the automatic
	// imports. The order ForEachSymbol visits them in is random, which the emitter
	// does not mind.
	pkgScope := c.packageAST.Scope().(*scope.SimpleScope)
	pkgScope.ForEachSymbol(func(sym symbol.Symbol) {
		switch sym := sym.(type) {
		case *symbol.GlobalVarSymbol:
			emitter.DeclareGlobal(sym.Name(), sym.GlobalNdx, sym.Pos())
		case *symbol.Import:
			emitter.DeclarePackageImport(sym.Name(), sym.Index())
		}
	})

	// Every other import is scoped to the file that declares it, which is the scope
	// of its unit.
	for _, src := range c.sources {
		file := src.path
		unitScope := src.unit.Scope().(*scope.SimpleScope)
		unitScope.ForEachSymbol(func(sym symbol.Symbol) {
			imp, ok := sym.(*symbol.Import)
			if !ok {
				return
			}
			emitter.DeclareFileImport(file, imp.Name(), imp.Index())
		})
	}
}
