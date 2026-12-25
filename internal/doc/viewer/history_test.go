package viewer

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// historyEntryOf returns an entry of the page with the id.
func historyEntryOf(id string) entry {
	return entry{ID: id, Width: 80}
}

// requireHistoryAt checks the current entry of h, and which ways h can move.
func requireHistoryAt(t *testing.T, h *history, id string, back, forward bool) {
	t.Helper()
	require.Equal(t, historyEntryOf(id), h.Current())
	require.Equal(t, back, h.CanBack(), "CanBack at %q", id)
	require.Equal(t, forward, h.CanForward(), "CanForward at %q", id)
}

// requireHistoryMove checks that a move reached the entry of the page with the
// id.
func requireHistoryMove(t *testing.T, id string, e entry, ok bool) {
	t.Helper()
	require.True(t, ok)
	require.Equal(t, historyEntryOf(id), e)
}

// requireHistoryStay checks that there was no entry to move to.
func requireHistoryStay(t *testing.T, e entry, ok bool) {
	t.Helper()
	require.False(t, ok)
	require.Equal(t, entry{}, e)
}

func TestHistoryOfOneEntry(t *testing.T) {
	h := newHistory(historyEntryOf(""))
	requireHistoryAt(t, h, "", false, false)

	e, ok := h.Back()
	requireHistoryStay(t, e, ok)
	e, ok = h.Forward()
	requireHistoryStay(t, e, ok)
	requireHistoryAt(t, h, "", false, false)
}

func TestHistoryBackAndForward(t *testing.T) {
	h := newHistory(historyEntryOf(""))
	h.Push(historyEntryOf("str"))
	h.Push(historyEntryOf("str.cut"))
	requireHistoryAt(t, h, "str.cut", true, false)

	e, ok := h.Forward()
	requireHistoryStay(t, e, ok)
	requireHistoryAt(t, h, "str.cut", true, false)

	e, ok = h.Back()
	requireHistoryMove(t, "str", e, ok)
	requireHistoryAt(t, h, "str", true, true)

	e, ok = h.Back()
	requireHistoryMove(t, "", e, ok)
	requireHistoryAt(t, h, "", false, true)

	e, ok = h.Back()
	requireHistoryStay(t, e, ok)
	requireHistoryAt(t, h, "", false, true)

	e, ok = h.Forward()
	requireHistoryMove(t, "str", e, ok)
	e, ok = h.Forward()
	requireHistoryMove(t, "str.cut", e, ok)
	requireHistoryAt(t, h, "str.cut", true, false)
}

func TestHistoryPushDropsTheEntriesAfter(t *testing.T) {
	h := newHistory(historyEntryOf(""))
	h.Push(historyEntryOf("str"))
	h.Push(historyEntryOf("str.cut"))
	h.Back()
	h.Back()

	h.Push(historyEntryOf("list"))
	requireHistoryAt(t, h, "list", true, false)

	e, ok := h.Back()
	requireHistoryMove(t, "", e, ok)
	e, ok = h.Forward()
	requireHistoryMove(t, "list", e, ok)
	e, ok = h.Forward()
	requireHistoryStay(t, e, ok)
}

func TestHistoryUpdate(t *testing.T) {
	h := newHistory(historyEntryOf(""))
	h.Push(historyEntryOf("str"))
	h.Push(historyEntryOf("str.cut"))
	h.Back()

	moved := entry{ID: "str", Width: 40, Cursor: cellPos{Line: 7, Col: 4}, Top: 3, Place: place{Chars: 9, Col: -1}}
	h.Update(moved)
	require.Equal(t, moved, h.Current())

	e, ok := h.Back()
	requireHistoryMove(t, "", e, ok)
	e, ok = h.Forward()
	require.True(t, ok)
	require.Equal(t, moved, e)
	e, ok = h.Forward()
	requireHistoryMove(t, "str.cut", e, ok)
}
