package tui

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/google/go-dap"
)

// This file is the file picker of the Source pane (spec 16.3, "gf"). It is made of what the shell has: the
// one-shot prompt of the console line is where the user types, as for a search, and the pane draws the files
// that match in its own area while the prompt is open, in place of the file. Enter opens the first of them
// and Esc leaves things as they were; the prompt has no keys to move through the list, so the way to a file
// that is not the first is to type more of its name.

// The scores of the matching of a file name: what a character that matches is worth, and how much more if it
// follows the one before it, if it starts a part of the path (the start, or what comes after a separator), or if
// it is in the name of the file and not in its directories; and what each character that is skipped between two
// matches costs.
const (
	sourceFuzzyMatch       = 8
	sourceFuzzyConsecutive = 16
	sourceFuzzyBoundary    = 14
	sourceFuzzyInName      = 6
	sourceFuzzyGap         = 1
)

// sourceFuzzy matches the query against the text, both as runes. It reports whether the characters of the query
// are in the text in the same order, though not next to each other, how good the best way to place them is, and
// where that puts them, as indexes in the text. exactCase says that a capital of the query matches a capital only:
// without it the case is not looked at. An empty query matches every text and has no places.
func sourceFuzzy(text, query []rune, exactCase bool) (score int, at []int, ok bool) {
	n, m := len(text), len(query)
	if m == 0 {
		return 0, nil, true
	}
	if m > n {
		return 0, nil, false
	}
	same := func(a, b rune) bool {
		return a == b || !exactCase && unicode.ToLower(a) == unicode.ToLower(b)
	}
	name := 0 // Where the name of the file starts: after the last separator.
	for j, r := range text {
		if r == '/' || r == '\\' {
			name = j + 1
		}
	}

	// best[i][j] is the best score of placing the characters of the query up to i with the i-th one at text[j], and
	// from[i][j] where the one before it is then. none says that it cannot be placed there.
	const none = math.MinInt
	best, from := make([][]int, m), make([][]int, m)
	for i := range best {
		best[i], from[i] = make([]int, n), make([]int, n)
		for j := range best[i] {
			best[i][j] = none
		}
	}
	for i := range m {
		// skip is the best score of the earlier character placed before j, less what the characters skipped between
		// cost: it is brought up to date at the end of each step, for the next.
		skip, skipAt := none, -1
		for j := range n {
			if same(query[i], text[j]) {
				gain := sourceFuzzyMatch
				if j == 0 || strings.ContainsRune("/\\._- ", text[j-1]) {
					gain += sourceFuzzyBoundary
				}
				if j >= name {
					gain += sourceFuzzyInName
				}
				prev, prevAt := skip, skipAt
				if i == 0 {
					prev, prevAt = 0, -1
				} else if j > 0 && best[i-1][j-1] != none && best[i-1][j-1]+sourceFuzzyConsecutive > prev {
					prev, prevAt = best[i-1][j-1]+sourceFuzzyConsecutive, j-1
				}
				if prev != none {
					best[i][j], from[i][j] = prev+gain, prevAt
				}
			}
			if i > 0 {
				if skip != none {
					skip -= sourceFuzzyGap
				}
				if best[i-1][j] != none && best[i-1][j] > skip {
					skip, skipAt = best[i-1][j], j
				}
			}
		}
	}

	end := -1
	for j := range n {
		if best[m-1][j] != none && (end < 0 || best[m-1][j] > best[m-1][end]) {
			end = j
		}
	}
	if end < 0 {
		return 0, nil, false
	}
	at = make([]int, m)
	for i, j := m-1, end; i >= 0; i-- {
		at[i] = j
		j = from[i][j]
	}
	return best[m-1][end], at, true
}

// sourcePickerFile is a file of the program as the picker lists it.
type sourcePickerFile struct {
	Src   dap.Source
	Title string // The path, made safe to show: what is matched and drawn.
	runes []rune // Title, for the matching.
}

// sourcePickerHit is a file that matches what was typed: how well, and which characters of its title, as
// indexes in the runes of it.
type sourcePickerHit struct {
	File  *sourcePickerFile
	Score int
	At    []int
}

// sourcePicker is the list of the files of the program, and which of them match what the user typed, the best
// first. It is made by newSourcePicker, and Filter changes what is typed.
type sourcePicker struct {
	files []sourcePickerFile
	query string
	hits  []sourcePickerHit
	ended bool
}

// sourcePickerEnded is the message that forgets a picker whose prompt ended with Cancel (see askFile).
type sourcePickerEnded struct{ Picker *sourcePicker }

// newSourcePicker returns the picker of the sources, with nothing typed: every file is a hit, in the order that
// the session has them.
func newSourcePicker(sources []dap.Source) *sourcePicker {
	k := &sourcePicker{files: make([]sourcePickerFile, len(sources))}
	for i, src := range sources {
		title := SanitizeText(src.Path)
		k.files[i] = sourcePickerFile{Src: src, Title: title, runes: []rune(title)}
	}
	k.Filter("")
	return k
}

// Filter makes query what was typed, and finds the files that match it. A capital makes the matching case
// sensitive, as it does for the search of the panes, and a blank is not part of a path, so it is dropped. The
// best match is first, and of equal ones the shorter path, and then the one that the session lists first; with
// nothing typed the files are in the order that the session lists them.
func (k *sourcePicker) Filter(query string) {
	k.query = strings.Join(strings.Fields(query), "")
	runes, exact := []rune(k.query), k.query != strings.ToLower(k.query)
	k.hits = k.hits[:0]
	for i := range k.files {
		score, at, ok := sourceFuzzy(k.files[i].runes, runes, exact)
		if ok {
			k.hits = append(k.hits, sourcePickerHit{File: &k.files[i], Score: score, At: at})
		}
	}
	if k.query == "" {
		return
	}
	slices.SortStableFunc(k.hits, func(a, b sourcePickerHit) int {
		return cmp.Or(cmp.Compare(b.Score, a.Score), cmp.Compare(len(a.File.runes), len(b.File.runes)))
	})
}

// Query returns what was typed, less the blanks.
func (k *sourcePicker) Query() string { return k.query }

// Total returns how many files the program has, which is how many the picker lists with nothing typed.
func (k *sourcePicker) Total() int { return len(k.files) }

// Hits returns the files that match what was typed, the best first.
func (k *sourcePicker) Hits() []sourcePickerHit { return k.hits }

// End says that the prompt of the picker ended without a choice: it is not drawn from now on.
func (k *sourcePicker) End() { k.ended = true }

// Ended reports whether End was called.
func (k *sourcePicker) Ended() bool { return k.ended }

// openPicker is "gf": it opens the picker over the files that the session says the program has, and asks for
// what to match with the prompt of the console line.
func (p *SourcePane) openPicker() tea.Cmd {
	sources := p.env.Session().Sources()
	if len(sources) == 0 {
		return p.env.Flash("the program has no source files")
	}
	p.picker = newSourcePicker(sources)
	return p.askFile("")
}

// askFile asks for the prompt, with the text that it starts from. Each change of the text filters the files, and
// Esc closes the picker. The prompt may be refused, if another is open: then it ends as Esc does.
func (p *SourcePane) askFile(initial string) tea.Cmd {
	k := p.picker
	return p.env.PromptWith(PromptMsg{
		Label:   "open file: ",
		Initial: initial,
		Change: func(text string) tea.Cmd {
			k.Filter(text)
			return nil
		},
		Cancel: func() tea.Cmd {
			k.End()
			return message(sourcePickerEnded{Picker: k})
		},
		Submit: p.pickerSubmit,
	})
}

// pickerEnded forgets the picker whose prompt ended with Cancel. The picker stops being drawn when it ends, and
// is forgotten when this message comes, which is after the click that may have ended it: the root ends a prompt
// when the pointer clicks anywhere but on the console, and then gives the click to the pane under it, which
// must not take it for a click on the file that the list was drawn over (a click in the gutter sets a breakpoint).
func (p *SourcePane) pickerEnded(m sourcePickerEnded) {
	if p.picker == m.Picker {
		p.picker = nil
	}
}

// pickerSubmit is Enter: the first file that matches is opened. With nothing typed there is nothing to choose,
// and the picker is closed; with text that no file matches the status bar says so, and the prompt comes back
// with the text, so that it can be corrected.
func (p *SourcePane) pickerSubmit(text string) tea.Cmd {
	defer p.tell()
	k := p.picker
	if k == nil {
		return nil
	}
	k.Filter(text)
	switch {
	case k.Query() == "":
		p.picker = nil
		return nil
	case len(k.Hits()) == 0:
		flash := p.env.Flash("no file matches " + k.Query())
		return tea.Batch(flash, p.askFile(text))
	}
	p.picker = nil
	src := k.Hits()[0].File.Src
	line := 1 // The first line of a file that is not the one that is shown, and where the cursor is if it is.
	if p.file != nil && p.file.Key() == sourceKey(src) {
		line = 0
	}
	return p.show(src, line)
}

// pickerView draws the pane while the picker is open: a line that says how many files match, and under it the
// files that do, the best first, with the one that Enter opens marked. When the pane has one row it is that
// one.
func (p *SourcePane) pickerView() string {
	th, k := p.env.Theme(), p.picker
	hits := k.Hits()
	head := fmt.Sprintf("open a file: %d files", k.Total())
	if k.Query() != "" {
		head = fmt.Sprintf("open a file: %d of %d files match", len(hits), k.Total())
	}
	var rows []string
	if len(hits) == 0 {
		rows = append(rows, th.Dim.Apply("   no file matches"))
	}
	for i, hit := range hits[:min(len(hits), p.h)] {
		rows = append(rows, p.pickerRow(hit, i == 0))
	}
	lines := append([]string{th.Dim.Apply(head)}, rows...)
	if p.h == 1 {
		lines = rows
	}
	lines = lines[:min(len(lines), p.h)]
	for len(lines) < p.h {
		lines = append(lines, "")
	}
	for i := range lines {
		lines[i] = fitLine(lines[i], p.w)
	}
	return strings.Join(lines, "\n")
}

// pickerRow draws a file of the list: the mark, and its path with the characters that matched painted. The first
// row, which Enter opens, is in reverse video, as the cursor row of a list is, without the paint of the matches. A
// path that does not fit has its start cut, since the end of it is the name of the file.
func (p *SourcePane) pickerRow(hit sourcePickerHit, selected bool) string {
	th := p.env.Theme()
	room := max(p.w-3, 0)
	if selected {
		return th.Reverse.Apply(fitLine(" › "+sourceTail(hit.File.Title, room), p.w))
	}
	runes := []rune(hit.File.Title)
	matched := make([]bool, len(runes))
	for _, j := range hit.At {
		matched[j] = true
	}
	var sb strings.Builder
	for j := 0; j < len(runes); {
		end := j
		for end < len(runes) && matched[end] == matched[j] {
			end++
		}
		run := string(runes[j:end])
		if matched[j] {
			run = th.Match.Apply(run)
		}
		sb.WriteString(run)
		j = end
	}
	return "   " + sourceTail(sb.String(), room)
}

// sourceTail returns the end of s that fits in w cells, with an ellipsis at its start if s was cut. s may have
// paint in it.
func sourceTail(s string, w int) string {
	width := ansi.StringWidth(s)
	if width <= w {
		return s
	}
	if w <= 0 {
		return ""
	}
	return ansi.TruncateLeft(s, width-w+1, "…")
}
