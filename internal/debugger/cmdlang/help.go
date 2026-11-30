package cmdlang

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

// helpIntro opens the output of HelpText. It restates the rules of spec 15
// that are not about one command.
const helpIntro = `Bag3l debugger commands.

A command may be abbreviated to any unambiguous prefix of its name; the
short forms listed below always win. An empty line repeats the previous
stepping command or list. "#" starts a comment and ";" separates
commands. In a script, a command that starts with "-" does not stop the
script when it fails. Tab completes command names, locations, file
names, function names and expressions. "help COMMAND" shows the usage
and examples of one command.
`

// Columns of the command list in HelpText. A summary of at most 46 characters
// keeps a row within 80 columns; a usage wider than the column takes a line of
// its own.
const (
	helpUsageWidth = 24
	helpShortWidth = 4
)

// HelpText returns the help for the whole language: the commands grouped by
// category, each with its usage, short form and summary, and the forms of a
// location. It is generated from the command table, and its lines fit in 80
// columns.
func HelpText() string {
	specs := defaultRegistry.all()

	var sb strings.Builder
	sb.WriteString(helpIntro)
	for _, cat := range Categories() {
		fmt.Fprintf(&sb, "\n%s\n", cat)
		for i := range specs {
			s := &specs[i]
			if s.Category != cat {
				continue
			}
			rest := fmt.Sprintf("%-*s  %s", helpShortWidth, strings.Join(s.Short, ","), s.Summary)
			if utf8.RuneCountInString(s.Usage) <= helpUsageWidth {
				fmt.Fprintf(&sb, "  %-*s  %s\n", helpUsageWidth, s.Usage, rest)
			} else {
				fmt.Fprintf(&sb, "  %s\n  %*s  %s\n", s.Usage, helpUsageWidth, "", rest)
			}
		}
	}

	var takers []string
	for i := range specs {
		if specs[i].takesLocation() {
			takers = append(takers, specs[i].Name)
		}
	}
	formWidth := 0
	for _, f := range locationForms {
		formWidth = max(formWidth, len(f.Form))
	}
	fmt.Fprintf(&sb, "\nLocations (for %s)\n", joinWords(takers, "and"))
	for _, f := range locationForms {
		fmt.Fprintf(&sb, "  %-*s  %s\n", formWidth, f.Form, f.Meaning)
	}
	return sb.String()
}

// HelpFor returns the help for one command: its usage, short forms, what it
// does, examples, and the notes that apply to it. name is resolved like a
// command word, so a short form or an unambiguous prefix works. The error is
// an *UnknownCommandError or an *AmbiguousCommandError.
func HelpFor(name string) (string, error) {
	spec, err := defaultRegistry.resolve(name)
	if err != nil {
		return "", err
	}

	var sb strings.Builder
	fmt.Fprintf(&sb, "usage: %s\n", spec.Usage)
	if len(spec.Short) > 0 {
		fmt.Fprintf(&sb, "short: %s\n", strings.Join(spec.Short, ", "))
	}
	fmt.Fprintf(&sb, "\n%s\n\n%s\n", spec.Summary, spec.Help)

	sb.WriteString("\nExamples:\n")
	for _, ex := range spec.Examples {
		fmt.Fprintf(&sb, "  %s\n", ex)
	}

	var notes []string
	if spec.LaunchOnly {
		notes = append(notes, "Available only when the debugger launched the program (bag3l --debug).")
	}
	if spec.AttachOnly {
		notes = append(notes, "Available only when the debugger attached to the program (bag3l --debug-attach).")
	}
	if spec.TUIOnly {
		notes = append(notes, "Available only in the TUI, not in line mode.")
	}
	if spec.Repeatable {
		notes = append(notes, "An empty line repeats this command.")
	}
	if len(notes) > 0 {
		sb.WriteString("\n")
		for _, note := range notes {
			fmt.Fprintf(&sb, "%s\n", note)
		}
	}
	return sb.String(), nil
}

// takesLocation reports whether the command has a location argument.
func (s *CommandSpec) takesLocation() bool {
	for _, p := range s.params {
		if p.Kind == ArgLocation {
			return true
		}
	}
	return false
}

// joinWords joins words as "a, b and c", with the conjunction that conj is.
func joinWords(words []string, conj string) string {
	switch len(words) {
	case 0:
		return ""
	case 1:
		return words[0]
	default:
		return strings.Join(words[:len(words)-1], ", ") + " " + conj + " " + words[len(words)-1]
	}
}
