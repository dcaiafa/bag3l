package tui_test

import (
	"strings"
	"testing"

	"github.com/dcaiafa/bag3l/internal/debugger/tui"
	"github.com/dcaiafa/bag3l/internal/debugger/tui/tuitest"
)

// userConfigLooks changes five roles that a frame of a focused Source pane and a Console draws, in the ways that
// the file can: a color written as a 24-bit one, as an entry of the palette of 256, as a name, and as default (the
// color of the role is gone), and an attribute turned off and one turned on. It starts the TUI with the wide layout,
// which is spelled in capitals to show that the case does not matter.
const userConfigLooks = `
colors:
  border_focus: {fg: "#ff8800"}
  title_focus: {fg: 208, reverse: false}
  border: {fg: bright_green, faint: false}
  warning: {fg: default}
  tab_active: {italic: true}
layout: WIDE
`

// userConfigEscapes writes the escape characters of a styled frame as \e, so that a golden file shows the paints.
func userConfigEscapes(frame string) string {
	return strings.ReplaceAll(frame, "\x1b", `\e`)
}

// The layout and the colors that the configuration file gives are those of the screen: the layout is placed,
// where the default one would have shown more panes at this size, and the paints of the roles that the file
// names are the ones that the file says (what it does not say of a role is as it was, and the roles that it
// does not name are not changed), in a golden frame that shows the escape sequences. NO_COLOR is stronger than
// the file: its colors are gone, and its attributes stay.
func TestUserConfigColorsAndLayoutAreOnTheScreen(t *testing.T) {
	cfg := parseUserConfig(t, userConfigLooks)

	t.Run("layout_100x30", func(t *testing.T) {
		tuitest.RequireGolden(t, newStopped(t, tui.Config{UserConfig: cfg}, 100, 30).Frame())
	})

	t.Run("colors_44x10", func(t *testing.T) {
		t.Setenv("NO_COLOR", "")
		tuitest.RequireGolden(t, userConfigEscapes(newStopped(t, tui.Config{UserConfig: cfg}, 44, 10).Styled()))
	})

	t.Run("no_color_44x10", func(t *testing.T) {
		t.Setenv("NO_COLOR", "1")
		tuitest.RequireGolden(t, userConfigEscapes(newStopped(t, tui.Config{UserConfig: cfg}, 44, 10).Styled()))
	})
}
