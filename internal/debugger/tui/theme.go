package tui

import (
	"image/color"
	"os"
	"strings"

	"charm.land/lipgloss/v2"
)

// Paint is a Lip Gloss style compiled to the escape sequences that switch it on and off, so that
// applying it is two string concatenations. Style.Render is far more general than that, and
// called for every line of every frame it was 43% of the time of a frame in the S6 spike: use
// Paint for what is drawn on every frame, and a Style only for what is cached.
//
// The zero Paint changes nothing. A Paint ends with a full reset of the attributes, so it must not be
// applied to text that holds another Paint: the rest of the text would lose the style of the
// outer one.
type Paint struct {
	open, close string
}

// NewPaint compiles a style. The style should have colors and attributes only (bold, faint,
// italic, reverse, underline): a width, a padding or a border is not part of a Paint.
func NewPaint(st lipgloss.Style) Paint {
	probe := st.Render("x")
	i := strings.Index(probe, "x")
	if i < 0 {
		return Paint{}
	}
	return Paint{open: probe[:i], close: probe[i+1:]}
}

// Apply returns s between the sequences that switch the paint on and off. It returns s as it is
// if the paint is empty, and if s is.
func (p Paint) Apply(s string) string {
	if p.open == "" || s == "" {
		return s
	}
	return p.open + s + p.close
}

// Open returns the sequence that switches the paint on, which is empty if the paint is.
func (p Paint) Open() string {
	return p.open
}

// Close returns the sequence that switches the paint off.
func (p Paint) Close() string {
	return p.close
}

// Theme is the set of paints of the TUI, by the role that they have. Everything that the TUI draws
// is painted with one of these, and not with a color of its own, so that the colors stay in
// one place: they are the 16 ANSI colors, which the terminal's own theme sets, and, with NO_COLOR
// (see NoColor), none of the paints has a color but all keep their attributes (bold, faint,
// italic, reverse, underline). A state is never shown by a color alone: a role that is a color
// has an attribute too, or the pane that uses it must show the state in another way as well
// (a glyph, a word).
type Theme struct {
	// The chrome, which Compose draws.

	Border      Paint // The lines between the panes.
	BorderFocus Paint // The lines around the focused pane.
	Title       Paint // The title of a pane that does not have the focus.
	TitleFocus  Paint // The title of the focused pane, or of its tab in front.
	TabActive   Paint // The tab in front, in a slot that does not have the focus.
	TabInactive Paint // The tabs that are behind.

	// The roles for the text of the panes.

	Dim     Paint // Secondary text: line numbers, types, hints.
	Bold    Paint // Emphasis: a value that changed since the last stop.
	Reverse Paint // The cursor line, the selected row.
	Match   Paint // A match of the search.
	Error   Paint // An error.
	Warning Paint // A warning, or something to look at.
	Success Paint // Something that went well, or the program running.
	Accent  Paint // A name or a mark that stands out: the execution point, a prompt.
	Stderr  Paint // A line of the standard error of the debuggee.

	// The tokens of the source.

	Keyword Paint // A keyword of the language.
	String  Paint // A string literal.
	Number  Paint // A number literal.
	Comment Paint // A comment.
}

// look is how one role of the Theme looks: a color, which NO_COLOR removes, and the attributes,
// which it keeps.
type look struct {
	fg                                      color.Color
	bold, faint, italic, reverse, underline bool
}

// Compile makes the Paint of l, with its color if colors is set.
func (l look) Compile(colors bool) Paint {
	st := lipgloss.NewStyle().
		Bold(l.bold).
		Faint(l.faint).
		Italic(l.italic).
		Reverse(l.reverse).
		Underline(l.underline)
	if colors && l.fg != nil {
		st = st.Foreground(l.fg)
	}
	return NewPaint(st)
}

// themeRole is a role of the Theme: the name that the configuration file gives it (spec 14.1: the
// name of the field in snake case), the field of a Theme that has its paint, and how it looks when the
// file does not say.
type themeRole struct {
	Name  string
	Field func(*Theme) *Paint
	Look  look
}

// themeRoles are the roles of the Theme, in the order of its fields. It is the one place that has how
// each looks by default: NewTheme makes the theme of it, and the colors of the configuration file are
// laid over it (NewApp, Config.UserConfig).
var themeRoles = []themeRole{
	{"border", func(t *Theme) *Paint { return &t.Border }, look{faint: true}},
	{"border_focus", func(t *Theme) *Paint { return &t.BorderFocus }, look{fg: lipgloss.BrightCyan, bold: true}},
	{"title", func(t *Theme) *Paint { return &t.Title }, look{}},
	{"title_focus", func(t *Theme) *Paint { return &t.TitleFocus }, look{fg: lipgloss.BrightCyan, bold: true, reverse: true}},
	{"tab_active", func(t *Theme) *Paint { return &t.TabActive }, look{bold: true}},
	{"tab_inactive", func(t *Theme) *Paint { return &t.TabInactive }, look{faint: true}},

	{"dim", func(t *Theme) *Paint { return &t.Dim }, look{faint: true}},
	{"bold", func(t *Theme) *Paint { return &t.Bold }, look{bold: true}},
	{"reverse", func(t *Theme) *Paint { return &t.Reverse }, look{reverse: true}},
	{"match", func(t *Theme) *Paint { return &t.Match }, look{fg: lipgloss.Yellow, bold: true, underline: true}},
	{"error", func(t *Theme) *Paint { return &t.Error }, look{fg: lipgloss.Red, bold: true}},
	{"warning", func(t *Theme) *Paint { return &t.Warning }, look{fg: lipgloss.Yellow}},
	{"success", func(t *Theme) *Paint { return &t.Success }, look{fg: lipgloss.Green}},
	{"accent", func(t *Theme) *Paint { return &t.Accent }, look{fg: lipgloss.Cyan}},
	{"stderr", func(t *Theme) *Paint { return &t.Stderr }, look{fg: lipgloss.Red, italic: true}},

	{"keyword", func(t *Theme) *Paint { return &t.Keyword }, look{fg: lipgloss.Magenta, bold: true}},
	{"string", func(t *Theme) *Paint { return &t.String }, look{fg: lipgloss.Green}},
	{"number", func(t *Theme) *Paint { return &t.Number }, look{fg: lipgloss.Cyan}},
	{"comment", func(t *Theme) *Paint { return &t.Comment }, look{faint: true, italic: true}},
}

// NewTheme returns the theme of the TUI, in the 16 ANSI colors if colors is set, and with no
// color if it is not.
func NewTheme(colors bool) *Theme {
	th := new(Theme)
	for _, r := range themeRoles {
		*r.Field(th) = r.Look.Compile(colors)
	}
	return th
}

// NoColor reports whether the environment asks for no colors: NO_COLOR is set, and is not empty
// (https://no-color.org). Spec 16.4 requires the TUI to honor it.
func NoColor() bool {
	return os.Getenv("NO_COLOR") != ""
}

// DefaultTheme returns the theme to use: NewTheme, with colors unless NoColor.
func DefaultTheme() *Theme {
	return NewTheme(!NoColor())
}
