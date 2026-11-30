package tui_test

import (
	"io"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/dcaiafa/bag3l/internal/debugger/tui"
	"github.com/stretchr/testify/require"
)

// endMarker is a character that no key makes: the probe quits when it gets it. It rides with the
// bytes that are tested, in the same read, and so the table has no row for a lone Esc, which would
// become Alt and the marker.
const endMarker = ""

// probe is a model that keeps the names that the key map gives to the keys that it gets.
type probe struct{ got []string }

func (p *probe) Init() tea.Cmd { return nil }

func (p *probe) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	key, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return p, nil
	}
	if key.Key().Text == endMarker {
		return p, tea.Quit
	}
	p.got = append(p.got, tui.KeyName(key.Key()))
	return p, nil
}

func (p *probe) View() tea.View { return tea.NewView("") }

// decode feeds the bytes to a real tea.Program, through the decoder that a terminal's input goes
// through (not Program.Send, which skips it), and returns the names of the keys that came out.
func decode(t *testing.T, raw string) []string {
	t.Helper()
	p := &probe{}
	prog := tea.NewProgram(p,
		tea.WithInput(strings.NewReader(raw+endMarker)),
		tea.WithOutput(io.Discard),
		tea.WithoutSignals(),
		tea.WithWindowSize(80, 24),
		tea.WithEnvironment([]string{"TERM=xterm-256color"}),
	)
	// A sequence that swallows the marker must fail the test, and not hang it.
	watchdog := time.AfterFunc(5*time.Second, prog.Kill)
	defer watchdog.Stop()
	_, err := prog.Run()
	require.NoError(t, err, "the program did not see the end marker after %q", raw)
	return p.got
}

// The bytes that a terminal sends for the keys of the key map arrive as the names that the map
// uses (spec 16.3): that is what a binding such as "shift+f11" is matched against.
func TestKeyDecoding(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want []string
	}{
		{"F1", "\x1bOP", []string{"f1"}},
		{"F1, as the linux console and tmux send it", "\x1b[11~", []string{"f1"}},
		{"F4", "\x1bOS", []string{"f4"}},
		{"F5", "\x1b[15~", []string{"f5"}},
		{"F9", "\x1b[20~", []string{"f9"}},
		{"F10", "\x1b[21~", []string{"f10"}},
		{"F11", "\x1b[23~", []string{"f11"}},
		{"Shift-F11", "\x1b[23;2~", []string{"shift+f11"}},
		{"Tab", "\t", []string{"tab"}},
		{"Shift-Tab", "\x1b[Z", []string{"shift+tab"}},
		{"Enter", "\r", []string{"enter"}},
		{"Space", " ", []string{"space"}},
		{"Ctrl-c", "\x03", []string{"ctrl+c"}},
		{"Ctrl-w", "\x17", []string{"ctrl+w"}},
		{"Ctrl-l", "\x0c", []string{"ctrl+l"}},
		{"Ctrl-d, Ctrl-u, Ctrl-f, Ctrl-b", "\x04\x15\x06\x02", []string{"ctrl+d", "ctrl+u", "ctrl+f", "ctrl+b"}},
		{"PgUp", "\x1b[5~", []string{"pgup"}},
		{"PgDn", "\x1b[6~", []string{"pgdown"}},
		{"Up, Down, Right, Left", "\x1b[A\x1b[B\x1b[C\x1b[D", []string{"up", "down", "right", "left"}},
		{"arrows of the application keypad mode", "\x1bOA\x1bOB\x1bOC\x1bOD", []string{"up", "down", "right", "left"}},
		{"letters and symbols are their characters", "jG?:./]", []string{"j", "G", "?", ":", ".", "/", "]"}},
		{"a chord", "\x17h", []string{"ctrl+w", "h"}},
		{"a count and a key", "12G", []string{"1", "2", "G"}},
	}
	km := tui.DefaultKeyMap()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := decode(t, tt.raw)
			require.Equal(t, tt.want, got)
			// And each of them is a key that the default map binds (in the Variables pane, where
			// Enter and Space are), or starts a chord of it, or is a digit of a count.
			for _, name := range got {
				actions, more := km.Resolve([]string{name}, tui.PaneVariables, 0)
				digit := len(name) == 1 && name[0] >= '0' && name[0] <= '9'
				require.True(t, len(actions) > 0 || more || digit, "the key map has no binding for %q", name)
			}
		})
	}
}
