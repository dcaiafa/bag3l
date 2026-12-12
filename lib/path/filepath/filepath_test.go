package filepath_test

import (
	"fmt"
	"path/filepath"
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
		print(filepath.match("*.txt", "a.txt"))
		print(filepath.match("a.txt", "*.txt"))
		print(filepath.match("**/*.txt", "a/b/c.txt"))
	`, "true\nfalse\ntrue")
}

func TestMatchOfABadPatternIsAFault(t *testing.T) {
	btesting.RunFault(t, `
		try {
			filepath.match("[a", "b")
		} catch e {
			print(e.message)
		}
	`, "syntax error in pattern")
}
