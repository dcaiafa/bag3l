package main_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dcaiafa/bag3l/internal/doc"
	"github.com/dcaiafa/bag3l/internal/doc/docdata"
	"github.com/dcaiafa/bag3l/internal/doc/model"
	"github.com/stretchr/testify/require"
)

// These tests run the docgen command as a subprocess, on the fixtures of
// internal/doc: ok is a repository with warnings and no error, and errors one
// with errors.
const (
	okRepo     = "../testdata/build/ok"
	errorsRepo = "../testdata/build/errors"
)

// docgenBin is the docgen command, which TestMain builds.
var docgenBin string

func TestMain(m *testing.M) {
	os.Exit(runTests(m))
}

func runTests(m *testing.M) int {
	dir, err := os.MkdirTemp("", "docgen-test-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer os.RemoveAll(dir)

	docgenBin = filepath.Join(dir, "docgen")
	out, err := exec.Command("go", "build", "-o", docgenBin, ".").CombinedOutput()
	if err != nil {
		fmt.Fprintf(os.Stderr, "building the docgen command: %v\n%s", err, out)
		return 1
	}
	return m.Run()
}

// runDocgen runs docgen with args in the directory dir (the one of the test, if
// it is empty), and returns what it wrote to its standard output and its standard
// error, and its exit status.
func runDocgen(t *testing.T, dir string, args ...string) (stdout, stderr string, status int) {
	t.Helper()
	cmd := exec.Command(docgenBin, args...)
	cmd.Dir = dir
	var out, errOut bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errOut
	err := cmd.Run()
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		status = exitErr.ExitCode()
	} else {
		require.NoError(t, err)
	}
	return out.String(), errOut.String(), status
}

func TestDocgenWritesJSON(t *testing.T) {
	stdout, stderr, status := runDocgen(t, "", "-root", okRepo)
	require.Equal(t, 0, status)
	require.Empty(t, stderr, "the warnings are printed with -lint only")

	// It is indented with two spaces, ends with a newline, and is a Docs.
	require.True(t, strings.HasPrefix(stdout, "{\n  \"schema\": 1,\n"), stdout)
	require.True(t, strings.HasSuffix(stdout, "}\n"))
	dec := json.NewDecoder(strings.NewReader(stdout))
	dec.DisallowUnknownFields()
	var got model.Docs
	require.NoError(t, dec.Decode(&got))
	want, _ := doc.Build(okRepo)
	require.Equal(t, model.Schema, got.Schema)
	require.NotEmpty(t, got.Packages)
	require.Len(t, got.Packages, len(want.Packages))
	require.Len(t, got.Entities, len(want.Entities))
	require.Len(t, got.Topics, len(want.Topics))
}

func TestDocgenOutputFile(t *testing.T) {
	want, _, _ := runDocgen(t, "", "-root", okRepo)

	// -o writes the JSON to the file and nothing to standard output. Without
	// -root the repository is the working directory.
	file := filepath.Join(t.TempDir(), "docs.json")
	stdout, stderr, status := runDocgen(t, okRepo, "-o", file)
	require.Equal(t, 0, status)
	require.Empty(t, stdout)
	require.Empty(t, stderr)
	got, err := os.ReadFile(file)
	require.NoError(t, err)
	require.Equal(t, want, string(got))
}

func TestDocgenGzipOutput(t *testing.T) {
	// A name that ends in .gz is the file that the bag3l binary embeds (section
	// 4.1 of specs/doc_cli.md): two runs write the same bytes.
	dir := t.TempDir()
	var files [2][]byte
	for i := range files {
		file := filepath.Join(dir, fmt.Sprintf("docs%d.json.gz", i))
		stdout, stderr, status := runDocgen(t, "", "-root", okRepo, "-o", file)
		require.Equal(t, 0, status)
		require.Empty(t, stdout)
		require.Empty(t, stderr)
		data, err := os.ReadFile(file)
		require.NoError(t, err)
		files[i] = data
	}
	require.Equal(t, files[0], files[1])

	// It is a file that docdata.Decode reads, and it is what docdata.Encode
	// writes for the model of the repository.
	_, err := docdata.Decode(files[0])
	require.NoError(t, err)
	want, _ := doc.Build(okRepo)
	wantGz, err := docdata.Encode(want)
	require.NoError(t, err)
	require.Equal(t, wantGz, files[0])
}

func TestDocgenLintAndCheck(t *testing.T) {
	// -lint prints the warnings, which are not errors: the JSON is written.
	stdout, stderr, status := runDocgen(t, "", "-lint", "-root", okRepo)
	require.Equal(t, 0, status)
	require.NotEmpty(t, stdout)
	require.NotEmpty(t, stderr)
	for _, line := range strings.Split(strings.TrimSpace(stderr), "\n") {
		require.Regexp(t, `^[^:]+:\d+: warning: `, line)
	}

	// -check writes nothing.
	file := filepath.Join(t.TempDir(), "docs.json")
	stdout, stderr, status = runDocgen(t, "", "-check", "-root", okRepo, "-o", file)
	require.Equal(t, 0, status)
	require.Empty(t, stdout)
	require.Empty(t, stderr)
	require.NoFileExists(t, file)
}

func TestDocgenErrors(t *testing.T) {
	dir := t.TempDir()
	created := filepath.Join(dir, "created.json")
	kept := filepath.Join(dir, "kept.json")
	require.NoError(t, os.WriteFile(kept, []byte("keep"), 0o644))

	// An error is exit status 1, with the errors and not the warnings on
	// standard error, and nothing written: the JSON is not on standard output, the
	// file of -o is not created, and one that exists is not changed. A half
	// written or emptied JSON would be taken for a good one.
	for _, args := range [][]string{{}, {"-o", created}, {"-o", kept}} {
		stdout, stderr, status := runDocgen(t, "", append([]string{"-root", errorsRepo}, args...)...)
		require.Equal(t, 1, status, "args %v", args)
		require.Empty(t, stdout, "args %v", args)
		require.Contains(t, stderr, ": error: ")
		require.NotContains(t, stderr, ": warning: ")
	}
	require.NoFileExists(t, created)
	content, err := os.ReadFile(kept)
	require.NoError(t, err)
	require.Equal(t, "keep", string(content))
}

func TestDocgenUsage(t *testing.T) {
	// A command line that is wrong is exit status 2, and writes nothing.
	for _, args := range [][]string{{"-nosuchflag"}, {"-root", okRepo, "extra"}} {
		stdout, stderr, status := runDocgen(t, "", args...)
		require.Equal(t, 2, status, "args %v", args)
		require.Empty(t, stdout)
		require.NotEmpty(t, stderr)
	}
}
