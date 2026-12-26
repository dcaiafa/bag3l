package tuikit

import (
	"strings"

	"charm.land/lipgloss/v2"
)

// Paint is a Lip Gloss style compiled to the escape sequences that switch it on and off, so that
// applying it is two string concatenations. Style.Render is far more general than that, and
// called for every line of every frame it takes about 43% of the time of a frame: use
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
