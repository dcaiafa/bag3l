package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

// The tests of stubtest call its committed stubtest.stubgen.go, so they pass
// whatever the generator does today. This test runs the generator, as the
// command does (parse, Check and Emit passes, gofmt), on stubtest.stubgen and
// requires the result to be the committed file: a change to the generator that
// alters its output, or a stubtest.stubgen edited without regenerating, fails
// here.
func TestStubtestGeneratedFileIsUpToDate(t *testing.T) {
	src, err := os.ReadFile("../stubtest/stubtest.stubgen")
	require.NoError(t, err)

	// run writes the generated file next to its input. Give it a copy, so that
	// the committed file is not touched.
	defFile := filepath.Join(t.TempDir(), "stubtest.stubgen")
	err = os.WriteFile(defFile, src, 0o644)
	require.NoError(t, err)

	err = run(defFile)
	require.NoError(t, err)

	got, err := os.ReadFile(defFile + ".go")
	require.NoError(t, err)
	want, err := os.ReadFile("../stubtest/stubtest.stubgen.go")
	require.NoError(t, err)

	require.Equal(t, string(want), string(got),
		"internal/stub/stubtest/stubtest.stubgen.go is not what the generator "+
			"produces from stubtest.stubgen. If the change to the generator is "+
			"intended, run `go generate ./internal/stub/stubtest/` and commit the "+
			"result.")
}
