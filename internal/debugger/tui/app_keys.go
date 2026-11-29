package tui

import (
	"context"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/dcaiafa/bag3l/internal/debugger/client"
	"github.com/dcaiafa/bag3l/internal/debugger/cmdlang"
	"github.com/dcaiafa/bag3l/internal/debugger/cmds"
)

// This file is the part of the root model that handles the keys: the three input states, the
// dispatch of an action to the root or to the focused pane, and the global actions.

// onKey handles a key press in whichever input state the application is in: the help overlay,
// while it is open, has the keys first, then a confirmation that waits for its answer, then the
// console line, then the key parser.
func (a *App) onKey(msg tea.KeyPressMsg) tea.Cmd {
	name := KeyName(msg.Key())
	a.flash = FlashMsg{}
	switch {
	case a.help != nil:
		return a.helpKey(name)
	case a.confirm != nil:
		return a.confirmKey(name)
	case a.input != InputNormal:
		return a.lineKey(name, msg)
	}
	return a.normalKey(name)
}

// normalKey handles a key of the Normal state: the parser makes actions of the keys, which are
// carried out or offered to the focused pane.
func (a *App) normalKey(name string) tea.Cmd {
	hadPending := !a.parser.Idle()
	if hadPending && name == "esc" {
		// Esc is how the keys typed so far, a count or the start of a chord, are given up: it is
		// not a cancel with a count, which would clear the search of the pane as well.
		a.parser.Reset()
		return nil
	}
	m := a.parser.Feed(name, a.focus)
	switch m.Kind {
	case MatchPending:
		return nil
	case MatchNone:
		if hadPending {
			a.flash = FlashMsg{Text: "no binding for " + m.Keys}
		}
		return nil
	}
	return a.dispatch(m.Actions)
}

// dispatch offers the actions of a key sequence in the order that the parser gave them. The first
// one that is carried out or handled ends it, and so does one that a pane did not handle but
// cannot decline (Action.MayDecline): that is how "n" is the next match of a search while the
// pane has one, and steps over when it declines.
func (a *App) dispatch(actions []Action) tea.Cmd {
	for _, act := range actions {
		handled, cmd := a.carryOut(act)
		if handled || !act.MayDecline {
			return cmd
		}
	}
	return nil
}

// carryOut carries out an action, which is the root model's if it is global and the focused
// pane's otherwise, and reports false if the pane declined it. The global actions that are about
// the cursor of a code view (breakpoints, the execution point) are offered to the focused pane
// first and then to the code pane of the mode, so that the key works from any pane; if neither takes
// it, the status bar says so, and the key sequence is done.
func (a *App) carryOut(act Action) (bool, tea.Cmd) {
	if act.Group != GroupGlobal {
		return a.panes[a.focus].Handle(act)
	}
	cmd, ok := a.global(act)
	if ok {
		return true, cmd
	}
	handled, cmd := a.panes[a.focus].Handle(act)
	if handled {
		return true, cmd
	}
	code := a.codePane()
	if code != a.focus {
		handled, cmd = a.panes[code].Handle(act)
		if handled {
			return true, cmd
		}
	}
	a.flash = FlashMsg{Text: "no code cursor to act on"}
	return true, nil
}

// codePane returns the pane that has the cursor of the code in the mode of the session.
func (a *App) codePane() PaneID {
	if a.session.Mode() == client.ModeIL {
		return PaneDisassembly
	}
	return PaneSource
}

// global carries out the global actions that the root model does by itself, and reports false for
// the others.
func (a *App) global(act Action) (tea.Cmd, bool) {
	switch act.ID {
	case ActCommand:
		a.enterCommand()
	case ActContinue, ActStepOver, ActStepInto, ActStepOut:
		return a.stepKey(act), true
	case ActPause:
		return a.pause(), true
	case ActRestart:
		return a.restartKey(), true
	case ActMode:
		mode := client.ModeIL
		if a.session.Mode() == client.ModeIL {
			mode = client.ModeSource
		}
		a.session.SetMode(mode) // The layout follows the notification of the change.
	case ActFrameUp, ActFrameDown:
		a.moveFrame(act)
	case ActCoroutineNext, ActCoroutinePrev:
		return a.moveCoroutine(act), true
	case ActFocusNext, ActFocusPrev, ActFocusDir, ActFocusNumber:
		a.flash.Text = a.moveFocus(act)
	case ActZoom:
		a.toggleZoom()
	case ActRedraw:
		return tea.ClearScreen, true
	case ActQuit:
		// The question says what quitting does here, and is the only one: the executor does not ask again.
		a.askConfirm(a.quitQuestion(), func() tea.Cmd { return a.execute("quit", cmdQuit, true) })
	case ActHelp:
		a.openHelp()
	default:
		return nil, false
	}
	return nil, true
}

// quitQuestion words the question that the quit key asks, by what quitting does in this mode and
// state: in launch mode it ends the program, if it is alive; in attach mode it leaves the debuggee
// running, and a program that is stopped is let go, which the executor asks about with the question
// that this one is, so that the user is asked once (the quit command that is typed is not asked: the
// executor does, if it has to).
func (a *App) quitQuestion() string {
	st := a.session.State()
	live := st.Kind != client.StateExited && st.Kind != client.StateDisconnected
	switch {
	case a.env.launched && live:
		return "Quit the debugger and end the program?"
	case a.env.launched:
		// Nothing to end: the program has ended.
	case st.Kind == client.StateStopped:
		return confirmQuestion(cmds.ConfirmationNeeded{Command: "quit", Action: cmds.ConfirmDetachStopped})
	case live:
		return "Quit the debugger? The program keeps running."
	}
	return "Quit the debugger?"
}

// again says what the key that starts the session again does now: the command that it runs
// (restart in launch mode, reconnect in attach mode), and whether it can be run. A program that
// the debugger launched can be started again when it has ended or its debuggee has gone, and a
// connection can be made again when there is none.
func (a *App) again() (command string, ok bool) {
	kind := a.session.State().Kind
	if a.env.launched {
		return "restart", kind == client.StateExited || kind == client.StateDisconnected
	}
	return "reconnect", kind == client.StateDisconnected
}

// restartKey runs restart or reconnect, as if it was typed, if the session has ended; it says on
// the status bar that it has not otherwise. restart is for a program that is alive too, but the
// key is not: the command is typed for that, so that the program is not ended by a key that was
// pressed by mistake.
func (a *App) restartKey() tea.Cmd {
	command, ok := a.again()
	switch {
	case ok:
		return a.runLine(command, false, false)
	case a.env.launched:
		a.flash = FlashMsg{Text: `the program is alive: ":restart" ends it and starts it again`, Error: true}
	case a.session.State().Kind == client.StateExited:
		a.flash = FlashMsg{Text: "the program has exited: there is no debuggee to connect to", Error: true}
	default:
		a.flash = FlashMsg{Text: "the connection to the debuggee is open", Error: true}
	}
	return nil
}

// stepKey continues or steps, by the granularity of the mode: a line in source mode, an
// instruction in IL mode. The call goes to the session, and what the program does next arrives as
// notifications.
func (a *App) stepKey(act Action) tea.Cmd {
	s := a.session
	g := client.GranularityLine
	if s.Mode() == client.ModeIL {
		g = client.GranularityInstruction
	}
	a.rememberStep(act)
	switch act.ID {
	case ActContinue:
		return a.resume("continue", s.Continue)
	case ActStepOver:
		return a.resume("next", func(ctx context.Context) error { return s.Next(ctx, g) })
	case ActStepInto:
		return a.resume("step", func(ctx context.Context) error { return s.StepIn(ctx, g) })
	}
	return a.resume("finish", s.StepOut)
}

// stepCommands are the commands that the keys that step are: by line in source mode, and by
// instruction in IL mode (the second name). Continue is not one of them: an empty line does not
// repeat it.
var stepCommands = map[ActionID][2]string{
	ActStepOver: {"next", "nexti"},
	ActStepInto: {"step", "stepi"},
	ActStepOut:  {"finish", "finish"},
}

// rememberStep makes a step that a key made the command that an empty line at the prompt repeats, as
// if it had been typed (spec 16.3: Enter on an empty prompt repeats the last stepping command).
func (a *App) rememberStep(act Action) {
	names, ok := stepCommands[act.ID]
	if !ok {
		return
	}
	name := names[0]
	if a.session.Mode() == client.ModeIL {
		name = names[1]
	}
	cmd, err := cmdlang.ParseLine(name)
	if err != nil || cmd == nil {
		return
	}
	spec, ok := cmdlang.Lookup(cmd.Name)
	if ok && spec.Repeatable {
		a.lastCmd = cmd
	}
}

// resume returns the command that makes a request that runs the program, if the program is
// stopped; the failure of the request is shown on the status bar.
func (a *App) resume(op string, call func(ctx context.Context) error) tea.Cmd {
	st := a.session.State()
	if st.Kind != client.StateStopped {
		a.flash = FlashMsg{Text: SanitizeText((&client.StateError{Op: op, State: st}).Error()), Error: true}
		return nil
	}
	a.executor.ClearView()
	ctx := a.env.life
	return flashOnError(func() error { return call(ctx) })
}

// flashOnError returns a command that runs f, and shows its error on the status bar.
func flashOnError(f func() error) tea.Cmd {
	return func() tea.Msg {
		err := f()
		if err == nil {
			return nil
		}
		return FlashMsg{Text: SanitizeText(err.Error()), Error: true}
	}
}

// pause is Ctrl-C, which never reaches the debuggee (spec 14): it ends the commands that wait for the
// program, and pauses the program if it runs. At a stop it ends the evaluations that panes have in
// flight (Env.Async): their contexts are cancelled, and the debuggee is asked to end the one that
// is running, with the pause that it takes for that, as the executor does for print; the program
// stays stopped.
func (a *App) pause() tea.Cmd {
	for _, cancel := range a.running {
		cancel()
	}
	switch a.session.State().Kind {
	case client.StateRunning:
		return a.sendPause()
	case client.StateStopped:
		if a.env.cancelAsync() {
			return a.sendPause()
		}
	}
	return nil
}

// sendPause returns the command that sends the pause, which the failure of is shown on the status bar.
func (a *App) sendPause() tea.Cmd {
	s, ctx := a.session, a.env.life
	return flashOnError(func() error { return s.Pause(ctx) })
}

// moveFrame selects the frame above (the caller) or below (the callee), as many as the count says.
func (a *App) moveFrame(act Action) {
	st := a.session.State()
	if st.Kind != client.StateStopped {
		a.flash = FlashMsg{Text: SanitizeText((&client.StateError{Op: "frame", State: st}).Error()), Error: true}
		return
	}
	frames := len(a.session.Stack().Frames)
	if frames == 0 {
		a.flash = FlashMsg{Text: "no frames"}
		return
	}
	n := max(act.Count, 1)
	if act.ID == ActFrameDown {
		n = -n
	}
	sel := a.session.Selection().Frame
	next := min(max(sel+n, 0), frames-1)
	if next == sel {
		a.flash = FlashMsg{Text: "no frame there"}
		return
	}
	err := a.session.SelectFrame(next)
	if err != nil {
		a.flash = FlashMsg{Text: SanitizeText(err.Error()), Error: true}
		return
	}
	a.executor.ClearView()
}

// moveCoroutine selects the next or the previous coroutine that has not exited, wrapping around.
func (a *App) moveCoroutine(act Action) tea.Cmd {
	st := a.session.State()
	if st.Kind != client.StateStopped {
		a.flash = FlashMsg{Text: SanitizeText((&client.StateError{Op: "coroutine", State: st}).Error()), Error: true}
		return nil
	}
	var live []int
	for _, c := range a.session.Coroutines() {
		if !c.Exited {
			live = append(live, c.ID)
		}
	}
	if len(live) == 0 {
		a.flash = FlashMsg{Text: "no coroutines"}
		return nil
	}
	cur := a.session.Selection().Coroutine
	at := -1
	for i, id := range live {
		if id == cur {
			at = i
		}
	}
	next := live[0]
	switch {
	case at >= 0 && act.ID == ActCoroutineNext:
		next = live[(at+1)%len(live)]
	case act.ID == ActCoroutinePrev:
		next = live[(max(at, 0)+len(live)-1)%len(live)]
	}
	if next == cur {
		a.flash = FlashMsg{Text: "there is no other coroutine"}
		return nil
	}
	s, ctx := a.session, a.env.life
	a.executor.ClearView()
	return flashOnError(func() error { return s.SelectCoroutine(ctx, next) })
}

// enterCommand moves to the Command state: the console is on the screen, in front of the Output
// pane (frontOf does that while the state lasts), and the line starts empty, with the prompt.
func (a *App) enterCommand() {
	a.input = InputCommand
	a.showSlotOf(PaneConsole)
	a.line.reset(a.prompt, "", promptHooks{})
	a.fitLine()
}

// openPrompt opens the one-shot prompt that a pane asked for, on the console line. If another prompt
// or a question is open, the request is refused and the pane is told, with Cancel.
func (a *App) openPrompt(msg PromptMsg) tea.Cmd {
	if a.input != InputNormal || a.confirm != nil {
		a.flash = FlashMsg{Text: "a prompt is open already"}
		if msg.Cancel == nil {
			return nil
		}
		return msg.Cancel()
	}
	a.closeHelp() // The prompt is to be seen.
	a.input = InputPrompt
	a.parser.Reset()
	a.showSlotOf(PaneConsole)
	a.line.reset(SanitizeText(msg.Label), SanitizeText(msg.Initial), promptHooks{submit: msg.Submit, cancel: msg.Cancel, change: msg.Change})
	a.fitLine()
	return nil
}

// leaveLine returns to the Normal state, and takes the line away.
func (a *App) leaveLine() {
	a.input = InputNormal
	a.line.reset("", "", promptHooks{})
}

// cancelLine is Esc on the console line: it returns to the Normal state, and tells the pane whose
// prompt it was, if it was one, that it ended without an answer.
func (a *App) cancelLine() tea.Cmd {
	cancel := a.line.hooks.cancel
	a.leaveLine()
	if cancel == nil {
		return nil
	}
	return cancel()
}

// lineKey handles a key of the Command and the prompt states: Esc leaves, Enter runs the line or
// hands it to the pane that asked for it, the function keys (in the Command state) and Ctrl-C keep
// their global meaning, and the rest edits the line, but for the keys that the Console pane takes
// (lineKeys). In a one-shot prompt Ctrl-C is Esc, and the function keys do nothing: spec 16.3 gives
// them their meaning in the Command state, where the line is the console's.
func (a *App) lineKey(name string, msg tea.KeyPressMsg) tea.Cmd {
	switch {
	case name == "esc", name == "ctrl+c" && a.input == InputPrompt:
		return a.cancelLine()
	case name == "enter":
		return a.submitLine()
	case isFunctionKey(name) && a.input == InputPrompt:
		return nil
	case isFunctionKey(name), name == "ctrl+c":
		actions, _ := a.km.Resolve([]string{name}, PaneConsole, 0)
		for _, act := range actions {
			if act.Group == GroupGlobal {
				_, cmd := a.carryOut(act)
				return cmd
			}
		}
	}
	if a.input == InputCommand {
		cmd, ok := a.lineAction(name)
		if ok {
			return cmd
		}
	}
	return a.editLine(msg)
}

// lineKeys are the keys of the console line that the Console pane takes in the Command state, if it
// is a LineHandler, and the action that each is.
var lineKeys = map[string]ActionID{
	"up":     ActLineHistoryPrev,
	"down":   ActLineHistoryNext,
	"ctrl+r": ActLineHistorySearch,
	"tab":    ActLineComplete,
}

// lineAction offers the key to the Console pane, if it is one of lineKeys and the pane is a
// LineHandler, and carries out the edit that it answers with. It reports whether the pane took the key.
func (a *App) lineAction(name string) (tea.Cmd, bool) {
	id, ok := lineKeys[name]
	if !ok {
		return nil, false
	}
	h, ok := a.panes[PaneConsole].(LineHandler)
	if !ok {
		return nil, false
	}
	edit, cmd := h.HandleLine(Action{ID: id, Keys: name}, LineState{Text: a.line.value(), Cursor: a.line.cursorByte()})
	if edit != nil {
		a.line.setText(edit.Text, edit.Cursor)
	}
	return cmd, true
}

// onLineEdit makes an edit that a command asked for with Env.EditLine, if the line is still in the
// Command state with the text that it was made for.
func (a *App) onLineEdit(msg LineEditMsg) {
	if a.input != InputCommand || a.line.value() != msg.Base {
		return
	}
	a.line.setText(msg.Text, msg.Cursor)
}

// editLine gives a key, or a paste, to the text input of the line, and tells the prompt that asked
// for it, if there is one and the text changed.
func (a *App) editLine(msg tea.Msg) tea.Cmd {
	before := a.line.value()
	cmd := a.line.update(msg)
	after := a.line.value()
	change := a.line.hooks.change
	if a.input != InputPrompt || change == nil || after == before {
		return cmd
	}
	return tea.Batch(cmd, change(after))
}

// submitLine is Enter on the console line.
func (a *App) submitLine() tea.Cmd {
	text := a.line.value()
	if a.input == InputPrompt {
		submit := a.line.hooks.submit
		a.leaveLine()
		if submit == nil {
			return nil
		}
		return submit(text)
	}
	a.line.reset(a.prompt, "", promptHooks{}) // The Command state stays, with a line to type the next command in.
	a.fitLine()
	return a.runLine(text, true, false)
}

// isFunctionKey reports whether the key name is that of a function key, with or without shift.
func isFunctionKey(name string) bool {
	name = strings.TrimPrefix(name, "shift+")
	if len(name) < 2 || name[0] != 'f' {
		return false
	}
	_, err := strconv.Atoi(name[1:])
	return err == nil
}
