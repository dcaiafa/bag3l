package config

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/dcaiafa/bag3l/internal/debugger/client"
	"github.com/dcaiafa/bag3l/internal/debugger/cmdlang"
	"gopkg.in/yaml.v3"
)

// This file is the reading of the YAML tree of a file into a Config. The tree is walked by hand and
// not decoded into structs, because the messages have to say the line and the keys that lead to the
// value that is wrong, which the decoder of the YAML package does not say, and because it has to
// refuse what the file has that nothing reads (a field that is spelled wrong) and a key that is given
// twice, which it takes without a word.

// decoder reads the tree of a file. It does not stop at what is wrong: it records it, and goes on, so
// that the error of Parse lists everything that is wrong with the file.
type decoder struct {
	file string
	errs []*Error
}

// topFields are the sections of the file, and its one setting that is not a section, inline_values.
var topFields = []string{"keys", "colors", "layout", "inline_values", "error_filters", "startup"}

// Config reads the top of the file, a mapping of sections. What is wrong is in Err.
func (d *decoder) Config(root *yaml.Node) *Config {
	cfg := &Config{File: d.file}
	if isNull(root) {
		return cfg // The file has a document and nothing in it: --- alone, or ~.
	}
	if root.Kind != yaml.MappingNode {
		d.fail(root, "", "the file must be a mapping of sections (%s), not %s", strings.Join(topFields, ", "), describe(root))
		return cfg
	}
	d.each(root, "", topFields, func(name string, _, value *yaml.Node) {
		if isNull(value) {
			return // A section with nothing in it, such as "keys:" with its entries commented out, is not there.
		}
		switch name {
		case "keys":
			cfg.Keys = d.keys(value)
		case "colors":
			cfg.Colors = d.colors(value)
		case "layout":
			cfg.Layout = d.layout(value)
		case "inline_values":
			on := d.flag(value, "inline_values")
			if on != nil {
				cfg.InlineValues = *on
			}
		case "error_filters":
			cfg.ErrorFilters = d.errorFilters(value)
		case "startup":
			cfg.Startup = d.startup(value)
		}
	})
	return cfg
}

// Err returns what was found wrong with the file, in the order of the file: nil if nothing, the
// error if one thing, and the errors joined (errors.Join) if more.
func (d *decoder) Err() error {
	switch len(d.errs) {
	case 0:
		return nil
	case 1:
		return d.errs[0]
	}
	slices.SortStableFunc(d.errs, func(a, b *Error) int { return cmp.Compare(a.Line, b.Line) })
	errs := make([]error, len(d.errs))
	for i, e := range d.errs {
		errs[i] = e
	}
	return errors.Join(errs...)
}

// layout reads the layout section: the name of a layout.
func (d *decoder) layout(n *yaml.Node) Layout {
	s, ok := d.str(n, "layout")
	if !ok {
		return Layout{}
	}
	name := strings.ToLower(s)
	if !slices.Contains(layoutNames, name) {
		d.fail(n, "layout", "unknown layout %q (the layouts are %s)", s, strings.Join(layoutNames, ", "))
		return Layout{}
	}
	return Layout{Pos: d.pos(n, "layout"), Name: name}
}

// errorFilters reads the error_filters section: a list of filters, each of which the client knows.
func (d *decoder) errorFilters(n *yaml.Node) ErrorFilters {
	out := ErrorFilters{Pos: d.pos(n, "error_filters"), Set: true}
	for i, item := range d.list(n, "error_filters") {
		path := index("error_filters", i)
		s, ok := d.str(item, path)
		if !ok {
			continue
		}
		f := client.ErrorFilter(s)
		if !f.Valid() {
			names := make([]string, 0, 3)
			for _, known := range client.AllErrorFilters() {
				names = append(names, string(known))
			}
			d.fail(item, path, "unknown error filter %q (the filters are %s)", s, strings.Join(names, ", "))
			continue
		}
		out.Filters = append(out.Filters, f)
	}
	return out
}

// startup reads the startup section: a list of commands, each of which has to parse as a command of
// the command language (the commands of a script do, and so do these, so a line with several
// commands separated by ";" is one item).
func (d *decoder) startup(n *yaml.Node) []StartupCommand {
	var out []StartupCommand
	for i, item := range d.list(n, "startup") {
		path := index("startup", i)
		s, ok := d.str(item, path)
		if !ok {
			continue
		}
		if strings.ContainsAny(s, "\r\n") {
			d.fail(item, path, "must be one line: write each command as an item of its own")
			continue
		}
		for _, sc := range cmdlang.ParseScript(s) {
			if sc.Err != nil {
				d.fail(item, path, "%v", sc.Err)
			}
		}
		out = append(out, StartupCommand{Pos: d.pos(item, path), Text: s})
	}
	return out
}

// pos returns the position of a node, whose keys are path.
func (d *decoder) pos(n *yaml.Node, path string) Pos {
	return Pos{File: d.file, Line: n.Line, Path: path}
}

// fail records that something is wrong with the value of a node.
func (d *decoder) fail(n *yaml.Node, path, format string, args ...any) {
	d.errs = append(d.errs, &Error{File: d.file, Line: n.Line, Path: path, Msg: fmt.Sprintf(format, args...)})
}

// each calls f for each field of the mapping n, in the order of the file, with the name of the
// field and the nodes of its key and its value. A key that is not a string, one that is not among
// the known ones, and one that was given before are recorded as wrong, and f is not called for them.
// It returns false, and records it, if n is not a mapping.
func (d *decoder) each(n *yaml.Node, path string, known []string, f func(name string, key, value *yaml.Node)) bool {
	if n.Kind != yaml.MappingNode {
		d.fail(n, path, "must be a mapping, not %s", describe(n))
		return false
	}
	seen := make(map[string]int)
	for i := 0; i+1 < len(n.Content); i += 2 {
		key, value := n.Content[i], n.Content[i+1]
		if key.Kind != yaml.ScalarNode {
			d.fail(key, path, "a field name must be a plain string, not %s", describe(key))
			continue
		}
		name := key.Value
		where := join(path, name)
		first, dup := seen[name]
		switch {
		case !slices.Contains(known, name):
			d.fail(key, where, "unknown field (the fields here are %s)", strings.Join(known, ", "))
		case dup:
			d.fail(key, where, "given twice (the first is on line %d)", first)
		default:
			seen[name] = key.Line
			f(name, key, value)
		}
	}
	return true
}

// list returns the items of the list n, and records that n is not one.
func (d *decoder) list(n *yaml.Node, path string) []*yaml.Node {
	if n.Kind != yaml.SequenceNode {
		d.fail(n, path, "must be a list, not %s", describe(n))
		return nil
	}
	return n.Content
}

// str returns the value of a node that is a string. A number or a boolean that is written without
// quotes is not one, and the message says to quote it.
func (d *decoder) str(n *yaml.Node, path string) (string, bool) {
	if n.Kind == yaml.ScalarNode && n.ShortTag() == "!!str" {
		return n.Value, true
	}
	hint := ""
	if n.Kind == yaml.ScalarNode && n.Value != "" {
		hint = fmt.Sprintf(" (write %q to make it one)", n.Value) // The ~ of a key is no string, either.
	}
	d.fail(n, path, "must be a string, not %s%s", describe(n), hint)
	return "", false
}

// text returns the text of a node that is a string or an integer, which is what an argument is.
func (d *decoder) text(n *yaml.Node, path string) (string, bool) {
	if n.Kind == yaml.ScalarNode && (n.ShortTag() == "!!str" || n.ShortTag() == "!!int") {
		return n.Value, true
	}
	d.fail(n, path, "must be a string or an integer, not %s", describe(n))
	return "", false
}

// flag returns the value of a node that is true or false, or nil if it is not.
func (d *decoder) flag(n *yaml.Node, path string) *bool {
	var v bool
	if n.Kind != yaml.ScalarNode || n.ShortTag() != "!!bool" || n.Decode(&v) != nil {
		d.fail(n, path, "must be true or false, not %s", describe(n))
		return nil
	}
	return &v
}

// isNull reports whether a node says nothing: no value after the key, or ~ or null.
func isNull(n *yaml.Node) bool {
	return n.Kind == yaml.ScalarNode && n.ShortTag() == "!!null"
}

// describe says what kind of value a node is, for a message.
func describe(n *yaml.Node) string {
	switch n.Kind {
	case yaml.MappingNode:
		return "a mapping"
	case yaml.SequenceNode:
		return "a list"
	case yaml.AliasNode:
		return "an alias, which is not supported"
	case yaml.ScalarNode:
		switch n.ShortTag() {
		case "!!str":
			return "a string"
		case "!!int":
			return "an integer"
		case "!!float":
			return "a number"
		case "!!bool":
			return "a boolean"
		case "!!null":
			return "nothing"
		}
	}
	return "a value of another kind"
}

// join returns the path of the field name of the value at path.
func join(path, name string) string {
	if path == "" {
		return name
	}
	return path + "." + name
}

// index returns the path of item i of the list at path.
func index(path string, i int) string {
	return fmt.Sprintf("%s[%d]", path, i)
}
