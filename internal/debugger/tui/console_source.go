package tui

import (
	"context"
	"fmt"
	"os"

	tea "charm.land/bubbletea/v2"
	"github.com/dcaiafa/bag3l/internal/debugger/cmdlang"
)

// This file is the source command of the Console pane: it reads the file that cmds.RunScript names
// and runs its commands, as line mode's RunScript does (spec 15, 17).
//
// The commands are run with Env.ExecConfirmed, one at a time: the root echoes each one, runs it with
// the executor, and tells the panes how it ended (CommandResultMsg), which is when the next one is
// run. A command that fails ends the script, and the command of the script that sourced it fails too,
// unless it starts with "-". As in line mode (spec 17) the commands run with what asks for
// confirmation (delete without ids, quit of a program that is stopped) taken as agreed, so that
// nothing is asked of the user in the middle of a script. The user takes over from a command that
// waits for the program (a continue) by typing a command, which ends the script.

// consoleMaxScriptDepth is how deep source commands nest: a file that sources itself ends. It is
// the depth of line mode.
const consoleMaxScriptDepth = 16

// consoleScript is a script that is being run: the commands of a file, and the one that is next.
type consoleScript struct {
	name string
	cmds []cmdlang.ScriptCommand
	next int                    // The index of the command to run next.
	cur  *cmdlang.ScriptCommand // The command that was run last, which the script waits for the end of.
}

// where is the place in the script of its current command, as an error says it: "script.cmds:7: ".
func (s *consoleScript) where() string {
	return fmt.Sprintf("%s:%d: ", s.name, s.cur.Line)
}

// consoleRead is the tag of the request that reads the file of a source command.
type consoleRead struct {
	file  string
	where string // The place of the source command, if it is in a script.
	gen   int
}

// scriptOf returns the script that waits for the end of the command line, if one does. The command
// is then its current one, and does not wait any more.
func (p *ConsolePane) scriptOf(line string) *consoleScript {
	if len(p.scripts) == 0 || p.waiting == "" || p.waiting != line {
		return nil
	}
	p.waiting = ""
	return p.scripts[len(p.scripts)-1]
}

// source starts reading the file of a source command. where is the place of the command, if it is
// in a script. The script that sourced it goes on when this one has ended.
func (p *ConsolePane) source(file, where string) tea.Cmd {
	if len(p.scripts) >= consoleMaxScriptDepth {
		p.addFailure(where, fmt.Errorf("source %s: scripts are nested more than %d deep", file, consoleMaxScriptDepth))
		return p.scriptFailed()
	}
	read := &consoleRead{file: file, where: where, gen: p.gen}
	return p.env.Call(PaneConsole, read, func(context.Context) (any, error) {
		text, err := os.ReadFile(file)
		return string(text), err
	})
}

// onRead handles the answer to the read of a file: its commands are the script that runs now.
func (p *ConsolePane) onRead(read *consoleRead, m ResponseMsg) tea.Cmd {
	if read.gen != p.gen {
		return nil // The script that sourced it has ended.
	}
	if m.Err != nil {
		p.addFailure(read.where, m.Err)
		return p.scriptFailed()
	}
	text, _ := m.Value.(string)
	return p.runText(read.file, text)
}

// runText makes the commands of a text the script that runs now, as those of a file that was read
// are (ScriptMsg is the way to it for a text that does not come from a file).
func (p *ConsolePane) runText(name, text string) tea.Cmd {
	p.scripts = append(p.scripts, &consoleScript{name: name, cmds: cmdlang.ParseScript(text)})
	return p.scriptAdvance()
}

// scriptAdvance runs the next command of the script that is innermost. When a script has no more,
// it is done, and the command of the script below that sourced it is done too: that one goes on.
func (p *ConsolePane) scriptAdvance() tea.Cmd {
	for len(p.scripts) > 0 {
		s := p.scripts[len(p.scripts)-1]
		if s.next >= len(s.cmds) {
			p.scripts = p.scripts[:len(p.scripts)-1]
			continue
		}
		sc := s.cmds[s.next]
		s.next++
		s.cur = &sc
		if sc.Err == nil {
			p.waiting = SanitizeText(sc.Raw)
			return p.env.ExecConfirmed(sc.Raw)
		}
		// A command that does not parse fails as one that is run does.
		p.addFailure(s.where(), sc.Err)
		return p.scriptFailed()
	}
	p.waiting = ""
	return nil
}

// scriptFailed handles the end of a command, of the innermost script, that failed (and was
// shown): the script ends, unless the command starts with "-", and then the source command that
// ran it has failed, in the script below, which ends in its turn unless that one starts with "-".
func (p *ConsolePane) scriptFailed() tea.Cmd {
	for len(p.scripts) > 0 {
		s := p.scripts[len(p.scripts)-1]
		if s.cur != nil && s.cur.IgnoreFailure {
			return p.scriptAdvance()
		}
		p.scripts = p.scripts[:len(p.scripts)-1]
	}
	p.waiting = ""
	return nil
}

// endScripts ends the scripts that are running, at once: nothing that they wait for is looked at
// when it comes.
func (p *ConsolePane) endScripts() {
	p.scripts, p.waiting = nil, ""
	p.gen++
}
