package doc_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/doc"
	"github.com/stretchr/testify/require"
)

// The fixture lint (testdata/build/lint) is a repository that has no error, a
// case of each warning of section 8.2 of specs/docs.md, and the cases that look
// like one and are not.

func TestLintWarnings(t *testing.T) {
	_, diags := doc.Build(buildFixture("lint"))
	require.Empty(t, buildDiagStrings(buildErrorsOf(diags)))

	// Sorted by file and then by line, with one warning for each of these:
	//   - Topics: one with a summary of 101 characters, and two that nothing
	//     points to. A third, byrelated, is pointed to only by the related of the
	//     topic lonely, so a topic that nothing points to still points to others;
	//     byref is linked to by a link to its heading, and bysee by a @see. The
	//     topic selfie links to itself, to its heading and in its related, which
	//     does not count.
	//   - A package and each kind of entity that has no doc comment, which have
	//     that warning and no other: plain.f has two parameters with no @param,
	//     and no example, and it is not told.
	//   - A documented package whose summary has 101 characters, and a function
	//     of 101. The summary of exact has 100 characters and more than 100 bytes,
	//     so the length is in characters and 100 is allowed.
	//   - A function of three parameters, one of them with a @param.
	//   - A function whose overloads have one parameter each, x and y: there are
	//     two over the function. Its example is in the note of the second
	//     overload, which counts as the function's, and it has no warning for it.
	//   - A documented function with no example.
	//   - A type with no doc comment whose constructor has a note.
	//
	// And the ones that must not have a warning: shown.Box and the type Int of
	// the language have constructors with several parameters, no @param and no
	// example, which are no functions; shown.ok has all it should;
	// shown.same has two overloads with a parameter of the same name, which are
	// one parameter, so it is not a function of several; shown.K is a constant
	// with no example.
	require.Equal(t, []string{
		"docs/topics/lonely.md:1: warning: the summary of topic:lonely is 101 characters long: keep it to 100 or fewer",
		"docs/topics/lonely.md:1: warning: nothing links to topic:lonely: no link, @see or related names it",
		"docs/topics/selfie.md:1: warning: nothing links to topic:selfie: no link, @see or related names it",
		"lib/plain/plain.stubgen:1: warning: package plain has no doc comment",
		"lib/plain/plain.stubgen:3: warning: function plain.f has no doc comment",
		"lib/plain/plain.stubgen:5: warning: constant plain.C has no doc comment",
		"lib/plain/plain.stubgen:7: warning: type plain.T has no doc comment",
		"lib/plain/plain.stubgen:9: warning: struct plain.S has no doc comment",
		"lib/plain/plain.stubgen:10: warning: field plain.S.x has no doc comment",
		"lib/shown/shown.stubgen:2: warning: the summary of package shown is 101 characters long: keep it to 100 or fewer",
		"lib/shown/shown.stubgen:22: warning: the summary of function shown.long is 101 characters long: keep it to 100 or fewer",
		"lib/shown/shown.stubgen:38: warning: function shown.few has several parameters, and no @param for b, c",
		"lib/shown/shown.stubgen:41: warning: function shown.overloads has several parameters, and no @param for x, y",
		"lib/shown/shown.stubgen:59: warning: function shown.bare has no b3 example",
		"lib/shown/shown.stubgen:71: warning: type shown.Unsaid has no doc comment",
	}, buildDiagStrings(diags))
}
