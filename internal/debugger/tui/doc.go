// Package tui is the full-screen terminal front end of the debugger (docs/debugger.md section 16),
// built on Bubble Tea v2 (charm.land/bubbletea/v2) and Lip Gloss v2 (charm.land/lipgloss/v2).
//
// It has the foundations, which have no session behind them and know nothing of the application
// (keys, layout, frame, colors, text), and the application that is built on them (App, Pane, Env,
// the bridge to the session, the status bar, the help overlay and the mouse). Package tuitest has
// the fakes, and the harness and the real program that test it.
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
// NewApp makes an App, a tea.Model, from a Config: the session and the executor, behind the interfaces
// Session and Executor that a *client.Session and a *cmds.Executor satisfy, the key map, the theme, the
// layout, the prompt of the console line, whether the debugger launched the program (Launched: only then
// has it a stdin to write to), whether the Source pane shows the values of the variables that a line assigns
// from the start (InlineValues), and the pane factories. It subscribes to the session at once. The App owns
// everything that is not the content of a pane: it places the layout, draws the borders, the titles and
// the status bar with Compose, keeps the focus, the tab that is in front in each slot and the zoom, and
// has three input states (InputState). In Normal, the keys go to the KeyParser, and the App carries out
// the global actions (continue and step, by the granularity of the mode; pause; the mode, which also
// changes the layout; the frame and the coroutine; the focus and the zoom; redraw; quit, after a
// question) and offers the others to the focused pane. In Command, which ":" enters and Esc leaves, the
// keys edit the console line: Enter runs it with the executor and stays, an empty Enter repeats the last
// stepping command (a step that a key made is one), and layout and focus are carried out by the App
// itself (the executor answers ErrTUIOnly for them). The function keys keep their global meaning in
// Command, and so does Ctrl-C, which pauses: spec 16.3 has no other pause while the user types, and Esc
// is what leaves. Up, Down, Ctrl-r and Tab of the line are the Console pane's, if it implements
// LineHandler (the history and the completion). A one-shot prompt, which a pane asks for with Env.Prompt,
// uses the same line, and ends with Enter, which calls back its Submit, or with Esc, Ctrl-C or a click
// outside the console, which call Cancel; the function keys do nothing in it, since spec 16.3 gives them
// their meaning in Command only. The terminal's cursor is on the line in both, and hidden in Normal.
//
// The session can end while the application stays, which it does so that the last state can be read: the
// program exits (the status bar says EXITED and the code), or the connection to the debuggee ends (it says
// DISCONNECTED, and "connection lost" where the end was not asked for), and the panes keep what they showed.
// Then the key of ActRestart (R in the default map) is hinted at the right of the status bar, and runs
// restart if the debugger launched the program (Config.Launched) and reconnect if it attached to it, as if
// the command was typed. In any other state it says on the status bar why it does nothing: a program that is
// alive is restarted with the command, so that a key that was pressed by mistake does not end it. The quit
// key asks one question, by what quitting does here, and runs quit as agreed to: the program is ended in
// launch mode, and the debuggee is left running in attach mode, a program that is stopped being let go (the
// executor's own question, which is not asked again). The quit command that is typed asks nothing in launch
// mode and what the executor asks in attach mode.
//
// The end of a command reaches the panes as a CommandResultMsg with the executor's answer: that of a
// command that waited for the program is the stop that it is in (cmds.Stop), or its exit, which the
// notifications tell of as well, in any order with the answer, since the two come from different
// goroutines: a pane that writes a stop writes it once, from its notification (the Console pane does, and
// takes from the answer what the notification does not have: the values that finish returned, and the
// stop that pause answers for a program that was stopped already). A command that is run as a script runs
// with what asks for confirmation taken as agreed (Env.ExecConfirmed), as line mode does it (spec 17).
//
// The notifications of the session reach the panes as messages: the values of package client, in
// the order that they happened, with the text of the debuggee in them made safe (sanitizeNotification
// is where it is done, once). The bridge takes what the session made while the program was busy, up
// to a few hundred, into one message (NotificationMsg), and the root hands the panes each one by
// itself, so a program that prints as fast as it can does not cost a turn of the message loop for
// each write. The stop epoch moves when the program resumes, stops (once, at the StateChanged),
// exits or loses the connection, and when the user selects another coroutine or frame; the answers
// to the requests that a pane made in an earlier epoch (Env.Async) are dropped before the pane sees
// them. Ctrl-C at a stop cancels the Async requests that are in flight, and sends the pause that ends
// an evaluation. A subscription that the session drops for being slow (client.ErrLagged) is made
// again, the epoch moves, and every pane gets a ResyncMsg: read it all again from the session.
//
// # Panes
//
// A Pane (pane.go) draws only its content, in the size SetSize gave it, and gets an Action from Handle
// and every other message from Update; it never sees a key and never calls the network on the goroutine
// of the program. Env (env.go) is what it has of the application: the session and the executor, the
// theme, what the application was made with (PromptText, Launched, InlineValues), which panes are on the screen
// (Visible), Async and Call for what takes time, and Prompt, PromptWith, Flash, Echo, Exec,
// ExecConfirmed, Goto, Focus and EditLine for what is the rest of the screen's. What changes where the
// keys go (Prompt, PromptWith, Focus) is carried out by the root when the message that the pane was
// handling is done, before the next, and not with a command, whose message would come behind the keys
// that the terminal sent in the same burst (App.applyRequests). A pane may also implement
// StatusHinter, to say something at the right of the status bar while it has the focus, and MouseHandler,
// to get the clicks on its content and the wheel; the Console pane may implement LineHandler, to supply
// the history and the completion of the console line. The root tells each pane when it becomes visible or
// hidden (AreaMsg), so that a pane does its work only while it is seen; the documentation of Pane has the
// order of the first messages, the sizes that a pane may be given, and which message is the one that a
// stop is read at.
//
// The ten panes are written, each in the files that start with its name, and the documentation of its
// type is the reference for what it shows, which actions and messages it takes, and what it does where
// spec 16 is silent: SourcePane (pane_source.go, source_*.go), DisassemblyPane (pane_disasm.go,
// disasm_*.go), VariablesPane, WatchPane and ILStackPane (pane_variables.go, pane_watch.go,
// pane_il_stack.go, and variables_*.go, watch_*.go and il_stack_*.go), which are each a Tree (tree.go,
// tree_*.go), StackPane, CoroutinesPane and BreakpointsPane (pane_stack.go, pane_coroutines.go and
// pane_breakpoints.go, which share stack_list.go), OutputPane (pane_output.go, output_log.go) and
// ConsolePane (pane_console.go, console_*.go). Each has a constructor, NewSourcePane(env *Env) and so on,
// which DefaultPanes calls; Config.Panes replaces the pane of a PaneID, and tuitest.TitlePanes makes the
// factories of panes that only draw their title, which is how a test leaves out the panes that it does
// not test. Three keys of the Source pane are in source_extras_*.go: gf opens a file of the program with a
// fuzzy picker, made of the one-shot prompt and a list that the pane draws in place of the file; gd goes to
// where the function that the cursor line names is declared, which the debuggee says (bag3l/functions); and
// v shows or hides the inline values, the current values of the variables that the lines of the selected
// frame's function assign (Config.InlineValues says whether they are shown from the start).
//
// # Rows
//
// The panes that show rows (a listing, the log, a list, a tree) share a Scroller (scroller.go), so that
// the navigation of spec 16.3 is written once: the pane says how many rows it has and draws the one that
// it is asked for, and the Scroller keeps the cursor and the window, carries out the nav.* actions with
// their counts, the wheel and the search ("/", "n", "N", Esc, "/pattern [2/10]" on the status bar), and
// draws the rows in view with the cursor and the matches painted. A pane embeds it or holds it; the
// documentation of Scroller says how it is used, and which actions it declines (search.next and cancel
// while there is no search, and left and right if the pane keeps them for itself). A log that keeps its
// last rows only (the Output pane, the Console) gives up the oldest with DropHead, which keeps the view of
// a reader who has scrolled up and what the search found. The three panes that are trees share a Tree,
// which keeps a Scroller over nodes that are fetched when they are opened, a page at a time.
//
// # Help
//
// The keys that open the help overlay (F1 and ?, in the default map) put a box on the screen, with a
// blank margin around it, that lists the key bindings in force for the focused pane: its own, then
// the navigation keys, then the global ones, each key of a binding with the letter first ("c, F5"),
// written as KeyLabel does ("Ctrl-w h/j/k/l", "PgDn", "Shift-F11"). It is generated from the KeyMap
// of the application, so a key that was remapped is the key that it shows. The overlay scrolls with
// the navigation keys when it is taller than the screen, and Esc, q and the keys that opened it close
// it; while it is open every other key is its own, and none reaches a pane, the console line or a
// command. "F1 help" is at the right of the status bar (App.HelpHint).
//
// # The configuration file
//
// Config.UserConfig takes the user's configuration file as package config read it (spec 14.1), and NewApp makes
// of it the key map, the theme, the layout to start with and whether the inline values of the Source pane are
// shown from the start (its setting inline_values sets Config.InlineValues). An entry of the keys section takes
// the place of the bindings of the key map that have its group, action and argument (the actions are fixed, and
// an entry changes their keys only; Config.KeyMap, or DefaultKeyMap, is the map it is applied to), so that the
// help overlay, which is generated from the map, lists the keys in force. The colors section is laid over the
// default looks of the roles (themeRoles has them), changing the fields that it says; NO_COLOR is stronger
// than the file, which loses its colors and keeps its attributes. The layout is the one to start with, unless
// Config.Layout names another.
//
// Package config checks what it can without this package, and what it cannot is checked here, in the same form
// (FILE:LINE: KEYS: message, a *config.Error at the value that is wrong): that an action exists, that a key is
// one, and the conflicts that KeyMap.Validate finds, said at the key of the file that is at fault, with the key
// sequences and the entries that they are in. All the mistakes are listed, not only the first. CheckUserConfig
// does this and nothing else, for a command to call before it touches the terminal, whatever the front end;
// NewApp makes the same check. The names that package config checks the file against (the groups, the panes,
// the layouts and the roles of the theme) are copies of the ones of this package, and a test says that they
// agree.
//
// # The mouse
//
// The mouse is on unless Config.NoMouse is set (the view asks the terminal for it). The root model
// makes the hit test: a click on the title row of a pane focuses it, and one on the label of a tab
// brings the tab to the front and focuses it; a click on the content of a pane focuses it, and
// offers the click to the pane, in the coordinates of its content area; the wheel is offered to the
// pane under the pointer, and the focus does not move. A pane that wants them implements
// MouseHandler: that is where a gutter click toggles a breakpoint, a click on a line places the cursor
// and a click on the arrow of a tree node expands it, and a pane that does not still has the focus
// when it is clicked. The mouse is ignored
// while the help overlay or a question is open, and on a screen that is too small to show the panes.
//
// # Running it
//
// An App is a tea.Model, and needs nothing else to run: tea.NewProgram(app).Run(), with a size
// from the terminal. The view asks for the alternate screen and for the mouse, which are fields of
// the view in Bubble Tea v2 and not options of the program. App.QuitResult says what quitting did
// to the debuggee, once the program has ended. The quit command ends the life of the application
// (App.Close: the subscription to the session ends, and the requests that panes have in flight are
// cancelled); the owner of a program that ended in another way calls Close when Run returns.
// tuitest.Program runs one in memory for the tests.
//
// bag3l --debug and bag3l --debug-attach (cmd/bag3l, tui_session.go) run it when Selection.UseTUI says so: both
// standard streams are terminals, and none of --no-tui, --exec and --json is given. The application is made
// before the session is started, so that it misses nothing. The program is given the context of the command
// (tea.WithContext), and the signals are the command's, not Bubble Tea's (tea.WithoutSignalHandler):
//
//   - SIGINT is the key Ctrl-C, which is how the terminal sends it while it is raw, and does not end the
//     debugger: the quit key does.
//   - SIGTERM and SIGHUP end the context, which kills the program and gives the terminal back before the
//     debuggee is ended and its directory is removed; the status is 128 plus the number of the signal.
//   - SIGQUIT gives the terminal back and is then taken as the process takes it, with the dump of its
//     goroutines.
//   - A panic of the application is caught by Bubble Tea, which restores the terminal and ends the program
//     with an error.
//
// NO_COLOR is honored by the theme (DefaultTheme, NoColor) and by the color profile of the program, which is
// colorprofile.Ascii then, so that nothing is drawn in a color and the attributes stay. The text that a
// launched debuggee writes comes on the pipes of its process, and goes to the Output pane through an
// OutputSink. The commands of --init are run in the console with an ExecMsg (source FILE), once the stop that
// they need has been fetched; when the configuration has startup commands (spec 14.1) they come first, and
// the script is a ScriptMsg that has them and the source command. The lines that the user types at the
// console are the History of the Config, which cmd/bag3l makes of the history file.
package tui
