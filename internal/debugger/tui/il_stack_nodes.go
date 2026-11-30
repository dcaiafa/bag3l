package tui

import (
	"strings"

	"github.com/google/go-dap"
)

// This file is what the IL Stack pane makes of the answer of the debuggee: the nodes of the tree for the slots.

// ilstackRoleWidth is the width of the column of the roles: "local" is the longest.
const ilstackRoleWidth = 5

// ilstackSlot is the name that the debuggee gives a slot of the IL stack (spec 10.1), taken apart: "5 tmp",
// "1 local n", "0 arg path".
type ilstackSlot struct {
	index string // Its place in the frame's region of the stack, counted from the first argument.
	role  string // arg, local or tmp.
	name  string // The variable that it holds, if it has a name: a tmp has none.
}

// ilstackParse takes the name of a slot apart. It reports false for a name that is not one: the pane then shows it as
// it is.
func ilstackParse(name string) (ilstackSlot, bool) {
	index, rest, found := strings.Cut(name, " ")
	if !found || index == "" || strings.Trim(index, "0123456789") != "" {
		return ilstackSlot{}, false
	}
	role, variable, _ := strings.Cut(rest, " ")
	switch role {
	case "arg", "local", "tmp":
		return ilstackSlot{index: index, role: role, name: variable}, true
	}
	return ilstackSlot{}, false
}

// label is the first column of the row of the slot: the index, aligned to the right in width cells, the role, and
// the name of the variable, which is in a column of its own when it has one.
func (s ilstackSlot) label(width int) string {
	text := strings.Repeat(" ", max(width-len(s.index), 0)) + s.index + " " + s.role
	if s.name != "" {
		text += strings.Repeat(" ", max(ilstackRoleWidth-len(s.role), 0)) + " " + s.name
	}
	return text
}

// ilstackRoots makes the roots of the tree of the slots, in the order that the debuggee gave them, which is the top
// of the stack first. total is how many slots the stack has: if the debuggee gave fewer (it gives a page), the last
// row says how many are left out, which are the lowest. Its text is the hint, and not the name, which would widen the
// column of the names of the slots.
func ilstackRoots(vars []dap.Variable, total int) []TreeNode {
	slots := make([]ilstackSlot, len(vars))
	width := 0
	for i, v := range vars {
		slots[i], _ = ilstackParse(v.Name)
		width = max(width, len(slots[i].index))
	}
	roots := make([]TreeNode, len(vars), len(vars)+1)
	for i, v := range vars {
		slot := slots[i]
		if slot.role != "" {
			v.Type = strings.TrimPrefix(v.Type, slot.role+" ") // "local Int": the role is in the name already.
		}
		n := variablesNode(v)
		n.Key = v.Name // What the debuggee calls it: the index is in it, so it is one of its siblings alone.
		if slot.role != "" {
			n.Name = slot.label(width)
		}
		roots[i] = n
	}
	if total > len(vars) {
		roots = append(roots, TreeNode{Name: "…", Type: treeCount(total-len(vars)) + " lower slots are not shown"})
	}
	return roots
}
