package tui_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/debugger/client"
	"github.com/dcaiafa/bag3l/internal/debugger/tui/tuitest"
	"github.com/google/go-dap"
	"github.com/stretchr/testify/require"
)

// The setting inline_values of the configuration file shows the inline values of the Source pane from the start,
// as Config.InlineValues does, on the scripted debuggee of the tests of the inline values. A file that does not
// say it, or says false, leaves them off: nothing is asked of the debuggee. A Config.InlineValues that is on stays
// on, whatever the file says.
func TestUserConfigInlineValuesAreOnFromTheStart(t *testing.T) {
	tests := []struct {
		name   string
		text   string
		config bool // Config.InlineValues.
		on     bool
	}{
		{"the file says true", "inline_values: true\n", false, true},
		{"the file does not say", "layout: default\n", false, false},
		{"the file says false", "inline_values: false\n", false, false},
		{"on in the config and false in the file", "inline_values: false\n", true, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := sourceExtrasNewDebuggee(t)
			d.frame(1, []dap.Variable{sourceExtrasVar("total", "3")}, nil)
			cfg := sourceConfig()
			cfg.InlineValues = tt.config
			cfg.UserConfig = parseUserConfig(t, tt.text)
			h := tuitest.New(t, cfg, sourceExtrasWidth, 30)
			h.Session.SetConn(d.conn)
			h.Session.SetSource(sourcePath, sourceExtrasScript)
			h.Session.SetCoroutines(client.Coroutine{ID: 1, Name: "main"})
			sourceExtrasStop(h, false)

			if tt.on {
				require.Contains(t, sourceRow(t, h, 1), "» total = 3")
				return
			}
			require.NotContains(t, h.Frame(), "»")
			require.Empty(t, d.requests(), "nothing is asked while they are off")
			h.Key("v")
			require.Contains(t, sourceRow(t, h, 1), "» total = 3", "the key still turns them on")
		})
	}
}
