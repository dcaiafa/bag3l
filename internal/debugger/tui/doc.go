// Package tui is the full-screen terminal front end of the debugger (docs/debugger.md section 16),
// built on Bubble Tea v2 (charm.land/bubbletea/v2) and Lip Gloss v2 (charm.land/lipgloss/v2).
//
// This part is the foundations: what has no session behind it and no root model above it. The root
// model, the panes, the session bridge and the status bar are built on top of it, and nothing here
// refers to them.
//
// # Keys
//
// The key bindings are data (Binding, KeyMap; DefaultKeyMap is spec 16.3, as amended by the S6
// spike), so that they can be remapped, checked (KeyMap.Validate) and listed in the help overlay,
// which is generated from them. In the Normal input state the root model names each key press
// with KeyName and gives it to a KeyParser, together with the pane that has the focus. The
// parser handles count prefixes ("12G") and chords ("gg", "]c", "ctrl+w h"), and has no timeout.
// What comes out is a Match, whose Actions are what the key sequence is bound to in that pane,
// nearest scope first (pane, navigation, global). The root model carries out the global ones,
// and offers the others to the focused pane, which never sees a raw key; a pane may decline an
// action that MayDecline, and then the next one runs. That is how "n" is the next match of a
// search and otherwise step over.
//
// # Layout and frame
//
// Arrange places one of the predefined layouts (LayoutNames) on a terminal and returns a Screen:
// the Slots, each a rectangle with one pane or several that are tabs; the numbers of the panes;
// where the focus goes (Cycle, Neighbor); the zoomed Screen (Zoom); and the labels of the title
// rows (Tabs). The layouts shrink with the terminal (SizeClass), and below MinWidth by MinHeight
// there is nothing to place (TooSmallFrame). The Screen holds no state of the user: the root model
// keeps the focus, the tab that is in front in each slot, and the zoom.
//
// Compose draws a frame from one Region for each slot: the pane in front, its lines, its labels
// and whether it has the focus. The panes draw only their content, in the size of Slot.Content;
// the borders, the titles and the focus are the root's.
//
// # Colors and text
//
// A Theme has the Paints that the TUI uses. They are in the 16 ANSI colors, so that the theme of
// the terminal applies; with NO_COLOR (DefaultTheme) the colors are dropped and the attributes
// (bold, faint, reverse) stay. A Paint is a compiled style, cheap to apply. All text that comes
// from the debuggee goes through SanitizeText before it is shown.
package tui
