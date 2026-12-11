package dapserver

import (
	"encoding/hex"
	"strings"

	"github.com/dcaiafa/bag3l/internal/debugger"
	"github.com/google/go-dap"
)

// This file is the source files of the program as a client sees them: the table
// of what the compiler recorded (specs/debugger.md, 6.3), the dap.Source that
// every response that names a file carries, and the requests source and
// loadedSources.
//
// A source is the file as the compiler read it: the debuggee is the authority for
// its text, as a remote client may not have the file, or another version of it. Its
// path is the one the compiler recorded, which is the one the position tables and
// the stack traces use. It carries the SHA-256 of its bytes as a checksum, and a
// sourceReference when the client asked for one for every source
// (SessionOptions.SourceReferences), or when there is no file to read, which is the
// case of the pseudo-file of -c ("<inline>"). The reference of a file is its
// position in the table, from 1, and is the same for the life of the debuggee.

// sourceEntry is a source file of the program.
type sourceEntry struct {
	path    string
	sha256  [32]byte
	text    string
	hasText bool
}

// sourceTable lists the source files of the program, once each. It is never changed
// after newSourceTable.
type sourceTable struct {
	entries []sourceEntry
	byPath  map[string]int
}

func newSourceTable(eng *debugger.Engine) *sourceTable {
	t := &sourceTable{byPath: make(map[string]int)}
	prog := eng.Program()
	texts := make(map[int]map[string]string) // By package position, and then by path.
	for _, file := range eng.Index().Files() {
		_, dup := t.byPath[file.Path]
		if dup {
			continue
		}
		entry := sourceEntry{
			path:    file.Path,
			sha256:  file.SHA256,
			hasText: file.HasText,
		}
		if file.HasText {
			byPath, ok := texts[file.PackageIndex]
			if !ok {
				byPath = make(map[string]string)
				for _, src := range prog.Packages[file.PackageIndex].DebugInfo().Sources {
					byPath[src.Path] = src.Text
				}
				texts[file.PackageIndex] = byPath
			}
			entry.text = byPath[file.Path]
		}
		t.byPath[file.Path] = len(t.entries)
		t.entries = append(t.entries, entry)
	}
	return t
}

// baseName is the short name of a source: the last element of its path.
func baseName(path string) string {
	i := strings.LastIndexAny(path, `/\`)
	return path[i+1:]
}

// isPseudoPath reports whether a recorded path is not a file: the name the compiler
// gives the text of -c, "<inline>".
func isPseudoPath(path string) bool {
	return strings.HasPrefix(path, "<") && strings.HasSuffix(path, ">")
}

// entry returns the source with the recorded path, or nil.
func (t *sourceTable) entry(path string) *sourceEntry {
	i, ok := t.byPath[path]
	if !ok {
		return nil
	}
	return &t.entries[i]
}

// Text returns the retained text of the file with the recorded path, and false if
// there is none.
func (t *sourceTable) Text(path string) (string, bool) {
	e := t.entry(path)
	if e == nil || !e.hasText {
		return "", false
	}
	return e.text, true
}

// PathOf returns the recorded path of the file that a sourceReference stands for.
func (t *sourceTable) PathOf(ref int) (string, bool) {
	if ref < 1 || ref > len(t.entries) {
		return "", false
	}
	return t.entries[ref-1].path, true
}

// Describe returns the dap.Source for a recorded path: its name, its path as
// recorded, its SHA-256, and a sourceReference if withRef (the client asked for one
// on every source) or if there is no file to read (see the comment at the top of
// the file). A path that is not part of the program (it cannot happen for one the
// position tables give) has a name and a path only.
func (t *sourceTable) Describe(path string, withRef bool) *dap.Source {
	src := &dap.Source{Name: baseName(path), Path: path}
	entry := t.entry(path)
	if entry == nil {
		return src
	}
	src.Checksums = []dap.Checksum{{Algorithm: "SHA256", Checksum: hex.EncodeToString(entry.sha256[:])}}
	if withRef || isPseudoPath(path) {
		src.SourceReference = t.reference(entry)
	}
	return src
}

// reference returns the sourceReference of an entry.
func (t *sourceTable) reference(e *sourceEntry) int {
	return t.byPath[e.path] + 1
}

// resolve finds the source that a client's dap.Source refers to: by its
// sourceReference if it has one (as DAP says, even if it has a path), and by its
// path otherwise, with the file names matched as debugger.ProgramIndex.ResolveFile
// does, so that a client that writes absolute paths finds a program that was
// compiled from relative ones. The error of a path that is not part of the program
// is the index's, and matches debugger.ErrFileNotFound; any other is a *RequestError.
func (g *codeGroup) resolve(src dap.Source) (*sourceEntry, error) {
	switch {
	case src.SourceReference > 0:
		i := src.SourceReference - 1
		if i >= len(g.sources.entries) {
			return nil, requestError("there is no source with the sourceReference %d", src.SourceReference)
		}
		return &g.sources.entries[i], nil
	case src.Path != "":
		path, err := g.ix.ResolveFile(src.Path)
		if err != nil {
			return nil, err
		}
		entry := g.sources.entry(path)
		if entry == nil {
			return nil, requestError("%s is not in the table of sources", path) // The index and the table disagree.
		}
		return entry, nil
	}
	return nil, requestError("the source has neither a path nor a sourceReference")
}

// sourceOf returns the dap.Source for a recorded path, as the session's client
// wants it: sourceTable.Describe.
func (g *codeGroup) sourceOf(sess *Session, path string) *dap.Source {
	return g.sources.Describe(path, sess.Options().SourceReferences)
}

// source answers source: the text of a file, by sourceReference or by path. DAP
// gives the reference twice, in the source and as an argument of its own for old
// clients; the one in the source is used if there is one.
func (g *codeGroup) source(rc *RequestContext, req *dap.SourceRequest) (*dap.SourceResponse, error) {
	var src dap.Source
	if req.Arguments.Source != nil {
		src = *req.Arguments.Source
	}
	if src.SourceReference == 0 && src.Path == "" {
		src.SourceReference = req.Arguments.SourceReference
	}
	entry, err := g.resolve(src)
	if err != nil {
		return nil, lookupError(err)
	}
	if !entry.hasText {
		return nil, requestError("the text of %s was not retained", entry.path)
	}
	return &dap.SourceResponse{Body: dap.SourceResponseBody{Content: entry.text}}, nil
}

// loadedSources answers loadedSources: every file the program was compiled from, by
// package and in the order the compiler read them, with its checksum.
func (g *codeGroup) loadedSources(rc *RequestContext, req *dap.LoadedSourcesRequest) (*dap.LoadedSourcesResponse, error) {
	sources := make([]dap.Source, 0, len(g.sources.entries))
	for i := range g.sources.entries {
		sources = append(sources, *g.sourceOf(rc.Session(), g.sources.entries[i].path))
	}
	return &dap.LoadedSourcesResponse{Body: dap.LoadedSourcesResponseBody{Sources: sources}}, nil
}
