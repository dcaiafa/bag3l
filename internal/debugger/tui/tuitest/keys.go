package tuitest

import (
	tea "charm.land/bubbletea/v2"
	"github.com/dcaiafa/bag3l/internal/tuikit/tuikittest"
)

// ParseKey is tuikittest.ParseKey.
func ParseKey(name string) tea.KeyPressMsg {
	return tuikittest.ParseKey(name)
}

// TypedKeys is tuikittest.TypedKeys.
func TypedKeys(text string) []tea.KeyPressMsg {
	return tuikittest.TypedKeys(text)
}
