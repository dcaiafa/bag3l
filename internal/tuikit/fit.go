package tuikit

import (
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// FitLine returns line, a line of content, made exactly w cells wide: cut where it is wider,
// and padded with spaces where it is narrower. The line breaks that it may have are removed.
func FitLine(line string, w int) string {
	if strings.ContainsAny(line, "\r\n") {
		line = strings.NewReplacer("\r", "", "\n", "").Replace(line)
	}
	width := ansi.StringWidth(line)
	if width > w {
		line = ansi.Truncate(line, w, "")
		width = ansi.StringWidth(line)
	}
	if width < w {
		line += strings.Repeat(" ", w-width)
	}
	return line
}
