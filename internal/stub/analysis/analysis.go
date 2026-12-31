package analysis

import (
	"bytes"
	"fmt"
	"os"
	"path"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/dcaiafa/bag3l/internal/nfadfa"
	"github.com/dcaiafa/bag3l/internal/util/set"
)

const vmPackage = "github.com/dcaiafa/bag3l/internal/vm"
const stubPackage = "github.com/dcaiafa/bag3l/internal/stub"
const exportPackage = "github.com/dcaiafa/bag3l/internal/export"

var valueGoType = GoType{Package: vmPackage, Name: "Value"}
var strGoType = GoType{Package: vmPackage, Name: "String"}
var mapGoType = GoType{Package: vmPackage, Name: "Map", Ref: true}

type Analysis struct {
	pkg          string
	goPkg        string
	types        map[string]Type
	funcs        map[string]*Func
	structs      map[string]*Struct
	consts       map[string]constant
	addedImports map[ /*alias*/ string] /*import*/ string
	imports      []string
	importMap    map[ /*package*/ string] /*alias*/ string
}

// typeTypeName is the stubgen name of the type of the values that are types.
const typeTypeName = "Type"

// constant is a `const` declaration.
type constant struct {
	typeName string
	expr     string
}

func NewAnalysis() *Analysis {
	a := &Analysis{
		types:        make(map[string]Type),
		funcs:        make(map[string]*Func),
		structs:      make(map[string]*Struct),
		consts:       make(map[string]constant),
		addedImports: make(map[string]string),
	}

	types := []struct {
		Name   string
		GoName string
		Ref    bool
	}{
		{"Any", "Value", false},
		{"Bool", "Bool", false},
		{"Callable", "Value", false},
		{"Float", "Float", false},
		{"Int", "Int", false},
		{"Iter", "Iterator", false},
		{"List", "List", true},
		{"Map", "Map", true},
		{"Reader", "Reader", false},
		{"Regex", "Regex", true},
		{"Str", "String", false},
		{typeTypeName, "Type", true},
		{"Writer", "Writer", false},
	}

	for _, typ := range types {
		err := a.AddGoType(Type{
			Name: typ.Name,
			GoType: GoType{
				Ref:     typ.Ref,
				Package: vmPackage,
				Name:    typ.GoName,
			},
		})
		if err != nil {
			panic(err)
		}
	}

	return a
}

func (a *Analysis) SetPackage(name string) {
	a.pkg = name
	a.goPkg = path.Base(a.pkg)
}

func (a *Analysis) AddImport(alias string, imp string) error {
	if _, ok := a.addedImports[alias]; ok {
		return fmt.Errorf("there is already an import with alias %q", alias)
	}
	a.addedImports[alias] = imp
	return nil
}

func (a *Analysis) AddConst(name, typeName, expr string) {
	a.consts[name] = constant{typeName: typeName, expr: expr}
}

func (a *Analysis) AddGoType(typ Type) error {
	if _, ok := a.types[typ.Name]; ok {
		return fmt.Errorf("there is already a type %q", typ.Name)
	}
	a.types[typ.Name] = typ
	return nil
}

func (a *Analysis) GetGoType(name string) (Type, bool) {
	typ, ok := a.types[name]
	return typ, ok
}

func (a *Analysis) AddFunc(fun *Func) error {
	existing := a.funcs[fun.Name]
	if existing != nil {
		existing.Signatures = append(existing.Signatures, fun.Signatures...)
		return nil
	}
	a.funcs[fun.Name] = fun
	return nil
}

// IsConstructor reports whether a function called name is the constructor of a
// type rather than a function of the package: whether name is that of a type
// that the package exports, or of a constant of type Type.
func (a *Analysis) IsConstructor(name string) bool {
	return a.exportsType(name) || a.consts[name].typeName == typeTypeName
}

// exportsType reports whether the package exports a type called name: whether a
// `type` declares it for a Go type of the package. A type of another package
// only refers to it, and a struct is what a Map converts to.
func (a *Analysis) exportsType(name string) bool {
	typ, ok := a.types[name]
	return ok && typ.GoType.Package == "" && !typ.GoType.Struct
}

func (a *Analysis) AddStruct(st *Struct) error {
	goType := Type{
		Name: st.Name,
		GoType: GoType{
			Name:   st.Name,
			Ref:    true,
			Struct: true,
		},
	}
	err := a.AddGoType(goType)
	if err != nil {
		return err
	}

	a.structs[st.Name] = st
	return nil
}

func (a *Analysis) Emit(w *bytes.Buffer) {
	fmt.Fprintf(w, "package %v\n", a.goPkg)

	importSet := set.Set[ /*package*/ string]{}
	importSet.Add(vmPackage)
	importSet.Add(stubPackage)
	importSet.Add(exportPackage)

	for _, typ := range a.types {
		if typ.GoType.Package != "" {
			importSet.Add(typ.GoType.Package)
		}
	}
	for _, imp := range a.addedImports {
		importSet.Add(imp)
	}

	a.imports = importSet.ToSlice()
	sort.Strings(a.imports)
	a.importMap = make(map[ /*package*/ string] /*alias*/ string, len(a.imports))
	for i, imp := range a.imports {
		alias := fmt.Sprintf("_p%d", i)
		a.importMap[imp] = alias
		fmt.Fprintf(w, "import %v %q\n", alias, imp)
	}

	structNames := make([]string, 0, len(a.structs))
	for structName := range a.structs {
		structNames = append(structNames, structName)
	}
	sort.Strings(structNames)

	for _, structName := range structNames {
		st := a.structs[structName]
		a.emitStruct(w, st)
	}

	funcNames := make([]string, 0, len(a.funcs))
	for funcName := range a.funcs {
		funcNames = append(funcNames, funcName)
	}
	sort.Strings(funcNames)

	for _, funcName := range funcNames {
		fn := a.funcs[funcName]
		a.emitFunc(w, fn)
	}

	// values are the exports that are not functions: the constants and the
	// types, with the Go expression of each.
	values := make(map[string]string)
	for constName, c := range a.consts {
		constExpr, err := a.expr(c.expr)
		if err != nil {
			panic(err)
		}
		values[constName] = constExpr
	}

	typeNames := make([]string, 0, len(a.types))
	for typeName := range a.types {
		if a.exportsType(typeName) {
			typeNames = append(typeNames, typeName)
		}
	}
	sort.Strings(typeNames)

	if len(typeNames) > 0 {
		fmt.Fprintf(w, "\n")
	}
	for _, typeName := range typeNames {
		goVar := typeName + "Type"
		fmt.Fprintf(w, "var %s = %s.NewType(%q)\n",
			goVar, a.vmAlias(), a.goPkg+"."+typeName)
		values[typeName] = goVar
	}

	// The constructors are set in init, and not where the types are declared,
	// because a constructor can refer to its type, which would be an
	// initialization cycle.
	var constructorNames []string
	for _, funcName := range funcNames {
		if a.IsConstructor(funcName) {
			constructorNames = append(constructorNames, funcName)
		}
	}
	if len(constructorNames) > 0 {
		fmt.Fprintf(w, "\nfunc init() {\n")
		for _, name := range constructorNames {
			fmt.Fprintf(w, "  %s.SetConstructor(_%s)\n", values[name], name)
		}
		fmt.Fprintf(w, "}\n")
	}

	valueNames := make([]string, 0, len(values))
	for valueName := range values {
		valueNames = append(valueNames, valueName)
	}
	sort.Strings(valueNames)

	exportAlias := a.importMap[exportPackage]
	fmt.Fprintf(w, "\n")
	fmt.Fprintf(w, "var Exports = %s.Exports{\n", exportAlias)
	for _, funcName := range funcNames {
		if a.IsConstructor(funcName) {
			continue
		}
		fmt.Fprintf(w, "  {N: %q, T: %s.Func, F: _%s},\n", funcName, exportAlias, funcName)
	}
	for _, valueName := range valueNames {
		fmt.Fprintf(w, "  {N: %q, T: %s.Value, V: %s},\n",
			valueName, exportAlias, values[valueName])
	}
	fmt.Fprintf(w, "}\n")
}

func (a *Analysis) emitStruct(w *bytes.Buffer, st *Struct) {
	stubAlias := a.importMap[stubPackage]

	stType := a.types[st.Name]
	fmt.Fprintf(w, "type %s struct {\n", stType.GoType.Name)
	for _, field := range st.Fields {
		fmt.Fprintf(w, "  %s %s\n",
			a.fieldGoName(field.Name),
			a.goType(a.getConvenienceType(field.Type)))
	}
	fmt.Fprintf(w, "}\n")
	fmt.Fprintf(w, "func (m *%s) FromMap(v %s) error {\n",
		stType.GoType.Name, a.goType(
			GoType{
				Package: vmPackage,
				Name:    "Map",
				Ref:     true,
			},
		))
	fmt.Fprintf(w, "var err error\n")
	fmt.Fprintf(w, "_ = err\n")
	fmt.Fprintf(w, "v.ForEach(func(k, v %s) bool {\n", a.goType(valueGoType))
	fmt.Fprintf(w, "n, ok := k.(%v)\n", a.goType(strGoType))
	fmt.Fprintf(w, "if !ok {\n")
	fmt.Fprintf(w, "  err = %s.ErrMapKeyMustBeStr\n", stubAlias)
	fmt.Fprintf(w, "  return false\n")
	fmt.Fprintf(w, "}\n")
	fmt.Fprintf(w, "switch n.String() {\n")
	for _, field := range st.Fields {
		fmt.Fprintf(w, "case %q:\n", field.Name)
		fmt.Fprintf(w, "cv, ok := v.(%v)\n", a.goType(field.Type.GoType))
		fmt.Fprintf(w, "if !ok {\n")
		fmt.Fprintf(w, "  err = %s.ErrInvalidFieldType\n", stubAlias)
		fmt.Fprintf(w, "  return false\n")
		fmt.Fprintf(w, "}\n")
		if field.Type.GoType.Struct {
			panic("notimpl")
		} else {
			fmt.Fprintf(w, "tv := %v\n",
				a.toConvenienceType("cv", field.Type))
		}
		fmt.Fprintf(w, "m.%s = tv\n", a.fieldGoName(field.Name))
	}
	fmt.Fprintf(w, "default:\n")
	fmt.Fprintf(w, "  err = %s.StructDoesNotHaveField(%q, n.String())\n",
		stubAlias, st.Name)
	fmt.Fprintf(w, "  return false\n")
	fmt.Fprintf(w, "}\n")
	fmt.Fprintf(w, "return true\n")
	fmt.Fprintf(w, "})\n")
	fmt.Fprintf(w, "if err != nil {\n")
	fmt.Fprintf(w, " return err\n")
	fmt.Fprintf(w, "}\n")
	fmt.Fprintf(w, "return nil\n")
	fmt.Fprintf(w, "}\n")
}

func (a *Analysis) Dump() {
	fmt.Println("Types")
	fmt.Println("=====")
	for name, typ := range a.types {
		fmt.Println("  ", name, typ.GoType)
	}
	fmt.Println("Funcs")
	fmt.Println("=====")
	for _, fun := range a.funcs {
		fmt.Println(fun.String())
		dfa := fun.DFA()
		dfa.Print(os.Stdout)
	}
}

func (a *Analysis) emitFunc(w *bytes.Buffer, fn *Func) {
	vmAlias := a.importMap[vmPackage]
	stubAlias := a.importMap[stubPackage]

	dfa := fn.DFA()
	fmt.Fprintf(w, "func _%s(vm *%s.VM, args []%s.Value, nret int)([]%s.Value, error) {\n",
		fn.Name, vmAlias, vmAlias, vmAlias)

	fmt.Fprintf(w, "var err error\n")
	fmt.Fprintf(w, "_ = err\n")

	if dfa.MinArgs > 0 {
		fmt.Fprintf(w, "if len(args) < %d {\n", dfa.MinArgs)
		fmt.Fprintf(w, "  return nil, %v.ErrInsufficientArgs\n", stubAlias)
		fmt.Fprintf(w, "}\n")
	}

	var emitDFA func(argIdx int, fromState *nfadfa.DFAState)
	emitDFA = func(argIdx int, fromState *nfadfa.DFAState) {
		if fromState.Accept {
			isCond := len(fromState.Transitions) > 0
			isVarArg := fromState.NFAStates[0].Data != nil && fromState.NFAStates[0].Data.(*FuncNFAData).Param.VarArg
			if isCond {
				fmt.Fprintf(w, "if len(args) == %d {\n", argIdx)
			} else if !isVarArg {
				fmt.Fprintf(w, "if len(args) > %d {\n", argIdx)
				fmt.Fprintf(w, "  return nil, %s.ErrTooManyArgs\n", stubAlias)
				fmt.Fprintf(w, "}\n")
			}

			// N.B. if the DFA has a single state, it will have multiple NFA states.
			var sig *Signature
			for _, nfaState := range fromState.NFAStates {
				if nfaState.Data != nil {
					sig = nfaState.Data.(*FuncNFAData).Signature
					break
				}
			}

			for i := argIdx; i < len(sig.Params); i++ {
				param := &sig.Params[i]
				if !param.HasDefault {
					panic("remaining parameters must have defaults")
				}
				def, err := a.expr(param.DefaultExpr)
				if err != nil {
					// We should check expressions before emit.
					panic(err)
				}
				// The variable of a nilable param or of a wide one holds a vm.Value
				// (see emitTypeCase and emitCondCase), so declare its default the
				// same way.
				defType := a.goTypeVM(param.Type.GoType)
				if param.Type.Nilable || param.Type.IsWide() {
					defType = a.goType(valueGoType)
				}
				fmt.Fprintf(w, "var _a%d %s = %v\n",
					i, defType,
					a.fromConvenienceType(def, param.Type))
			}

			// Function invocation.

			fmt.Fprintf(w, "{\n")
			// errDeclared is set when a conversion declares an err in this block.
			errDeclared := false
			for i, param := range sig.Params {
				convert := wideTypes[param.Type.Name].Convert
				if st := a.structs[param.Type.Name]; st != nil {
					fmt.Fprintf(w, "var _ta%d %s\n", i, a.goType(param.Type.GoType))
					fmt.Fprintf(w, "if _a%d != nil {\n", i)
					fmt.Fprintf(w, "_ta%d = new(%v)\n", i, a.goType(param.Type.GoType.NoRef()))
					fmt.Fprintf(w, "err = _ta%d.FromMap(%s)\n", i, a.nilableArg(i, param.Type))
					fmt.Fprintf(w, "if err != nil {\n")
					fmt.Fprintf(w, "  return nil, %s.InvalidArgErr(args, %d, err)\n",
						stubAlias, argIdx)
					fmt.Fprintf(w, "}\n")
					fmt.Fprintf(w, "}\n")
				} else if param.VarArg && param.Type.Name != "Any" {
					fmt.Fprintf(w, "_ta%d := make([]%s, len(_a%d))\n", i, a.goType(a.getConvenienceType(param.Type)), i)
					fmt.Fprintf(w, "for i := range _a%d {\n", i)
					if param.Type.IsWide() {
						a.emitWideElem(w, i, param.Type)
					} else {
						fmt.Fprintf(w, "  switch _a := _a%d[i].(type) {\n", i)
						a.emitTypeCase(w, param.Type)
						fmt.Fprintf(w, "  _ta%d[i] = %s\n", i, a.toConvenienceType("_a", param.Type))
						fmt.Fprintf(w, "default:\n")
						fmt.Fprintf(w, "  return nil, %s.InvalidArg(args, %d)\n", stubAlias, i)
						fmt.Fprintf(w, "}\n")
					}
					fmt.Fprintf(w, "}\n")
				} else if param.Type.Nilable {
					fmt.Fprintf(w, "var _ta%d %s\n", i, a.goType(a.getConvenienceType(param.Type)))
					fmt.Fprintf(w, "if _a%d != nil {\n", i)
					if convert != "" {
						a.emitConversion(w, fmt.Sprintf("_ta%d", i), "=", convert,
							fmt.Sprintf("_a%d", i))
					} else {
						fmt.Fprintf(w, "  _ta%d = %v\n",
							i, a.toConvenienceType(a.nilableArg(i, param.Type), param.Type))
					}
					fmt.Fprintf(w, "}\n")
				} else if convert != "" {
					a.emitConversion(w, fmt.Sprintf("_ta%d", i), ":=", convert,
						fmt.Sprintf("_a%d", i))
					errDeclared = true
				} else {
					fmt.Fprintf(w, "_ta%d := %v\n",
						i, a.toConvenienceType(fmt.Sprintf("_a%d", i), param.Type))
				}
			}
			// A variadic return (sig.VarRet) has no fixed return types: the
			// implementation gets nret right after the VM and returns the
			// []vm.Value that the wrapper returns unchanged.
			if sig.VarRet {
				fmt.Fprintf(w, "_rs, ")
			}
			for i := range sig.Rets {
				if i != 0 {
					fmt.Fprintf(w, ", ")
				}
				retVar := fmt.Sprintf("_r%d", i)
				fmt.Fprint(w, retVar)
			}
			if len(sig.Rets) > 0 {
				fmt.Fprintf(w, ", ")
			}
			assign := ":="
			if errDeclared && !sig.VarRet && len(sig.Rets) == 0 {
				// There is nothing new to declare on the left.
				assign = "="
			}
			fmt.Fprintf(w, "err %s ", assign)

			fmt.Fprintf(w, "%s%d(vm", fn.Name, fn.GetSignatureIndex(sig))
			if sig.VarRet {
				fmt.Fprintf(w, ", nret")
			}
			for i := range sig.Params {
				fmt.Fprintf(w, ", _ta%d", i)
			}
			fmt.Fprintf(w, ")\n")
			a.emitReturnErr(w)
			if sig.VarRet {
				fmt.Fprintf(w, "return _rs, nil\n")
			} else {
				fmt.Fprintf(w, "return []%s.Value{", vmAlias)
				for i, ret := range sig.Rets {
					if i != 0 {
						fmt.Fprintf(w, ", ")
					}
					retVar := fmt.Sprintf("_r%d", i)
					fmt.Fprint(w, a.fromConvenienceType(retVar, ret))
				}
				fmt.Fprintf(w, "}, nil\n")
			}
			fmt.Fprintf(w, "}\n")

			if isCond {
				fmt.Fprintf(w, "}\n")
			}
		}
		if len(fromState.Transitions) != 0 {
			type transition struct {
				Type    Type
				ToState *nfadfa.DFAState
			}
			transitions := make([]transition, 0, len(fromState.Transitions))
			for typ, toState := range fromState.Transitions {
				t := transition{
					Type:    typ.(Type),
					ToState: toState,
				}
				transitions = append(transitions, t)
			}
			sort.Slice(transitions, func(i, j int) bool {
				// A value is taken by the first overload that it matches, and one
				// value can have several of the wide types, so their order is
				// part of what a builtin does. Its own type comes before them, and
				// Any, which every value matches, after all of them.
				ri := typeRank(transitions[i].Type.Name)
				rj := typeRank(transitions[j].Type.Name)
				if ri != rj {
					return ri < rj
				}
				return transitions[i].Type.Name < transitions[j].Type.Name
			})

			nilable := 0
			for _, t := range transitions {
				if t.Type.Nilable {
					nilable++
				}
			}
			if nilable > 1 {
				panic(fmt.Sprintf(
					"%s: argument %d: more than one overload accepts nil", fn.Name, argIdx))
			}

			// A variadic parameter takes the rest of the arguments, so it cannot
			// share its position with another overload. Every transition is
			// looked at, because the sort above puts Any, the usual type of a
			// variadic, last.
			isVarArg := false
			for _, t := range transitions {
				if t.ToState.NFAStates[0].Data.(*FuncNFAData).Param.VarArg {
					isVarArg = true
				}
			}
			if isVarArg {
				if len(transitions) != 1 {
					panic("there should be only one transition for vararg param")
				}
				fmt.Fprintf(w, "var _a%d []%s.Value = args[%d:]\n", argIdx, vmAlias, argIdx)
				emitDFA(argIdx+1, transitions[0].ToState)
			} else {
				// args[argIdx] is only guaranteed to exist below MinArgs. Accepting
				// states have already returned if len(args) == argIdx.
				if !fromState.Accept && argIdx >= dfa.MinArgs {
					fmt.Fprintf(w, "if len(args) <= %d {\n", argIdx)
					fmt.Fprintf(w, "  return nil, %v.ErrInsufficientArgs\n", stubAlias)
					fmt.Fprintf(w, "}\n")
				}
				// The types that are not wide are the cases of a type switch. The
				// others, from the first wide one on, are the cases of a switch
				// that asks the type of the value, in the default case of the
				// former.
				cases, conds := transitions, []transition(nil)
				firstWide := slices.IndexFunc(transitions, func(t transition) bool {
					return t.Type.IsWide()
				})
				if firstWide != -1 {
					cases, conds = transitions[:firstWide], transitions[firstWide:]
				}

				if len(cases) > 0 {
					fmt.Fprintf(w, "switch _a%d := args[%d].(type) {\n", argIdx, argIdx)
					for _, t := range cases {
						a.emitTypeCase(w, t.Type)
						emitDFA(argIdx+1, t.ToState)
					}
					if len(conds) > 0 {
						fmt.Fprintf(w, "default:\n")
					}
				} else {
					fmt.Fprintf(w, "_a%d := args[%d]\n", argIdx, argIdx)
				}

				// The case of Any? is a default that takes every other value.
				takesAll := false
				if len(conds) > 0 {
					fmt.Fprintf(w, "switch {\n")
					for _, t := range conds {
						a.emitCondCase(w, argIdx, t.Type)
						emitDFA(argIdx+1, t.ToState)
					}
					last := conds[len(conds)-1].Type
					takesAll = last.Name == "Any" && last.Nilable
				}
				if !takesAll {
					fmt.Fprintf(w, "default:\n")
					fmt.Fprintf(w, "  return nil, %s.InvalidArg(args, %d)\n",
						stubAlias, argIdx)
				}

				if len(conds) > 0 {
					fmt.Fprintf(w, "}\n")
				}
				if len(cases) > 0 {
					fmt.Fprintf(w, "}\n")
				}
			}
		}
	}

	emitDFA(0, dfa.Start)
	fmt.Fprintf(w, "}\n")
}

// typeRank is the rank of a type among the overloads of an argument, which are
// tried in the order of their ranks and then of their type names: 0 for a type
// that is neither wide nor Any.
func typeRank(name string) int {
	switch name {
	case "Callable":
		return 1
	case "Writer":
		return 2
	case "Iter":
		return 3
	case "Reader":
		return 4
	case "Any":
		return 5
	default:
		return 0
	}
}

// emitTypeCase emits the type-switch case for typ, which is not wide. A nilable
// type also matches nil, which makes the switch variable a vm.Value (see
// nilableArg).
func (a *Analysis) emitTypeCase(w *bytes.Buffer, typ Type) {
	nilCase := ""
	if typ.Nilable {
		nilCase = "nil,"
	}
	fmt.Fprintf(w, "case %s%s:\n", nilCase, a.goTypeVM(typ.GoType))
}

// emitCondCase emits the case for argument i of typ, a wide type or Any, in a
// switch that has no expression.
func (a *Analysis) emitCondCase(w *bytes.Buffer, i int, typ Type) {
	if typ.Name == "Any" {
		if typ.Nilable {
			fmt.Fprintf(w, "default:\n")
		} else {
			fmt.Fprintf(w, "case _a%d != nil:\n", i)
		}
		return
	}
	nilCond := ""
	if typ.Nilable {
		nilCond = fmt.Sprintf("_a%d == nil || ", i)
	}
	fmt.Fprintf(w, "case %s%s.%s(_a%d):\n",
		nilCond, a.vmAlias(), wideTypes[typ.Name].Test, i)
}

// emitWideElem emits the body of the loop over the elements of parameter i,
// which is variadic and of the wide type typ.
func (a *Analysis) emitWideElem(w *bytes.Buffer, i int, typ Type) {
	wide := wideTypes[typ.Name]
	elem := fmt.Sprintf("_a%d[i]", i)
	fmt.Fprintf(w, "if !%s.%s(%s) {\n", a.vmAlias(), wide.Test, elem)
	fmt.Fprintf(w, "  return nil, %s.InvalidArg(args, %d)\n",
		a.importMap[stubPackage], i)
	fmt.Fprintf(w, "}\n")
	if wide.Convert != "" {
		a.emitConversion(w, fmt.Sprintf("_ta%d[i]", i), "=", wide.Convert, elem)
	} else {
		fmt.Fprintf(w, "_ta%d[i] = %s\n", i, elem)
	}
}

// emitConversion emits the assignment to dst, with the operator assign, of what
// the function convert of vm makes from the value v, and the return of its error.
func (a *Analysis) emitConversion(
	w *bytes.Buffer,
	dst string,
	assign string,
	convert string,
	v string,
) {
	fmt.Fprintf(w, "%s, err %s %s.%s(vm, %s)\n",
		dst, assign, a.vmAlias(), convert, v)
	a.emitReturnErr(w)
}

func (a *Analysis) emitReturnErr(w *bytes.Buffer) {
	fmt.Fprintf(w, "if err != nil {\n")
	fmt.Fprintf(w, "  return nil, err\n")
	fmt.Fprintf(w, "}\n")
}

// nilableArg returns the expression for argument i as its VM type. For a
// nilable param the switch variable is a vm.Value, so it needs a type
// assertion, unless the param is Any or of a wide type, which take a vm.Value.
func (a *Analysis) nilableArg(i int, typ Type) string {
	if !typ.Nilable || typ.IsWide() || typ.Name == "Any" {
		return fmt.Sprintf("_a%d", i)
	}
	return fmt.Sprintf("_a%d.(%s)", i, a.goTypeVM(typ.GoType))
}

func (a *Analysis) getConvenienceType(typ Type) GoType {
	switch typ.Name {
	case "Str":
		return GoType{Name: "string"}
	case "Int":
		return GoType{Name: "int64"}
	case "Float":
		return GoType{Name: "float64"}
	case "Bool":
		return GoType{Name: "bool"}
	default:
		return typ.GoType
	}
}

func (a *Analysis) toConvenienceType(v string, typ Type) string {
	switch typ.Name {
	case "Str":
		return fmt.Sprintf("(%v).String()", v)
	case "Int":
		return fmt.Sprintf("(%v).Int64()", v)
	case "Float":
		return fmt.Sprintf("(%v).Float64()", v)
	case "Bool":
		return fmt.Sprintf("(%v).Bool()", v)
	default:
		return v
	}
}

func (a *Analysis) fromConvenienceType(v string, typ Type) string {
	alias := a.importMap["github.com/dcaiafa/bag3l/internal/vm"]
	switch typ.Name {
	case "Str":
		return fmt.Sprintf("%s.NewString(%v)", alias, v)
	case "Int":
		return fmt.Sprintf("%s.NewInt(%v)", alias, v)
	case "Float":
		return fmt.Sprintf("%s.NewFloat(%v)", alias, v)
	case "Bool":
		return fmt.Sprintf("%s.NewBool(%v)", alias, v)
	default:
		return v
	}
}

func (a *Analysis) goType(goType GoType) string {
	ref := ""
	if goType.Ref {
		ref = "*"
	}
	importPrefix := ""
	if goType.Package != "" {
		importPrefix = a.importMap[goType.Package] + "."
	}

	return ref + importPrefix + goType.Name
}

func (a *Analysis) goTypeVM(goType GoType) string {
	if goType.Struct {
		return a.goType(mapGoType)
	}
	return a.goType(goType)
}

func (a *Analysis) vmAlias() string {
	return a.importMap[vmPackage]
}

func (a *Analysis) fieldGoName(n string) string {
	// TODO: handle snake.
	return strings.Title(n)
}

var aliasRegex = regexp.MustCompile(`#([a-z]\w*)\.`)

func (a *Analysis) expr(expr string) (string, error) {
	var err error
	expr = aliasRegex.ReplaceAllStringFunc(expr, func(s string) string {
		alias := s[1 : len(s)-1]
		imp, ok := a.addedImports[alias]
		if !ok {
			err = fmt.Errorf("there is no import with alias %q", alias)
			return s
		}
		actualAlias := a.importMap[imp]
		if actualAlias == "" {
			panic("added import not in importMap")
		}
		return actualAlias + "."
	})
	if err != nil {
		return "", err
	}
	return expr, nil
}
