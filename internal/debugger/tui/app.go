package tui

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/dcaiafa/bag3l/internal/debugger/client"
	"github.com/dcaiafa/bag3l/internal/debugger/cmdlang"
	"github.com/dcaiafa/bag3l/internal/debugger/cmds"
	"github.com/dcaiafa/bag3l/internal/debugger/config"
)

// Config is the input to NewApp. It is not retained.
type Config struct {
	// Session is the debugging session, and Executor runs the commands against it. Both are
	// required, and the application closes neither. NewApp subscribes to the session at once, so
	// make the application before Session.Start, as line mode does.
	Session  Session
	Executor Executor

	// Subscribe makes the subscription to the notifications of Session, and is called again when
	// the session drops it for lagging. Nil means that Session has a method Subscribe() that
	// returns a *client.Subscription, as a *client.Session does. A function that returns a nil
	// Subscription, or one with no channel, makes an application that listens to nothing: its
	// owner delivers the notifications as NotificationMsg, which is what the synchronous harness
	// of package tuitest does.
	Subscribe func() Subscription

	// KeyMap is the key bindings: DefaultKeyMap if nil.
	KeyMap *KeyMap

	// Theme is the paints: DefaultTheme if nil.
	Theme *Theme

	// Layout is the name of the layout to start with (LayoutNames). If it is empty the layout
	// is that of the mode of the session: LayoutIL in IL mode, LayoutDefault otherwise.
	Layout string

	// UserConfig is the configuration file of the user as config.Load read it (spec 14.1), or nil if the
	// application is to have no file's settings. Its keys section is applied to the key map (the one of
	// KeyMap, or DefaultKeyMap), its colors section is laid over the default theme (Theme must be nil), and
	// its layout is the one to start with if Layout is empty, and its inline_values setting turns InlineValues
	// on (a file that says false does not turn it off). NewApp refuses a file that the TUI cannot make these
	// of, with the error that CheckUserConfig returns, which a command calls before it touches the terminal.
	UserConfig *config.Config

	// Prompt is the label of the console line in the Command state: "(b3db) " if empty. The console
	// writes it before the commands that it echoes (Env.PromptText).
	Prompt string

	// Addr is the text for the connection in the status bar: the address of the debuggee.
	Addr string

	// Launched says that the debugger started the debuggee (bag3l --debug) and did not attach to it
	// (bag3l --debug-attach): only then has the program a standard input that the debugger writes to (spec
	// 14, the launch-mode extras), and the Output pane asks for a line for it only if this is set
	// (Env.Launched). It is false by default, which is the attach mode.
	Launched bool

	// InlineValues shows the inline values of the Source pane from the start (spec 16.2): after a stop, the lines
	// of the function that the selected frame is in that assign variables show their current values at their
	// end, dimmed. It is false by default, and is set by the inline_values setting of UserConfig; the key of
	// ActInlineValues turns them on and off while the application runs.
	InlineValues bool

	// Panes replaces the pane of a PaneID with the one that its factory makes: the panes of
	// DefaultPanes are the rest.
	Panes map[PaneID]PaneFactory

	// History keeps the lines that the user types at the console between runs of the debugger: the
	// console starts with its lines, and adds to it. Nil is a history that lasts as long as the
	// application.
	History History

	// NoMouse turns the mouse off (spec 16.3 has it on by default): the terminal is not asked to
	// report it, so that its own selection and wheel work, and the mouse messages that do come are
	// ignored.
	NoMouse bool
}

var _ tea.Model = (*App)(nil)

// DefaultPrompt is Config.Prompt when it is empty, which is the prompt of line mode.
const DefaultPrompt = "(b3db) "

// App is the root model of the TUI, a tea.Model (give it to tea.NewProgram). It owns the chrome:
// the layout and the borders, the focus, the tab that is in front in each slot of tabs, the zoom,
// the status bar, the console line, the help overlay and the confirmations; resolves the keys of
// the Normal input state into actions, which it carries out or offers to the focused pane; makes
// the hit test of the mouse; carries the notifications of the session to the panes as messages; and
// moves the stop epoch that decides which answers to the panes' requests are still good. The panes
// draw their content (Pane).
//
// An App is used from one goroutine, the program's, except for the methods that say otherwise.
type App struct {
	session  Session
	executor Executor
	km       *KeyMap
	parser   *KeyParser
	theme    *Theme
	env      *Env
	prompt   string
	addr     string
	againKey string // The label of the key that restarts or reconnects, for the status bar.

	panes map[PaneID]Pane

	// The screen: the size, the layout placed on it, the zoom, and the state of the user that the
	// layout does not hold (see Screen).
	w, h     int
	layout   string
	screen   *Screen // The layout placed on the terminal, whole.
	zoomed   bool
	zoomPane PaneID  // The pane whose slot is zoomed: any pane of the slot.
	zscreen  *Screen // screen.Zoom, while zoomed.
	focus    PaneID  // The pane with the focus in the Normal state, which is on the screen.
	pushed   PaneID  // The pane that was last told that it has the focus.
	front    map[PaneID]PaneID
	sizes    map[PaneID][2]int
	areas    map[PaneID]sentArea // What each pane was last told of its place (AreaMsg).
	consoleW int                 // The width of the content area of the slot of the console.

	// The input.
	input    InputState
	line     *promptLine
	confirm  *confirmation
	flash    FlashMsg
	help     *helpOverlay // The help overlay, while it is open: it has the keys and the mouse.
	helpHint string       // What the status bar says of the help ("F1 help"): see HelpHint.
	noMouse  bool

	// The commands that were run from the prompt, or by a pane.
	lastCmd *cmdlang.Command // What an empty line repeats.
	running map[int]context.CancelFunc
	runs    int
	quit    cmds.Quit

	// The session.
	subscribe func() Subscription
	sub       Subscription
	subGen    int
	lastKind  client.StateKind
	lastMode  client.Mode
	fetching  bool // The program stopped, and the Stopped that says that its stack is fetched has not come.
	closed    bool

	// stopped says that the program was stopped when the application subscribed to the session: no
	// notification tells of that stop (ResyncMsg.Stopped).
	stopped bool
}

// NewApp returns an application for the session of cfg. It subscribes to the session at once, so
// that nothing that happens after it returns is missed, and makes the panes with their
// factories; the size of the screen is that of the first tea.WindowSizeMsg.
func NewApp(cfg Config) (*App, error) {
	if cfg.Session == nil || cfg.Executor == nil {
		return nil, errors.New("tui: an application needs a session and an executor")
	}
	cfg, userErr := withUserConfig(cfg)
	if userErr != nil {
		return nil, userErr
	}
	subscribe := cfg.Subscribe
	if subscribe == nil {
		s, ok := cfg.Session.(interface{ Subscribe() *client.Subscription })
		if !ok {
			return nil, errors.New("tui: the session has no Subscribe() *client.Subscription: set Config.Subscribe")
		}
		subscribe = func() Subscription { return s.Subscribe() }
	}
	a := &App{
		session:   cfg.Session,
		executor:  cfg.Executor,
		km:        cfg.KeyMap,
		theme:     cfg.Theme,
		prompt:    cfg.Prompt,
		addr:      SanitizeText(cfg.Addr),
		noMouse:   cfg.NoMouse,
		panes:     make(map[PaneID]Pane),
		front:     make(map[PaneID]PaneID),
		sizes:     make(map[PaneID][2]int),
		areas:     make(map[PaneID]sentArea),
		line:      newPromptLine(),
		running:   make(map[int]context.CancelFunc),
		subscribe: subscribe,
	}
	if a.km == nil {
		a.km = DefaultKeyMap()
	}
	if a.theme == nil {
		a.theme = DefaultTheme()
	}
	if a.prompt == "" {
		a.prompt = DefaultPrompt
	}
	a.parser = NewKeyParser(a.km)
	a.helpHint = helpHintOf(a.km)
	a.againKey = againKeyOf(a.km)
	a.env = newEnv(a.session, a.executor, a.theme, a.prompt, cfg.Launched, cfg.History)
	a.env.visible = a.isVisible
	a.env.inlineValues = cfg.InlineValues

	// Subscribe first, and then read the session: a change in between is delivered too.
	a.sub = a.subscribe()
	a.lastKind, a.lastMode = a.session.State().Kind, a.session.Mode()
	a.stopped = a.lastKind == client.StateStopped
	err := a.start(cfg)
	if err != nil {
		a.Close()
		return nil, err
	}
	return a, nil
}

// start makes the panes and places the layout of the config: what NewApp does that can fail.
func (a *App) start(cfg Config) error {
	factories := DefaultPanes()
	for id, factory := range cfg.Panes {
		if factory != nil {
			factories[id] = factory
		}
	}
	for _, id := range focusablePanes {
		pane := factories[id](a.env)
		if pane.ID() != id {
			return fmt.Errorf("tui: the factory of the %s pane made the %s pane", id, pane.ID())
		}
		a.panes[id] = pane
	}
	a.layout = cfg.Layout
	if a.layout == "" {
		a.layout = layoutOf(a.lastMode)
	}
	scr, err := Arrange(a.layout, 0, 0)
	if err != nil {
		return err
	}
	a.screen = scr
	a.focus = PaneSource // The first pane in the reading order of every layout; relayout moves it if the layout has none.
	a.syncFocus()
	return nil
}

// layoutOf returns the layout that goes with a mode.
func layoutOf(m client.Mode) string {
	if m == client.ModeIL {
		return LayoutIL
	}
	return LayoutDefault
}

// Init starts listening to the session, and has the panes read its state. The notifications that the
// session made since NewApp subscribed (the program was started, and stopped at its entry) are in the
// subscription, and come after it.
func (a *App) Init() tea.Cmd {
	return tea.Batch(listen(a.sub, a.subGen), a.broadcast(ResyncMsg{Stopped: a.stopped}))
}

// Update handles a message: see the files of the package for each part of it.
func (a *App) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmd := a.update(msg)
	cmd = tea.Batch(cmd, a.applyRequests())
	a.syncFocus()
	return a, tea.Batch(cmd, a.syncAreas())
}

// applyRequests carries out what the panes asked of the root with Env.Prompt, Env.PromptWith and
// Env.Focus while the message was handled, in the order that they asked, as the messages that they
// stand for are carried out when they arrive; and what that makes them ask, which is only what a
// callback of a refused prompt may. The request is carried out before the next message is handled,
// which is the point of it: the keys that a terminal sends in one burst arrive as messages one behind
// the other, and the message of a command comes behind them all. A prompt that opened with the
// message of a command would have the keys that were typed behind "/" handled in the Normal state, one
// of them a command to step, or to quit.
func (a *App) applyRequests() tea.Cmd {
	var batch []tea.Cmd
	for len(a.env.requests) > 0 {
		pending := a.env.requests
		a.env.requests = nil
		for _, msg := range pending {
			batch = append(batch, a.update(msg))
		}
	}
	return tea.Batch(batch...)
}

func (a *App) update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		a.w, a.h = msg.Width, msg.Height
		a.relayout()
		return nil
	case tea.KeyPressMsg:
		return a.onKey(msg)
	case tea.KeyReleaseMsg:
		return nil
	case tea.MouseMsg:
		return a.onMouse(msg)
	case tea.PasteMsg:
		if a.input != InputNormal && a.help == nil {
			return a.editLine(msg)
		}
		return nil

	case NotificationMsg:
		cmd := a.onNotifications(msg.Notifications)
		if !msg.bridged {
			return cmd // Not the bridge's: nothing was taken from the subscription, so there is nothing to wait for again.
		}
		return tea.Batch(cmd, listen(a.sub, a.subGen))
	case SubscriptionEndedMsg:
		return a.onSubscriptionEnded(msg)
	case ResponseMsg:
		if msg.from != a.env {
			return nil // Only Env makes an answer: this one answers nothing, and is not counted.
		}
		// Counted after the pane had its chance to ask for more, so that the count is never zero in between.
		defer a.env.answered(msg)
		pane, ok := a.panes[msg.Pane]
		if !ok || !a.env.accept(msg) {
			return nil
		}
		return pane.Update(msg)

	case PromptMsg:
		return a.openPrompt(msg)
	case LineEditMsg:
		a.onLineEdit(msg)
		return nil
	case FlashMsg:
		a.flash = FlashMsg{Text: SanitizeText(msg.Text), Error: msg.Error}
		return nil
	case ExecMsg:
		return a.runLine(msg.Line, false, msg.Confirmed)
	case FocusMsg:
		if !a.focusPane(msg.Pane) {
			a.flash = FlashMsg{Text: fmt.Sprintf("the %s pane is not on the screen at this size", msg.Pane)}
		}
		return nil
	case EchoMsg:
		// Env.Echo makes the text safe, and so does the root, as it does for a flash: a pane that
		// makes the message itself must not be able to get text of the debuggee past it.
		return a.broadcast(EchoMsg{Text: SanitizeText(msg.Text)})
	case GotoMsg:
		msg.File, msg.Address = SanitizeText(msg.File), SanitizeText(msg.Address)
		return a.broadcast(msg)
	case commandDoneMsg:
		return a.onCommandDone(msg)
	}
	return a.broadcast(msg)
}

// broadcast delivers a message to every pane, and returns their commands.
func (a *App) broadcast(msg tea.Msg) tea.Cmd {
	batch := make([]tea.Cmd, 0, len(focusablePanes))
	for _, id := range focusablePanes {
		batch = append(batch, a.panes[id].Update(msg))
	}
	return tea.Batch(batch...)
}

// onNotifications delivers the notifications that the bridge brought, one at a time, in the order
// that the session made them, and returns the commands that the panes made of them.
func (a *App) onNotifications(list []client.Notification) tea.Cmd {
	cmds := make([]tea.Cmd, 0, len(list))
	for _, n := range list {
		cmds = append(cmds, a.onNotification(n))
	}
	return tea.Batch(cmds...)
}

// onNotification moves the epoch when what the panes show is not what it was, follows the mode, and
// delivers the notification, with its text sanitized, to the panes. The epoch moves first, so
// that what the panes ask for in answer to it is about the new state. It moves when the program
// resumes, stops, exits or loses the connection, and when the user selects another coroutine or frame.
// A stop moves it once, at the StateChanged that says that the program stopped: the SelectionChanged
// that publishes the stack of the stop, and the Stopped that says that it is all fetched, do not, so
// that what a pane asks for at them is answered.
func (a *App) onNotification(n client.Notification) tea.Cmd {
	n = sanitizeNotification(n)
	switch n := n.(type) {
	case client.StateChanged:
		if n.State.Kind != a.lastKind {
			a.lastKind = n.State.Kind
			a.fetching = n.State.Kind == client.StateStopped
			a.env.bump()
		}
	case client.Stopped:
		a.fetching = false
	case client.SelectionChanged:
		if !a.fetching {
			a.env.bump()
		}
	case client.Disconnected:
		a.fetching = false
		a.env.bump()
	case client.ModeChanged:
		a.onMode(n.Mode)
	}
	return a.broadcast(n)
}

// onMode follows a change of the mode of the session with the layout: IL mode shows the il
// layout, and source mode leaves it for the default one. Another layout that the user chose stays.
func (a *App) onMode(m client.Mode) {
	if m == a.lastMode {
		return
	}
	a.lastMode = m
	switch {
	case m == client.ModeIL:
		a.useLayout(LayoutIL)
	case a.layout == LayoutIL:
		a.useLayout(LayoutDefault)
	}
}

// onSubscriptionEnded subscribes again if the session dropped the subscription because the program
// did not keep up with it, and has the panes read the state from the session, since the
// notifications that it missed are gone. Any other end is the session's: there is nothing to
// listen to.
func (a *App) onSubscriptionEnded(msg SubscriptionEndedMsg) tea.Cmd {
	if a.closed || msg.gen != a.subGen {
		return nil
	}
	if !errors.Is(msg.Err, client.ErrLagged) {
		a.sub = nil
		return nil
	}
	a.subGen++
	a.sub = a.subscribe() // Before the state is read.
	a.lastKind = a.session.State().Kind
	a.fetching = false
	a.env.bump()
	a.onMode(a.session.Mode())
	a.flash = FlashMsg{Text: "the debugger missed some events, and read the state again"}
	return tea.Batch(listen(a.sub, a.subGen), a.broadcast(ResyncMsg{}))
}

// View draws the frame: the panes in their slots with their borders, tabs and titles, the status
// bar, and the console line, or the message of a terminal that is too small, and, while the help
// overlay is open, the overlay and nothing else. The real cursor is on the console line in the
// Command and the prompt states, and hidden in the Normal one and while the overlay is open. The
// view asks for the alternate screen, and for the mouse unless Config.NoMouse is set.
func (a *App) View() tea.View {
	if a.w <= 0 || a.h <= 0 {
		return tea.NewView("")
	}
	scr := a.current()
	var v tea.View
	switch {
	case scr.Class() == SizeTooSmall:
		v = tea.NewView(TooSmallFrame(a.w, a.h, a.theme))
	case a.help != nil:
		v = tea.NewView(a.overlayHelp())
	default:
		v = tea.NewView(Compose(a.w, a.h, a.regions(scr), a.theme))
		v.Cursor = a.cursor(scr)
	}
	v.AltScreen = true
	if !a.noMouse {
		v.MouseMode = tea.MouseModeCellMotion
	}
	return v
}

// regions returns what to draw for each slot of the screen.
func (a *App) regions(scr *Screen) []Region {
	focus := a.effectiveFocus()
	title := func(id PaneID) string { return a.panes[id].Title() }
	regions := make([]Region, 0, len(scr.Slots()))
	for i, slot := range scr.Slots() {
		content := slot.Content()
		r := Region{Rect: slot.Rect}
		if !slot.Focusable() {
			r.Lines = []string{a.statusLine(content.W)}
			regions = append(regions, r)
			continue
		}
		front := a.frontOf(slot)
		r.Tabs = scr.Tabs(i, front, title)
		r.Focused = slices.Contains(slot.Panes, focus)
		r.Lines = strings.Split(a.panes[front].View(), "\n")
		if slices.Contains(slot.Panes, PaneConsole) && content.H > 0 {
			// The last row of the slot of the console is the console line, and the panes of
			// the slot have the rows above it.
			rows := content.H - 1
			r.Lines = r.Lines[:min(len(r.Lines), rows)]
			for len(r.Lines) < rows {
				r.Lines = append(r.Lines, "")
			}
			r.Lines = append(r.Lines, a.consoleLine())
		}
		regions = append(regions, r)
	}
	return regions
}

// consoleLine returns the console line: the prompt, as it is in the Normal state, or the label
// and the text of the Command and prompt states.
func (a *App) consoleLine() string {
	if a.input == InputNormal {
		return " " + a.theme.Dim.Apply(a.prompt)
	}
	return " " + a.theme.Accent.Apply(a.line.shown) + a.line.view()
}

// cursor returns the real cursor, on the console line, or nil if it is not to be shown.
func (a *App) cursor(scr *Screen) *tea.Cursor {
	if a.input == InputNormal || a.confirm != nil {
		return nil
	}
	i, ok := scr.SlotOf(PaneConsole)
	if !ok || scr.Slots()[i].Content().Empty() {
		return nil
	}
	c := scr.Slots()[i].Content()
	return tea.NewCursor(c.X+1+ansi.StringWidth(a.line.shown)+a.line.cursorX(), c.Y+c.H-1)
}

// The state of the application, for the code that tests or diagnoses it.

// Focus returns the pane that has the focus in the Normal input state.
func (a *App) Focus() PaneID { return a.focus }

// Input returns the input state.
func (a *App) Input() InputState { return a.input }

// Zoomed returns the pane that was focused when the zoom began, and whether the screen is zoomed.
func (a *App) Zoomed() (PaneID, bool) { return a.zoomPane, a.zoomed }

// LayoutName returns the name of the layout.
func (a *App) LayoutName() string { return a.layout }

// Front returns the pane that is in front in the slot that holds the pane id, which is id itself
// unless the slot has tabs.
func (a *App) Front(id PaneID) PaneID {
	i, ok := a.screen.SlotOf(id)
	if !ok {
		return id
	}
	return a.frontOf(a.screen.Slots()[i])
}

// HelpHint returns what the status bar says of the help, at its right: the label of the key that
// opens the overlay and "help" ("F1 help" in the default key map), or nothing if no key does.
func (a *App) HelpHint() string { return a.helpHint }

// Outstanding is Env.Outstanding: safe to call from any goroutine.
func (a *App) Outstanding() int64 { return a.env.Outstanding() }

// StaleDropped is Env.StaleDropped.
func (a *App) StaleDropped() int64 { return a.env.StaleDropped() }

// Close ends the life of the application: it ends the subscription to the session, and cancels the
// context of the requests that panes have in flight (Env.Async and Env.Call) and of the commands
// that wait for the program. It does not close the session or the executor, which are its owner's.
// The quit command does it when the program ends that way, and the owner of a program that ended in
// another (the program was killed, a signal ended it) calls it when Run returns; it may be called
// more than once.
func (a *App) Close() {
	if a.closed {
		return
	}
	a.closed = true
	if a.sub != nil {
		a.sub.Unsubscribe()
		a.sub = nil
	}
	for _, cancel := range a.running {
		cancel()
	}
	a.env.end()
}

// QuitResult returns what the quit command did to the debuggee, once the program ended: Killed if
// it was alive and was told to end, Detached if it was left running. Launch mode needs it for its
// exit status.
func (a *App) QuitResult() cmds.Quit { return a.quit }
