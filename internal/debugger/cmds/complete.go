package cmds

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/dcaiafa/bag3l/internal/debugger/client"
	"github.com/dcaiafa/bag3l/internal/debugger/cmdlang"
	"github.com/dcaiafa/bag3l/internal/debugger/dapwire"
	"github.com/dcaiafa/bag3l/internal/debugger/filematch"
	"github.com/google/go-dap"
)

// DefaultCompleteTimeout is how long a lookup of a Completer waits for what it asks the
// debuggee: a prompt is held up for that long at most.
const DefaultCompleteTimeout = time.Second

// Completer completes the arguments of the commands that only the session can, which is
// what spec 15 says Tab does beyond the names of the commands: it is the
// cmdlang.ArgCompleter of the front ends (cmdlang.Complete finds the command names, the
// fixed words and the flags itself, and asks the completer for the rest). It answers for
// three kinds of argument:
//
//   - cmdlang.ArgExpr: what the completions request offers in the selected frame: the
//     names it can use, the symbols of a package after "pkg.", and the members of a value
//     after "path." (spec 13.3). It needs a stop whose frames have been fetched, as the
//     commands that evaluate do: while the program runs, there is nothing to offer.
//   - cmdlang.ArgLocation: the files of the program, as "FILE:", which is the part of
//     FILE:LINE that comes before the line, and its functions (bag3l/functions): "f" for the
//     main package, and "pkg.f" for the others. Nothing is offered for the forms that are
//     no file and no function ("N", "+N", "-N", "*ADDR"), nor after the colon of a file,
//     where the line is typed. These work in every state of the program.
//   - cmdlang.ArgFile: the files and the directories of the debugger's own file system
//     (the argument of source), as the shell offers them: a directory ends with the path
//     separator, and a name that starts with a dot is offered only if what was typed does.
//
// A file or a function is offered by the shortest spelling of its name that starts with
// what was typed, the spellings being the suffixes of its path (of the package for a
// function) that are made of whole components, as the debuggee takes them (spec 9.1, 9.2).
// Of the spellings of a file, one that no other file has is preferred, so that what is
// offered names one file. The files and functions that the compiler made up ("$init",
// "$anon") are not offered, nor are the functions that cannot be named from outside their
// own function.
//
// A completer never holds the prompt for long: each call has a deadline (the timeout of
// NewCompleter), and any failure of what it asks, of the debuggee, of the connection or of
// the state of the program, is no candidates. The candidates are the debuggee's text, which
// the front end must make fit to be shown before it shows it. A Completer is safe for
// concurrent use.
type Completer struct {
	e       *Executor
	timeout time.Duration
}

// NewCompleter returns the completer for the session of the executor. timeout is the
// deadline of each lookup: zero or less is DefaultCompleteTimeout.
func NewCompleter(e *Executor, timeout time.Duration) *Completer {
	if timeout <= 0 {
		timeout = DefaultCompleteTimeout
	}
	return &Completer{e: e, timeout: timeout}
}

// CompleteArg returns the candidates for the argument of req, as cmdlang.ArgCompleter
// says: each is a word that starts with req.Prefix, and replaces it. It returns nil for
// the kinds of argument that it does not complete.
func (c *Completer) CompleteArg(req cmdlang.ArgRequest) []string {
	ctx, cancel := context.WithTimeout(context.Background(), c.timeout)
	defer cancel()

	// The lookup runs on a goroutine of its own, and is given up at the deadline: a request
	// to the debuggee can be stuck where the context does not reach (a write to a
	// connection whose peer does not read), and so can the file system (a network mount
	// that does not answer). What the lookup does after that is not used.
	found := make(chan []string, 1)
	go func() {
		switch req.Kind {
		case cmdlang.ArgExpr:
			found <- c.expressions(ctx, req)
		case cmdlang.ArgLocation:
			found <- c.locations(ctx, req.Prefix)
		case cmdlang.ArgFile:
			found <- listFiles(req.Prefix)
		default:
			found <- nil
		}
	}()

	var list []string
	select {
	case list = <-found:
	case <-ctx.Done():
		return nil
	}
	// The contract of a request: a candidate continues the prefix.
	return slices.DeleteFunc(list, func(s string) bool { return !strings.HasPrefix(s, req.Prefix) })
}

// expressions asks the debuggee, in the selected frame, for what the text of an expression
// can be completed with.
func (c *Completer) expressions(ctx context.Context, req cmdlang.ArgRequest) []string {
	frame, err := c.e.evalFrame()
	if err != nil {
		return nil
	}
	args := dap.CompletionsArguments{
		FrameId: frame,
		Text:    req.Text,
		Line:    1,
		Column:  utf16Len(req.Text) + 1, // The cursor is at the end, and the client counts from 1.
	}
	var items []dap.CompletionItem
	err = c.e.sess.Query(ctx, func(ctx context.Context, conn *client.Conn) error {
		var err error
		items, err = conn.Completions(ctx, args)
		return err
	})
	if err != nil {
		return nil
	}
	names := make([]string, len(items))
	for i, item := range items {
		names[i] = item.Label
	}
	return names
}

// utf16Len returns the number of UTF-16 code units of s, the unit of the columns that the
// session asks the debuggee for (a byte that is not valid UTF-8 is one unit).
func utf16Len(s string) int {
	n := 0
	for _, r := range s {
		n += utf16.RuneLen(r)
	}
	return n
}

// locations returns the files and the functions that a location that starts with prefix
// can be.
func (c *Completer) locations(ctx context.Context, prefix string) []string {
	if prefix != "" {
		switch {
		case strings.ContainsAny(prefix[:1], "*+-"), strings.Contains(prefix, ":"), isDecimal(prefix):
			return nil // An address, a line, or the line of a file, which are not completed.
		}
	}
	return append(c.sourceFiles(prefix), c.functions(ctx, prefix)...)
}

func isDecimal(s string) bool {
	return strings.Trim(s, "0123456789") == ""
}

// sourceFiles returns the files of the program that prefix can start the name of, each
// followed by the colon that makes it a file location.
func (c *Completer) sourceFiles(prefix string) []string {
	var paths []string
	for _, src := range c.e.sess.Sources() {
		if src.Path != "" {
			paths = append(paths, src.Path)
		}
	}
	files := filematch.NewSet(paths)

	var found []string
	for _, p := range paths {
		spelling := ""
		for _, s := range pathSuffixes(p) {
			if !strings.HasPrefix(s, prefix) {
				continue
			}
			if spelling == "" {
				spelling = s // The shortest that continues what was typed...
			}
			if len(files.Match(s)) == 1 {
				spelling = s // ...and the shortest that is one file, if there is one.
				break
			}
		}
		if spelling != "" {
			found = append(found, spelling+":")
		}
	}
	return found
}

// functions returns the names of the functions of the program that prefix can start,
// as a location writes them (spec 9.2).
func (c *Completer) functions(ctx context.Context, prefix string) []string {
	all, err := c.e.sess.Conn().Functions(ctx, "")
	if err != nil || len(all) == 0 {
		return nil
	}
	mainPackage := all[len(all)-1].Package // The list is by package, and ends with the main one.

	var found []string
	for _, f := range all {
		inMain := f.Package == mainPackage
		if !isNameable(f, inMain) {
			continue
		}
		if inMain {
			found = append(found, f.Name)
			continue
		}
		for _, pkg := range pathSuffixes(f.Package) {
			spelling := pkg + "." + f.Name
			if strings.HasPrefix(spelling, prefix) {
				found = append(found, spelling)
				break
			}
		}
	}
	return found
}

// isNameable reports whether a function can be named in a location: it has a name that is
// written, and is declared at the top level of its package, or in the main package inside
// another function (the functions of a script without func main are closures of the main
// that the compiler makes, and the debuggee finds a function there by its declared name).
func isNameable(f dapwire.FunctionInfo, inMain bool) bool {
	if f.Name == "" || f.Name[0] == '$' {
		return false
	}
	switch f.Kind {
	case "func":
		return true
	case "closure":
		return inMain
	}
	return false
}

// pathSuffixes returns the suffixes of a path that are made of whole components, the
// shortest first and the path itself last: "a/b/c.b3" is "c.b3", "b/c.b3" and "a/b/c.b3".
// Either separator divides components, as the debuggee's matching of paths has it.
func pathSuffixes(p string) []string {
	var suffixes []string
	for i := len(p) - 1; i > 0; i-- {
		if p[i-1] == '/' || p[i-1] == '\\' {
			suffixes = append(suffixes, p[i:])
		}
	}
	if p != "" {
		suffixes = append(suffixes, p)
	}
	return suffixes
}

// listFiles lists what prefix can start: the entries of the directory that it names whose
// names start with the rest, where a directory ends with the path separator.
func listFiles(prefix string) []string {
	dir, base := filepath.Split(prefix)
	listed := dir
	if listed == "" {
		listed = "."
	}
	entries, err := os.ReadDir(listed)
	if err != nil {
		return nil
	}

	var found []string
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasPrefix(name, base) || (strings.HasPrefix(name, ".") && !strings.HasPrefix(base, ".")) {
			continue
		}
		if entry.IsDir() {
			name += string(filepath.Separator)
		}
		found = append(found, dir+name)
	}
	return found
}
