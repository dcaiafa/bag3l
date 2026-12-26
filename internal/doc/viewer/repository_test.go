package viewer

import (
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/dcaiafa/bag3l/internal/doc"
	"github.com/dcaiafa/bag3l/internal/doc/lookup"
	"github.com/dcaiafa/bag3l/internal/doc/model"
	"github.com/dcaiafa/bag3l/internal/doc/render"
	"github.com/stretchr/testify/require"
)

// The tests of this file run over the documentation of this repository, as docgen
// builds it (section 11 of specs/docs-tui.md). It changes often, so they hold
// whatever it says.

// repositoryHeight is the height of the screen that the pages are opened on. It
// is lower than that of a screen whose size is not known, so that a section near
// the end of its page has to be put at the top again when the size arrives.
const repositoryHeight = 12

// repositoryBuild builds the model once for all the tests of this file.
var repositoryBuild = sync.OnceValues(func() (*model.Docs, []doc.Diag) {
	return doc.Build("../../..")
})

// repositoryDocs returns the documentation of this repository, and fails the test
// when it has errors, since the model is not meant to be used then.
func repositoryDocs(t *testing.T) *model.Docs {
	t.Helper()
	docs, diags := repositoryBuild()
	var errs []string
	for _, diag := range diags {
		if diag.Severity == doc.Error {
			errs = append(errs, diag.String())
		}
	}
	require.Empty(t, errs, "the documentation has errors:\n%s", strings.Join(errs, "\n"))
	return docs
}

// repositoryPages returns every page of the documentation laid out for width, by
// id: the home page and that of each thing. A section has no page of its own,
// since it is a place in that of its topic.
func repositoryPages(index *lookup.Index, width int) map[string]*page {
	renderer := render.New(render.Config{Index: index, Width: width})
	pages := map[string]*page{"": newPage("", width, renderer.Home())}
	for _, thing := range index.Things() {
		if thing.Kind() != lookup.KindSection {
			pages[thing.ID()] = newPage(thing.ID(), width, renderer.Page(thing))
		}
	}
	return pages
}

// repositoryIDs returns the ids of the pages, sorted, so that what a test reports
// is in the same order in each run.
func repositoryIDs(pages map[string]*page) []string {
	ids := make([]string, 0, len(pages))
	for id := range pages {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	return ids
}

// repositoryRows returns the rows that a window of w by n cells shows of p when
// the line top is first in it and it is not scrolled to the side.
func repositoryRows(p *page, top, w, n int) []string {
	rows := make([]string, n)
	for i := range rows {
		text := strings.ReplaceAll(lineText(p.Line(top+i)), "\t", tabText)
		rows[i] = viewerPad(ansi.Truncate(text, w, ""), w)
	}
	return rows
}

// repositoryOpenFault opens the thing as a key of the command does, and returns
// what is wrong with what the screen then shows, or "" when nothing is. The page
// is that of pages, which are laid out for width.
func repositoryOpenFault(t *testing.T, docs *model.Docs, pages map[string]*page, thing lookup.Thing, width int) string {
	t.Helper()
	pageID, anchor := thing.ID(), ""
	if thing.Kind() == lookup.KindSection {
		pageID, anchor = thing.Topic().ID, thing.Heading().Anchor
	}
	p := pages[pageID]
	line := 0
	if anchor != "" {
		line = -1
		for i := range p.Len() {
			if p.Line(i).Heading > 0 && p.Line(i).Anchor == anchor {
				line = i
				break
			}
		}
		if line < 0 {
			return "the page of its topic has no heading with its anchor"
		}
	}

	h := newHarness(t, Config{Docs: docs, Key: thing.ID()}, width, repositoryHeight)
	window := viewerWindow(h)
	if strings.TrimSpace(strings.Join(window, "")) == "" {
		return "the window is empty"
	}

	// A heading near the end of a page cannot be the first row of the window.
	top := min(line, max(p.Len()-len(window), 0))
	x, y, ok := h.Cursor()
	if !ok || x != 0 || y != 1+line-top {
		return fmt.Sprintf("the cursor is at (%d, %d), shown: %t, and not at (0, %d)", x, y, ok, 1+line-top)
	}
	want := repositoryRows(p, top, width, len(window))
	if !slices.Equal(want, window) {
		return fmt.Sprintf("the window does not show the page from line %d:\n%s", top, h.Frame())
	}
	return ""
}

func TestRepositoryEveryThingOpens(t *testing.T) {
	docs := repositoryDocs(t)
	index := lookup.New(docs)

	var faults []string
	for _, width := range []int{80, 40} {
		pages := repositoryPages(index, width)
		for _, thing := range index.Things() {
			// The viewer opens the home page for a key that does not resolve.
			found, ok := index.Resolve(thing.ID())
			if !ok || found != thing {
				faults = append(faults, fmt.Sprintf("%s: the id does not resolve to the thing", thing.ID()))
				continue
			}
			fault := repositoryOpenFault(t, docs, pages, thing, width)
			if fault != "" {
				faults = append(faults, fmt.Sprintf("%s at %d: %s", thing.ID(), width, fault))
			}
		}
	}
	require.Empty(t, faults, "things that do not open:\n%s", strings.Join(faults, "\n"))
}

func TestRepositoryEveryLinkLeadsSomewhere(t *testing.T) {
	index := lookup.New(repositoryDocs(t))

	var faults []string
	for _, width := range []int{80, 40} {
		pages := repositoryPages(index, width)
		for _, id := range repositoryIDs(pages) {
			for _, l := range pages[id].Links() {
				if l.Link.URL != "" {
					continue
				}
				_, ok := index.Thing(l.Link.ID)
				if !ok {
					faults = append(faults, fmt.Sprintf("page %q at %d, line %d: a link to %q",
						id, width, l.Start.Line, l.Link.ID))
				}
			}
		}
	}
	require.Empty(t, faults, "links that lead nowhere:\n%s", strings.Join(faults, "\n"))
}

func TestRepositoryEveryThingIsReached(t *testing.T) {
	index := lookup.New(repositoryDocs(t))

	for _, width := range []int{80, 40} {
		pages := repositoryPages(index, width)
		reached := make(map[string]bool) // The ids of the links.
		visited := map[string]bool{"": true}
		queue := []string{""} // The ids of the pages to read the links of.
		for len(queue) > 0 {
			p := pages[queue[0]]
			queue = queue[1:]
			for _, l := range p.Links() {
				thing, ok := index.Thing(l.Link.ID)
				if !ok {
					continue // An address of the web.
				}
				reached[thing.ID()] = true
				next := thing.ID()
				if thing.Kind() == lookup.KindSection {
					next = thing.Topic().ID
				}
				if !visited[next] {
					visited[next] = true
					queue = append(queue, next)
				}
			}
		}

		var missing []string
		for _, thing := range index.Things() {
			if !reached[thing.ID()] {
				missing = append(missing, thing.ID())
			}
		}
		require.Empty(t, missing, "no links lead from the home page to these at %d:\n%s",
			width, strings.Join(missing, "\n"))
	}
}

func TestRepositoryEveryPlaceIsFound(t *testing.T) {
	index := lookup.New(repositoryDocs(t))

	var faults []string
	for _, width := range []int{80, 40} {
		pages := repositoryPages(index, width)
		for _, id := range repositoryIDs(pages) {
			p := pages[id]
			for line := range p.Len() {
				pos := p.Snap(cellPos{Line: line})
				found := p.Find(p.Place(pos))
				if found != pos {
					faults = append(faults, fmt.Sprintf("page %q at %d: %v %q is found at %v",
						id, width, pos, lineText(p.Line(line)), found))
				}
			}
		}
	}
	require.Empty(t, faults, "places that are not found:\n%s", strings.Join(faults, "\n"))
}
