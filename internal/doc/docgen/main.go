// Command docgen builds the documentation of the repository (section 8 of
// specs/docs.md): it collects the doc comments of the .stubgen specs under lib/
// and the doc files under docs/, checks them, and writes them as JSON.
//
// Usage:
//
//	go run ./internal/doc/docgen [-root DIR] [-o FILE] [-lint] [-check]
//
//	-root DIR  the root directory of the repository (default ".")
//	-o FILE    write the JSON to FILE (default: standard output); when FILE
//	           ends in .gz the JSON is compact and gzipped, as the bag3l
//	           binary embeds it (section 4.1 of specs/doc_cli.md), and
//	           otherwise it is indented
//	-lint      also print the warnings
//	-check     check the documentation, but do not write the JSON
//
// The errors, and the warnings with -lint, are printed to standard error, one
// per line: "lib/str/str.stubgen:12: error: ...". When there is an error docgen
// exits with status 1 and writes nothing: the file of -o is neither created nor
// changed. It exits with status 2 when the command line is wrong.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/dcaiafa/bag3l/internal/doc"
	"github.com/dcaiafa/bag3l/internal/doc/docdata"
	"github.com/dcaiafa/bag3l/internal/doc/model"
)

// The exit statuses of docgen.
const (
	exitOK    = 0
	exitError = 1 // The documentation has an error, or the JSON could not be written.
	exitUsage = 2
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// run is docgen with the given arguments and streams. It returns the exit
// status.
func run(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("docgen", flag.ContinueOnError)
	flags.SetOutput(stderr)
	root := flags.String("root", ".", "the root directory of the repository")
	out := flags.String("o", "", "the file to write the JSON to (default: standard output); compact and gzipped when it ends in .gz")
	lint := flags.Bool("lint", false, "also print the warnings")
	check := flags.Bool("check", false, "check the documentation, but do not write the JSON")
	err := flags.Parse(args)
	switch {
	case errors.Is(err, flag.ErrHelp):
		return exitOK
	case err != nil:
		return exitUsage
	case flags.NArg() > 0:
		fmt.Fprintf(stderr, "docgen: unexpected argument %q\n", flags.Arg(0))
		return exitUsage
	}

	d, diags := doc.Build(*root)
	for _, diag := range diags {
		if diag.Severity == doc.Error || *lint {
			fmt.Fprintln(stderr, diag.String())
		}
	}
	if doc.HasErrors(diags) {
		return exitError
	}
	if *check {
		return exitOK
	}

	// The bytes are whole before anything is written: a file that is emptied or
	// half written would pass for a good one.
	data, err := encode(d, strings.HasSuffix(*out, ".gz"))
	if err != nil {
		fmt.Fprintf(stderr, "docgen: %v\n", err)
		return exitError
	}
	if *out == "" {
		_, err = stdout.Write(data)
	} else {
		err = os.WriteFile(*out, data, 0o644)
	}
	if err != nil {
		fmt.Fprintf(stderr, "docgen: %v\n", err)
		return exitError
	}
	return exitOK
}

// encode returns the bytes that docgen writes for d: with gz, the compact JSON,
// gzipped, that the bag3l binary embeds (docdata.Encode, section 4.1 of
// specs/doc_cli.md), and otherwise the indented JSON, which ends with a newline.
func encode(d *model.Docs, gz bool) ([]byte, error) {
	if gz {
		return docdata.Encode(d)
	}
	data, err := json.MarshalIndent(d, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}
