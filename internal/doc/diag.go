package doc

import (
	"fmt"

	"github.com/dcaiafa/bag3l/internal/doc/model"
)

// Severity says how bad a Diag is.
type Severity int

const (
	// Error is a problem that fails the build of the documentation.
	Error Severity = iota
	// Warning is a matter of style, which is reported on request.
	Warning
)

// Diag is a problem found in a source file.
type Diag struct {
	Pos      model.Source
	Severity Severity
	Msg      string
}

// String returns the diagnostic as a line of output:
// "lib/str/str.stubgen:12: error: ...".
func (d Diag) String() string {
	return fmt.Sprintf("%s:%d: %s: %s", d.Pos.File, d.Pos.Line, severityName(d.Severity), d.Msg)
}

func severityName(s Severity) string {
	if s == Warning {
		return "warning"
	}
	return "error"
}

// HasErrors reports whether any of diags is an error.
func HasErrors(diags []Diag) bool {
	for _, d := range diags {
		if d.Severity == Error {
			return true
		}
	}
	return false
}
