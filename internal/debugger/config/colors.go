package config

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// This file is the reading of the colors section: a mapping from the name of a role of the theme to
// what the file changes of its look.

// ColorKind says how a Color names its color.
type ColorKind int

const (
	// ColorDefault is the color that the terminal uses for text: the role has no color of its own.
	ColorDefault ColorKind = iota + 1

	// ColorIndexed is an entry of the palette of 256 colors, Index. The first 16 are the colors
	// that the terminal's own theme sets (the ANSI colors, which have names), and are what the
	// theme of the TUI uses by default.
	ColorIndexed

	// ColorRGB is the 24-bit color R, G, B.
	ColorRGB
)

// Color is a color of the colors section. The file writes it as one of the 16 names of the ANSI
// colors (black, red, green, yellow, blue, magenta, cyan, white, and bright_ and each of them), a
// number from 0 to 255, "#rrggbb", or default.
type Color struct {
	Kind ColorKind

	// Index is the entry of the palette of a ColorIndexed color.
	Index uint8

	// R, G and B are the components of a ColorRGB color.
	R, G, B uint8
}

// ansiNames are the names of the colors of the palette that have one, by their index.
var ansiNames = []string{
	"black", "red", "green", "yellow", "blue", "magenta", "cyan", "white",
	"bright_black", "bright_red", "bright_green", "bright_yellow",
	"bright_blue", "bright_magenta", "bright_cyan", "bright_white",
}

// String writes the color as the file does: the name of an ANSI color, the number of another entry
// of the palette, "#rrggbb", or default.
func (c Color) String() string {
	switch c.Kind {
	case ColorDefault:
		return "default"
	case ColorIndexed:
		if int(c.Index) < len(ansiNames) {
			return ansiNames[c.Index]
		}
		return strconv.Itoa(int(c.Index))
	case ColorRGB:
		return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
	}
	return fmt.Sprintf("Color(%d)", int(c.Kind))
}

// lookFields are the fields of the look of a role.
var lookFields = []string{"fg", "bold", "faint", "italic", "reverse", "underline"}

// colors reads the colors section.
func (d *decoder) colors(n *yaml.Node) map[string]Look {
	looks := make(map[string]Look)
	d.each(n, "colors", colorRoles, func(role string, _, value *yaml.Node) {
		looks[role] = d.look(value, join("colors", role))
	})
	return looks
}

// look reads what the file says of a role.
func (d *decoder) look(n *yaml.Node, path string) Look {
	l := Look{Pos: d.pos(n, path)}
	if n.Kind != yaml.MappingNode {
		d.fail(n, path, "must be a mapping of the color and the attributes, as in {fg: red, bold: true}, not %s", describe(n))
		return l
	}
	d.each(n, path, lookFields, func(name string, _, value *yaml.Node) {
		p := join(path, name)
		switch name {
		case "fg":
			l.Fg = d.color(value, p)
		case "bold":
			l.Bold = d.flag(value, p)
		case "faint":
			l.Faint = d.flag(value, p)
		case "italic":
			l.Italic = d.flag(value, p)
		case "reverse":
			l.Reverse = d.flag(value, p)
		case "underline":
			l.Underline = d.flag(value, p)
		}
	})
	return l
}

// color reads a color, or records what is wrong with it and returns nil.
func (d *decoder) color(n *yaml.Node, path string) *Color {
	if isNull(n) {
		// What a color that starts with # is when it is not in quotes: the rest is a comment.
		d.fail(n, path, `has no color (write a color that starts with # in quotes, as in "#ff8800")`)
		return nil
	}
	if n.Kind != yaml.ScalarNode || (n.ShortTag() != "!!str" && n.ShortTag() != "!!int") {
		d.fail(n, path, "must be a color, not %s", describe(n))
		return nil
	}
	c, err := parseColor(n.Value)
	if err != nil {
		d.fail(n, path, "%v", err)
		return nil
	}
	return &c
}

// parseColor reads the text of a color.
func parseColor(text string) (Color, error) {
	s := strings.ToLower(strings.TrimSpace(text))
	if s == "default" {
		return Color{Kind: ColorDefault}, nil
	}
	i := slices.Index(ansiNames, s)
	if i >= 0 {
		return Color{Kind: ColorIndexed, Index: uint8(i)}, nil
	}
	digits := strings.Trim(s, "0123456789") == ""
	if digits && s != "" {
		v, err := strconv.ParseUint(s, 10, 16)
		if err != nil || v > 255 {
			return Color{}, fmt.Errorf("the color %s is not in the palette, which has the numbers 0 to 255", s)
		}
		return Color{Kind: ColorIndexed, Index: uint8(v)}, nil
	}
	hex, isHex := strings.CutPrefix(s, "#")
	if isHex && len(hex) == 6 {
		v, err := strconv.ParseUint(hex, 16, 32)
		if err == nil {
			return Color{Kind: ColorRGB, R: uint8(v >> 16), G: uint8(v >> 8), B: uint8(v)}, nil
		}
	}
	return Color{}, fmt.Errorf("unknown color %q (a color is a name such as red or bright_cyan, a number from 0 to 255, \"#rrggbb\" in quotes, or default)", text)
}
