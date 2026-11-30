package cmdlang

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// LocKind says which of the five forms of spec 15 a Location is written in.
type LocKind int

const (
	// LocLine is "N": line N of the file being viewed.
	LocLine LocKind = iota + 1

	// LocOffset is "+N" or "-N": relative to the current line.
	LocOffset

	// LocFileLine is "FILE:N" or "FILE:N:C": a line, and optionally a column,
	// in a file.
	LocFileLine

	// LocFunc is "FUNC" or "PKG.FUNC": a function entry.
	LocFunc

	// LocAddr is "*ADDR": an IL address, written as a hex address or as
	// "FUNC+IP".
	LocAddr
)

func (k LocKind) String() string {
	switch k {
	case LocLine:
		return "line"
	case LocOffset:
		return "offset"
	case LocFileLine:
		return "file:line"
	case LocFunc:
		return "func"
	case LocAddr:
		return "addr"
	default:
		return fmt.Sprintf("LocKind(%d)", int(k))
	}
}

// Location is a parsed location. It is a plain value: ParseLocation fills
// the fields that go with Kind and leaves the others zero. Nothing here is
// resolved against a program; a Location says what the user typed.
type Location struct {
	Kind LocKind

	// Raw is the text as written, trimmed.
	Raw string

	// Line is the 1-based line of LocLine and LocFileLine.
	Line int

	// Col is the 1-based column of LocFileLine, as it was written: nothing here
	// converts it. The debuggee counts UTF-16 code units (spec 13.3), which are
	// bytes for ASCII text. It is 0 when the location has no column.
	Col int

	// Offset is the signed distance of LocOffset: "+3" is 3, "-3" is -3.
	Offset int

	// File is the file of LocFileLine as written: a path, or a unique suffix
	// of one. It is not checked in any way, so "<inline>:3" works.
	File string

	// Func is the function of LocFunc: "FUNC", or "PKG.FUNC" where PKG may be
	// a path such as "path/filepath".
	Func string

	// Addr is the address of LocAddr in its hex form. It is meaningful when
	// AddrFunc is empty.
	Addr uint64

	// AddrFunc and AddrIP are the "FUNC+IP" form of LocAddr: the function, as
	// in Func, and the decimal instruction index within it. AddrFunc is
	// empty in the hex form.
	AddrFunc string
	AddrIP   int
}

// locationForm is a row of spec 15's table of locations.
type locationForm struct {
	Form    string
	Meaning string
}

// locationForms is spec 15's table of locations, shown by the help text.
var locationForms = []locationForm{
	{"N", "Line N of the file being viewed"},
	{"+N, -N", "Relative to the current line"},
	{"FILE:N, FILE:N:C", "Line (and column) in a file; unique path suffix allowed"},
	{"FUNC, PKG.FUNC", "Function entry"},
	{"*ADDR", "IL address: hex address, or FUNC+IP"},
}

// ParseLocation parses one location. Surrounding blanks are ignored. The
// form is told from the text alone:
//
//   - a leading "*" makes it an address: "*0x…" or "*" and bare hex digits
//     (up to 64 bits), or "*FUNC+IP" with a decimal IP;
//   - a leading "+" or "-" makes it a relative line, which needs digits only
//     after it;
//   - digits only make it a line;
//   - otherwise, text with a colon is a file location, and text without one
//     is a function.
//
// A file location must end in ":N" or ":N:C", and everything before those
// numbers is the file. The colon is what tells "a.b3:10" (line 10 of a.b3)
// from "pkg.func" (a function): "a.b3" alone is the function b3 of package
// a. A file name may contain dots, slashes, dashes, blanks and even colons,
// as the numbers are taken from the end.
//
// A function is "FUNC" or "PKG.FUNC". FUNC is an identifier, which may start
// with "$" for the compiler's "$init" and "$main". PKG is split from it at
// the last dot, so it may itself contain dots, dashes and slashes:
// "path/filepath.join" and "github.com/x/y.f" work.
func ParseLocation(s string) (Location, error) {
	text := trimSpace(s)
	if text == "" {
		return Location{}, errors.New("empty location")
	}
	loc := Location{Raw: text}

	switch {
	case text[0] == '*':
		return parseAddrLocation(loc, text[1:])
	case text[0] == '+' || text[0] == '-':
		return parseOffsetLocation(loc, text)
	case isAllDigits(text):
		line, err := parseNumber(text, 1, "line number")
		if err != nil {
			return Location{}, err
		}
		loc.Kind = LocLine
		loc.Line = line
		return loc, nil
	case strings.IndexByte(text, ':') >= 0:
		return parseFileLocation(loc, text)
	default:
		return parseFuncLocation(loc, text)
	}
}

func parseOffsetLocation(loc Location, text string) (Location, error) {
	digits := text[1:]
	if !isAllDigits(digits) {
		return Location{}, fmt.Errorf("invalid relative line %q: expected +N or -N", text)
	}
	n, err := parseNumber(digits, 0, "line offset")
	if err != nil {
		return Location{}, err
	}
	if text[0] == '-' {
		n = -n
	}
	loc.Kind = LocOffset
	loc.Offset = n
	return loc, nil
}

func parseFileLocation(loc Location, text string) (Location, error) {
	parts := strings.Split(text, ":")
	n := len(parts)
	if !isAllDigits(parts[n-1]) {
		return Location{}, fmt.Errorf("invalid location %q: expected FILE:N or FILE:N:C", text)
	}

	lineText, colText := parts[n-1], ""
	fileParts := parts[:n-1]
	if n >= 3 && isAllDigits(parts[n-2]) {
		lineText, colText = parts[n-2], parts[n-1]
		fileParts = parts[:n-2]
	}

	file := trimSpace(strings.Join(fileParts, ":"))
	if file == "" {
		return Location{}, fmt.Errorf("invalid location %q: missing file name", text)
	}
	line, err := parseNumber(lineText, 1, "line number")
	if err != nil {
		return Location{}, err
	}
	col := 0
	if colText != "" {
		col, err = parseNumber(colText, 1, "column")
		if err != nil {
			return Location{}, err
		}
	}

	loc.Kind = LocFileLine
	loc.File = file
	loc.Line = line
	loc.Col = col
	return loc, nil
}

func parseFuncLocation(loc Location, text string) (Location, error) {
	if !validFuncName(text) {
		hint := ""
		if strings.HasPrefix(text, "0x") || strings.HasPrefix(text, "0X") {
			hint = "; an address is written *" + text
		}
		return Location{}, fmt.Errorf("invalid location %q: expected N, +N, -N, FILE:N, FUNC, PKG.FUNC or *ADDR%s", text, hint)
	}
	loc.Kind = LocFunc
	loc.Func = text
	return loc, nil
}

func parseAddrLocation(loc Location, text string) (Location, error) {
	if text == "" {
		return Location{}, errors.New(`missing address after "*"`)
	}
	loc.Kind = LocAddr

	plus := strings.LastIndexByte(text, '+')
	if plus >= 0 {
		fn, ip := text[:plus], text[plus+1:]
		if !validFuncName(fn) {
			return Location{}, fmt.Errorf("invalid address %q: expected *0xHEX or *FUNC+IP", "*"+text)
		}
		n, err := parseNumber(ip, 0, "instruction offset")
		if err != nil {
			return Location{}, err
		}
		loc.AddrFunc = fn
		loc.AddrIP = n
		return loc, nil
	}

	digits := text
	if len(digits) >= 2 && digits[0] == '0' && (digits[1] == 'x' || digits[1] == 'X') {
		digits = digits[2:]
	}
	if digits == "" {
		return Location{}, fmt.Errorf("invalid address %q: no hex digits", "*"+text)
	}
	for i := 0; i < len(digits); i++ {
		if !isHexDigit(digits[i]) {
			return Location{}, fmt.Errorf("invalid address %q: expected *0xHEX or *FUNC+IP", "*"+text)
		}
	}
	addr, err := strconv.ParseUint(digits, 16, 64)
	if err != nil {
		return Location{}, fmt.Errorf("address %q does not fit in 64 bits", "*"+text)
	}
	loc.Addr = addr
	return loc, nil
}

// validFuncName reports whether s is "FUNC" or "PKG.FUNC".
func validFuncName(s string) bool {
	name := s
	dot := strings.LastIndexByte(s, '.')
	if dot >= 0 {
		if !validPkgPath(s[:dot]) {
			return false
		}
		name = s[dot+1:]
	}
	if strings.HasPrefix(name, "$") {
		name = name[1:]
	}
	if name == "" || !isIdentStart(name[0]) {
		return false
	}
	for i := 1; i < len(name); i++ {
		if !isIdentChar(name[i]) {
			return false
		}
	}
	return true
}

// validPkgPath reports whether s can be the package part of "PKG.FUNC": a
// package name or a path of them. It begins and ends with an identifier
// character and holds only those, dots, dashes and slashes in between.
func validPkgPath(s string) bool {
	if s == "" || !isIdentChar(s[0]) || !isIdentChar(s[len(s)-1]) {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !isIdentChar(c) && c != '.' && c != '-' && c != '/' {
			return false
		}
	}
	return true
}

func isHexDigit(b byte) bool {
	return isDigit(b) || (b >= 'a' && b <= 'f') || (b >= 'A' && b <= 'F')
}
