package tui_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/debugger/tui"
	"github.com/stretchr/testify/require"
)

// The debugger runs the TUI when it is at a terminal, and line mode when it is not or when the user asks for
// it: --no-tui, and the flags that are line mode's own, --exec (a script that ends the debugger) and --json.
// --init is not one of them: the TUI runs its file in the console.
func TestSelectionOfTheFrontEnd(t *testing.T) {
	tests := []struct {
		name string
		sel  tui.Selection
		want bool
	}{
		{"both are terminals", tui.Selection{InputIsTerminal: true, OutputIsTerminal: true}, true},
		{"the input is not a terminal", tui.Selection{OutputIsTerminal: true}, false},
		{"the output is not a terminal", tui.Selection{InputIsTerminal: true}, false},
		{"neither is a terminal", tui.Selection{}, false},
		{"--no-tui", tui.Selection{InputIsTerminal: true, OutputIsTerminal: true, NoTUI: true}, false},
		{"--exec", tui.Selection{InputIsTerminal: true, OutputIsTerminal: true, Exec: true}, false},
		{"--json", tui.Selection{InputIsTerminal: true, OutputIsTerminal: true, JSON: true}, false},
		{"every flag at no terminal", tui.Selection{NoTUI: true, Exec: true, JSON: true}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, tt.sel.UseTUI())
		})
	}
}
