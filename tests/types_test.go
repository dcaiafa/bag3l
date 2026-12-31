package tests

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// typeRow is a value, as the program that writes it, with its type and every
// type that it is.
type typeRow struct {
	name  string
	value string
	typ   string
	is    []string
}

// typeRows returns a row for a value of every kind, and the code that the values
// need ahead of them.
func typeRows(t *testing.T) (string, []typeRow) {
	t.Helper()

	path := filepath.Join(t.TempDir(), "data.txt")
	require.NoError(t, os.WriteFile(path, []byte("data"), 0o644))
	openFile := fmt.Sprintf("file.open(%q)", path)

	const prologue = `
		import "accum"
		import "buf"
		import "error"
		import "exec"
		import "file"
		import "io"
		import "time"

		func f() {}
		func thrown() {
			try {
				throw "thrown"
			} catch e {
				return e
			}
		}
		func closed(v) {
			close(v)
			return v
		}
	`

	rows := []typeRow{
		{"nil", `nil`, "Nil", []string{"Nil"}},
		{"bool", `true`, "Bool", []string{"Bool"}},
		{"int", `1`, "Int", []string{"Int"}},
		{"float", `1.5`, "Float", []string{"Float"}},
		{"str", `"s"`, "Str", []string{"Str"}},
		{"list", `[1]`, "List", []string{"List", "Iterable"}},
		{"map", `{k: 1}`, "Map", []string{"Map", "Iterable"}},
		{"regex", "r`a`", "Regex", []string{"Regex"}},

		{"function", `f`, "Func", []string{"Func", "Callable"}},
		{"lambda", `&x -> x`, "Func", []string{"Func", "Callable"}},
		{"builtin", `print`, "Func", []string{"Func", "Callable"}},

		{"type that can be called", `Int`, "Type", []string{"Type", "Callable"}},
		{"type that cannot be called", `time.Time`, "Type",
			[]string{"Type", "Callable"}},
		{"error type", `error.IO`, "Type", []string{"Type", "Callable"}},

		{"error of error.new", `error.new("x")()`, `error.new("x")`,
			[]string{"error.Error"}},
		{"thrown string", `thrown()`, "error.Error", []string{"error.Error"}},
		{"error.Error", `error.Error()`, "error.Error", []string{"error.Error"}},
		{"error.IO", `error.IO()`, "error.IO",
			[]string{"error.IO", "error.Error"}},
		{"error.NotFound", `error.NotFound()`, "error.NotFound",
			[]string{"error.NotFound", "error.IO", "error.Error"}},
		{"error.Parse", `error.Parse()`, "error.Parse",
			[]string{"error.Parse", "error.Error"}},
		{"error.Exec", `error.Exec()`, "error.Exec",
			[]string{"error.Exec", "error.Error"}},
		{"error.Timeout", `error.Timeout()`, "error.Timeout",
			[]string{"error.Timeout", "error.Error"}},

		{"generator", `(func() { yield 1 })()`, "Iter",
			[]string{"Iter", "Iterable"}},
		{"native iterator", `range(3)`, "Iter", []string{"Iter", "Iterable"}},

		{"standard input", `io.in()`, "Reader", []string{"Reader"}},
		{"standard output", `io.out()`, "Writer",
			[]string{"Writer", "Callable"}},
		{"standard error", `io.err()`, "Writer",
			[]string{"Writer", "Callable"}},
		{"stream", `stream(range(3))`, "Reader", []string{"Reader"}},
		{"take of a file", `take(` + openFile + `, 1)`, "Reader",
			[]string{"Reader"}},
		{"to_crlf of a reader", `io.to_crlf(io.in(), true)`, "Reader",
			[]string{"Reader"}},
		{"from_crlf of a reader", `io.from_crlf(io.in())`, "Reader",
			[]string{"Reader"}},
		{"from_crlf of a writer", `io.from_crlf(io.out())`, "Writer",
			[]string{"Writer", "Callable"}},
		{"from_crlf of a reader and writer", `io.from_crlf(buf.Buffer())`,
			"io.ReadWriter",
			[]string{"io.ReadWriter", "Reader", "Writer", "Callable"}},

		{"buffer", `buf.Buffer()`, "buf.Buffer",
			[]string{"buf.Buffer", "Reader", "Writer", "Callable"}},
		{"file", openFile, "file.File",
			[]string{"file.File", "Reader", "Writer", "Callable"}},
		// The command never runs: a process starts when it is read.
		{"process", `closed(exec.exec(["never-run"]))`, "exec.Process",
			[]string{"exec.Process", "Reader"}},
		{"time", `time.now()`, "time.Time", []string{"time.Time"}},
		{"duration", `time.SECOND`, "time.Duration", []string{"time.Duration"}},
		{"location", `time.fixed_zone("z", 0)`, "time.Location",
			[]string{"time.Location"}},
		{"accumulator", `accum.Accum()`, "accum.Accum", []string{"accum.Accum"}},
	}

	return prologue, rows
}

// Every value is tested against every type, so a type that a row does not name
// is one that the value is not, which is what catches a value that claims too
// much.
func TestTypesOfValues(t *testing.T) {
	prologue, rows := typeRows(t)

	// A pattern that is a type matches the type itself besides what is of it,
	// which is all that sets it apart from `is`. The patterns of the second
	// match are only there to see that none of them faults.
	const checks = `
		print(type_of(v))
		var types = [
			Nil, Bool, Int, Float, Str, List, Map, Regex, Func, Type,
			Iter, Reader, Writer, Iterable, Callable,
			accum.Accum, buf.Buffer, exec.Process, file.File, io.ReadWriter,
			time.Time, time.Duration, time.Location,
			error.Error, error.IO, error.NotFound, error.Parse, error.Exec,
			error.Timeout,
		]
		for t in types {
			if v is t {
				print(t)
			}

			var matched = false
			match v {
				t { matched = true }
			}
			if matched != (v == t or v is t) {
				print("the pattern disagrees on", t)
			}

			var bound = false
			match v {
				var n is t { bound = true }
			}
			if bound != (v is t) {
				print("var n is T disagrees on", t)
			}

			match v {
				[var a is t, ...] {}
				{k: var b is t, ...} {}
				var _ is t {}
			}
		}
		match v {
			[_, ...] {}
			[] {}
			{k: _, ...} {}
			{} {}
			1 {}
			1.5 {}
			"s" {}
			r` + "`a`" + ` {}
			true {}
			nil {}
			_ {}
		}
	`

	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			output, err := run(prologue+"var v = "+row.value+"\n"+checks, nil)
			require.NoError(t, err)

			lines := strings.Split(output, "\n")
			require.Equal(t, row.typ, lines[0])
			require.ElementsMatch(t, row.is, lines[1:])
		})
	}
}

// A capability is a property of the type of a value, so two values of one type
// have the same ones.
func TestCapabilitiesGoByType(t *testing.T) {
	prologue, rows := typeRows(t)

	const checks = `
		print(type_of(v))
		print(v is Iter, v is Iterable, v is Reader, v is Writer, v is Callable)
	`

	type seen struct {
		name         string
		capabilities string
	}
	byType := make(map[string]seen)
	compared := 0
	for _, row := range rows {
		output, err := run(prologue+"var v = "+row.value+"\n"+checks, nil)
		require.NoError(t, err, row.name)

		typ, capabilities, ok := strings.Cut(output, "\n")
		require.True(t, ok, row.name)

		first, ok := byType[typ]
		if !ok {
			byType[typ] = seen{name: row.name, capabilities: capabilities}
			continue
		}
		compared++
		require.Equal(t, first.capabilities, capabilities,
			"%q and %q are both %v", first.name, row.name, typ)
	}
	require.NotZero(t, compared)
}

// A program that names a builtin that converts or constructs a value, where
// calling the type does it, is told that there is no such builtin.
func TestNoBuiltinBesidesTheTypeConverts(t *testing.T) {
	for _, tc := range []struct{ name, src, want string }{
		{"int_into", "import \"int\"\nprint(int.into(\"1\"))",
			"main.b3:2:7: into not declared by package int"},
		{"str_into", "import \"str\"\nprint(str.into(1))",
			"main.b3:2:7: into not declared by package str"},
		{"list_into", "import \"list\"\nprint(list.into(range(3)))",
			"main.b3:2:7: into not declared by package list"},
		// The package has no position: it is not found before any of its names is.
		{"bool_into", "import \"bool\"\nprint(bool.into(1))",
			`couldn't find module for package "bool"`},
		{"regex", `print(regex("a"))`,
			`main.b3:1:7: Symbol "regex" not found.`},
		{"buf_new", "import \"buf\"\nprint(buf.new(\"a\"))",
			"main.b3:2:7: new not declared by package buf"},
		{"accum_new", "import \"accum\"\nprint(accum.new())",
			"main.b3:2:7: new not declared by package accum"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := compile(tc.src)
			require.EqualError(t, err, tc.want)
		})
	}
}
