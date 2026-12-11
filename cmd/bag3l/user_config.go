package main

import (
	"context"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/dcaiafa/bag3l/internal/debugger/client"
	"github.com/dcaiafa/bag3l/internal/debugger/config"
	"github.com/dcaiafa/bag3l/internal/debugger/tui"
)

// This file is what the debugger modes (--debug, --debug-attach) do with the configuration file and the history file of the
// debugger (specs/debugger.md section 14.1): attach (attach.go) and debug (debug_cmd.go) read the
// configuration before they start anything, so that a file that is wrong ends the command (with status 2)
// before a connection is made, a program is launched or the terminal is touched. What the file says that
// does not depend on the front end is applied here, the error filters and the startup commands; the
// history goes to the front ends that have a person typing (line_session.go, tui_session.go).

// startupScriptName is what the messages call the startup commands: "startup:2" is the second.
const startupScriptName = "startup"

// loadUserConfig reads the configuration file and checks all of it, which is the first thing that attach and
// debug do. Package config checks what it can alone; what only the TUI can check (that an action exists, that a
// key is one, that the key map the file makes has no conflict) is checked by tui.CheckUserConfig right after, and
// for line mode as well: the file is one for both front ends, and a file that the TUI would refuse is not
// accepted in silence because this run has no TUI. A mistake of either kind is a message for each, at the
// line of the file, and ends the command with status 2.
func loadUserConfig() (*config.Config, error) {
	cfg, err := config.LoadDefault()
	if err != nil {
		return nil, err
	}
	err = tui.CheckUserConfig(cfg)
	if err != nil {
		return nil, err
	}
	return cfg, nil
}

// StartupCommands returns the commands of the startup section, which run before those of --init. A run with
// --exec or --json is a script's or a tool's, whose results are what its own commands make: it has none.
func (f *lineModeFlags) StartupCommands(cfg *config.Config) []string {
	if len(*f.exec) > 0 || f.JSON() {
		return nil
	}
	commands := make([]string, len(cfg.Startup))
	for i, c := range cfg.Startup {
		commands[i] = c.Text
	}
	return commands
}

// withStartup returns the scripts that line mode runs with the startup commands before them, as one script,
// each command a line of it.
func withStartup(startup []string, scripts []script) []script {
	if len(startup) == 0 {
		return scripts
	}
	return slices.Concat([]script{{name: startupScriptName, text: strings.Join(startup, "\n")}}, scripts)
}

// applyErrorFilters makes the error filters of the configuration the ones that the session starts with, when
// the file has the section. It is called before the program is started: the filters are sent to the debuggee
// as it is started at the latest.
func applyErrorFilters(ctx context.Context, sess *client.Session, cfg *config.Config) error {
	if !cfg.ErrorFilters.Set {
		return nil
	}
	err := sess.SetErrorFilters(ctx, cfg.ErrorFilters.Filters...)
	if err != nil {
		return fmt.Errorf("the error filters of %s: %w", cfg.File, err)
	}
	return nil
}

// openHistory reads the history file, and returns the history that the front end of a person types to
// starts with and adds to. A history that cannot be read is a warning, shown now, before the terminal is in
// use, and the front end has one that is kept in memory.
func openHistory() *config.History {
	h, err := config.LoadHistory(config.HistoryPath())
	if err != nil {
		fmt.Fprintf(os.Stderr, "Warning: %v\n", err)
	}
	return h
}

// warnAboutHistory says that the lines typed could not be written to the history file, if they could not. It is
// for after the front end has given the terminal back, which is when a message can be shown without
// disturbing it.
func warnAboutHistory(h *config.History) {
	err := h.Err()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Warning: %v\n", err)
	}
}
