package config

import (
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

// This file is the reading of the keys section: a list of the entries that say the keys of an action.

// bindingFields are the fields of an entry of the keys section.
var bindingFields = []string{"group", "panes", "keys", "action", "arg", "help", "may_decline"}

// keys reads the keys section.
func (d *decoder) keys(n *yaml.Node) []Binding {
	var out []Binding
	for i, item := range d.list(n, "keys") {
		out = append(out, d.binding(item, index("keys", i)))
	}
	return out
}

// binding reads an entry of the keys section. The group and the panes are checked against the
// names that the key map has; the action, and what a key sequence is, are for the key map to check,
// which is the only one that knows them.
func (d *decoder) binding(n *yaml.Node, path string) Binding {
	b := Binding{Pos: d.pos(n, path)}
	var haveGroup, haveKeys, haveAction bool
	var panesNode *yaml.Node
	mapping := d.each(n, path, bindingFields, func(name string, _, value *yaml.Node) {
		p := join(path, name)
		switch name {
		case "group":
			haveGroup = true
			s, ok := d.str(value, p)
			if ok && !slices.Contains(groups, s) {
				d.fail(value, p, "unknown group %q (the groups are %s)", s, strings.Join(groups, ", "))
			}
			b.Group = s
		case "panes":
			panesNode = value
			for i, item := range d.list(value, p) {
				ip := index(p, i)
				s, ok := d.str(item, ip)
				if ok && !slices.Contains(panes, s) {
					d.fail(item, ip, "unknown pane %q (the panes are %s)", s, strings.Join(panes, ", "))
				}
				b.Panes = append(b.Panes, s)
			}
		case "keys":
			haveKeys = true
			for i, item := range d.list(value, p) {
				ip := index(p, i)
				s, ok := d.str(item, ip)
				if ok && strings.TrimSpace(s) == "" {
					d.fail(item, ip, "a key sequence cannot be empty")
				}
				b.Keys = append(b.Keys, s)
				b.KeyPos = append(b.KeyPos, d.pos(item, ip))
			}
		case "action":
			haveAction = true
			s, ok := d.str(value, p)
			if ok && strings.TrimSpace(s) == "" {
				d.fail(value, p, "an action cannot be empty")
			}
			b.Action, b.ActionPos = s, d.pos(value, p)
		case "arg":
			b.Arg, _ = d.text(value, p)
		case "help":
			b.Help, _ = d.str(value, p)
		case "may_decline":
			b.MayDecline = d.flag(value, p)
		}
	})
	if !mapping {
		return b
	}

	if !haveGroup {
		d.fail(n, path, `missing field "group" (global, navigation or pane)`)
	}
	if !haveAction {
		d.fail(n, path, `missing field "action"`)
	}
	if !haveKeys {
		d.fail(n, path, `missing field "keys" (write keys: [] to take the keys of the action away)`)
	}
	switch {
	case b.Group == "pane" && panesNode == nil:
		d.fail(n, path, `a binding of the group pane needs "panes"`)
	case b.Group == "pane" && len(b.Panes) == 0 && panesNode.Kind == yaml.SequenceNode:
		d.fail(panesNode, join(path, "panes"), "needs at least one pane")
	case (b.Group == "global" || b.Group == "navigation") && panesNode != nil:
		d.fail(panesNode, join(path, "panes"), `is for the group pane only: a binding of the group %s is for every pane`, b.Group)
	}
	return b
}
