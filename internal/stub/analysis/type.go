package analysis

import "fmt"

type GoType struct {
	Package string
	Name    string
	Ref     bool
	Struct  bool
}

func (t GoType) String() string {
	ref := ""
	if t.Ref {
		ref = "*"
	}
	pkg := ""
	if t.Package != "" {
		pkg = fmt.Sprintf("(%s).", t.Package)
	}
	return ref + pkg + t.Name
}

func (t GoType) NoRef() GoType {
	t.Ref = false
	return t
}

// wideType is what a wrapper calls for a value of a wide type: a type that values
// of any Go type can have, so that the wrapper asks the type of the value.
type wideType struct {
	// Test is the function of vm that reports whether a value has the type.
	Test string
	// Convert is the function of vm that makes what the implementation gets from
	// the value. It is empty when the implementation gets the value itself.
	Convert string
}

var wideTypes = map[string]wideType{
	"Callable": {Test: "IsCallable"},
	"Iter":     {Test: "IsIterable", Convert: "MakeIterator"},
	"Reader":   {Test: "IsReadable", Convert: "MakeReader"},
	"Writer":   {Test: "IsWritable", Convert: "MakeWriter"},
}

type Type struct {
	Name    string
	GoType  GoType
	Nilable bool
	Iter    bool
}

// IsWide reports whether t is a wide type.
func (t Type) IsWide() bool {
	_, ok := wideTypes[t.Name]
	return ok
}

func (t Type) String() string {
	nilable := ""
	if t.Nilable {
		nilable = "?"
	}
	if t.Iter {
		return fmt.Sprintf("Iter<%v>%v", t.GoType.Name, nilable)
	}
	return fmt.Sprintf("%v%v", t.GoType.Name, nilable)
}
