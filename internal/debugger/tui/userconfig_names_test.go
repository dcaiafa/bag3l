package tui_test

import (
	"fmt"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/dcaiafa/bag3l/internal/debugger/config"
	"github.com/dcaiafa/bag3l/internal/debugger/tui"
	"github.com/stretchr/testify/require"
)

// userConfigSnakeCase writes the name of a field of the theme as the file spells a role: BorderFocus is border_focus.
func userConfigSnakeCase(name string) string {
	return strings.ToLower(regexp.MustCompile(`([a-z0-9])([A-Z])`).ReplaceAllString(name, "${1}_${2}"))
}

// Package config cannot import the TUI, so it has copies of the names that it checks the file against (the
// groups and the panes of a binding, the layouts, the roles of the theme). They are the TUI's own, and this is
// what says so: a name that one has and the other does not is a mistake that the file would find first.
func TestConfigNamesAgreeWithTheTUI(t *testing.T) {
	t.Run("groups", func(t *testing.T) {
		own := []string{string(tui.GroupPane), string(tui.GroupNav), string(tui.GroupGlobal)}
		require.ElementsMatch(t, own, config.Groups())
		for _, b := range tui.DefaultBindings() {
			require.Contains(t, config.Groups(), string(b.Group), "the group of %s", b.Action)
		}
	})

	t.Run("panes", func(t *testing.T) {
		var own []string
		for id := range tui.DefaultPanes() {
			own = append(own, string(id))
		}
		require.ElementsMatch(t, own, config.Panes())
	})

	t.Run("layouts", func(t *testing.T) {
		require.ElementsMatch(t, tui.LayoutNames(), config.LayoutNames())
	})

	// The roles are the fields of the Theme in snake case, and the name that the file gives a role is the one
	// that makes its paint: each role is given a color of its own, and the field of that name has it.
	t.Run("color roles", func(t *testing.T) {
		t.Setenv("NO_COLOR", "")
		roles := config.ColorRoles()
		looks := make(map[string]config.Look)
		for i, role := range roles {
			color := config.Color{Kind: config.ColorIndexed, Index: uint8(100 + i)}
			looks[role] = config.Look{Fg: &color}
		}
		makeSource, source := record(tui.PaneSource)
		cfg := tui.Config{
			UserConfig: &config.Config{Colors: looks},
			Panes:      map[tui.PaneID]tui.PaneFactory{tui.PaneSource: makeSource},
		}
		newStopped(t, cfg, 100, 30)

		theme := reflect.ValueOf(*source.env.Theme())
		var own []string
		for i := range theme.NumField() {
			field := theme.Type().Field(i).Name
			role := userConfigSnakeCase(field)
			own = append(own, role)
			at := slices.Index(roles, role)
			if at < 0 {
				continue // The comparison below says it.
			}
			paint, ok := theme.Field(i).Interface().(tui.Paint)
			require.True(t, ok, "%s is a paint", field)
			require.Contains(t, paint.Open(), fmt.Sprintf("38;5;%d", 100+at), "the role %s is the paint %s", role, field)
		}
		require.ElementsMatch(t, own, roles)
	})
}
