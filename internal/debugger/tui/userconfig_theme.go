package tui

import (
	"image/color"
	"maps"
	"slices"

	"github.com/charmbracelet/x/ansi"
	"github.com/dcaiafa/bag3l/internal/debugger/config"
)

// This file applies the colors section of the configuration file (spec 14.1) to the theme: the section
// says, for a role, what changes of how it looks by default (the color of its text, and attributes), and the
// fields that it does not say stay as they are.

// userTheme returns the default theme with what the looks of the file change of the roles that they name. It
// has the colors unless the environment asks for none (NoColor): NO_COLOR wins over the file, which takes
// away its colors, and not its attributes (spec 16.4). A role that the theme does not have is recorded in probs;
// package config has checked the names against its own list, so this says that the two lists do not agree.
func userTheme(looks map[string]config.Look, probs *userProblems) *Theme {
	colors := !NoColor()
	th := new(Theme)
	known := make(map[string]bool, len(themeRoles))
	for _, r := range themeRoles {
		known[r.Name] = true
		l := r.Look
		change, ok := looks[r.Name]
		if ok {
			l = l.With(change)
		}
		*r.Field(th) = l.Compile(colors)
	}
	for _, name := range slices.Sorted(maps.Keys(looks)) {
		if !known[name] {
			probs.Add(looks[name].Pos, "unknown role %q", name)
		}
	}
	return th
}

// With returns the look with what the entry of the colors section changes of it: the color if it has
// one, and each attribute that it says. A color that is default is no color of the role's own: the text is
// the terminal's.
func (l look) With(c config.Look) look {
	if c.Fg != nil {
		l.fg = userColor(*c.Fg)
	}
	set := func(attr *bool, v *bool) {
		if v != nil {
			*attr = *v
		}
	}
	set(&l.bold, c.Bold)
	set(&l.faint, c.Faint)
	set(&l.italic, c.Italic)
	set(&l.reverse, c.Reverse)
	set(&l.underline, c.Underline)
	return l
}

// userColor returns the color of the file: nil for the color that the terminal uses for text, an ANSI color for
// the first 16 entries of the palette (the colors that the terminal's own theme sets, as the default theme
// uses), the entry of the palette of 256 colors, or the 24-bit color.
func userColor(c config.Color) color.Color {
	switch c.Kind {
	case config.ColorIndexed:
		if c.Index < 16 {
			return ansi.BasicColor(c.Index)
		}
		return ansi.IndexedColor(c.Index)
	case config.ColorRGB:
		return color.RGBA{R: c.R, G: c.G, B: c.B, A: 0xff}
	}
	return nil
}
