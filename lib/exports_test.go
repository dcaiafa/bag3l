package lib_test

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/dcaiafa/bag3l/internal/export"
	"github.com/dcaiafa/bag3l/lib"
	"github.com/stretchr/testify/require"
)

// update rewrites the golden file under testdata instead of comparing with it.
// After a deliberate change to the names that the library exports:
//
//	go test ./lib -run 'TestExportsGolden' -update
//
// and review the diff of testdata/exports.golden before committing it.
var update = flag.Bool("update", false, "rewrite the golden file in testdata instead of comparing")

// exportRecorder is a lib.BuiltinRegistry that writes down what it is given
// instead of registering it.
type exportRecorder struct {
	// Lines has a line "<package> <name> <func|value>" for each export, in
	// the order that lib.RegisterAll registers them.
	Lines []string
}

func (r *exportRecorder) RegisterBuiltins(pkgName string, exports export.Exports) {
	for _, e := range exports {
		var kind string
		switch e.T {
		case export.Func:
			kind = "func"
		case export.Value:
			kind = "value"
		default:
			panic(fmt.Sprintf("%s %s has the unknown export type %d", pkgName, e.N, e.T))
		}
		r.Lines = append(r.Lines, pkgName+" "+e.N+" "+kind)
	}
}

// TestExportsGolden freezes the export surface of the library: the name and
// the kind (func or value) of every export of every builtin package that
// lib.RegisterAll registers, one sorted line per export, in
// testdata/exports.golden. A builtin that is dropped or renamed, say by a
// change that moves it to another implementation, fails the test.
func TestExportsGolden(t *testing.T) {
	registry := &exportRecorder{}
	lib.RegisterAll(registry)
	slices.Sort(registry.Lines)
	got := strings.Join(registry.Lines, "\n") + "\n"

	path := filepath.Join("testdata", "exports.golden")
	if *update {
		require.NoError(t, os.MkdirAll("testdata", 0o755))
		require.NoError(t, os.WriteFile(path, []byte(got), 0o644))
		return
	}

	want, err := os.ReadFile(path)
	require.NoError(t, err, "no golden file: run the test with -update to create it")
	if string(want) == got {
		return
	}

	diff := lineDiff(strings.Split(strings.TrimSuffix(string(want), "\n"), "\n"), registry.Lines)
	if diff == "" {
		diff = "(the same lines, but not sorted or not one per line)"
	}
	t.Errorf("the exports of the library are not those of %s\n"+
		"(- in the golden file only: a builtin was dropped or renamed; + exported only: one was added or renamed):\n"+
		"%s\n"+
		"if the change is intended, run the test with -update", path, diff)
}

// lineDiff returns the lines that are in want and not in got, each after "- ",
// and then the lines that are in got and not in want, each after "+ ", sorted
// and one per line. A line that is repeated counts once for each repetition.
// The result is empty if want and got have the same lines, in any order.
func lineDiff(want, got []string) string {
	counts := make(map[string]int)
	for _, line := range want {
		counts[line]++
	}
	for _, line := range got {
		counts[line]--
	}

	var minus, plus []string
	for line, n := range counts {
		for ; n > 0; n-- {
			minus = append(minus, "- "+line)
		}
		for ; n < 0; n++ {
			plus = append(plus, "+ "+line)
		}
	}
	slices.Sort(minus)
	slices.Sort(plus)
	return strings.Join(append(minus, plus...), "\n")
}
