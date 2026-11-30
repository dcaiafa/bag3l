package config_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/dcaiafa/bag3l/internal/debugger/client"
	"github.com/dcaiafa/bag3l/internal/debugger/config"
	"github.com/stretchr/testify/require"
)

// A file that has every section is read into data that has the position of each value, and a file
// that is not there is an empty configuration, not an error.
func TestLoadReadsEverySection(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "debugger.yaml")
	text := `# The keys of an action replace those it has.
keys:
  - {group: global, action: breakpoint.toggle, keys: [f9, x]}
  - group: pane
    panes: [watch, breakpoints]
    action: item.delete
    keys: [d, delete]
    help: Delete the entry
  - {group: global, action: focus.number, arg: 3, keys: ["ctrl+w 3"], may_decline: false}
colors:
  accent: {fg: bright_cyan}
  match: {fg: "#ffcc00", bold: true, underline: false}
  comment: {fg: 8, italic: true}
layout: Wide
error_filters: [runtime, uncaught, throw]
startup:
  - break main
  - -layout il
`
	require.NoError(t, os.WriteFile(path, []byte(text), 0o600))

	cfg, err := config.Load(path)
	require.NoError(t, err)
	require.Equal(t, path, cfg.File)

	require.Len(t, cfg.Keys, 3)
	first := cfg.Keys[0]
	require.Equal(t, "global", first.Group)
	require.Equal(t, "breakpoint.toggle", first.Action)
	require.Equal(t, []string{"f9", "x"}, first.Keys)
	require.Equal(t, config.Pos{File: path, Line: 3, Path: "keys[0].keys[1]"}, first.KeyPos[1])
	second := cfg.Keys[1]
	require.Equal(t, []string{"watch", "breakpoints"}, second.Panes)
	require.Equal(t, "Delete the entry", second.Help)
	require.Equal(t, config.Pos{File: path, Line: 4, Path: "keys[1]"}, second.Pos)
	third := cfg.Keys[2]
	require.Equal(t, "3", third.Arg)
	require.NotNil(t, third.MayDecline)
	require.False(t, *third.MayDecline)

	require.Equal(t, config.Color{Kind: config.ColorIndexed, Index: 14}, *cfg.Colors["accent"].Fg)
	match := cfg.Colors["match"]
	require.Equal(t, config.Color{Kind: config.ColorRGB, R: 0xff, G: 0xcc, B: 0}, *match.Fg)
	require.True(t, *match.Bold)
	require.False(t, *match.Underline)
	require.Nil(t, match.Italic, "what the file does not say is left alone")
	require.Equal(t, config.Color{Kind: config.ColorIndexed, Index: 8}, *cfg.Colors["comment"].Fg)
	require.NotContains(t, cfg.Colors, "error")

	require.Equal(t, "wide", cfg.Layout.Name)
	require.Equal(t, config.Pos{File: path, Line: 14, Path: "layout"}, cfg.Layout.Pos)
	require.True(t, cfg.ErrorFilters.Set)
	require.Equal(t, []client.ErrorFilter{client.FilterRuntime, client.FilterUncaught, client.FilterThrow}, cfg.ErrorFilters.Filters)
	require.Len(t, cfg.Startup, 2)
	require.Equal(t, "-layout il", cfg.Startup[1].Text)
	require.Equal(t, config.Pos{File: path, Line: 18, Path: "startup[1]"}, cfg.Startup[1].Pos)

	missing, err := config.Load(filepath.Join(dir, "no", "such", "file.yaml"))
	require.NoError(t, err)
	require.Equal(t, &config.Config{}, missing)
}

// An error says the file, the line, and the keys that lead to the value that is wrong, and a file
// that has several mistakes has all of them listed.
func TestInvalidConfigNamesTheOffendingKey(t *testing.T) {
	tests := []struct {
		name string
		text string
		want []string // Each is part of the message.
	}{
		{"a section that does not exist", "layout: wide\ncolours: {}\n", []string{
			"debugger.yaml:2: colours: unknown field (the fields here are keys, colors, layout, inline_values, error_filters, startup)"}},
		{"a field of a binding that does not exist", "keys:\n  - group: global\n    action: run.continue\n    keys: [c]\n    kyes: [d]\n", []string{
			"debugger.yaml:5: keys[0].kyes: unknown field"}},
		{"a binding without an action", "keys:\n  - {group: global, keys: [c]}\n  - {group: global, action: help.toggle, keys: [h]}\n", []string{
			`debugger.yaml:2: keys[0]: missing field "action"`}},
		{"a key that is a number", "keys:\n  - {group: global, action: run.continue, keys: [c, 1]}\n", []string{
			`debugger.yaml:2: keys[0].keys[1]: must be a string, not an integer (write "1" to make it one)`}},
		{"a group that does not exist", "keys:\n  - {group: all, action: run.continue, keys: [c]}\n", []string{
			`debugger.yaml:2: keys[0].group: unknown group "all" (the groups are global, navigation, pane)`}},
		{"panes of a global binding", "keys:\n  - {group: global, panes: [source], action: run.continue, keys: [c]}\n", []string{
			"debugger.yaml:2: keys[0].panes: is for the group pane only"}},
		{"a pane that does not exist", "keys:\n  - {group: pane, panes: [source, sauce], action: value.print, keys: [p]}\n", []string{
			`debugger.yaml:2: keys[0].panes[1]: unknown pane "sauce"`}},
		{"a role that does not exist", "colors:\n  acent: {fg: red}\n", []string{
			"debugger.yaml:2: colors.acent: unknown field"}},
		{"a color that does not exist", "colors:\n  accent:\n    fg: pink\n", []string{
			`debugger.yaml:3: colors.accent.fg: unknown color "pink"`}},
		{"a color that is a comment", "colors:\n  accent:\n    fg: #ff0000\n", []string{
			"debugger.yaml:3: colors.accent.fg: has no color"}},
		{"an attribute that is not a boolean", "colors:\n  match:\n    bold: maybe\n", []string{
			"debugger.yaml:3: colors.match.bold: must be true or false, not a string"}},
		{"a layout that is not a string", "layout: 5\n", []string{
			`debugger.yaml:1: layout: must be a string, not an integer (write "5" to make it one)`}},
		{"a layout that does not exist", "keys:\nlayout: huge\n", []string{
			`debugger.yaml:2: layout: unknown layout "huge" (the layouts are default, il, wide, data)`}},
		{"an error filter that does not exist", "error_filters: [runtime, everything]\n", []string{
			`debugger.yaml:1: error_filters[1]: unknown error filter "everything" (the filters are runtime, uncaught, throw)`}},
		{"a startup command that does not exist", "startup:\n  - break main\n  - frobnicate now\n", []string{
			`debugger.yaml:3: startup[1]: unknown command "frobnicate"`}},
		{"a field that is given twice", "layout: wide\nlayout: il\n", []string{
			"debugger.yaml:2: layout: given twice (the first is on line 1)"}},
		{"text that is not YAML", "layout: wide\n  keys: x\n", []string{
			"debugger.yaml:2: mapping values are not allowed in this context"}},
		{"several mistakes", "layout: huge\nerror_filters: [nope]\nstartup: [frob]\n", []string{
			"debugger.yaml:1: layout: unknown layout",
			"debugger.yaml:2: error_filters[0]: unknown error filter",
			"debugger.yaml:3: startup[0]: unknown command"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg, err := config.Parse("debugger.yaml", []byte(tc.text))
			require.Nil(t, cfg)
			require.Error(t, err)
			for _, want := range tc.want {
				require.Contains(t, err.Error(), want)
			}
			var found *config.Error
			require.True(t, errors.As(err, &found), "the error is an *config.Error, or has one: %v", err)
		})
	}
}

// The setting inline_values is a boolean, and is off if the file does not say. A value of another kind is a
// mistake that names the key and the line.
func TestInlineValuesSetting(t *testing.T) {
	tests := []struct {
		text string
		want bool
	}{
		{"", false},
		{"layout: wide\n", false},
		{"inline_values: false\n", false},
		{"inline_values:\n", false},
		{"layout: wide\ninline_values: true\n", true},
	}
	for _, tc := range tests {
		cfg, err := config.Parse("debugger.yaml", []byte(tc.text))
		require.NoError(t, err, "%q", tc.text)
		require.Equal(t, tc.want, cfg.InlineValues, "%q", tc.text)
	}

	cfg, err := config.Parse("debugger.yaml", []byte("layout: wide\ninline_values: yes\n"))
	require.Nil(t, cfg)
	require.EqualError(t, err, "debugger.yaml:2: inline_values: must be true or false, not a string")
}
