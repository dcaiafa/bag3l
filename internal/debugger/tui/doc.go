// Package tui is the full-screen terminal front end of the debugger (docs/debugger.md section 16),
// built on Bubble Tea v2 (charm.land/bubbletea/v2) and Lip Gloss v2 (charm.land/lipgloss/v2).
//
// It has the foundations, which have no session behind them and know nothing of the application
// (keys, layout, frame, colors, text), and the application that is built on them (App, Pane, Env,
// the bridge to the session, the status bar); the mouse and the help overlay are not there yet.
// Package tuitest has the fakes and the harness that test it.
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
//
// # The application
//
// NewApp makes an App, a tea.Model, from a Config: the session and the executor, behind the
// interfaces Session and Executor that a *client.Session and a *cmds.Executor satisfy, the key map,
// the theme, the layout, and the pane factories. It subscribes to the session at once. The App owns
// everything that is not the content of a pane: it places the layout, draws the borders, the titles
// and the status bar with Compose, keeps the focus, the tab that is in front in each slot and the
// zoom, and has three input states (InputState). In Normal, the keys go to the KeyParser, and the
// App carries out the global actions (continue and step, by the granularity of the mode; pause;
// the mode, which also changes the layout; the frame and the coroutine; the focus and the zoom;
// redraw; quit, after a question) and offers the others to the focused pane. In Command, which ":"
// enters and Esc leaves, the keys edit the console line: Enter runs it with the executor and stays,
// an empty Enter repeats the last stepping command, and layout and focus are carried out by the App
// itself (the executor answers ErrTUIOnly for them). A one-shot prompt, which a pane asks for with
// Env.Prompt, uses the same line, and ends with Enter or Esc. The terminal's cursor is on the line
// in both, and hidden in Normal.
//
// The notifications of the session reach the panes as messages: the values of package client, in
// the order that they happened, with the text of the debuggee in them made safe (sanitizeNotification
// is where it is done, once). When the program resumes, stops, exits or loses the connection, the
// stop epoch moves; the answers to the requests that a pane made in an earlier epoch (Env.Async)
// are dropped before the pane sees them. A subscription that the session drops for being slow
// (client.ErrLagged) is made again, the epoch moves, and every pane gets a ResyncMsg: read it all
// again from the session.
//
// # Panes
//
// A Pane (pane.go) draws only its content, in the size SetSize gave it, and gets an Action from
// Handle and every other message from Update; it never sees a key and never calls the network on
// the goroutine of the program. Env (env.go) is what it has of the application: the session and the
// executor, the theme, Async and Call for what takes time, and Prompt, Flash, Echo, Exec, Goto and
// Focus for what is the rest of the screen's.
//
// Every PaneID has a placeholder (pane_source.go and the files like it) that draws its title, and
// whose documentation says what the real pane gets. A task fills one in by writing the pane in its
// file under the same constructor name, NewSourcePane(env *Env) and so on: DefaultPanes calls it, and
// nothing else changes.
package tui
