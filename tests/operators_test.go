package tests

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/dcaiafa/bag3l/internal/vm"
	"github.com/stretchr/testify/require"
)

// operatorOperands are the values that the operators are tried with, each held
// in a variable, so that an operand used on both sides is one value. The two
// zeros are there for what a duration makes of 0, and for division by zero.
var operatorOperands = []struct{ Name, Value string }{
	{"null", "nil"},
	{"yes", "true"},
	{"two", "2"},
	{"zero", "0"},
	{"frac", "1.5"},
	{"text", `"a"`},
	{"list", "[1]"},
	{"dict", "{k: 1}"},
	{"regex", "r`a+`"},
	{"fn", "func() {}"},
	{"typ", "Int"},
	{"iter", "range(2)"},
	{"sec", "time.SECOND"},
	{"d0", "0 * time.SECOND"},
	{"epoch", "time.utc(time.from_unix(0))"},
	{"buffer", "buf.Buffer()"},
}

// operatorValues has the text of the result of every expression over
// operatorOperands that gives a value. Any other one is a fault, except for ==
// and !=, which never fail: == is true when both sides are the same variable and
// false otherwise, unless a line here says so, and != is its negation.
var operatorValues = map[string]string{
	"two + two":   "4",
	"two + zero":  "2",
	"two + frac":  "3.5",
	"zero + two":  "2",
	"zero + zero": "0",
	"zero + frac": "1.5",
	"zero + sec":  "1s",
	"zero + d0":   "0s",
	"frac + two":  "3.5",
	"frac + zero": "1.5",
	"frac + frac": "3",
	"text + text": "aa",
	"sec + zero":  "1s",
	"sec + sec":   "2s",
	"sec + d0":    "1s",
	"d0 + zero":   "0s",
	"d0 + sec":    "1s",
	"d0 + d0":     "0s",
	"epoch + sec": "1970-01-01 00:00:01 +0000 UTC",
	"epoch + d0":  "1970-01-01 00:00:00 +0000 UTC",

	"two - two":     "0",
	"two - zero":    "2",
	"two - frac":    "0.5",
	"zero - two":    "-2",
	"zero - zero":   "0",
	"zero - frac":   "-1.5",
	"zero - sec":    "-1s",
	"zero - d0":     "0s",
	"frac - two":    "-0.5",
	"frac - zero":   "1.5",
	"frac - frac":   "0",
	"sec - zero":    "1s",
	"sec - sec":     "0s",
	"sec - d0":      "1s",
	"d0 - zero":     "0s",
	"d0 - sec":      "-1s",
	"d0 - d0":       "0s",
	"epoch - epoch": "0s",

	"two * two":   "4",
	"two * zero":  "0",
	"two * frac":  "3",
	"two * sec":   "2s",
	"two * d0":    "0s",
	"zero * two":  "0",
	"zero * zero": "0",
	"zero * frac": "0",
	"zero * sec":  "0s",
	"zero * d0":   "0s",
	"frac * two":  "3",
	"frac * zero": "0",
	"frac * frac": "2.25",
	"sec * two":   "2s",
	"sec * zero":  "0s",
	"d0 * two":    "0s",
	"d0 * zero":   "0s",

	"two / two":   "1",
	"two / frac":  "1.3333333333333333",
	"zero / two":  "0",
	"zero / frac": "0",
	"frac / two":  "0.75",
	"frac / frac": "1",
	"sec / two":   "500ms",
	"sec / sec":   "1",
	"d0 / two":    "0s",
	"d0 / sec":    "0",

	"two < two":     "false",
	"two < zero":    "false",
	"two < frac":    "false",
	"zero < two":    "true",
	"zero < zero":   "false",
	"zero < frac":   "true",
	"zero < sec":    "true",
	"zero < d0":     "false",
	"frac < two":    "true",
	"frac < zero":   "false",
	"frac < frac":   "false",
	"text < text":   "false",
	"sec < zero":    "false",
	"sec < sec":     "false",
	"sec < d0":      "false",
	"d0 < zero":     "false",
	"d0 < sec":      "true",
	"d0 < d0":       "false",
	"epoch < epoch": "false",

	"two <= two":     "true",
	"two <= zero":    "false",
	"two <= frac":    "false",
	"zero <= two":    "true",
	"zero <= zero":   "true",
	"zero <= frac":   "true",
	"zero <= sec":    "true",
	"zero <= d0":     "true",
	"frac <= two":    "true",
	"frac <= zero":   "false",
	"frac <= frac":   "true",
	"text <= text":   "true",
	"sec <= zero":    "false",
	"sec <= sec":     "true",
	"sec <= d0":      "false",
	"d0 <= zero":     "true",
	"d0 <= sec":      "true",
	"d0 <= d0":       "true",
	"epoch <= epoch": "true",

	"two > two":     "false",
	"two > zero":    "true",
	"two > frac":    "true",
	"zero > two":    "false",
	"zero > zero":   "false",
	"zero > frac":   "false",
	"zero > sec":    "false",
	"zero > d0":     "false",
	"frac > two":    "false",
	"frac > zero":   "true",
	"frac > frac":   "false",
	"text > text":   "false",
	"sec > zero":    "true",
	"sec > sec":     "false",
	"sec > d0":      "true",
	"d0 > zero":     "false",
	"d0 > sec":      "false",
	"d0 > d0":       "false",
	"epoch > epoch": "false",

	"two >= two":     "true",
	"two >= zero":    "true",
	"two >= frac":    "true",
	"zero >= two":    "false",
	"zero >= zero":   "true",
	"zero >= frac":   "false",
	"zero >= sec":    "false",
	"zero >= d0":     "true",
	"frac >= two":    "false",
	"frac >= zero":   "true",
	"frac >= frac":   "true",
	"text >= text":   "true",
	"sec >= zero":    "true",
	"sec >= sec":     "true",
	"sec >= d0":      "true",
	"d0 >= zero":     "true",
	"d0 >= sec":      "false",
	"d0 >= d0":       "true",
	"epoch >= epoch": "true",

	// The pairs of two different operands that are equal go here. A zero Int
	// stands for a zero duration, on either side.
	"zero == d0": "true",
	"d0 == zero": "true",

	"mod(two, two)":  "0",
	"mod(zero, two)": "0",
	"mod(sec, sec)":  "0s",
	"mod(d0, sec)":   "0s",

	"-two":  "-2",
	"-zero": "0",
	"-frac": "-1.5",
	"-sec":  "-1s",
	"-d0":   "0s",
}

type operatorCase struct {
	Expr  string
	Want  string
	Fault bool
}

// operatorCases returns every expression that has left as its first or only
// operand, with what it gives.
func operatorCases(left string) []operatorCase {
	var cases []operatorCase
	add := func(expr string) {
		want, ok := operatorValues[expr]
		cases = append(cases, operatorCase{Expr: expr, Want: want, Fault: !ok})
	}

	for _, right := range operatorOperands {
		for _, op := range []string{"+", "-", "*", "/", "<", "<=", ">", ">="} {
			add(left + " " + op + " " + right.Name)
		}
		add("mod(" + left + ", " + right.Name + ")")

		eqExpr := left + " == " + right.Name
		equal := left == right.Name
		text, ok := operatorValues[eqExpr]
		if ok {
			equal = text == "true"
		}
		cases = append(cases,
			operatorCase{Expr: eqExpr, Want: strconv.FormatBool(equal)},
			operatorCase{
				Expr: left + " != " + right.Name,
				Want: strconv.FormatBool(!equal),
			})
	}
	add("-" + left)

	return cases
}

func TestOperatorsBetweenTypes(t *testing.T) {
	var prelude strings.Builder
	prelude.WriteString("import \"buf\"\nimport \"time\"\n")
	for _, operand := range operatorOperands {
		fmt.Fprintf(&prelude, "var %s = %s\n", operand.Name, operand.Value)
	}

	var values []operatorCase
	faults := make(map[string][]string)
	tried := make(map[string]bool)
	for _, left := range operatorOperands {
		for _, c := range operatorCases(left.Name) {
			tried[c.Expr] = true
			if c.Fault {
				faults[left.Name] = append(faults[left.Name], c.Expr)
			} else {
				values = append(values, c)
			}
		}
	}

	// A misspelled line of the table would otherwise pass unnoticed.
	for expr := range operatorValues {
		require.True(t, tried[expr], "%q is in the table and is not tried", expr)
	}

	// Every fault writes its error to the standard error, and there are
	// thousands of them.
	devNull, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	require.NoError(t, err)
	stderr := os.Stderr
	os.Stderr = devNull
	t.Cleanup(func() {
		os.Stderr = stderr
		devNull.Close()
	})

	t.Run("values", func(t *testing.T) {
		t.Parallel()

		var prog strings.Builder
		prog.WriteString(prelude.String())
		for _, c := range values {
			fmt.Fprintf(&prog, "print(\"%s =\", %s)\n", c.Expr, c.Expr)
		}

		output, err := run(prog.String(), nil)
		lines := strings.Split(output, "\n")
		for i, c := range values {
			if i >= len(lines) || lines[i] == "" {
				t.Fatalf("%s: the program stopped here: %v", c.Expr, err)
			}
			want := c.Expr + " = " + c.Want
			if lines[i] != want {
				t.Errorf("got %q, want %q", lines[i], want)
			}
		}
		require.NoError(t, err)
	})

	// A fault ends the program, so each of these needs one of its own.
	for _, left := range operatorOperands {
		t.Run(left.Name, func(t *testing.T) {
			t.Parallel()

			for _, expr := range faults[left.Name] {
				// The first line shows that the fault is not one of the compiler or
				// of the operands.
				prog := prelude.String() + "print(\"ran\")\nprint(" + expr + ")\n"
				output, err := run(prog, nil)
				switch {
				case err == nil:
					t.Errorf("%s: want a fault, got %q", expr, output)
				case !vm.IsFault(err):
					t.Errorf("%s: want a fault, got the error %v", expr, err)
				case output != "ran":
					t.Errorf("%s: the operator was not reached: %v", expr, err)
				}
			}
		})
	}
}

// A value that can be indexed and not assigned to says that it is read-only.
func TestIndexAssignReadOnly(t *testing.T) {
	for _, tc := range []struct{ name, stmt, want string }{
		{"str", `"abc"[0] = 1`, "Str is read-only"},
		{"error", `var e = error.IO()
			e.message = 1`, "error.IO is read-only"},
		{"type", `Int.x = 1`, "Type is read-only"},
		{"not indexable", `var n = 1
			n[0] = 1`, "type Int is not indexable"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := run("import \"error\"\n"+tc.stmt, nil)
			require.True(t, vm.IsFault(err), "error: %v", err)
			require.ErrorContains(t, err, tc.want)
		})
	}
}

// The operand is in a variable: the compiler rejects the negation of a literal
// that has none.
func TestUnaryMinusFaults(t *testing.T) {
	for _, tc := range []struct{ name, value, want string }{
		{"str", `"a"`, "operation not supported for Str"},
		{"nil", `nil`, "operation not supported for Nil"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := run("var v = "+tc.value+"\nprint(-v)", nil)
			require.True(t, vm.IsFault(err), "error: %v", err)
			require.ErrorIs(t, err, vm.ErrOperationNotSupported)
			require.ErrorContains(t, err, tc.want)
		})
	}
}
