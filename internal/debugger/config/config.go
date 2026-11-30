package config

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/dcaiafa/bag3l/internal/debugger/client"
	"gopkg.in/yaml.v3"
)

// Config is what debugger.yaml says, as data. Every field is empty when the file does not say
// anything about it, so that the zero Config is the configuration of a debugger that has no file.
// The values have been checked as far as this package can without the packages that use them
// (see the package comment): what remains to check is said on each field, and the value has a
// Pos to say where it was read when the check fails.
type Config struct {
	// File is the name of the file that was read. It is empty if there was no file.
	File string

	// Keys are the entries of the keys section, in the order of the file. Each says the keys of
	// the bindings of one action, and replaces the bindings of the default key map that have
	// the same Group, Action and Arg.
	Keys []Binding

	// Colors says what the colors section changes of the look of the roles of the theme, by the
	// name of the role (ColorRoles). A role that is not in the map has the look it has by default.
	Colors map[string]Look

	// Layout is the layout that the TUI starts with.
	Layout Layout

	// InlineValues says that the Source pane of the TUI shows the inline values from the start (spec
	// 16.2). It is false if the file does not say, which is the same as saying false.
	InlineValues bool

	// ErrorFilters are the error filters that a session starts with.
	ErrorFilters ErrorFilters

	// Startup are the commands to run first, in the order of the file. Each has been parsed, and
	// is known to be a command of the command language that is written correctly, which is not
	// to say that it succeeds: that depends on the program.
	Startup []StartupCommand
}

// Binding is an entry of the keys section: the key sequences of an action, as the key map of the
// TUI has them. The fields are those of the bindings of the key map (spec 16.3), and the names
// of the key sequences are written as they are there ("f10", "ctrl+w h", "G", "shift+tab").
//
// This package checks that the group and the panes exist, and that the entry is complete; it
// does not know the actions, or what a key sequence is, which only the key map does.
type Binding struct {
	Pos // The entry: its Path is "keys[N]".

	// Group is "global", "navigation" or "pane" (Groups).
	Group string

	// Panes are the panes that a binding of the group "pane" is for (Panes). It is empty for the
	// other groups, which are for every pane.
	Panes []string

	// Keys are the key sequences of the action, as written. It is empty to say that the action
	// has no keys, which is how an entry takes a binding away.
	Keys []string

	// KeyPos is the position of each of Keys.
	KeyPos []Pos

	// Action is the name of the action, such as "run.continue". It is not empty.
	Action string

	// ActionPos is the position of Action.
	ActionPos Pos

	// Arg is the argument of the action, such as the direction of "focus.dir". It is empty if
	// the entry has none.
	Arg string

	// Help is the text of the help overlay. It is empty if the entry has none, and then the text
	// of the binding that the entry replaces is used.
	Help string

	// MayDecline is the entry's flag of the same name of the key map: nil if the entry does not
	// say.
	MayDecline *bool
}

// Look is what an entry of the colors section changes of the look of a role: the color of its
// text and its attributes. The fields that the entry does not say are nil, and keep what the
// role has by default. The Pos is the one of the entry: its Path is "colors.ROLE".
type Look struct {
	Pos

	// Fg is the color of the text.
	Fg *Color

	// Bold, Faint, Italic, Reverse and Underline set or clear the attribute.
	Bold, Faint, Italic, Reverse, Underline *bool
}

// Layout is the layout section: the name of the layout that the TUI starts with, which is one of
// LayoutNames. Name is empty if the file does not say.
type Layout struct {
	Pos
	Name string
}

// ErrorFilters is the error_filters section. Set says that the file has it, and then Filters,
// which may be empty, are the filters that are on and every other one is off: that is not the same
// as a file that does not have the section, which leaves the defaults of the client.
type ErrorFilters struct {
	Pos
	Set     bool
	Filters []client.ErrorFilter
}

// StartupCommand is a command of the startup section, as written.
type StartupCommand struct {
	Pos
	Text string
}

// The names that the file uses and that this package checks: the groups and the panes of the
// key map of the TUI, its layouts, and the roles of its theme (the fields of tui.Theme, in snake
// case). They are the TUI's, and this package cannot import it, so the lists are copied here: a
// change to the TUI's names is a change to these, and a test of package tui says that they agree.
var (
	groups      = []string{"global", "navigation", "pane"}
	panes       = []string{"source", "disassembly", "variables", "watch", "ilstack", "stack", "coroutines", "breakpoints", "output", "console"}
	layoutNames = []string{"default", "il", "wide", "data"}
	colorRoles  = []string{
		"border", "border_focus", "title", "title_focus", "tab_active", "tab_inactive",
		"dim", "bold", "reverse", "match", "error", "warning", "success", "accent", "stderr",
		"keyword", "string", "number", "comment",
	}
)

// Groups returns the groups that a binding can be in: the scopes of the key map.
func Groups() []string { return slices.Clone(groups) }

// Panes returns the names of the panes, as a pane binding spells them.
func Panes() []string { return slices.Clone(panes) }

// LayoutNames returns the names of the layouts that the layout section can have.
func LayoutNames() []string { return slices.Clone(layoutNames) }

// ColorRoles returns the names of the roles of the theme that the colors section can change.
func ColorRoles() []string { return slices.Clone(colorRoles) }

// LoadDefault reads the file at ConfigPath. See Load.
func LoadDefault() (*Config, error) {
	return Load(ConfigPath())
}

// Load reads the file at path, and checks it. A file that does not exist is not an error, and
// is the same as an empty one: the Config has nothing in it and no File. A file that cannot be
// read, one that is not YAML and one that says something that cannot work are errors, and the
// message says where: see Parse.
func Load(path string) (*Config, error) {
	if path == "" {
		return &Config{}, nil
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return &Config{}, nil
	}
	if err != nil {
		return nil, err
	}
	return Parse(path, data)
}

// Parse reads the YAML text of a configuration file, and checks it. file is what the messages
// call the text.
//
// The error is an *Error when one thing is wrong, and several of them joined (errors.Join)
// when more are: the file is checked as a whole, and what is wrong with it is listed, so that
// a mistake does not hide the ones after it. Each says the file, the line when there is one,
// and the keys that lead to the value that is wrong ("keys[2].keys[0]"). There is no Config if
// there is an error.
func Parse(file string, data []byte) (*Config, error) {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	var doc yaml.Node
	err := dec.Decode(&doc)
	if errors.Is(err, io.EOF) {
		return &Config{File: file}, nil // Nothing but comments, or nothing at all.
	}
	if err != nil {
		return nil, syntaxError(file, err)
	}
	var next yaml.Node
	err = dec.Decode(&next)
	if err == nil {
		line := 0
		if len(next.Content) > 0 {
			line = next.Content[0].Line
		}
		return nil, &Error{File: file, Line: line, Msg: "the file has more than one YAML document: remove the --- line"}
	}
	if !errors.Is(err, io.EOF) {
		return nil, syntaxError(file, err)
	}

	if len(doc.Content) == 0 {
		return &Config{File: file}, nil
	}
	d := &decoder{file: file}
	cfg := d.Config(doc.Content[0])
	err = d.Err()
	if err != nil {
		return nil, err
	}
	return cfg, nil
}

// yamlLine finds the line in the message of an error of the YAML parser.
var yamlLine = regexp.MustCompile(`(?s)^yaml: line (\d+): (.*)$`)

// syntaxError makes the Error for a file that is not YAML, from what the parser said.
func syntaxError(file string, err error) error {
	msg := err.Error()
	m := yamlLine.FindStringSubmatch(msg)
	if m == nil {
		return &Error{File: file, Msg: strings.TrimPrefix(msg, "yaml: ")}
	}
	line, _ := strconv.Atoi(m[1])
	return &Error{File: file, Line: line, Msg: m[2]}
}
