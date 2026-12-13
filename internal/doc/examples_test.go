package doc_test

import (
	"fmt"
	"runtime"
	"strings"
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
	"github.com/dcaiafa/bag3l/internal/doc"
	"github.com/dcaiafa/bag3l/internal/doc/model"
	"github.com/stretchr/testify/require"
)

// The b3 examples of the documentation are programs (section 8.3 of
// specs/docs.md): TestDocExamples compiles each one, and runs the ones that have
// an output block. The fixture testdata/examples is a repository with examples
// that pass and examples that fail, to show that the failing ones fail, and that
// the failure leads to the example.

// exampleTB is the testing.TB that an example runs against. It starts the message
// of a failure with the place of the example, as a diagnostic of docgen does, so
// that the author finds the example: the positions that btesting reports are
// those of the program (main.b3), which are not in any file. Fatalf is the only
// method that btesting.RunO and btesting.CompileSource report a failure with.
type exampleTB struct {
	testing.TB
	Pos model.Source
}

func (e exampleTB) Fatalf(format string, args ...any) {
	e.Helper()
	e.TB.Fatalf("%s:%d: %s", e.Pos.File, e.Pos.Line, fmt.Sprintf(format, args...))
}

// checkExample compiles the program of ex and, when ex has an expected output,
// runs it and compares what it prints with that output, both trimmed as
// btesting.RunO does. A program that does not compile, one that fails when it
// runs, and a different output fail tb, with the place of ex in the message.
func checkExample(tb testing.TB, ex doc.Example) {
	tb.Helper()
	tb = exampleTB{TB: tb, Pos: ex.Pos}
	if ex.Output == nil {
		btesting.CompileSource(tb, ex.Code)
		return
	}
	btesting.RunO(tb, ex.Code, *ex.Output)
}

// buildExamples builds the documentation of the repository whose root directory
// is root, which must have no error, and returns its examples.
func buildExamples(t *testing.T, root string) []doc.Example {
	t.Helper()
	d, diags := doc.Build(root)
	errs := buildDiagStrings(buildErrorsOf(diags))
	require.Emptyf(t, errs, "the documentation has errors:\n%s", strings.Join(errs, "\n"))
	return doc.Examples(d)
}

// TestDocExamples runs the examples of the documentation of this repository. Each
// is a subtest named after what it belongs to and its index among the examples of
// that, so that `go test -run TestDocExamples/str.replace/1` runs one.
func TestDocExamples(t *testing.T) {
	seen := make(map[string]int)
	for _, ex := range buildExamples(t, "../..") {
		name := fmt.Sprintf("%s/%d", ex.Where, seen[ex.Where])
		seen[ex.Where]++
		t.Run(name, func(t *testing.T) {
			checkExample(t, ex)
		})
	}
}

// recordingTB is a testing.TB that records a Fatalf instead of failing the test,
// and ends the goroutine it was called on, as the real one does. It is the one of
// internal/btesting/compile_test.go.
type recordingTB struct {
	testing.TB
	failed  bool
	message string
}

func (r *recordingTB) Helper() {}

func (r *recordingTB) Fatalf(format string, args ...any) {
	r.failed = true
	r.message = fmt.Sprintf(format, args...)
	runtime.Goexit()
}

// Failed reports whether a failure was recorded.
func (r *recordingTB) Failed() bool {
	return r.failed
}

// Message returns the message of the failure that was recorded.
func (r *recordingTB) Message() string {
	return r.message
}

// recordExample checks ex against a recordingTB, and returns it. The check runs
// in a goroutine of its own, since a failure ends it.
func recordExample(ex doc.Example) *recordingTB {
	rec := &recordingTB{}
	done := make(chan struct{})
	go func() {
		defer close(done)
		checkExample(rec, ex)
	}()
	<-done
	return rec
}

// fixtureExamples returns the examples of the fixture testdata/examples by what
// they belong to: each function of its package has one.
func fixtureExamples(t *testing.T) map[string]doc.Example {
	t.Helper()
	examples := make(map[string]doc.Example)
	for _, ex := range buildExamples(t, "testdata/examples") {
		examples[ex.Where] = ex
	}
	return examples
}

// TestDocExamplesOnFixture shows that an example with the right output, and one
// that is only compiled, pass, and that a wrong output and a program that does
// not compile fail, whether or not the example has an output block. The failures
// say what is wrong: the outputs, and the compile error.
func TestDocExamplesOnFixture(t *testing.T) {
	examples := fixtureExamples(t)

	for _, tc := range []struct {
		where string
		says  []string // What the failure says; none if the example passes.
	}{
		{where: "demo.passes"},
		// Its program fails when it runs, so it passes because it is not run.
		{where: "demo.compile_only"},
		{where: "demo.wrong_output", says: []string{"hello", "goodbye"}},
		{where: "demo.no_compile", says: []string{"nosuch_run"}},
		{where: "demo.no_compile_only", says: []string{"nosuch_compile"}},
	} {
		t.Run(tc.where, func(t *testing.T) {
			require.Contains(t, examples, tc.where)
			rec := recordExample(examples[tc.where])

			if len(tc.says) == 0 {
				require.False(t, rec.Failed(), rec.Message())
				return
			}
			require.True(t, rec.Failed())
			for _, says := range tc.says {
				require.Contains(t, rec.Message(), says)
			}
		})
	}
}

// TestDocExamplesFailureNamesTheExample requires that a failure leads the author
// to the example: it names the file, relative to the root of the repository, and
// the line of the opening fence of the code block, for a wrong output and for a
// program that does not compile.
func TestDocExamplesFailureNamesTheExample(t *testing.T) {
	examples := fixtureExamples(t)

	for _, tc := range []struct{ where, pos string }{
		{"demo.wrong_output", "lib/demo/demo.stubgen:23"},
		{"demo.no_compile", "lib/demo/demo.stubgen:33"},
		{"demo.no_compile_only", "lib/demo/demo.stubgen:43"},
	} {
		t.Run(tc.where, func(t *testing.T) {
			require.Contains(t, examples, tc.where)
			rec := recordExample(examples[tc.where])

			require.True(t, rec.Failed())
			require.Contains(t, rec.Message(), tc.pos+": ")
		})
	}
}
