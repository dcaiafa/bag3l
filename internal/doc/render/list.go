package render

import (
	"fmt"

	"github.com/charmbracelet/x/ansi"
	"github.com/dcaiafa/bag3l/internal/doc/lookup"
)

// The layout of the list of a search (section 8.3 of specs/doc_cli.md).
const (
	// listKindWidth is the width of the longest kind, "package" and "section".
	// The column of kinds is this wide, and listGap more.
	listKindWidth = 7

	// listGap is the number of spaces that follow the column of kinds and the
	// column of keys.
	listGap = 2

	// listSpare is how many cells at the end of a line a list for a terminal leaves
	// free: the last column of the terminal. A line that fills it makes some
	// terminals wrap, and print an empty line after it, and the lines of the example
	// of section 8.3 stop one cell short of it.
	listSpare = 1

	// listMaxThings is how many things the list of a search shows at a terminal,
	// the two groups of it together, unless it is asked for all of them.
	listMaxThings = 20

	// listMentionedIn is the label of the matches that are in the text only.
	listMentionedIn = "MENTIONED IN"

	// listEllipsis ends a summary that is cut, and starts the line that says how
	// many things the list leaves out. It is one cell wide.
	listEllipsis = "…"
)

// ListConfig is how SearchList and ThingList lay a list out (section 8.3 of
// specs/doc_cli.md).
type ListConfig struct {
	// Terminal is true when the list is for a terminal: the summaries are cut so
	// that no line reaches the last column of the terminal, and the list of
	// SearchList stops at 20 things, unless All is true. When it is false the
	// summaries are whole and the list is complete, which is what grep and head
	// need.
	Terminal bool

	// All is true when the list for a terminal is complete too: it does not stop at
	// 20 things, and has no line that says how many it leaves out (section 8 of
	// specs/docs-tui.md). The summaries are still cut. It changes nothing when
	// Terminal is false, and nothing of ThingList, which has no limit.
	All bool

	// Width is the width of the terminal, in display cells, and counts only when
	// Terminal is true. It is the terminal's own width, not the one that prose
	// wraps at, and a line of the list is at most Width-1 cells wide, so that the
	// last column stays free. A Width that is not positive is 80, as for Config.
	Width int
}

// SearchList lays out the list of what a search found (section 8.3 of
// specs/doc_cli.md, and section 6.2 for the style of a kind). matches are what
// lookup.Index.Search returns, and are listed in its order: they are not sorted
// again. SearchList changes neither them nor the model that they point into, and
// reads nothing of the Renderer, so calls may run at the same time.
//
// A thing is one line, in three columns that all the lines share:
//
//   - Its kind, dim, padded to 9 cells: package, func, const, type (for a type and
//     for a builtin value type), struct, field, topic or section.
//   - Its shortest key (Thing.Key), which --doc-get takes as it is (R6), padded to
//     the longest key of the list plus 2. The key is a link to the thing, and the
//     padding is not of it. It has no style, because what --doc-search prints must
//     not change.
//   - Its summary: the title for a topic, and Title › Heading for a section. A thing
//     that has no summary yet has no third column, and its line ends with its key,
//     with no space after it.
//
// The matches of lookup.TierText, which are in the text only, come last: a blank
// line, the label MENTIONED IN, which is bold, and then their lines. When no other
// match comes before them, the label is the first line. Neither the label nor the
// blank line is a thing.
//
// With cfg.Terminal false the list is complete and the summaries are whole, for grep
// and head. With it true:
//
//   - A line is at most cfg.Width-1 cells wide, so that the last column of the
//     terminal stays free (some terminals wrap after a line that fills it). A
//     summary that would make its line wider is cut, by display cells, to the
//     longest start of it that leaves one cell for the ellipsis "…", which ends it.
//     A wide character is never cut in half or pushed past that width, so the line
//     may be a cell shorter. A summary that fits is whole. The kind and the key are
//     never cut, since a key has to work with --doc-get: where they leave no room
//     for a summary, the line has none, and no ellipsis, and may be wider than
//     cfg.Width-1.
//   - Unless cfg.All is true, the list stops after 20 things, the two groups counted
//     together, and ends with the line "… and N more", N being the number of things
//     that it leaves out. The column of keys is as wide as the longest key of the
//     things that are shown, so a thing that is left out does not widen it. When the
//     cut leaves no thing of the last group, its label is left out too.
//
// No line is Prose (see Line). With no match there is no line.
func (*Renderer) SearchList(matches []lookup.Match, cfg ListConfig) []Line {
	var found, mentioned []lookup.Thing
	for _, m := range matches {
		if m.Tier() == lookup.TierText {
			mentioned = append(mentioned, m.Thing())
		} else {
			found = append(found, m.Thing())
		}
	}

	left := 0 // How many things the list leaves out.
	if cfg.Terminal && !cfg.All {
		found, mentioned, left = listLimit(found, mentioned)
	}

	layout := listNewLayout(cfg, found, mentioned)
	var lines []Line
	for _, t := range found {
		lines = append(lines, layout.Row(t))
	}
	if len(mentioned) > 0 {
		if len(lines) > 0 {
			lines = append(lines, Line{})
		}
		lines = append(lines, newLine(false, newSpan(listMentionedIn, Bold)))
		for _, t := range mentioned {
			lines = append(lines, layout.Row(t))
		}
	}
	if left > 0 {
		lines = append(lines, newLine(false, newSpan(fmt.Sprintf("%s and %d more", listEllipsis, left), 0)))
	}
	return lines
}

// ThingList lays out a list of things: a row for each, in their order, as
// SearchList lays out the row of a match, in columns that they all share. There is
// no label and no limit: every thing is listed, and with cfg.Terminal the summaries
// are cut as those of SearchList are. With no thing there is no line. Like
// SearchList, it changes neither things nor the model, and reads nothing of the
// Renderer.
func (*Renderer) ThingList(things []lookup.Thing, cfg ListConfig) []Line {
	layout := listNewLayout(cfg, things)
	var lines []Line
	for _, t := range things {
		lines = append(lines, layout.Row(t))
	}
	return lines
}

// listLimit keeps the first listMaxThings of the things of the two groups, the
// first group before the second, and returns what is kept of each and how many
// things it leaves out. It does not change the slices that it is given.
func listLimit(found, mentioned []lookup.Thing) (keptFound, keptMentioned []lookup.Thing, left int) {
	total := len(found) + len(mentioned)
	if total <= listMaxThings {
		return found, mentioned, 0
	}
	left = total - listMaxThings
	if len(found) >= listMaxThings {
		return found[:listMaxThings], nil, left
	}
	return found, mentioned[:listMaxThings-len(found)], left
}

// listLayout is the columns that the lines of one list share. A list makes its
// layout from the things that it shows, with listNewLayout.
type listLayout struct {
	// keyWidth is the width of the column of keys, its gap included.
	keyWidth int

	// cut is true when a summary is cut to room.
	cut bool

	// room is how many cells of a line are left for the summary, once the kind, the
	// key and the spare last column are in it. It is not positive when they leave
	// none.
	room int
}

// listNewLayout returns the layout of a list that shows the things of the groups,
// as cfg says. cfg is not kept.
func listNewLayout(cfg ListConfig, groups ...[]lookup.Thing) listLayout {
	keyWidth := 0
	for _, group := range groups {
		for _, t := range group {
			keyWidth = max(keyWidth, cells(t.Key()))
		}
	}
	keyWidth += listGap

	width := cfg.Width
	if width <= 0 {
		width = defaultWidth
	}
	return listLayout{
		keyWidth: keyWidth,
		cut:      cfg.Terminal,
		room:     width - listSpare - (listKindWidth + listGap) - keyWidth,
	}
}

// Row returns the line of the thing t: its kind, dim, its key, which is a link to
// t, and its summary, in the columns of the layout. The summary is cut to the room
// that is left when the list is for a terminal.
func (l listLayout) Row(t lookup.Thing) Line {
	kind := listKind(t.Kind())
	summary := Summary(t)
	if l.cut {
		// Truncate counts in cells, keeps a character whole, and returns nothing
		// when even the ellipsis does not fit.
		summary = ansi.Truncate(summary, l.room, listEllipsis)
	}
	return newLine(false,
		newSpan(kind, Dim),
		newSpan(spaces(listKindWidth+listGap-cells(kind)), 0),
		newLinkSpan(t.Key(), 0, &Link{ID: t.ID()}),
		newSpan(spaces(l.keyWidth-cells(t.Key())), 0),
		newSpan(summary, 0),
	)
}

// listKind returns the word that a list shows for a kind of thing (section 8.3 of
// specs/doc_cli.md): a type and a builtin value type are both a type. It is empty
// for the kind of the zero Thing, which a search never returns.
func listKind(k lookup.Kind) string {
	switch k {
	case lookup.KindPackage:
		return "package"
	case lookup.KindFunc:
		return "func"
	case lookup.KindConst:
		return "const"
	case lookup.KindType, lookup.KindBuiltinType:
		return "type"
	case lookup.KindStruct:
		return "struct"
	case lookup.KindField:
		return "field"
	case lookup.KindTopic:
		return "topic"
	case lookup.KindSection:
		return "section"
	}
	return ""
}

// Summary returns what a list shows after the key of the thing t: its summary, the
// title of a topic, and Title › Heading for a section (section 8.3 of
// specs/doc_cli.md). It is plain text, whole, and empty for a thing that has no doc
// yet.
func Summary(t lookup.Thing) string {
	switch t.Kind() {
	case lookup.KindPackage:
		return t.Package().Summary
	case lookup.KindTopic, lookup.KindSection:
		name, _ := displayName(t)
		return name
	case lookup.KindFunc, lookup.KindConst, lookup.KindType, lookup.KindBuiltinType,
		lookup.KindStruct, lookup.KindField:
		return t.Entity().Summary
	}
	return ""
}
