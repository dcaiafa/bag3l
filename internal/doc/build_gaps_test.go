package doc_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/doc"
	"github.com/stretchr/testify/require"
)

// The fixture gaps (testdata/build/gaps) is a repository with four mistakes that
// the fixture errors does not have, each in a file of its own: an unknown type
// of a constant and of a field of a struct, the related of a type page that
// resolves to nothing, and a link to nothing in the header of a table. It also
// has a type page whose related resolves.

// gapsDiagsOf returns the diagnostics of diags that are in file, as lines of
// output.
func gapsDiagsOf(diags []doc.Diag, file string) []string {
	var lines []string
	for _, d := range diags {
		if d.Pos.File == file {
			lines = append(lines, d.String())
		}
	}
	return lines
}

func TestBuildGaps(t *testing.T) {
	d, diags := doc.Build(buildFixture("gaps"))
	require.NotNil(t, d)

	// The type of a constant and the type of a field are checked like those of a
	// signature: an unknown one is an error at the declaration that names it.
	t.Run("unknown_type_of_a_constant", func(t *testing.T) {
		require.Equal(t, []string{
			"lib/consts/consts.stubgen:3: error: unknown type Nope in consts.C" + buildUnknownType,
		}, gapsDiagsOf(diags, "lib/consts/consts.stubgen"))
	})
	t.Run("unknown_type_of_a_field", func(t *testing.T) {
		require.Equal(t, []string{
			"lib/fields/fields.stubgen:5: error: unknown type Nope in fields.S.b" + buildUnknownType,
		}, gapsDiagsOf(diags, "lib/fields/fields.stubgen"))
	})

	// The related of a type page is the See of its entity, and is resolved as a
	// @see is. The error calls it related, the name that the page gives it. What
	// resolves is in the canonical form: print is global.print, and the heading
	// of a topic has the topic: that was left out.
	t.Run("related_of_a_type_page_resolves_to_nothing", func(t *testing.T) {
		require.Equal(t, []string{
			"docs/types/Float.md:1: error: related nosuch does not resolve: " + buildNoSuch,
		}, gapsDiagsOf(diags, "docs/types/Float.md"))
	})
	t.Run("related_of_a_type_page_resolves", func(t *testing.T) {
		require.Empty(t, gapsDiagsOf(diags, "docs/types/Int.md"))
		require.Equal(t, []string{"global.print", "topic:errors#faults"}, buildEntity(t, d, "Int").See)
	})

	// The header of a table is a row of cells with links, as the rows are. The
	// error is at the line of the table, which is the line of its header.
	t.Run("link_in_a_table_header", func(t *testing.T) {
		require.Equal(t, []string{
			"docs/topics/tables.md:8: error: the link [nosuch] does not resolve: " + buildNoSuch,
		}, gapsDiagsOf(diags, "docs/topics/tables.md"))
	})

	// The fixture has no other mistake.
	require.Len(t, diags, 4)
}
