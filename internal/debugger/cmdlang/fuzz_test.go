package cmdlang_test

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/dcaiafa/bag3l/internal/debugger/cmdlang"
)

// fuzzSeeds are the starting points of the fuzzers: every line of the parse
// and error tables, and inputs that stress the scanner.
func fuzzSeeds() []string {
	var seeds []string
	for _, tc := range parseCases {
		seeds = append(seeds, tc.line)
	}
	for _, tc := range errorCases {
		seeds = append(seeds, tc.line)
	}
	return append(seeds,
		"break count; continue; print path; bt",
		"break count\nfrob\ncontinue\r\n# comment\n;;\n  -next 3 ; step",
		`print f"x{y["a;}"]}z"; next`,
		`print f"{f"{x;}"};"; next # c`,
		"print e`ls \"a;b\" 'c#d' {x}`; next",
		"print e`echo {f(\"a;b\")}`",
		"print r`a;b#c`; print `a;b`",
		`print ';'; print '\''; print x'; next`,
		`print "a\";b"; print "a\\"; next`,
		"print func(x) { var y = x; return y }(1); next",
		"print f({a: [1; (2; 3)]}); next",
		"set m[\"a=b\"] = f(a == b) ; set x += 1; set a <= b",
		"stdin a; b # c\nnext",
		"-; - ; --; -3; -next; - next",
		"print (; print ]; print }; print ({]})",
		"print \"; print `; print f\"; print e`",
		"print f\"{; print f\"{\"; print f\"{f\"{",
		"é; ü \"é \xff\xfe; \x00",
		"b*0x10; list+5; p(x)",
		"print -d 99999999999999999999 x",
		"break *0xffffffffffffffffff; break *a+99999999999999999999",
		strings.Repeat("(", 5000)+strings.Repeat(")", 5000),
		strings.Repeat(`f"{`, 2000),
		strings.Repeat("next;", 2000),
	)
}

// FuzzParseScript checks that parsing any text never panics, and that what
// it returns is consistent: every item is a command or an error, positions
// point at the text of the item, and a command parses to the same thing
// when its text is parsed alone.
//
//	go test -fuzz=FuzzParseScript -fuzztime=30s ./internal/debugger/cmdlang/
func FuzzParseScript(f *testing.F) {
	for _, seed := range fuzzSeeds() {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, text string) {
		lines := strings.Split(text, "\n")
		cmds := cmdlang.ParseScript(text)

		prevLine, prevCol := 0, 0
		for _, c := range cmds {
			if (c.Command == nil) == (c.Err == nil) {
				t.Fatalf("item %+v has both or neither of Command and Err", c)
			}
			if c.Raw == "" {
				t.Fatalf("item at %d:%d has no text", c.Line, c.Col)
			}
			if c.Line < 1 || c.Line > len(lines) || c.Col < 1 {
				t.Fatalf("item %q has position %d:%d outside the text", c.Raw, c.Line, c.Col)
			}
			if c.Line < prevLine || (c.Line == prevLine && c.Col <= prevCol) {
				t.Fatalf("item %q at %d:%d is not after the previous one at %d:%d",
					c.Raw, c.Line, c.Col, prevLine, prevCol)
			}
			prevLine, prevCol = c.Line, c.Col

			line := strings.TrimSuffix(lines[c.Line-1], "\r")
			if c.Col-1 > len(line) || !strings.HasPrefix(line[c.Col-1:], c.Raw) {
				t.Fatalf("item %q is not at %d:%d of %q", c.Raw, c.Line, c.Col, line)
			}

			if c.Err != nil {
				var perr *cmdlang.ParseError
				if !errors.As(c.Err, &perr) || perr.Line != c.Line || perr.Col != c.Col {
					t.Fatalf("item %q at %d:%d has the error %#v", c.Raw, c.Line, c.Col, c.Err)
				}
				if c.Err.Error() == "" {
					t.Fatalf("item %q has an error with no message", c.Raw)
				}
				continue
			}

			cmd := c.Command
			if cmd.Args == nil || cmd.IgnoreFailure != c.IgnoreFailure || cmd.Raw != c.Raw {
				t.Fatalf("item %q has an inconsistent command %#v", c.Raw, cmd)
			}
			_, known := cmdlang.Lookup(cmd.Name)
			if !known {
				t.Fatalf("item %q has the unknown command name %q", c.Raw, cmd.Name)
			}
			again, err := cmdlang.ParseLine(c.Raw)
			if err != nil || !reflect.DeepEqual(again, cmd) {
				t.Fatalf("item %q parses as %#v, and alone as %#v (error %v)", c.Raw, cmd, again, err)
			}
		}

		// Whatever a line holds, parsing it alone must not panic either, and
		// its error has a position.
		for _, line := range lines {
			_, err := cmdlang.ParseLine(line)
			if err != nil {
				var perr *cmdlang.ParseError
				if !errors.As(err, &perr) || perr.Line != 1 || perr.Col < 1 {
					t.Fatalf("line %q has the error %#v", line, err)
				}
			}
		}
	})
}

// FuzzParseLocation checks that no text makes ParseLocation panic and that
// a location it accepts has the fields of its kind.
func FuzzParseLocation(f *testing.F) {
	for _, seed := range []string{
		"12", "+3", "-3", "a.b3:1", "a.b3:1:2", "f", "p.f", "path/filepath.join",
		"*0x10", "*f+3", "*", "+", "a:", ":1", "a:1:2:3", "", " ", "*0x", "0x10",
		"<inline>:3", "é:1", "\x00", "99999999999999999999", "*0x10000000000000000",
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, text string) {
		loc, err := cmdlang.ParseLocation(text)
		if err != nil {
			if loc != (cmdlang.Location{}) {
				t.Fatalf("%q: error %v with a location %+v", text, err, loc)
			}
			return
		}
		if loc.Raw == "" || strings.TrimSpace(text) == "" {
			t.Fatalf("%q: accepted as %+v", text, loc)
		}
		switch loc.Kind {
		case cmdlang.LocLine:
			if loc.Line < 1 {
				t.Fatalf("%q: line %d", text, loc.Line)
			}
		case cmdlang.LocOffset:
		case cmdlang.LocFileLine:
			if loc.Line < 1 || loc.File == "" || loc.Col < 0 {
				t.Fatalf("%q: %+v", text, loc)
			}
		case cmdlang.LocFunc:
			if loc.Func == "" {
				t.Fatalf("%q: %+v", text, loc)
			}
		case cmdlang.LocAddr:
			if loc.AddrIP < 0 {
				t.Fatalf("%q: %+v", text, loc)
			}
		default:
			t.Fatalf("%q: kind %v", text, loc.Kind)
		}
	})
}

// FuzzComplete checks that completion never panics, whatever the line and
// the cursor, and that its ranges lie within the line.
func FuzzComplete(f *testing.F) {
	for _, seed := range fuzzSeeds() {
		f.Add(seed, len(seed))
		f.Add(seed, len(seed)/2)
	}
	f.Add("", 0)
	f.Add("co", -1)
	f.Add("co", 99)

	hook := cmdlang.ArgCompleterFunc(func(req cmdlang.ArgRequest) []string {
		return []string{req.Prefix + "x", "b", "a", "b"}
	})
	f.Fuzz(func(t *testing.T, line string, cursor int) {
		got, from, to := cmdlang.Complete(line, cursor, hook)
		clamped := max(0, min(cursor, len(line)))
		if len(got) == 0 {
			if from != clamped || to != clamped {
				t.Fatalf("no candidates, but the range is %d:%d for a cursor at %d", from, to, clamped)
			}
			return
		}
		if from < 0 || from > clamped || to < clamped || to > len(line) {
			t.Fatalf("%q at %d: range %d:%d", line, cursor, from, to)
		}
		if !slices.IsSorted(got) || len(slices.Compact(slices.Clone(got))) != len(got) {
			t.Fatalf("%q at %d: candidates %q are not sorted and unique", line, cursor, got)
		}
		for _, cand := range got {
			if cand == "" {
				t.Fatalf("%q at %d: an empty candidate", line, cursor)
			}
		}
	})
}
