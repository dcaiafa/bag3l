package debugger_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// This is the end-to-end harness of the debugger: it builds the bag3l command, and runs
// each case of testdata through it, as "bag3l --debug --no-tui --init script program", and
// compares what the command writes with the golden transcript of the case. README.md says
// how to add a case.

var update = flag.Bool("update", false, "rewrite the golden transcripts")

// caseTimeout is a safety net that turns a hang into a failure. Nothing relies on it.
const caseTimeout = 60 * time.Second

// bag3lBin is the bag3l command, built once for the tests of this package.
var bag3lBin string

func TestMain(m *testing.M) {
	os.Exit(runTests(m))
}

func runTests(m *testing.M) int {
	dir, err := os.MkdirTemp("", "bag3l-e2e-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer os.RemoveAll(dir)

	bag3lBin = filepath.Join(dir, "bag3l")
	out, err := exec.Command("go", "build", "-o", bag3lBin, "github.com/dcaiafa/bag3l/cmd/bag3l").CombinedOutput()
	if err != nil {
		fmt.Fprintf(os.Stderr, "building the bag3l command: %v\n%s", err, out)
		return 1
	}

	// A transcript must not depend on whoever runs the tests: the debugger reads a configuration file and
	// writes a history file of the user, and the processes that the tests start have places of their own
	// for both.
	for name, sub := range map[string]string{"XDG_CONFIG_HOME": "config", "XDG_STATE_HOME": "state"} {
		err = os.Setenv(name, filepath.Join(dir, sub))
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
	}
	return m.Run()
}

// shortTempDir makes a directory with a short path, which a debuggee can make its socket
// in: the runtime directory of a debugger, or the directory of an attach.
func shortTempDir(t *testing.T) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("launch mode needs Unix sockets and process groups")
	}
	dir, err := os.MkdirTemp("/tmp", "b3e-")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return dir
}

// header is what the first comments of the script of a case say about how to run it: the
// lines that start with "#!", each one "#! key: value".
type header struct {
	// program is the program to debug, and its arguments, which are separated by blanks.
	// Without it the program is the only .b3 file of the case.
	program []string

	// args are arguments for the debugger, one for each "arg" line, as they are written:
	// "#! arg: --json", "#! arg: --exec=break 5; continue".
	args []string

	// status is the exit status that the command must have: 0 if there is no "status" line.
	status int
}

func parseHeader(script string) (header, error) {
	var h header
	for _, line := range strings.Split(script, "\n") {
		rest, ok := strings.CutPrefix(line, "#!")
		if !ok {
			continue
		}
		key, value, ok := strings.Cut(rest, ":")
		if !ok {
			return h, fmt.Errorf("%q: a line of the header is #! key: value", line)
		}
		key, value = strings.TrimSpace(key), strings.TrimSpace(value)
		switch key {
		case "program":
			h.program = strings.Fields(value)
		case "arg":
			h.args = append(h.args, value)
		case "status":
			status, err := strconv.Atoi(value)
			if err != nil {
				return h, fmt.Errorf("%q: %w", line, err)
			}
			h.status = status
		default:
			return h, fmt.Errorf("%q: the keys of the header are program, arg and status", line)
		}
	}
	return h, nil
}

// testCase is a directory of testdata.
type testCase struct {
	name string
	dir  string // Absolute.
	header
}

// scriptFile is the commands of a case, which the debugger runs with --init, and
// goldenFile what it must write.
const (
	scriptFile = "script.cmds"
	goldenFile = "transcript.golden"
)

func loadCase(t *testing.T, name string) testCase {
	t.Helper()
	dir, err := filepath.Abs(filepath.Join("testdata", name))
	require.NoError(t, err)
	script, err := os.ReadFile(filepath.Join(dir, scriptFile))
	require.NoError(t, err, "a case has a %s", scriptFile)
	h, err := parseHeader(string(script))
	require.NoError(t, err)
	if len(h.program) == 0 {
		programs, err := filepath.Glob(filepath.Join(dir, "*.b3"))
		require.NoError(t, err)
		require.Len(t, programs, 1, "a case with more than one .b3 file needs a #! program: line")
		h.program = []string{filepath.Base(programs[0])}
	}
	return testCase{name: name, dir: dir, header: h}
}

// run is what a run of the debugger wrote and ended with.
type run struct {
	stdout, stderr string
	status         int
}

// command is the command line of the debugger for the case: the program is debugged in the
// directory of the case, so that the paths in the transcript are the ones of the case, and
// the commands are those of the script, which --init runs.
func (c testCase) command() []string {
	return slices.Concat([]string{"--debug", "--no-tui", "--init", scriptFile}, c.args, c.program)
}

// runCommand runs bag3l in dir, with runtimeDir for the private directories of the
// debugger, and no input: the end of the input is where a script leaves the debugger. It
// requires that no private directory is left.
func runCommand(t *testing.T, dir, runtimeDir string, args ...string) run {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), caseTimeout)
	defer cancel()

	var stdout, stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, bag3lBin, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "XDG_RUNTIME_DIR="+runtimeDir)
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	cmd.WaitDelay = 5 * time.Second
	err := cmd.Run()
	status := 0
	var exit *exec.ExitError
	switch {
	case err == nil:
	case errors.As(err, &exit):
		status = exit.ExitCode()
	default:
		t.Fatalf("running bag3l %v: %v", args, err)
	}
	require.NoError(t, ctx.Err(), "bag3l %v did not end within %v\nstdout: %s\nstderr: %s", args, caseTimeout, &stdout, &stderr)

	entries, err := os.ReadDir(runtimeDir)
	require.NoError(t, err)
	require.Empty(t, entries, "the debugger did not remove its private directory")
	return run{stdout: stdout.String(), stderr: stderr.String(), status: status}
}

// The JSON of a transcript has what a transcript must not depend on: the ids of frames,
// which are numbers that the debuggee hands out; the addresses of instructions, which
// have the number of the packages of the standard library in them; and the start of the
// first coroutine, which the debugger sees only if it is attached before the program
// begins (spec 13, T3.2).
var (
	frameIDs      = regexp.MustCompile(`("index":\d+,"id":)\d+`)
	addresses     = regexp.MustCompile(`"address":"0x[0-9a-f]{16}"`)
	mainStartLine = `{"type":"coroutine","event":"started","id":1}`
)

// versions is the version of the debuggee, which status shows, and which has the commit of
// the build.
var versions = regexp.MustCompile(`(Debuggee: bag3l |"vmVersion":")[^,"]*`)

// normalize makes the text of a run the same on every run: the directories of the case and
// of the private directories are named, the version of the debuggee is masked, and in JSON
// what else varies is.
func normalize(t *testing.T, c testCase, runtimeDir, text string) string {
	t.Helper()
	dirs := []string{c.dir}
	resolved, err := filepath.EvalSymlinks(c.dir)
	if err == nil && resolved != c.dir {
		dirs = append(dirs, resolved)
	}
	for _, dir := range dirs {
		text = strings.ReplaceAll(text, dir, "<dir>")
	}
	if runtimeDir != "" {
		text = strings.ReplaceAll(text, runtimeDir, "<tmp>")
	}
	text = versions.ReplaceAllString(text, "${1}<version>")
	if !slices.Contains(c.args, "--json") {
		return text
	}
	var kept []string
	for line := range strings.Lines(text) {
		if strings.TrimSuffix(line, "\n") == mainStartLine {
			continue
		}
		line = frameIDs.ReplaceAllString(line, "${1}<id>")
		line = addresses.ReplaceAllString(line, `"address":"<address>"`)
		kept = append(kept, line)
	}
	return strings.Join(kept, "")
}

// transcript is the text that a run is compared with: what it wrote on its standard
// output, and then, if it wrote any, on its standard error.
func transcript(r run) string {
	if r.stderr == "" {
		return r.stdout
	}
	return r.stdout + "\n=== stderr ===\n" + r.stderr
}

// requireGolden requires text to be the content of the golden file, or writes it there
// with -update.
func requireGolden(t *testing.T, path, text string) {
	t.Helper()
	if *update {
		require.NoError(t, os.WriteFile(path, []byte(text), 0o644))
		return
	}
	want, err := os.ReadFile(path)
	require.NoError(t, err, "run the test with -update to make the golden file")
	require.Equal(t, string(want), text)
}

// requireJSONLines requires every line of text to be a JSON object with a type that spec
// 17.1 has, and no member name twice: the grammar allows it, and a reader takes one of the two.
func requireJSONLines(t *testing.T, text string) {
	t.Helper()
	known := []string{"result", "stopped", "exited", "error", "output", "coroutine", "watchpoint", "disconnected", "notice"}
	for line := range strings.Lines(text) {
		var object map[string]any
		err := json.Unmarshal([]byte(line), &object)
		require.NoError(t, err, "not a JSON object: %q", line)
		typ, _ := object["type"].(string)
		require.Contains(t, known, typ, "a type that spec 17.1 does not have, in %q", line)

		dec := json.NewDecoder(strings.NewReader(line))
		_, err = dec.Token() // The {.
		require.NoError(t, err)
		seen := map[string]bool{}
		for dec.More() {
			name, err := dec.Token()
			require.NoError(t, err)
			require.False(t, seen[name.(string)], "the member %q is twice in %q", name, line)
			seen[name.(string)] = true
			var value json.RawMessage
			require.NoError(t, dec.Decode(&value))
		}
	}
}

// Every directory of testdata is a case: the program, the script, and the transcript that
// the debugger must write when it runs the script on the program.
func TestTranscripts(t *testing.T) {
	entries, err := os.ReadDir("testdata")
	require.NoError(t, err)
	cases := 0
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		cases++
		t.Run(entry.Name(), func(t *testing.T) {
			t.Parallel()
			c := loadCase(t, entry.Name())
			runtimeDir := shortTempDir(t)
			r := runCommand(t, c.dir, runtimeDir, c.command()...)

			got := normalize(t, c, runtimeDir, transcript(r))
			if slices.Contains(c.args, "--json") {
				requireJSONLines(t, r.stdout)
			}
			requireGolden(t, filepath.Join(c.dir, goldenFile), got)
			require.Equal(t, c.status, r.status, "the exit status; the debugger wrote:\n%s", got)
		})
	}
	require.NotZero(t, cases, "testdata has no case")
}
