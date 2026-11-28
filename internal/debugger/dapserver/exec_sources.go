package dapserver

import (
	"encoding/hex"
	"path"
	"strings"

	"github.com/dcaiafa/bag3l/internal/debugger"
	"github.com/google/go-dap"
)

// programSources knows the source files of the program, by the path the compiler
// recorded for each, which is how the engine names them and how the position table does
// (debugger.FileInfo.Path). It is what a handler needs to describe a file to the client,
// and to find the text of one for the conversion of columns (exec_columns.go). It is
// built once, from the program, which does not change, and is safe for concurrent use.
//
// A source reference is the position of the file in debugger.ProgramIndex.Files,
// counting from 1: the same on every run of the same program, never 0, and resolved by
// PathOf. The client asks for it with the sourceReferences attach option (spec 13.1).
type programSources struct {
	files map[string]programSource
	byRef []string // The path of the file with reference i+1.
}

// programSource is what is known of one source file.
type programSource struct {
	ref      int    // The sourceReference of the file.
	checksum string // The SHA-256 of the file as the compiler read it, in hex.
	text     string // The retained text, if hasText.
	hasText  bool
}

// newProgramSources collects the source files of the engine's program. The text of a
// file is there only if the compiler was asked to retain it, which the command does
// when the debugger is on.
func newProgramSources(eng *debugger.Engine) *programSources {
	list := eng.Index().Files()
	prog := eng.Program()

	s := &programSources{
		files: make(map[string]programSource, len(list)),
		byRef: make([]string, len(list)),
	}
	for i, f := range list {
		s.byRef[i] = f.Path
		_, seen := s.files[f.Path]
		if seen {
			continue // The same file in two packages: the first is the one.
		}
		sf := programSource{ref: i + 1, checksum: hex.EncodeToString(f.SHA256[:])}
		if f.HasText && prog != nil && f.PackageIndex < len(prog.Packages) && prog.Packages[f.PackageIndex] != nil {
			for _, src := range prog.Packages[f.PackageIndex].DebugInfo().Sources {
				if src.Path == f.Path && src.HasText {
					sf.text, sf.hasText = src.Text, true
					break
				}
			}
		}
		s.files[f.Path] = sf
	}
	return s
}

// Text returns the retained text of the file with the recorded path, and false if
// there is none.
func (s *programSources) Text(file string) (string, bool) {
	sf, ok := s.files[file]
	if !ok || !sf.hasText {
		return "", false
	}
	return sf.text, true
}

// PathOf returns the recorded path of the file that a source reference stands for.
func (s *programSources) PathOf(ref int) (string, bool) {
	if ref < 1 || ref > len(s.byRef) {
		return "", false
	}
	return s.byRef[ref-1], true
}

// Describe returns the client's description of the file with the recorded path: its
// name, its path as recorded (the debuggee is the authority on it, and a client turns
// it into one of its own with the working directory that bag3l/status reports), its
// SHA-256, and, if withRef, the source reference that makes the client fetch the text
// from the debuggee. A path that is not a file of the program has only the name and
// the path.
func (s *programSources) Describe(file string, withRef bool) *dap.Source {
	src := &dap.Source{Name: path.Base(strings.ReplaceAll(file, `\`, "/")), Path: file}
	sf, ok := s.files[file]
	if !ok {
		return src
	}
	if withRef {
		src.SourceReference = sf.ref
	}
	src.Checksums = []dap.Checksum{{Algorithm: "SHA256", Checksum: sf.checksum}}
	return src
}
