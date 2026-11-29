package tui

import (
	"context"
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/dcaiafa/bag3l/internal/debugger/cmdlang"
	"github.com/dcaiafa/bag3l/internal/debugger/cmds"
)

// This file is the part of the root model that runs command lines, which come from the prompt of
// the Command state or from a pane (Env.Exec), and that asks for the user's consent.

// cmdQuit is the command that quitting runs, made as the parser would make it.
var cmdQuit = &cmdlang.Command{Name: "quit", Args: cmdlang.NoArgs{}, Raw: "quit"}

// commandDoneMsg is the end of a command that the root model ran with the executor.
type commandDoneMsg struct {
	id   int
	line string
	cmd  *cmdlang.Command
	res  cmds.Result
	err  error
}

// runLine runs a command line, which is echoed to the console first: layout and focus are the
// root model's, and the others go to the executor, on a goroutine of their own, so that a command
// that waits for the program does not hold the interface. An empty line repeats the last stepping
// command or list (spec 15), which a key that steps sets as well (rememberStep). typed says that
// the user typed the line at the prompt, and not that a pane asked for it (CommandMsg.Typed), and
// confirmed that what the command asks to be confirmed is agreed to already (ExecMsg.Confirmed).
func (a *App) runLine(line string, typed, confirmed bool) tea.Cmd {
	echo := a.broadcast(CommandMsg{Line: SanitizeText(line), Typed: typed})
	cmd, err := cmdlang.ParseLine(line)
	if err != nil {
		return tea.Batch(echo, a.finish(line, nil, err))
	}
	repeated := cmd == nil
	if repeated {
		if strings.TrimSpace(line) != "" || a.lastCmd == nil {
			return echo // A comment, or nothing to repeat.
		}
		cmd = a.lastCmd
	}
	spec, ok := cmdlang.Lookup(cmd.Name)
	if ok && spec.Repeatable {
		a.lastCmd = cmd
	}
	if repeated && cmd.Name == "list" {
		cmd = &cmdlang.Command{Name: "list", Args: cmdlang.ListArgs{}, Raw: "list"} // It goes on where the last one ended.
	}
	switch args := cmd.Args.(type) {
	case cmdlang.LayoutArgs:
		return tea.Batch(echo, a.finish(line, nil, a.setLayout(strings.ToLower(args.Name))))
	case cmdlang.FocusArgs:
		return tea.Batch(echo, a.finish(line, nil, a.focusByName(args.Pane)))
	}
	return tea.Batch(echo, a.execute(line, cmd, confirmed))
}

// execute returns the command that runs a command with the executor, with a context that Ctrl-C
// cancels (see pause), and that delivers its end as a commandDoneMsg.
func (a *App) execute(line string, cmd *cmdlang.Command, confirmed bool) tea.Cmd {
	ctx, cancel := context.WithCancel(context.Background())
	a.runs++
	id := a.runs
	a.running[id] = cancel
	ex := a.executor
	return func() tea.Msg {
		var res cmds.Result
		var err error
		if confirmed {
			res, err = ex.ExecuteConfirmed(ctx, cmd)
		} else {
			res, err = ex.Execute(ctx, cmd)
		}
		return commandDoneMsg{id: id, line: line, cmd: cmd, res: res, err: err}
	}
}

// onCommandDone handles the end of a command: quit ends the program, a command that needs consent
// asks for it, and the answer of the others is delivered to the panes, those that wait for the
// program too (a cmds.Stop, a cmds.Exited): the stop and the exit are also told by the notifications,
// and it is for a pane that writes them to write each once.
func (a *App) onCommandDone(m commandDoneMsg) tea.Cmd {
	cancel, ok := a.running[m.id]
	if ok {
		cancel()
		delete(a.running, m.id)
	}
	if m.err != nil {
		if m.cmd == cmdQuit {
			a.flash = FlashMsg{Text: SanitizeText(m.err.Error()), Error: true}
		}
		return a.finish(m.line, nil, m.err)
	}
	switch res := m.res.(type) {
	case cmds.Quit:
		a.quit = res
		a.Close()
		return tea.Quit
	case cmds.ConfirmationNeeded:
		a.askConfirm(confirmQuestion(res), func() tea.Cmd { return a.execute(m.line, m.cmd, true) })
		return nil
	}
	return a.finish(m.line, m.res, nil)
}

// finish delivers the end of a command to the panes.
func (a *App) finish(line string, res cmds.Result, err error) tea.Cmd {
	return a.broadcast(CommandResultMsg{Line: SanitizeText(line), Result: res, Err: sanitizeError(err)})
}

// confirmation is a question that waits for the user's answer: yes runs what was asked for.
type confirmation struct {
	question string
	yes      func() tea.Cmd
}

// askConfirm asks a question, which the status bar shows until a key answers it: "y" or Enter
// is yes, and any other key is no.
func (a *App) askConfirm(question string, yes func() tea.Cmd) {
	a.closeHelp() // The question is to be seen.
	a.confirm = &confirmation{question: question, yes: yes}
	a.parser.Reset()
}

// confirmKey handles the key that answers a question.
func (a *App) confirmKey(name string) tea.Cmd {
	c := a.confirm
	a.confirm = nil
	if name == "y" || name == "Y" || name == "enter" {
		return c.yes()
	}
	a.flash = FlashMsg{Text: "Not confirmed"}
	return nil
}

// confirmQuestion words the question of a command that asks for consent, as line mode does.
func confirmQuestion(c cmds.ConfirmationNeeded) string {
	switch c.Action {
	case cmds.ConfirmDeleteAll:
		if c.Count == 1 {
			return "Delete the breakpoint?"
		}
		return fmt.Sprintf("Delete all %d breakpoints?", c.Count)
	case cmds.ConfirmDetachStopped:
		return "The program is stopped, and quitting lets it run. Quit anyway?"
	}
	return c.Command + ": are you sure?"
}
