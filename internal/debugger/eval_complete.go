package debugger

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/dcaiafa/bag3l/internal/compiler"
	"github.com/dcaiafa/bag3l/internal/vm"
)

// This file is completion (specs/debugger.md, section 13.3, completions): what the text
// that a user is typing can be completed to, in the scope of a frame of the stopped
// program. Complete is its one method. It answers three questions, by what stands left
// of the word that is being typed:
//
//   - Nothing, or anything that is not a dot: which names the scope has. They come from
//     compiler.EvalNames, which is the resolver of CompileEval, so a name is offered if
//     and as an expression would resolve it (a local that is out of scope at the frame's
//     instruction is not offered, an import of the frame's file is, and a local hides
//     the global of its name).
//   - A dot, and before it the name of an import (`str.`): the symbols that the package
//     exports.
//   - A dot, and before it a path of names (`cfg.net.`): the members of the value of the
//     path. What the path starts with, a name of the scope or a symbol of an import
//     (`conf.limits`), is evaluated, and it is the one thing that completion evaluates: it
//     reads a variable, and has no side effect. The names after it are read from the value
//     here, as keys of a map or fields of an error, and any other value ends the path.
//     Completion runs no code of the program this way, which evaluating the whole path
//     would, for a value of a type that has an index. The members that are offered are the
//     keys of a map that can be written after a dot, and the fields of an error (message
//     and data).

// MaxCompletions is the most completions that Complete returns. A package or a map can
// have more names than a client can use, and it comes from a client's request: the first
// ones, in the order that Complete gives them, are the ones that are returned.
const MaxCompletions = 1000

// maxCompletionPath is the longest path whose members are offered. The path comes from a
// client's request, and is followed for every position that a user completes: no path that
// a person types is as long as this.
const maxCompletionPath = 1024

// CompletionKind says what a completion is, which is how a client presents it.
type CompletionKind int

const (
	// CompletionPseudo is a pseudo-variable of the stop: $ret, $error.
	CompletionPseudo CompletionKind = iota + 1

	// CompletionLocal is a local variable of the frame.
	CompletionLocal

	// CompletionParam is a parameter of the frame's function.
	CompletionParam

	// CompletionCapture is a variable that the frame's function captured.
	CompletionCapture

	// CompletionGlobal is a global variable: one of the frame's package, or one of a
	// package that it imports.
	CompletionGlobal

	// CompletionFunction is a function: one of the frame's package, a builtin, or one
	// that a package exports.
	CompletionFunction

	// CompletionPackage is an import: a package that can be followed by a dot and one of
	// its symbols.
	CompletionPackage

	// CompletionMember is a member of a value: a key of a map, or a field of an error.
	CompletionMember

	// CompletionValue is a symbol of a package that is not a function: a constant.
	CompletionValue
)

func (k CompletionKind) String() string {
	switch k {
	case CompletionPseudo:
		return "pseudo"
	case CompletionLocal:
		return "local"
	case CompletionParam:
		return "param"
	case CompletionCapture:
		return "capture"
	case CompletionGlobal:
		return "global"
	case CompletionFunction:
		return "function"
	case CompletionPackage:
		return "package"
	case CompletionMember:
		return "member"
	case CompletionValue:
		return "value"
	default:
		return fmt.Sprintf("CompletionKind(%d)", int(k))
	}
}

// Completion is one name that the text can be completed with.
type Completion struct {
	// Name is the name: what the word that is being typed becomes. It is an identifier,
	// or a pseudo-variable ($ret).
	Name string

	Kind CompletionKind

	// Detail is a short text that says more about the name: what kind of variable it is,
	// the package an import stands for, or, for a member, the type of its value.
	Detail string
}

// Completions is the answer of Complete.
type Completions struct {
	// Start and Length are the bytes of the text that a completion replaces: the word
	// that has been typed so far, which ends at the cursor. Length is 0 if the cursor is
	// not after a word, and then a completion is inserted.
	Start, Length int

	// Items are the completions, whose names start with the word that has been typed,
	// at most MaxCompletions. The names of the scope are innermost first, and by name
	// within a kind; the symbols of a package and the members of a value are by name. It
	// is empty, and not an error, for a position that has nothing to offer.
	Items []Completion
}

// Complete says what the text can be completed with at cursor, a byte offset in it
// (between 0 and len(text)), in the scope of the frame, where frame 0 is no frame, as it
// is for Evaluate. The word that ends at the cursor is the prefix of every completion,
// matched case sensitively. See the top of this file for what is offered, and where.
//
// It follows the rules of an evaluation, since it can be one: the program has to be
// stopped, and the call fails with an error that satisfies errors.Is(err, ErrNotStopped)
// otherwise; a second evaluation fails while it runs, and it fails with ErrEvalInProgress
// while another one does; Pause and the resumes cancel it; and ctx ends it. The errors are
// those of Evaluate, and a cursor that is not in the text. A path that cannot be
// followed, because it names nothing or what it names has no such member, offers
// nothing: the user has not finished typing, and that is not a failure. The evaluation of
// what a path starts with has the time limit of EvalHover. A path of more than 1024 bytes
// is not followed.
func (e *Engine) Complete(ctx context.Context, frame FrameID, text string, cursor int) (Completions, error) {
	if cursor < 0 || cursor > len(text) {
		return Completions{}, fmt.Errorf("debugger: the cursor %d is not in a text of %d bytes", cursor, len(text))
	}
	site := completionSiteOf(text, cursor)
	result := Completions{Start: site.start, Length: cursor - site.start}

	err := e.inEvalStop(ctx, func(runCtx context.Context) error {
		ref, err := e.evalFrameRef(frame)
		if err != nil {
			return err
		}
		target, err := e.evalTargetInStop(ref)
		if err != nil {
			return err
		}

		switch {
		case site.none:
		case !site.member:
			result.Items, err = completeNames(target.scope(), site.prefix)
		default:
			result.Items, err = e.completeMembers(runCtx, target, site)
		}
		return err
	})
	if err != nil {
		return Completions{}, err
	}
	return result, nil
}

// completionSite is where the cursor is in a text, for the question that Complete
// answers.
type completionSite struct {
	// none says that nothing can be offered: the word is a number.
	none bool

	// start is where the word that is being typed starts, and prefix is that word, up to
	// the cursor.
	start  int
	prefix string

	// member says that a dot is before the word, and path is what is before the dot: the
	// names and dots that make a path. It is empty if what is before the dot is not one
	// (a call, an index, a string, a number), which has no completions.
	member bool
	path   string
}

// completionSiteOf finds where the cursor is in text, which is only a matter of the
// characters before it: the word that it is in, and what leads to it.
func completionSiteOf(text string, cursor int) completionSite {
	start := cursor
	for start > 0 && isWordByte(text[start-1]) {
		start--
	}
	if start > 0 && text[start-1] == '$' {
		start-- // A pseudo-variable.
	}
	site := completionSite{start: start, prefix: text[start:cursor]}
	if site.prefix != "" && site.prefix[0] >= '0' && site.prefix[0] <= '9' {
		site.none = true // A number.
		return site
	}

	// The dot that the word follows, with blanks between if the user left them.
	dot := start
	for dot > 0 && (text[dot-1] == ' ' || text[dot-1] == '\t') {
		dot--
	}
	if dot == 0 || text[dot-1] != '.' {
		return site
	}
	site.member = true
	site.path = pathBefore(text, dot-1)
	if site.path == "" || len(site.path) > maxCompletionPath {
		site.none = true
	}
	return site
}

// pathBefore returns the path that ends at end, which is names with a dot between each
// two (`cfg.net`), or "" if what ends there is not one: a call, an index, a literal. A
// name that starts with a digit is a number, and is not one.
func pathBefore(text string, end int) string {
	k := end
	for {
		s := k
		for s > 0 && isWordByte(text[s-1]) {
			s--
		}
		if s > 0 && text[s-1] == '$' {
			s-- // A pseudo-variable.
		}
		if s == k || (text[s] >= '0' && text[s] <= '9') {
			return ""
		}
		if s > 0 && text[s-1] == '.' {
			k = s - 1
			continue
		}
		return text[s:end]
	}
}

// isWordByte reports whether c can be in a name.
func isWordByte(c byte) bool {
	return c == '_' || 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || '0' <= c && c <= '9'
}

// completeNames returns the names that the scope has and that start with prefix. A name
// that is a keyword cannot be typed, and is not offered.
func completeNames(sc compiler.EvalScope, prefix string) ([]Completion, error) {
	names, err := compiler.EvalNames(sc)
	if err != nil {
		return nil, err
	}
	var items []Completion
	for _, n := range names {
		if !strings.HasPrefix(n.Name, prefix) || keywords[n.Name] {
			continue
		}
		kind, detail := describeName(n)
		items = append(items, Completion{Name: n.Name, Kind: kind, Detail: detail})
		if len(items) == MaxCompletions {
			break
		}
	}
	return items, nil
}

// describeName returns the kind of completion that a name of the scope is, and its
// detail.
func describeName(n compiler.EvalName) (CompletionKind, string) {
	switch n.Kind {
	case compiler.EvalNamePseudo:
		return CompletionPseudo, "pseudo-variable"
	case compiler.EvalNameLocal:
		return CompletionLocal, "local variable"
	case compiler.EvalNameParam:
		return CompletionParam, "parameter"
	case compiler.EvalNameCapture:
		return CompletionCapture, "captured variable"
	case compiler.EvalNameGlobal:
		return CompletionGlobal, "global variable"
	case compiler.EvalNameFunction:
		return CompletionFunction, "function"
	case compiler.EvalNameBuiltin:
		return CompletionFunction, "builtin"
	default: // An import.
		detail := "package"
		if n.Pkg != nil {
			detail += " " + n.Pkg.Name
		}
		return CompletionPackage, detail
	}
}

// completeMembers returns what follows the dot of the site: the symbols of a package,
// if the path is the name of an import, and otherwise the members of the value that the
// path has. It runs in a stop, in the function of inEvalStop.
func (e *Engine) completeMembers(ctx context.Context, target evalTarget, site completionSite) ([]Completion, error) {
	names, err := compiler.EvalNames(target.scope())
	if err != nil {
		return nil, err
	}

	// The path starts with a name of the scope or, after an import, with a symbol of it.
	path := strings.Split(site.path, ".")
	start := 1
	imported := slices.IndexFunc(names, func(n compiler.EvalName) bool {
		return n.Name == path[0] && n.Pkg != nil
	})
	if imported >= 0 {
		if len(path) == 1 {
			return packageMembers(names[imported].Pkg, site.prefix), nil
		}
		start = 2
	}

	head := strings.Join(path[:start], ".")
	value, _, err := e.evalIn(ctx, target, head, evalExpression, EvalTimeout)
	if err != nil {
		if isCompletionDeadEnd(err) {
			return nil, nil
		}
		return nil, err
	}
	for _, name := range path[start:] {
		member, ok := memberOf(value, name)
		if !ok {
			return nil, nil
		}
		value = member
	}
	return valueMembers(value, site.prefix), nil
}

// memberOf returns the member of v that a dot and name say, and false if there is none
// to be had without running code: only a map that has the key and an error have one,
// and only for a name that can follow a dot.
func memberOf(v vm.Value, name string) (vm.Value, bool) {
	if !isIdentifier(name) || keywords[name] {
		return nil, false
	}
	switch v := v.(type) {
	case *vm.Map:
		return v.Get(vm.NewString(name))
	case *vm.RuntimeError:
		member, found, err := v.Index(vm.NewString(name))
		return member, found && err == nil
	}
	return nil, false
}

// isCompletionDeadEnd reports whether err is why a path has no members, and not a
// failure of the call: the path names nothing, or what it names has no such member (a
// nil has none), or evaluating it took too long. An abort that somebody asked for (a
// pause, the end of the program, the caller's context) is not.
func isCompletionDeadEnd(err error) bool {
	var compileErr *compiler.EvalError
	if errors.As(err, &compileErr) || errors.Is(err, ErrEvalTimeout) {
		return true
	}
	var runtimeErr *vm.RuntimeError
	return errors.As(err, &runtimeErr) &&
		!errors.Is(err, vm.ErrEvalAborted) &&
		!errors.Is(err, ErrTerminated)
}

// packageMembers returns the symbols and the variables of a package that start with
// prefix, by name. The names that the compiler makes up for a package (they start with $) and the ones that
// cannot be written after a dot are not offered.
func packageMembers(pkg *vm.CompiledPackage, prefix string) []Completion {
	offered := func(name string) bool {
		return isIdentifier(name) && !keywords[name] && strings.HasPrefix(name, prefix)
	}

	var items []Completion
	for name, literal := range pkg.Symbols {
		if !offered(name) {
			continue
		}
		item := Completion{Name: name, Kind: CompletionFunction, Detail: "function"}
		if literal >= 0 && literal < len(pkg.Literals) {
			switch v := pkg.Literals[literal].(type) {
			case *vm.NativeFn, *vm.Fn:
			default:
				item.Kind, item.Detail = CompletionValue, TypeName(v)
			}
		}
		items = append(items, item)
	}
	for name := range pkg.Globals {
		if offered(name) {
			items = append(items, Completion{Name: name, Kind: CompletionGlobal, Detail: "global variable"})
		}
	}
	return sortedCompletions(items)
}

// valueMembers returns the members of a value that start with prefix, by name: the
// string keys of a map that can follow a dot, in the order of the map until
// MaxCompletions are found, and the fields of an error: message and data. Any other
// value has none: a list is indexed, not read with a dot.
func valueMembers(v vm.Value, prefix string) []Completion {
	var items []Completion
	switch v := v.(type) {
	case *vm.Map:
		v.ForEach(func(key, value vm.Value) bool {
			k, ok := key.(vm.String)
			if !ok {
				return true
			}
			name := k.String()
			if !isIdentifier(name) || keywords[name] || !strings.HasPrefix(name, prefix) {
				return true
			}
			items = append(items, Completion{Name: name, Kind: CompletionMember, Detail: TypeName(value)})
			return len(items) < MaxCompletions
		})
	case *vm.RuntimeError:
		for _, name := range []string{"message", "data"} {
			if !strings.HasPrefix(name, prefix) {
				continue
			}
			field, _, err := v.Index(vm.NewString(name))
			if err != nil {
				continue
			}
			items = append(items, Completion{Name: name, Kind: CompletionMember, Detail: TypeName(field)})
		}
	}
	return sortedCompletions(items)
}

// sortedCompletions returns items by name, and at most MaxCompletions of them.
func sortedCompletions(items []Completion) []Completion {
	slices.SortFunc(items, func(a, b Completion) int { return strings.Compare(a.Name, b.Name) })
	if len(items) > MaxCompletions {
		items = items[:MaxCompletions]
	}
	return items
}
