package filepath_test

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/dcaiafa/bag3l/internal/btesting"
)

// mkdir of a path that exists fails with an error.IO, and not with an error.NotFound,
// which is the one of a path that does not exist.
func TestMkdirOfAnExistingPathIsIO(t *testing.T) {
	dir := t.TempDir()
	btesting.RunO(t, fmt.Sprintf(`
		try {
			filepath.mkdir(%q)
		} catch e of error.NotFound {
			print("not found")
		} catch e of error.IO {
			print(e.message)
		}
	`, dir), fmt.Sprintf("mkdir %s: file exists", dir))
}

func TestRenameOfAMissingPathIsNotFound(t *testing.T) {
	dir := t.TempDir()
	from := filepath.Join(dir, "missing")
	to := filepath.Join(dir, "other")
	btesting.RunO(t, fmt.Sprintf(`
		try {
			filepath.rename(%q, %q)
		} catch e of error.NotFound {
			print(e.message)
		}
	`, from, to), fmt.Sprintf("rename %s %s: no such file or directory", from, to))
}

// A pattern with a path separator is a mistake of the caller, and not a failure of the
// file system: mkdir_temp does not raise an error.IO for it, but a fault, which no
// clause catches.
func TestMkdirTempPatternWithASeparatorIsNotIO(t *testing.T) {
	btesting.RunFault(t, fmt.Sprintf(`
		try {
			filepath.mkdir_temp("a/b", %q)
		} catch e of error.IO {
			print("io")
		} catch e {
			print(e.message)
		}
	`, t.TempDir()), "mkdirtemp a/b: pattern contains path separator")
}

// The pattern is the first argument and the path the second, as the spec declares.
func TestMatchTakesThePatternFirst(t *testing.T) {
	btesting.RunO(t, `
		print(filepath.matches("*.txt", "a.txt"))
		print(filepath.matches("a.txt", "*.txt"))
		print(filepath.matches("**/*.txt", "a/b/c.txt"))
	`, "true\nfalse\ntrue")
}

func TestMatchOfABadPatternIsAFault(t *testing.T) {
	btesting.RunFault(t, `
		try {
			filepath.matches("[a", "b")
		} catch e {
			print(e.message)
		}
	`, "syntax error in pattern")
}

func TestLSOfABadPatternIsAFault(t *testing.T) {
	btesting.RunFault(t, `
		try {
			filepath.ls("d/[")
		} catch e {
			print(e.message)
		}
	`, "syntax error in pattern")
}

// A directory that the walk of a pattern with ** cannot read is a failure of the file
// system: ls raises an error.IO, after the entries that it did find.
func TestLSOfAnUnreadableDirectoryIsIO(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("permission bits do not make a directory unreadable on Windows")
	}
	if os.Geteuid() == 0 {
		t.Skip("root can read any directory")
	}

	dir := t.TempDir()
	err := os.MkdirAll(filepath.Join(dir, "ok"), 0o755)
	if err != nil {
		t.Fatal(err)
	}
	err = os.MkdirAll(filepath.Join(dir, "locked"), 0o755)
	if err != nil {
		t.Fatal(err)
	}
	err = os.WriteFile(filepath.Join(dir, "ok", "a.txt"), nil, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	locked := filepath.Join(dir, "locked")
	err = os.Chmod(locked, 0o000)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = os.Chmod(locked, 0o755)
	})

	btesting.RunO(t, fmt.Sprintf(`
		try {
			for p in filepath.ls(filepath.join(%q, "**", "*.txt")) {
			}
			print("done")
		} catch e of error.IO {
			print(e.message)
		}
	`, dir), fmt.Sprintf("open %s: permission denied", locked))
}

// A pattern under a path that is a file has nothing to match, like one under a
// directory that does not exist: it yields nothing and is not an error.
func TestLSUnderAFileYieldsNothing(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "a.txt")
	err := os.WriteFile(file, nil, 0o644)
	if err != nil {
		t.Fatal(err)
	}

	btesting.RunO(t, fmt.Sprintf(`
		for p in filepath.ls(filepath.join(%q, "*")) {
			print(p)
		}
		for p in filepath.ls(filepath.join(%q, "**", "*.txt")) {
			print(p)
		}
		for p in filepath.ls(filepath.join(%q, "*", "b.txt")) {
			print(p)
		}
		print("done")
	`, file, file, dir), "done")
}
