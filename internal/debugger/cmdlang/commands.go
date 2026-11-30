package cmdlang

import (
	"fmt"
	"slices"
	"strings"
)

// Category groups commands in the help text. The values follow the
// subsections of spec 15, in the order the help lists them, and Commands
// returns the commands grouped in that order.
type Category int

const (
	CategoryExecution Category = iota + 1
	CategoryBreakpoints
	CategoryStack
	CategoryData
	CategoryCode
	CategoryClient
)

// Categories lists every category in display order.
func Categories() []Category {
	return []Category{
		CategoryExecution,
		CategoryBreakpoints,
		CategoryStack,
		CategoryData,
		CategoryCode,
		CategoryClient,
	}
}

func (c Category) String() string {
	switch c {
	case CategoryExecution:
		return "Execution"
	case CategoryBreakpoints:
		return "Breakpoints"
	case CategoryStack:
		return "Stack and coroutines"
	case CategoryData:
		return "Data"
	case CategoryCode:
		return "Code"
	case CategoryClient:
		return "Client"
	default:
		return fmt.Sprintf("Category(%d)", int(c))
	}
}

// CommandSpec describes one command. The command table is the single source
// of truth for the parser, the help text and completion; the executor, the
// help overlay and the prompt read it through Commands, Lookup and Resolve.
//
// A CommandSpec obtained from this package is a copy and may be modified by
// the caller without effect on the package.
type CommandSpec struct {
	// Name is the canonical name, such as "continue". It is what
	// Command.Name holds.
	Name string

	// Short lists the short forms of spec 15, such as "c". A short form is
	// selected even when it is also a prefix of other command names.
	Short []string

	Category Category

	// Usage is the argument grammar on one line, starting with the name:
	// "next [N]", "print [-d N] [-x] [-r] [--] EXPR".
	Usage string

	// Summary is one line saying what the command does.
	Summary string

	// Help is the long description: paragraphs separated by blank lines, with
	// no trailing newline.
	Help string

	// Examples are command lines that parse as this command.
	Examples []string

	// LaunchOnly marks a command that only works when the debugger launched
	// the debuggee ("bag3l --debug"), not when it attached.
	LaunchOnly bool

	// AttachOnly marks a command that only works when the debugger attached to a
	// debuggee ("bag3l --debug-attach"), and not when it launched it.
	AttachOnly bool

	// TUIOnly marks a command that only means something in the TUI.
	TUIOnly bool

	// Repeatable marks a command that an empty input line repeats: the
	// stepping commands and list.
	Repeatable bool

	// The fields below are the parser's and completion's view of the
	// grammar. They are not part of the data this type exposes.
	parse  parseFunc
	lex    lexMode
	flags  []flagSpec
	params []paramSpec

	// flagsAnywhere says that the flags may follow the positional arguments
	// ("bt 3 -a"). Otherwise they must come first, as print's do: after the
	// first argument, a word that looks like a flag belongs to the expression.
	flagsAnywhere bool
}

// parseFunc builds the typed arguments of a command from the text after the
// command word. The text is trimmed of blanks, except for a lexVerbatim
// command, which gets it as is.
type parseFunc func(args string) (Args, error)

// lexMode says how much of the text after the command word the scanner has
// to understand to find where the command ends.
type lexMode int

const (
	// lexPlain commands end at the first "#" or, in a script, ";": their
	// arguments are words, numbers, locations and file names, none of which
	// contain either.
	lexPlain lexMode = iota

	// lexExpr commands take an expression: string literals and brackets are
	// skipped, so a "#" or ";" inside them does not end the command.
	lexExpr

	// lexVerbatim commands take the rest of the line as is.
	lexVerbatim
)

// flagSpec is an option of a command, such as print's -d.
type flagSpec struct {
	Name  string
	Value bool // takes a value: "-d N"
}

// paramSpec is one positional argument, for completion.
type paramSpec struct {
	Kind     ArgKind
	Keywords []string // the fixed set, for ArgKeyword
	Variadic bool     // may repeat
	Rest     bool     // takes the rest of the text, blanks included
	Assign   bool     // the operand restarts after a top-level "="
	After    []string // only applies if the previous word is one of these
}

// clone returns a copy of s that shares no slice with it, for the parts the
// type exposes.
func (s *CommandSpec) clone() CommandSpec {
	c := *s
	c.Short = slices.Clone(s.Short)
	c.Examples = slices.Clone(s.Examples)
	return c
}

// parseArgs builds the typed arguments from the text after the command word.
func (s *CommandSpec) parseArgs(text string) (Args, error) {
	return s.parse(text)
}

// lexing says how the scanner has to treat the arguments.
func (s *CommandSpec) lexing() lexMode {
	return s.lex
}

// registry indexes a command table.
type registry struct {
	specs   []CommandSpec
	byName  map[string]int
	byShort map[string]int
	names   []string // canonical names, sorted
}

// newRegistry indexes specs. It panics if two commands share a name or a
// short form, or if a short form is also a command name: the table is code,
// and such a mistake would make abbreviation ambiguous by construction.
func newRegistry(specs []CommandSpec) *registry {
	r := &registry{
		specs:   specs,
		byName:  make(map[string]int, len(specs)),
		byShort: make(map[string]int),
	}
	for i := range specs {
		name := specs[i].Name
		_, dup := r.byName[name]
		if dup {
			panic(fmt.Sprintf("cmdlang: duplicate command %q", name))
		}
		r.byName[name] = i
		r.names = append(r.names, name)
	}
	for i := range specs {
		for _, short := range specs[i].Short {
			_, dup := r.byShort[short]
			if dup {
				panic(fmt.Sprintf("cmdlang: duplicate short form %q", short))
			}
			_, isName := r.byName[short]
			if isName {
				panic(fmt.Sprintf("cmdlang: short form %q is a command name", short))
			}
			r.byShort[short] = i
		}
	}
	slices.Sort(r.names)
	return r
}

// lookup finds a command by its exact canonical name.
func (r *registry) lookup(name string) (*CommandSpec, bool) {
	i, ok := r.byName[name]
	if !ok {
		return nil, false
	}
	return &r.specs[i], true
}

// lookupShort finds a command by one of its listed short forms.
func (r *registry) lookupShort(short string) (*CommandSpec, bool) {
	i, ok := r.byShort[short]
	if !ok {
		return nil, false
	}
	return &r.specs[i], true
}

// resolve finds the command a word selects. In order of precedence: an exact
// command name, a listed short form, the only command whose name the word is
// a prefix of. A word that is a prefix of several names is an
// *AmbiguousCommandError; one that selects nothing is an
// *UnknownCommandError. Matching is case-sensitive.
func (r *registry) resolve(word string) (*CommandSpec, error) {
	i, ok := r.byName[word]
	if ok {
		return &r.specs[i], nil
	}
	i, ok = r.byShort[word]
	if ok {
		return &r.specs[i], nil
	}
	if word == "" {
		return nil, &UnknownCommandError{Name: word}
	}
	matches := r.namesWithPrefix(word)
	switch len(matches) {
	case 0:
		return nil, &UnknownCommandError{Name: word}
	case 1:
		return &r.specs[r.byName[matches[0]]], nil
	default:
		return nil, &AmbiguousCommandError{Name: word, Candidates: matches}
	}
}

// all returns a copy of the table.
func (r *registry) all() []CommandSpec {
	specs := make([]CommandSpec, len(r.specs))
	for i := range r.specs {
		specs[i] = r.specs[i].clone()
	}
	return specs
}

// namesWithPrefix returns, sorted, the canonical names that start with
// prefix.
func (r *registry) namesWithPrefix(prefix string) []string {
	var names []string
	for _, name := range r.names {
		if strings.HasPrefix(name, prefix) {
			names = append(names, name)
		}
	}
	return names
}

// defaultRegistry indexes commandTable. It is set in init, not by an
// initializer, because the parse functions in the table consult it.
var defaultRegistry *registry

func init() {
	defaultRegistry = newRegistry(commandTable)
}

// Commands returns the whole command table, in the order of the spec:
// grouped by category, in the order of Categories.
func Commands() []CommandSpec {
	return defaultRegistry.all()
}

// Lookup returns the command with exactly this canonical name, such as
// Command.Name. It does not expand abbreviations: see Resolve.
func Lookup(name string) (CommandSpec, bool) {
	spec, ok := defaultRegistry.lookup(name)
	if !ok {
		return CommandSpec{}, false
	}
	return spec.clone(), true
}

// Resolve returns the command that a word written by a user selects, by the
// rules of abbreviation: an exact command name, then a short form listed in
// the table, then an unambiguous prefix of a name. The error is an
// *UnknownCommandError or an *AmbiguousCommandError.
func Resolve(word string) (CommandSpec, error) {
	spec, err := defaultRegistry.resolve(word)
	if err != nil {
		return CommandSpec{}, err
	}
	return spec.clone(), nil
}
