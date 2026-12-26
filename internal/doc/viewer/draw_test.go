package viewer

import (
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/dcaiafa/bag3l/internal/doc/render"
	"github.com/stretchr/testify/require"
)

// drawStyledOf returns a span of the text in the style, of link when it is not
// nil.
func drawStyledOf(text string, style render.Style, link *render.Link) render.Span {
	return render.Span{Text: text, Style: style, Link: link}
}

func TestDrawLineLooks(t *testing.T) {
	const (
		reset   = "\x1b[m"
		webOpen = "\x1b]8;;https://bag3l.dev\a"
		webEnd  = "\x1b]8;;\a"
	)
	link := &render.Link{ID: "str"}
	web := &render.Link{URL: "https://bag3l.dev"}

	tests := []struct {
		name          string
		line          render.Line
		options       lineOptions
		colored, gray string // What is drawn with and without colors.
	}{
		{
			name:    "plain link",
			line:    pageLineOf(pageSpanOf("see ", nil), pageSpanOf("str", link), pageSpanOf(" now", nil)),
			options: lineOptions{Width: 13},
			colored: "see \x1b[4;94;4mstr" + reset + " now  ",
			gray:    "see \x1b[4;4mstr" + reset + " now  ",
		},
		{
			name:    "bold link that is current",
			line:    pageLineOf(drawStyledOf("str", render.Bold, link), pageSpanOf("!", nil)),
			options: lineOptions{Width: 4, Current: link},
			colored: "\x1b[1;4;7;94;4mstr" + reset + "!",
			gray:    "\x1b[1;4;7;4mstr" + reset + "!",
		},
		{
			name:    "match over half a link",
			line:    pageLineOf(pageSpanOf("a ", nil), pageSpanOf("string", link)),
			options: lineOptions{Width: 8, Matches: []cellRange{{From: 1, To: 5}}},
			colored: "a\x1b[1;4;33;4m " + reset + "\x1b[1;4;33;4mstr" + reset + "\x1b[4;94;4ming" + reset,
			gray:    "a\x1b[1;3;4;4m " + reset + "\x1b[1;3;4;4mstr" + reset + "\x1b[4;4ming" + reset,
		},
		{
			name: "link in code",
			line: pageLineOf(
				drawStyledOf("a ", render.Code, nil),
				drawStyledOf("str", render.Code, link),
			),
			options: lineOptions{Width: 5},
			colored: "\x1b[36ma " + reset + "\x1b[4;94;4mstr" + reset,
			gray:    "a \x1b[4;4mstr" + reset,
		},
		{
			name:    "selected row",
			line:    pageLineOf(drawStyledOf("ab ", render.Keyword, nil), pageSpanOf("str", link)),
			options: lineOptions{Width: 9, Selected: true},
			colored: "\x1b[1;7;35mab " + reset + "\x1b[4;7;94;4mstr" + reset + "\x1b[7m   " + reset,
			gray:    "\x1b[1;7mab " + reset + "\x1b[4;7;4mstr" + reset + "\x1b[7m   " + reset,
		},
		{
			name:    "selected row with the current link",
			line:    pageLineOf(pageSpanOf("ab ", nil), pageSpanOf("str", link)),
			options: lineOptions{Width: 7, Selected: true, Current: link},
			colored: "\x1b[7mab " + reset + "\x1b[4;7;94;4mstr" + reset + "\x1b[7m " + reset,
			gray:    "\x1b[7mab " + reset + "\x1b[4;7;4mstr" + reset + "\x1b[7m " + reset,
		},
		{
			name:    "selected blank row",
			line:    render.Line{},
			options: lineOptions{Width: 3, Selected: true},
			colored: "\x1b[7m   " + reset,
			gray:    "\x1b[7m   " + reset,
		},
		{
			name:    "url",
			line:    pageLineOf(pageSpanOf("at ", nil), pageSpanOf("here", web)),
			options: lineOptions{Width: 8},
			colored: "at " + webOpen + "\x1b[4;94;4mhere" + reset + webEnd + " ",
			gray:    "at " + webOpen + "\x1b[4;4mhere" + reset + webEnd + " ",
		},
		{
			name: "match in a url",
			line: pageLineOf(pageSpanOf("here", web)),
			options: lineOptions{
				Width: 4, Current: web, Matches: []cellRange{{From: 0, To: 2}},
			},
			colored: webOpen + "\x1b[1;4;7;33;4mhe" + reset + webEnd + webOpen + "\x1b[4;7;94;4mre" + reset + webEnd,
			gray:    webOpen + "\x1b[1;3;4;7;4mhe" + reset + webEnd + webOpen + "\x1b[4;7;4mre" + reset + webEnd,
		},
		{
			name:    "cut wide characters keep their looks",
			line:    pageLineOf(pageSpanOf("漢", link), drawStyledOf("字", render.Number, nil)),
			options: lineOptions{Left: 1, Width: 2},
			colored: "\x1b[4;94;4m " + reset + "\x1b[36m " + reset,
			gray:    "\x1b[4;4m " + reset + " ",
		},
		{
			name: "matches in any order and over the edges",
			line: pageTextLine("abcdefgh"),
			options: lineOptions{
				Left: 2, Width: 4, Matches: []cellRange{{From: 5, To: 20}, {From: 0, To: 3}},
			},
			colored: "\x1b[1;4;33;4mc" + reset + "de\x1b[1;4;33;4mf" + reset,
			gray:    "\x1b[1;3;4;4mc" + reset + "de\x1b[1;3;4;4mf" + reset,
		},
	}

	colored, gray := newTheme(true), newTheme(false)
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.colored, colored.DrawLine(tc.line, tc.options), "with colors")
			require.Equal(t, tc.gray, gray.DrawLine(tc.line, tc.options), "without colors")
		})
	}
}

func TestDrawLineRuns(t *testing.T) {
	const (
		open  = "\x1b[4;94;4m"
		reset = "\x1b[m"
		end   = "\x1b]8;;\a"
	)
	one := &render.Link{ID: "str"}
	two := &render.Link{ID: "str"}
	web := &render.Link{URL: "https://a"}
	sameWeb := &render.Link{URL: "https://a"}
	webOpen := "\x1b]8;;https://a\a"

	tests := []struct {
		name  string
		spans []render.Span
		want  string
	}{
		{
			name:  "spans of one look",
			spans: []render.Span{pageSpanOf("a", nil), drawStyledOf("b", render.Underline, nil)},
			want:  "ab",
		},
		{
			name:  "two links to one target",
			spans: []render.Span{pageSpanOf("a", one), pageSpanOf("b", two)},
			want:  open + "ab" + reset,
		},
		{
			name:  "spans of one link to the web",
			spans: []render.Span{pageSpanOf("a ", web), pageSpanOf("b", web)},
			want:  webOpen + open + "a b" + reset + end,
		},
		{
			name:  "two links to one address",
			spans: []render.Span{pageSpanOf("a", web), pageSpanOf("b", sameWeb)},
			want:  webOpen + open + "a" + reset + end + webOpen + open + "b" + reset + end,
		},
		{
			name:  "a link to the web beside another link",
			spans: []render.Span{pageSpanOf("a", web), pageSpanOf("b", one)},
			want:  webOpen + open + "a" + reset + end + open + "b" + reset,
		},
	}

	th := newTheme(true)
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.want, th.DrawLine(pageLineOf(tc.spans...), lineOptions{Width: ansi.StringWidth(tc.want)}))
		})
	}
}

func TestDrawLineCurrentLink(t *testing.T) {
	link := &render.Link{ID: "str"}
	other := &render.Link{ID: "str"}
	line := pageLineOf(
		pageSpanOf("a", link),
		drawStyledOf("b", render.Bold, link),
		pageSpanOf(" ", nil),
		pageSpanOf("c", other),
	)

	got := newTheme(true).DrawLine(line, lineOptions{Width: 4, Current: link})

	require.Equal(t, "\x1b[4;7;94;4ma\x1b[m\x1b[1;4;7;94;4mb\x1b[m \x1b[4;94;4mc\x1b[m", got)
}

func TestDrawLineCells(t *testing.T) {
	tests := []struct {
		name        string
		text        string
		left, width int
		want        string
	}{
		{"short", "ab", 0, 5, "ab   "},
		{"exact", "abcde", 0, 5, "abcde"},
		{"long", "abcdefgh", 0, 5, "abcde"},
		{"scrolled", "abcdefgh", 2, 4, "cdef"},
		{"scrolled past the text", "abcd", 2, 4, "cd  "},
		{"left at the end", "abcd", 4, 3, "   "},
		{"left past the end", "abcd", 90, 3, "   "},
		{"blank line", "", 0, 3, "   "},
		{"wide character at the left edge", "漢字ab", 1, 4, " 字a"},
		{"wide character at the right edge", "漢字ab", 0, 3, "漢 "},
		{"wide characters at both edges", "漢字ab", 1, 2, "  "},
		{"wide character wider than the view", "漢", 0, 1, " "},
		{"second cell of the last wide character", "a漢", 2, 3, "   "},
		{"tab", "a\tb", 0, 7, "a    b "},
		{"cut tab", "a\tb", 2, 4, "   b"},
		{"combining accent", "e\u0301xy", 0, 2, "e\u0301x"},
		{"keycap", "1\ufe0f\u20e3x", 0, 4, "1\ufe0f\u20e3x "},
		{"cut keycap", "1\ufe0f\u20e3x", 1, 2, " x"},
		{"no width", "abc", 0, 0, ""},
		{"negative width", "abc", 1, -2, ""},
	}

	link := &render.Link{URL: "https://a"}
	marks := []struct {
		name    string
		link    *render.Link
		options lineOptions
	}{
		{name: "plain"},
		{name: "current link to the web", link: link, options: lineOptions{Current: link}},
		{name: "matched", options: lineOptions{Matches: []cellRange{{From: 0, To: 2}, {From: 3, To: 90}}}},
		{name: "selected", options: lineOptions{Selected: true}},
	}

	th := newTheme(true)
	for _, tc := range tests {
		for _, m := range marks {
			t.Run(tc.name+"/"+m.name, func(t *testing.T) {
				var line render.Line
				if tc.text != "" {
					line = pageLineOf(pageSpanOf(tc.text, m.link))
				}
				o := m.options
				o.Left, o.Width = tc.left, tc.width

				got := th.DrawLine(line, o)

				require.Equal(t, tc.want, ansi.Strip(got))
				require.Equal(t, max(tc.width, 0), ansi.StringWidth(got), "drawn %q", got)
			})
		}
	}
}

func TestDrawLineOfAPage(t *testing.T) {
	th := newTheme(true)
	for _, id := range []string{"topic:guide", "topic:table"} {
		p := renderedPage(t, id, 40)
		for i := range p.Len() {
			for left := range p.LineWidth(i) + 2 {
				for _, width := range []int{1, 2, 7, 80} {
					got := th.DrawLine(p.Line(i), lineOptions{Left: left, Width: width})
					require.Equal(t, width, ansi.StringWidth(got), "%s line %d left %d: %q", id, i, left, got)
				}
			}
		}
	}
}
