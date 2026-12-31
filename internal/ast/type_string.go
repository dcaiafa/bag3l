package ast

import "github.com/dcaiafa/bag3l/internal/vm"

// typeStrings maps the strings that programs use to name a type of the language
// to that type. Besides the names of the types, they include other spellings that
// a program is likely to expect of `type_of`.
var typeStrings = map[string]*vm.Type{
	"Nil":        vm.NilType,
	"nil":        vm.NilType,
	"Bool":       vm.BoolType,
	"Int":        vm.IntType,
	"Float":      vm.FloatType,
	"float":      vm.FloatType,
	"Str":        vm.StrType,
	"str":        vm.StrType,
	"List":       vm.ListType,
	"list":       vm.ListType,
	"Map":        vm.MapType,
	"map":        vm.MapType,
	"Regex":      vm.RegexType,
	"Func":       vm.FuncType,
	"Type":       vm.TypeType,
	"error_type": vm.TypeType,
	"Iter":       vm.IterType,
	"iterator":   vm.IterType,
	"Iterator":   vm.IterType,
	"Reader":     vm.ReaderType,
	"reader":     vm.ReaderType,
	"Writer":     vm.WriterType,
}

// checkTypeString reports value, if it is a string literal, when it is compared
// with subject, if that is a call of the builtin type_of. A type is never equal
// to a string, so without the error the comparison would be quietly false.
func checkTypeString(ctx *Context, subject, value Expr) {
	call, ok := subject.(*FuncCallExpr)
	if !ok {
		return
	}
	ref, ok := call.Target.(*SimpleRef)
	if !ok || !ctx.IsBuiltin(ref.Symbol(), "type_of") {
		return
	}

	lit, ok := value.(*LiteralExpr)
	if !ok {
		return
	}
	str, ok := lit.Val.(string)
	if !ok {
		return
	}

	t, ok := typeStrings[str]
	if !ok {
		ctx.Failf(lit.Pos(), "type_of returns a type, not a string")
		return
	}
	ctx.Failf(
		lit.Pos(),
		`type_of returns a type, not a string: compare with %v, or write "x is %v"`,
		t, t)
}
