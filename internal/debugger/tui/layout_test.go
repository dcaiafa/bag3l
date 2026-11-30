package tui_test

import (
	"fmt"
	"testing"

	"github.com/dcaiafa/bag3l/internal/debugger/tui"
	"github.com/stretchr/testify/require"
)

// tilingError returns why the slots of the screen do not tile it exactly, or "" if they do: every
// cell is on the border of a slot or inside one, no cell is inside two, and none is inside one and
// on the border of another.
func tilingError(scr *tui.Screen) string {
	w, h := scr.Size()
	covered := make([]int, w*h) // The slots whose rectangle, border included, has the cell.
	inside := make([]int, w*h)  // The slots whose content has it.
	for i, slot := range scr.Slots() {
		r, c := slot.Rect, slot.Content()
		if r.X < 0 || r.Y < 0 || r.X+r.W > w || r.Y+r.H > h {
			return fmt.Sprintf("slot %d is not on the screen: %+v", i, r)
		}
		if c.Empty() {
			return fmt.Sprintf("slot %d has no content: %+v", i, r)
		}
		for y := r.Y; y < r.Y+r.H; y++ {
			for x := r.X; x < r.X+r.W; x++ {
				covered[y*w+x]++
			}
		}
		for y := c.Y; y < c.Y+c.H; y++ {
			for x := c.X; x < c.X+c.W; x++ {
				inside[y*w+x]++
			}
		}
	}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c, in := covered[y*w+x], inside[y*w+x]
			switch {
			case c == 0:
				return fmt.Sprintf("a gap at %d,%d", x, y)
			case in > 1:
				return fmt.Sprintf("an overlap at %d,%d", x, y)
			case in == 1 && c != 1:
				return fmt.Sprintf("the content of a slot is on the border of another at %d,%d", x, y)
			}
		}
	}
	return ""
}

// The panes of every layout tile the screen exactly, at every size that shows panes: the content of
// no two overlap, and what is not content is border; and the panes are numbered one to n in the
// order of the slots, a zoomed slot included.
func TestPanesTileTheScreen(t *testing.T) {
	for _, name := range tui.LayoutNames() {
		for w := tui.MinWidth; w <= 130; w++ {
			for h := tui.MinHeight; h <= 50; h++ {
				scr, err := tui.Arrange(name, w, h)
				require.NoError(t, err)
				msg := tilingError(scr)
				if msg != "" {
					t.Fatalf("layout %s at %dx%d: %s", name, w, h, msg)
				}
				last := scr.Slots()[len(scr.Slots())-1]
				if last.Focusable() || last.Rect.Y+last.Rect.H != h || last.Rect.H != 3 {
					t.Fatalf("layout %s at %dx%d: the last slot is not the status bar: %+v", name, w, h, last)
				}
				for i, p := range scr.Panes() {
					if scr.Number(p) != i+1 {
						t.Fatalf("layout %s at %dx%d: pane %s is not number %d", name, w, h, p, i+1)
					}
				}
				if w%9 != 0 || h%7 != 0 {
					continue // The zoomed screens are checked at some of the sizes, to keep the test short.
				}
				for i, slot := range scr.Slots() {
					if !slot.Focusable() {
						continue
					}
					zoomed := scr.Zoom(i)
					msg = tilingError(zoomed)
					if msg != "" {
						t.Fatalf("layout %s at %dx%d zoomed on slot %d: %s", name, w, h, i, msg)
					}
					require.Equal(t, scr.Panes(), zoomed.Panes())
					require.Equal(t, slot.Panes, zoomed.Slots()[0].Panes)
				}
			}
		}
	}
}

// Panes are numbered in the reading order of the layout, the tabs behind included (spec 16.1).
func TestPaneNumbers(t *testing.T) {
	tests := []struct {
		layout string
		panes  []tui.PaneID
	}{
		{tui.LayoutDefault, []tui.PaneID{
			tui.PaneSource, tui.PaneVariables, tui.PaneWatch, tui.PaneStack, tui.PaneCoroutines,
			tui.PaneBreakpoints, tui.PaneConsole, tui.PaneOutput,
		}},
		{tui.LayoutIL, []tui.PaneID{
			tui.PaneSource, tui.PaneVariables, tui.PaneDisassembly, tui.PaneILStack, tui.PaneStack,
			tui.PaneCoroutines, tui.PaneBreakpoints, tui.PaneConsole, tui.PaneOutput,
		}},
		{tui.LayoutWide, []tui.PaneID{tui.PaneSource, tui.PaneConsole, tui.PaneOutput}},
	}
	for _, tt := range tests {
		t.Run(tt.layout, func(t *testing.T) {
			scr, err := tui.Arrange(tt.layout, 120, 40)
			require.NoError(t, err)
			require.Equal(t, tt.panes, scr.Panes())
			require.Equal(t, len(tt.panes)-1, scr.Number(tui.PaneConsole))
			p, ok := scr.PaneByNumber(2)
			require.True(t, ok)
			require.Equal(t, tt.panes[1], p)
		})
	}
}

// What a terminal of a given size shows (spec 16.1): the layouts stack below 90 columns, only the
// code and the console are shown below 80 columns or below 20 rows, and nothing below 30 by 8.
func TestSmallTerminalThresholds(t *testing.T) {
	full := []tui.PaneID{
		tui.PaneSource, tui.PaneVariables, tui.PaneWatch, tui.PaneStack, tui.PaneCoroutines,
		tui.PaneBreakpoints, tui.PaneConsole, tui.PaneOutput,
	}
	stacked := []tui.PaneID{
		tui.PaneSource, tui.PaneVariables, tui.PaneStack, tui.PaneWatch, tui.PaneCoroutines,
		tui.PaneBreakpoints, tui.PaneConsole, tui.PaneOutput,
	}
	minimal := []tui.PaneID{tui.PaneSource, tui.PaneConsole, tui.PaneOutput}
	tests := []struct {
		w, h  int
		class tui.SizeClass
		panes []tui.PaneID
	}{
		{29, 40, tui.SizeTooSmall, nil},
		{200, 7, tui.SizeTooSmall, nil},
		{30, 8, tui.SizeMinimal, minimal},
		{79, 50, tui.SizeMinimal, minimal},
		{200, 19, tui.SizeMinimal, minimal},
		{80, 20, tui.SizeStacked, stacked},
		{89, 50, tui.SizeStacked, stacked},
		{90, 20, tui.SizeFull, full},
		{200, 50, tui.SizeFull, full},
	}
	for _, tt := range tests {
		t.Run(fmt.Sprintf("%dx%d", tt.w, tt.h), func(t *testing.T) {
			scr, err := tui.Arrange(tui.LayoutDefault, tt.w, tt.h)
			require.NoError(t, err)
			require.Equal(t, tt.class, scr.Class())
			require.Equal(t, tt.panes, scr.Panes())
			if tt.class == tui.SizeTooSmall {
				require.Empty(t, scr.Slots())
				require.Contains(t, tui.TooSmallFrame(tt.w, tt.h, nil), "too small: need 30x8")
				return
			}
			source, _ := scr.SlotOf(tui.PaneSource)
			variables, ok := scr.SlotOf(tui.PaneVariables)
			if !ok {
				return
			}
			s, v := scr.Slots()[source].Rect, scr.Slots()[variables].Rect
			if tt.class == tui.SizeFull {
				require.Greater(t, v.X, s.X, "Variables is beside Source")
			} else {
				require.Equal(t, s.X, v.X, "Variables is below Source")
				require.Greater(t, v.Y, s.Y)
			}
		})
	}

	// The IL layout keeps the code that matters to it when only the code is shown.
	scr, err := tui.Arrange(tui.LayoutIL, 70, 18)
	require.NoError(t, err)
	require.Equal(t, []tui.PaneID{tui.PaneDisassembly, tui.PaneConsole, tui.PaneOutput}, scr.Panes())

	_, err = tui.Arrange("no such layout", 80, 24)
	require.Error(t, err)
}
