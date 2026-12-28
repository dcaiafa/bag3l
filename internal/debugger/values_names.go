package debugger

import (
	"math"
	"strconv"
	"strings"

	"github.com/dcaiafa/bag3l/internal/vm"
)

// This file builds evaluate names (specs/debugger.md, section 10.2): for a variable,
// a Bag3l expression that gives the variable's value again when it is evaluated in
// the scope of the frame it was found in, which is what a client uses to watch it,
// to hover over it or to set it. The rules:
//
//	a parameter, local, capture or global  its own name, if it is an identifier;
//	                                       "" if another variable of the frame
//	                                       hides it at the frame's ip, since the
//	                                       name would then be that one
//	a list element                         parent[3]
//	a map entry, a key that is a string    parent.key if it is an identifier that
//	                                       is not a keyword, parent["a b"]
//	                                       otherwise, the string quoted as a
//	                                       literal
//	a map entry, an int, float, bool or    parent[5], parent[-5], parent[1.5],
//	nil key                                parent[true], parent[nil]
//	a field of an error                    parent.message, parent.type, parent.data
//	anything else                          "": an extra argument (the function
//	                                       args() reads the arguments of the
//	                                       function that calls it, and an
//	                                       expression evaluated in a frame runs as a
//	                                       function of its own), the compiler's
//	                                       temporaries, an IL slot, a register, a
//	                                       capture of a closure value, the frames of
//	                                       an error's stack, a map entry with a key
//	                                       that has no literal (a list, NaN, an
//	                                       infinity...)
//
// A name is only built on a parent that has one: a child of something with no
// evaluate name has none.

// keywords are the words of the language (lexer.lox) that cannot be the name of a
// variable, and cannot follow a dot.
var keywords = map[string]bool{
	"and": true, "break": true, "catch": true, "continue": true, "defer": true,
	"else": true, "false": true, "for": true, "func": true, "if": true,
	"import": true, "is": true, "match": true, "nil": true, "not": true, "or": true,
	"return": true, "throw": true, "true": true, "try": true, "var": true,
	"while": true, "yield": true,
}

// isIdentifier reports whether s is an identifier of the language (lexer.lox,
// ID = [a-zA-Z_] [a-zA-Z0-9_]*), keywords included.
func isIdentifier(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		letter := c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '_'
		digit := c >= '0' && c <= '9'
		if !letter && !(digit && i > 0) {
			return false
		}
	}
	return true
}

// evalVarName returns the evaluate name of a variable called name: the name, if an
// expression can say it, and otherwise "". A name that starts with $ (the compiler's
// temporaries, and the parameter of a .field shorthand) is not one.
func evalVarName(name string) string {
	if isIdentifier(name) && !keywords[name] {
		return name
	}
	return ""
}

// evalIndex returns the evaluate name of element i of the collection that parent
// names: parent[i].
func evalIndex(parent string, i int) string {
	if parent == "" {
		return ""
	}
	return parent + "[" + strconv.Itoa(i) + "]"
}

// evalField returns the evaluate name of a field of parent that is read with a
// dot: parent.field.
func evalField(parent, field string) string {
	if parent == "" {
		return ""
	}
	return parent + "." + field
}

// evalKey returns the evaluate name of the entry of the map that parent names whose
// key is key, or "" if the key has no literal that makes the same key.
func evalKey(parent string, key vm.Value) string {
	if parent == "" {
		return ""
	}
	switch k := key.(type) {
	case vm.String:
		s := k.String()
		if isIdentifier(s) && !keywords[s] {
			return parent + "." + s
		}
		return parent + "[" + quoteString(s) + "]"
	case vm.Int:
		n := k.Int64()
		if n == math.MinInt64 {
			// The literal is the negation of a number that is out of range.
			return ""
		}
		return parent + "[" + strconv.FormatInt(n, 10) + "]"
	case vm.Bool:
		return parent + "[" + strconv.FormatBool(k.Bool()) + "]"
	case vm.Float:
		lit, ok := floatLiteral(k.Float64())
		if !ok {
			return ""
		}
		return parent + "[" + lit + "]"
	case nil:
		return parent + "[nil]"
	}
	return ""
}

// floatLiteral returns the literal of a float: digits, a point and digits, which is the
// only form that the language has (no exponent, and a whole number needs its ".0" to
// be a float and not an int), with a minus sign for a negative one, as for an int. ok is
// false for NaN and the infinities, which no literal makes.
func floatLiteral(f float64) (lit string, ok bool) {
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return "", false
	}
	lit = strconv.FormatFloat(math.Abs(f), 'f', -1, 64)
	if !strings.Contains(lit, ".") {
		lit += ".0"
	}
	if math.Signbit(f) {
		lit = "-" + lit
	}
	return lit, true
}
