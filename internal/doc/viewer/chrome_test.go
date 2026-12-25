package viewer

import (
	"fmt"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/dcaiafa/bag3l/internal/doc/lookup"
	"github.com/dcaiafa/bag3l/internal/doc/model"
	"github.com/dcaiafa/bag3l/internal/doc/render"
	"github.com/stretchr/testify/require"
)

// chromeIndex returns the index of a small model with a thing of each kind of
// path, and two things whose parent it does not have.
func chromeIndex() *lookup.Index {
	entity := func(id, kind, pkg, name, summary string) *model.Entity {
		return &model.Entity{ID: id, Kind: kind, Package: pkg, Name: name, Summary: summary}
	}
	return lookup.New(&model.Docs{
		Schema: model.Schema,
		Packages: []*model.Package{
			{ID: "str", Summary: "Works with strings."},
			{ID: "global", Summary: "Provides the builtins."},
		},
		Entities: []*model.Entity{
			entity("Regex", model.KindBuiltinType, "", "Regex", "Represents a compiled regular expression."),
			entity("global.print", model.KindFunc, "global", "print", "Writes its arguments."),
			entity("str.replace", model.KindFunc, "str", "replace", "Replaces."),
			entity("str.MAX", model.KindConst, "str", "MAX", "The most."),
			entity("str.Builder", model.KindType, "str", "Builder", "Builds."),
			entity("str.LinesOptions", model.KindStruct, "str", "LinesOptions", ""),
			entity("str.LinesOptions.max_line_size", model.KindField, "str", "max_line_size", "The limit."),
			entity("str.Gone.field", model.KindField, "str", "field", ""),
			entity("gone.func", model.KindFunc, "gone", "func", ""),
		},
		Topics: []*model.Topic{{
			ID:       "topic:errors",
			Title:    "Errors, try and catch",
			Headings: []*model.Heading{{Anchor: "faults", Level: 2, Title: "Faults"}},
		}},
	})
}

func TestChromeCrumbs(t *testing.T) {
	var (
		home    = crumb{Label: "Docs"}
		str     = crumb{Label: "str", ID: "str"}
		global  = crumb{Label: "builtins", ID: "global"}
		options = crumb{Label: "str.LinesOptions", ID: "str.LinesOptions"}
		errors  = crumb{Label: "errors", ID: "topic:errors"}
	)
	tests := []struct {
		id     string
		want   []crumb
		parent string
	}{
		{"", []crumb{home}, ""},
		{"nosuch", []crumb{home}, ""},
		{"str", []crumb{home, str}, ""},
		{"global", []crumb{home, global}, ""},
		{"Regex", []crumb{home, {Label: "Regex", ID: "Regex"}}, ""},
		{"topic:errors", []crumb{home, errors}, ""},
		{"topic:errors#faults", []crumb{home, errors, {Label: "errors#faults", ID: "topic:errors#faults"}}, "topic:errors"},
		{"global.print", []crumb{home, global, {Label: "print", ID: "global.print"}}, "global"},
		{"str.replace", []crumb{home, str, {Label: "str.replace", ID: "str.replace"}}, "str"},
		{"str.MAX", []crumb{home, str, {Label: "str.MAX", ID: "str.MAX"}}, "str"},
		{"str.Builder", []crumb{home, str, {Label: "str.Builder", ID: "str.Builder"}}, "str"},
		{"str.LinesOptions", []crumb{home, str, options}, "str"},
		{
			"str.LinesOptions.max_line_size",
			[]crumb{home, str, options, {Label: "str.LinesOptions.max_line_size", ID: "str.LinesOptions.max_line_size"}},
			"str.LinesOptions",
		},
		{"str.Gone.field", []crumb{home, str, {Label: "str.Gone.field", ID: "str.Gone.field"}}, "str"},
		{"gone.func", []crumb{home, {Label: "gone.func", ID: "gone.func"}}, ""},
	}

	index := chromeIndex()
	for _, tc := range tests {
		t.Run(tc.id, func(t *testing.T) {
			require.Equal(t, tc.want, crumbsOf(index, tc.id))
			require.Equal(t, tc.parent, parentOf(index, tc.id))
		})
	}
}

// chromeZoneText is a zone of a header as the text that it covers.
type chromeZoneText struct {
	Text string
	Kind zoneKind
	ID   string
}

// chromeZoneTexts returns the text that each zone covers in the row.
func chromeZoneTexts(row string, zones []zone) []chromeZoneText {
	var out []chromeZoneText
	for _, z := range zones {
		out = append(out, chromeZoneText{Text: ansi.Cut(ansi.Strip(row), z.From, z.To), Kind: z.Kind, ID: z.ID})
	}
	return out
}

func TestChromeHeader(t *testing.T) {
	var (
		back    = chromeZoneText{Text: "‹", Kind: zoneBack}
		forward = chromeZoneText{Text: "›", Kind: zoneForward}
		help    = chromeZoneText{Text: "? help", Kind: zoneHelp}
		home    = chromeZoneText{Text: "Docs", Kind: zonePage}
		str     = chromeZoneText{Text: "str", Kind: zonePage, ID: "str"}
		global  = chromeZoneText{Text: "builtins", Kind: zonePage, ID: "global"}
		options = chromeZoneText{Text: "str.LinesOptions", Kind: zonePage, ID: "str.LinesOptions"}
	)
	const field = "str.LinesOptions.max_line_size"
	// pad returns the row with the help at its right edge.
	pad := func(left string, width int) string {
		return left + strings.Repeat(" ", width-ansi.StringWidth(left)-len("? help")) + "? help"
	}
	// fill returns the row with no help.
	fill := func(left string, width int) string {
		return left + strings.Repeat(" ", width-ansi.StringWidth(left))
	}

	tests := []struct {
		name  string
		id    string
		width int
		want  string
		zones []chromeZoneText // Those between the arrows and the help.
		help  bool
	}{
		{"home", "", 80, pad(" ‹ ›  Docs", 80), nil, true},
		{"home", "", 40, pad(" ‹ ›  Docs", 40), nil, true},
		{"home", "", 20, pad(" ‹ ›  Docs", 20), nil, true},
		{"home with just room for the help", "", 17, " ‹ ›  Docs ? help", nil, true},
		{"home with no room for the help", "", 16, fill(" ‹ ›  Docs", 16), nil, false},

		{"package", "str", 80, pad(" ‹ ›  Docs › str", 80), []chromeZoneText{home}, true},
		{"package", "str", 40, pad(" ‹ ›  Docs › str", 40), []chromeZoneText{home}, true},
		{"package", "str", 20, fill(" ‹ ›  Docs › str", 20), []chromeZoneText{home}, false},

		{"builtins", "global", 80, pad(" ‹ ›  Docs › builtins", 80), []chromeZoneText{home}, true},
		{"builtins", "global", 40, pad(" ‹ ›  Docs › builtins", 40), []chromeZoneText{home}, true},
		{"builtins", "global", 20, " ‹ ›  Docs › builti…", []chromeZoneText{home}, false},

		{"builtin", "global.print", 80, pad(" ‹ ›  Docs › builtins › print", 80), []chromeZoneText{home, global}, true},
		{"builtin", "global.print", 40, pad(" ‹ ›  Docs › builtins › print", 40), []chromeZoneText{home, global}, true},
		{"builtin", "global.print", 20, " ‹ ›  Docs › … › pr…", []chromeZoneText{home}, false},

		{
			"field", "str.LinesOptions.max_line_size", 80,
			pad(" ‹ ›  Docs › str › str.LinesOptions › "+field, 80),
			[]chromeZoneText{home, str, options}, true,
		},
		{
			"field with one part left out", "str.LinesOptions.max_line_size", 73,
			pad(" ‹ ›  Docs › … › str.LinesOptions › "+field, 73),
			[]chromeZoneText{home, options}, true,
		},
		{
			"field with all parts left out", "str.LinesOptions.max_line_size", 72,
			pad(" ‹ ›  Docs › … › "+field, 72),
			[]chromeZoneText{home}, true,
		},
		{
			"field with its label cut", "str.LinesOptions.max_line_size", 40,
			" ‹ ›  Docs › … › str.LinesOption… ? help",
			[]chromeZoneText{home}, true,
		},
		{"field", "str.LinesOptions.max_line_size", 20, " ‹ ›  Docs › … › st…", []chromeZoneText{home}, false},

		{"topic", "topic:errors", 80, pad(" ‹ ›  Docs › errors", 80), []chromeZoneText{home}, true},
		{"topic", "topic:errors", 40, pad(" ‹ ›  Docs › errors", 40), []chromeZoneText{home}, true},
		{"topic", "topic:errors", 20, fill(" ‹ ›  Docs › errors", 20), []chromeZoneText{home}, false},
	}

	index := chromeIndex()
	th := newTheme(true)
	for _, tc := range tests {
		t.Run(fmt.Sprintf("%s at %d", tc.name, tc.width), func(t *testing.T) {
			row, zones := th.DrawHeader(headerInfo{Crumbs: crumbsOf(index, tc.id)}, tc.width)

			require.Equal(t, tc.want, ansi.Strip(row))
			want := append([]chromeZoneText{back, forward}, tc.zones...)
			if tc.help {
				want = append(want, help)
			}
			require.Equal(t, want, chromeZoneTexts(row, zones))
		})
	}
}

func TestChromeHeaderLooks(t *testing.T) {
	const reset = "\x1b[m"
	info := headerInfo{Crumbs: crumbsOf(chromeIndex(), "str.replace")}
	separator := "\x1b[2m › " + reset

	info.CanBack = true
	row, _ := newTheme(true).DrawHeader(info, 37)
	require.Equal(t, " \x1b[1m‹"+reset+" \x1b[2m›"+reset+"  "+
		"\x1b[4;94;4mDocs"+reset+separator+"\x1b[4;94;4mstr"+reset+separator+"str.replace ? help", row,
		"with colors, and back only")

	info.CanBack, info.CanForward = false, true
	row, _ = newTheme(false).DrawHeader(info, 37)
	require.Equal(t, " \x1b[2m‹"+reset+" \x1b[1m›"+reset+"  "+
		"\x1b[4;4mDocs"+reset+separator+"\x1b[4;4mstr"+reset+separator+"str.replace ? help", row,
		"without colors, and forward only")
}

// TestChromeHeaderAnyWidth checks that every header has its exact width, and that
// no zone is outside of it.
func TestChromeHeaderAnyWidth(t *testing.T) {
	index := chromeIndex()
	th := newTheme(true)
	ids := []string{"", "str", "global", "global.print", "str.LinesOptions.max_line_size", "topic:errors#faults"}
	for _, id := range ids {
		crumbs := crumbsOf(index, id)
		for w := 1; w <= 90; w++ {
			row, zones := th.DrawHeader(headerInfo{Crumbs: crumbs}, w)

			require.Equal(t, w, ansi.StringWidth(row), "%q at %d: %q", id, w, row)
			end := 0
			for _, z := range zones {
				require.GreaterOrEqual(t, z.From, end, "%q at %d: %v", id, w, zones)
				require.Greater(t, z.To, z.From, "%q at %d: %v", id, w, zones)
				require.LessOrEqual(t, z.To, w, "%q at %d: %v", id, w, zones)
				end = z.To
			}
		}
		require.Equal(t, crumbsOf(index, id), crumbs, "the crumbs of %q are not changed", id)
	}
}

func TestChromeHeaderVeryNarrow(t *testing.T) {
	row, zones := newTheme(true).DrawHeader(headerInfo{Crumbs: crumbsOf(chromeIndex(), "str")}, 8)

	require.Equal(t, " ‹ ›  Do", ansi.Strip(row))
	require.Equal(t, []chromeZoneText{
		{Text: "‹", Kind: zoneBack},
		{Text: "›", Kind: zoneForward},
		{Text: "Do", Kind: zonePage},
	}, chromeZoneTexts(row, zones))
}

func TestChromeHeaderWideLabel(t *testing.T) {
	crumbs := []crumb{{Label: "Docs"}, {Label: "漢字漢字", ID: "x"}}

	row, _ := newTheme(true).DrawHeader(headerInfo{Crumbs: crumbs}, 17)

	// The second character does not fit beside the "…", and leaves its cell free.
	require.Equal(t, " ‹ ›  Docs › 漢… ", ansi.Strip(row))
}

func TestChromeStatus(t *testing.T) {
	const link = "→ Regex  Represents a compiled regular expression that matches text."

	tests := []struct {
		name  string
		info  statusInfo
		width int
		want  string
	}{
		{"whole", statusInfo{Left: link, Place: "Top"}, 80, link + "         Top"},
		{"whole with just two cells", statusInfo{Left: "abc", Place: "All"}, 8, "abc  All"},
		{"cut by one cell", statusInfo{Left: "abcd", Place: "All"}, 8, "ab…  All"},
		{"long", statusInfo{Left: link, Place: "Top"}, 40, "→ Regex  Represents a compiled reg…  Top"},
		{"long", statusInfo{Left: link, Place: "Top"}, 20, "→ Regex  Repre…  Top"},
		{"with a count", statusInfo{Left: link, Count: "2/7", Place: "42%"}, 20, "→ Regex  …  2/7  42%"},
		{"nothing at the left", statusInfo{Place: "Bot"}, 10, "       Bot"},
		{"room for the ellipsis only", statusInfo{Left: "abc", Place: "All"}, 6, "…  All"},
		{"no room for the left", statusInfo{Left: "abc", Place: "All"}, 5, "  All"},
		{"the right part alone fits", statusInfo{Left: "abc", Count: "2/7", Place: "42%"}, 8, "2/7  42%"},
		{"the right part does not fit", statusInfo{Left: "abc", Count: "2/7", Place: "42%"}, 7, "2/7  42"},
		{"one cell", statusInfo{Left: "abc", Count: "2/7", Place: "42%"}, 1, "2"},
		{"wide characters that fit", statusInfo{Left: "漢字漢字", Place: "All"}, 10, "漢字…  All"},
		{"wide character beside the ellipsis", statusInfo{Left: "漢字漢字", Place: "All"}, 9, "漢…   All"},
		{"keycaps", statusInfo{Left: "1\ufe0f\u20e32\ufe0f\u20e33", Place: "All"}, 9, "1\ufe0f\u20e3…   All"},
		{"no width", statusInfo{Left: "abc", Place: "All"}, 0, ""},
	}

	th := newTheme(true)
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := th.DrawStatus(tc.info, tc.width)

			require.Equal(t, tc.want, got, "at %d", tc.width)
			require.Equal(t, tc.width, ansi.StringWidth(got), "at %d: %q", tc.width, got)
		})
	}
}

func TestChromeLinkText(t *testing.T) {
	tests := []struct {
		name string
		link render.Link
		want string
	}{
		{"entity", render.Link{ID: "Regex"}, "→ Regex  Represents a compiled regular expression."},
		{"builtin", render.Link{ID: "global.print"}, "→ print  Writes its arguments."},
		{"package of the builtins", render.Link{ID: "global"}, "→ global  Provides the builtins."},
		{"topic", render.Link{ID: "topic:errors"}, "→ errors  Errors, try and catch"},
		{"section", render.Link{ID: "topic:errors#faults"}, "→ errors#faults  Errors, try and catch › Faults"},
		{"no summary", render.Link{ID: "str.LinesOptions"}, "→ str.LinesOptions"},
		{"url", render.Link{URL: "https://bag3l.dev"}, "→ https://bag3l.dev"},
		{"unknown id", render.Link{ID: "nosuch"}, "→ nosuch"},
	}

	index := chromeIndex()
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.want, linkText(index, &tc.link))
		})
	}
}
