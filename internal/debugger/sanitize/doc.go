// Package sanitize makes text that comes from the debuggee, or from the files that it reads,
// fit to be shown on a terminal (specs/debugger.md section 16.4). It is a leaf package, used by
// both front ends: line mode (internal/debugger/linemode, as Sanitize) and the TUI
// (internal/debugger/tui, as SanitizeText).
package sanitize
