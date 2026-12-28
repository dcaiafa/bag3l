package doc

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"slices"
	"strings"

	"github.com/dcaiafa/bag3l/internal/doc/model"
)

// This file builds the documentation of a repository (section 8.1 of
// specs/docs.md): it finds the specs of lib/ and the doc files of docs/, loads
// them, and puts the model together. build_types.go derives the types of the
// signatures, build_resolve.go resolves the links, and lint.go has the warnings.

// Example is a b3 code block of the documentation: a program that a test
// compiles, and runs when it has an expected output (section 8.3 of
// specs/docs.md).
type Example struct {
	Where  string       // The id of the entity, package or topic that the example is in.
	Pos    model.Source // The line of the opening fence of the code block.
	Code   string       // The program.
	Output *string      // The expected output; nil: the example is only compiled.
}

// Build reads the sources of the repository whose root directory is root, and
// returns its documentation, the Docs that docgen writes as JSON, and the
// diagnostics, sorted by file and then by line and without duplicates.
//
// The packages are the directories under root/lib that hold a .stubgen spec,
// except lib/intrinsic, and the id of a package is the path of its directory
// under lib/. The doc files are the Markdown files under root/docs: the ones of
// docs/topics are topics and the ones of docs/types builtin types (the page of a
// type that is not a builtin value type is an error), and any other is an error.
// A missing docs/ is not an error.
//
// Build derives what section 4.4 of specs/docs.md says: the owner of every type
// (the declaration of a type that refers to the type of another package is not
// an entity), the id of every type that a signature names, the functions that
// each type takes (TakenBy), and the Members of each package. A constructor is
// no entity of its own: its overloads and errors are those of its type, which
// for a type of the language (a constant of global whose type is Type, and that
// is no entity either) is the builtin type of its page. It resolves every
// link, @see, related and @error type to a canonical id (section 7.1), and it
// reports what that finds wrong, the packages and entities that have one id, and
// the duplicate topics and keywords.
//
// When there is no error, the diagnostics have the warnings of section 8.2 of
// specs/docs.md (lint.go): what is not documented, a summary that is too long,
// the parameters that a doc leaves out, a function with no example, and a topic
// that nothing links to. With an error there are only errors: the warnings wait
// until it is fixed.
//
// The Docs is never nil, and none of the lists that the JSON always writes is
// nil, so that they encode as [] and never as null. When there are errors it is
// as complete as the sources let it be, so that one mistake does not cause others
// (a topic whose front matter has a typo is still a topic that a link finds), but
// it is not meant to be used: the JSON is not written then.
func Build(root string) (*model.Docs, []Diag) {
	return newBuildRun(os.DirFS(root)).Run()
}

// Examples returns every b3 code block of the documentation d, each with the id
// of what it belongs to: the ones of the doc of the packages, then the ones of
// the doc of the entities (each followed by the ones of the notes of its
// overloads) and then the ones of the doc of the topics, each in the order of
// the model. It is a function, and not a method of model.Docs, because a
// package cannot add a method to the type of another (section 4.4 of
// specs/doc_cli.md).
func Examples(d *model.Docs) []Example {
	examples := []Example{}
	for _, p := range buildAllProse(d) {
		buildEachBlock(p.Blocks, func(b *model.Block) {
			if b.T == model.BlockCode && b.Lang == "b3" {
				examples = append(examples, Example{Where: p.Where, Pos: b.Pos, Code: b.Text, Output: b.Output})
			}
		})
	}
	return examples
}

// buildFiles are the files of the repository that Build reads, as paths
// relative to its root with "/".
type buildFiles struct {
	Specs  []buildSpecFile // By package id.
	Topics []string        // The files of docs/topics, by name.
	Types  []string        // The files of docs/types, by name.
}

// buildSpecFile is the spec of a package.
type buildSpecFile struct {
	Path string
	Pkg  string // The id of the package.
}

// buildRun is one run of Build: the file system that it reads, and the
// diagnostics that it has found. A run builds once.
type buildRun struct {
	fsys  fs.FS
	diags []Diag
}

func newBuildRun(fsys fs.FS) *buildRun {
	return &buildRun{fsys: fsys}
}

// buildError returns an error at pos.
func buildError(pos model.Source, format string, args ...any) Diag {
	return Diag{Pos: pos, Severity: Error, Msg: fmt.Sprintf(format, args...)}
}

// Run builds the documentation.
func (r *buildRun) Run() (*model.Docs, []Diag) {
	files := r.discover()
	specs := r.loadSpecs(files.Specs)

	d := &model.Docs{Schema: model.Schema}
	for _, s := range specs {
		d.Packages = append(d.Packages, s.Package)
		d.Entities = append(d.Entities, s.Entities...)
	}
	types := newBuildTypes(specs)
	r.add(types.Diags())
	d.Entities = append(d.Entities, types.Owned()...)
	d.Entities = append(d.Entities, r.loadTypePages(files.Types)...)
	d.Topics = r.loadTopics(files.Topics)
	// The types are resolved while every constructor of global is still in its
	// package, which is what says what the names in its signatures stand for.
	r.resolveTypes(d, types)
	r.joinLanguageTypes(d)
	buildSortModel(d)

	index := newBuildIndex(d)
	buildTakenBy(d, index)
	buildMembers(d)
	r.resolveLinks(d, index)
	r.checkIDs(d)
	r.checkTopics(d)
	// The warnings wait until the errors are fixed: a model that has errors is
	// not complete, and what it lacks would be told twice (a spec that does not
	// parse is also a package with no doc comment).
	if !HasErrors(r.diags) {
		r.add(newLintRun(d).Run())
	}
	buildNoNils(d)
	return d, buildSortDiags(r.diags)
}

func (r *buildRun) add(diags []Diag) {
	r.diags = append(r.diags, diags...)
}

func (r *buildRun) errorf(pos model.Source, format string, args ...any) {
	r.diags = append(r.diags, buildError(pos, format, args...))
}

// ioError reports a file or a directory that could not be read, at the first
// line of it.
func (r *buildRun) ioError(err error) {
	var perr *fs.PathError
	if errors.As(err, &perr) {
		r.errorf(model.Source{File: perr.Path, Line: 1}, "%v", perr.Err)
		return
	}
	r.errorf(model.Source{File: ".", Line: 1}, "%v", err)
}

// read returns the content of a file of the repository. It reports a file that
// cannot be read, and says whether it could.
func (r *buildRun) read(file string) ([]byte, bool) {
	src, err := fs.ReadFile(r.fsys, file)
	if err != nil {
		r.ioError(err)
		return nil, false
	}
	return src, true
}

// walk calls fn with every file under dir, in the order of their names. A dir
// that does not exist is an error, unless optional says that it need not.
func (r *buildRun) walk(dir string, optional bool, fn func(file string)) {
	err := fs.WalkDir(r.fsys, dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			fn(p)
		}
		return nil
	})
	if err == nil || (optional && errors.Is(err, fs.ErrNotExist)) {
		return
	}
	r.ioError(err)
}

// discover finds the files that Build reads (section 8.1 of specs/docs.md,
// step 1), and reports the Markdown files of docs/ that are in neither
// docs/topics nor docs/types.
func (r *buildRun) discover() *buildFiles {
	files := &buildFiles{}
	r.walk("lib", false, func(file string) {
		if path.Ext(file) != ".stubgen" {
			return
		}
		pkg, ok := strings.CutPrefix(path.Dir(file), "lib/")
		if !ok || pkg == "intrinsic" {
			return
		}
		files.Specs = append(files.Specs, buildSpecFile{Path: file, Pkg: pkg})
	})
	slices.SortFunc(files.Specs, func(a, b buildSpecFile) int {
		return cmp.Or(cmp.Compare(a.Pkg, b.Pkg), cmp.Compare(a.Path, b.Path))
	})

	r.walk("docs", true, func(file string) {
		if path.Ext(file) != ".md" {
			return
		}
		parts := strings.Split(file, "/")
		switch {
		case len(parts) == 3 && parts[1] == "topics":
			files.Topics = append(files.Topics, file)
		case len(parts) == 3 && parts[1] == "types":
			files.Types = append(files.Types, file)
		default:
			r.errorf(model.Source{File: file, Line: 1},
				"a Markdown file of docs/ must be in docs/topics/ (a topic) or in docs/types/ (a builtin type)")
		}
	})
	return files
}

// loadSpecs loads the spec of every package, in the order of files.
func (r *buildRun) loadSpecs(files []buildSpecFile) []*Spec {
	specs := make([]*Spec, 0, len(files))
	for _, f := range files {
		src, ok := r.read(f.Path)
		if !ok {
			continue
		}
		spec, diags := LoadSpec(f.Path, f.Pkg, src)
		r.add(diags)
		specs = append(specs, spec)
	}
	return specs
}

// loadTopics loads the topics of the doc files. A topic is kept also when it
// has errors, so that one mistake does not cause others: LoadTopic gives it the
// name of its file as its id when its front matter gives none. One that has no
// id at all could not be named by a link, and is not kept.
func (r *buildRun) loadTopics(files []string) []*model.Topic {
	var topics []*model.Topic
	for _, file := range files {
		src, ok := r.read(file)
		if !ok {
			continue
		}
		t, diags := LoadTopic(file, src)
		r.add(diags)
		if t.ID != "" {
			topics = append(topics, t)
		}
	}
	return topics
}

// loadTypePages loads the entities of the builtin types of the doc files, with
// the same rule as loadTopics. The name of a page has to be one of the builtin
// value types (buildPageTypes): any other is an error, at the first line of the
// file, and the page is kept all the same.
func (r *buildRun) loadTypePages(files []string) []*model.Entity {
	var types []*model.Entity
	for _, file := range files {
		src, ok := r.read(file)
		if !ok {
			continue
		}
		e, diags := LoadType(file, src)
		r.add(diags)
		if e.ID == "" {
			continue
		}
		if !slices.Contains(buildPageTypes, e.ID) {
			r.errorf(e.Source, "%s is not a builtin value type, and docs/types has pages for those only: %s",
				e.ID, strings.Join(buildPageTypes, ", "))
		}
		types = append(types, e)
	}
	return types
}

// resolveTypes replaces the name of every type that a signature, a constant or
// a field names by the id of its entity, and reports a name that no builtin
// type, type or struct has.
func (r *buildRun) resolveTypes(d *model.Docs, types *buildTypes) {
	for _, e := range d.Entities {
		if e.Kind == model.KindConst || e.Kind == model.KindField {
			r.resolveType(types, e.Package, e.Source, e.Type, e.ID)
		}
		for _, o := range e.Overloads {
			for _, p := range o.Params {
				r.resolveType(types, e.Package, o.Source, p.Type, "the parameter "+p.Name+" of "+o.Signature)
			}
			for _, ret := range o.Returns {
				r.resolveType(types, e.Package, o.Source, ret, "the returns of "+o.Signature)
			}
		}
	}
}

// resolveType resolves ref, which is in the declaration of what, in the spec of
// the package pkg.
func (r *buildRun) resolveType(types *buildTypes, pkg string, pos model.Source, ref *model.TypeRef, what string) {
	if !types.Resolve(pkg, ref) {
		r.errorf(pos, "unknown type %s in %s: it is not a builtin type, and the spec declares no type or struct of that name", ref.Type, what)
	}
}

// joinLanguageTypes makes one entity of each type of the language: the builtin
// type of its page, which takes the overloads and the errors of its constructor,
// while the constant and the constructor stop being entities. A type that has no
// page is reported, and gets an empty one, so that what names it is not wrong
// too.
func (r *buildRun) joinLanguageTypes(d *model.Docs) {
	pages := make(map[string]*model.Entity) // By id, which is the name of the type.
	for _, e := range d.Entities {
		if e.Kind == model.KindBuiltinType {
			pages[e.ID] = e
		}
	}

	constants := make(map[*model.Entity]bool)
	joined := make(map[string]*model.Entity) // The pages, by the id of the constant.
	var missing []*model.Entity
	for _, c := range d.Entities {
		if c.Kind != model.KindConst || !buildIsLanguageType(c.Package, c.Type) {
			continue
		}
		page := pages[c.Name]
		if page == nil {
			r.errorf(c.Source, "the type %s has no page: write docs/types/%s.md", c.Name, c.Name)
			page = &model.Entity{ID: c.Name, Kind: model.KindBuiltinType, Name: c.Name, Doc: []*model.Block{}, Source: c.Source}
			missing = append(missing, page)
		}
		constants[c] = true
		joined[c.ID] = page
	}

	d.Entities = slices.DeleteFunc(d.Entities, func(e *model.Entity) bool {
		if constants[e] {
			return true
		}
		page := joined[e.ID]
		if page == nil || e.Kind != model.KindFunc {
			return false
		}
		page.Overloads = e.Overloads
		page.Errors = e.Errors
		return true
	})
	d.Entities = append(d.Entities, missing...)
}

// checkIDs reports the packages and the entities that have the id of an earlier
// one: an id is of one thing, and a link could find only one. d.Packages and
// d.Entities are sorted by id and then by where they are declared, so that the
// one at fault is the one that is declared later.
func (r *buildRun) checkIDs(d *model.Docs) {
	var firstPackage *model.Package
	for _, p := range d.Packages {
		if firstPackage != nil && firstPackage.ID == p.ID {
			r.errorf(p.Source, "the package %s is also declared in %s", p.ID, firstPackage.Source.File)
		} else {
			firstPackage = p
		}
	}
	var firstEntity *model.Entity
	for _, e := range d.Entities {
		if firstEntity != nil && firstEntity.ID == e.ID {
			r.errorf(e.Source, "%s is also the id of the %s declared at %s:%d",
				e.ID, lintKindName(firstEntity.Kind), firstEntity.Source.File, firstEntity.Source.Line)
		} else {
			firstEntity = e
		}
	}
}

// checkTopics reports the topics that have the id of an earlier one and the
// keywords that an earlier one claims (D12 of specs/docs.md). d.Topics is in the
// order of the reader, so that the later topic is the one that is at fault.
func (r *buildRun) checkTopics(d *model.Docs) {
	ids := make(map[string]*model.Topic)
	keywords := make(map[string]*model.Topic)
	for _, t := range d.Topics {
		first, seen := ids[t.ID]
		if seen {
			r.errorf(t.Source, "the topic id %q is also the id of %s", t.ID, first.Source.File)
		} else {
			ids[t.ID] = t
		}
		for _, k := range t.Keywords {
			claimant, claimed := keywords[k]
			switch {
			case !claimed:
				keywords[k] = t
			case claimant != t:
				r.errorf(t.Source, "the keyword %q is also claimed by %s", k, claimant.Source.File)
			}
		}
	}
}

// buildSortModel puts the packages and the entities in the order of their ids
// (then the place where they are declared: a valid model has no two with one
// id, and checkIDs reports the later of those that do), and the topics in the
// order of section, order and title (then id, so that the order is total). The
// sections, as strings, are in the order that the design lists them in.
func buildSortModel(d *model.Docs) {
	slices.SortStableFunc(d.Packages, func(a, b *model.Package) int {
		return cmp.Or(cmp.Compare(a.ID, b.ID), buildCompareSources(a.Source, b.Source))
	})
	slices.SortStableFunc(d.Entities, func(a, b *model.Entity) int {
		return cmp.Or(cmp.Compare(a.ID, b.ID), buildCompareSources(a.Source, b.Source))
	})
	slices.SortStableFunc(d.Topics, func(a, b *model.Topic) int {
		return cmp.Or(
			cmp.Compare(a.Section, b.Section),
			cmp.Compare(a.Order, b.Order),
			cmp.Compare(a.Title, b.Title),
			cmp.Compare(a.ID, b.ID),
		)
	})
}

// buildTakenBy fills the TakenBy of the types, structs and builtin types of d:
// the ids of the functions that have an overload whose first parameter is of
// that type. A constructor is not one of them. d.Entities is sorted, so every
// list is too.
func buildTakenBy(d *model.Docs, index *buildIndex) {
	for _, f := range d.Entities {
		if f.Kind != model.KindFunc {
			continue
		}
		for _, o := range f.Overloads {
			if len(o.Params) == 0 {
				continue
			}
			t := index.Entity(o.Params[0].Type.Type)
			if t == nil || (t.Kind != model.KindType && t.Kind != model.KindStruct && t.Kind != model.KindBuiltinType) {
				continue
			}
			if !slices.Contains(t.TakenBy, f.ID) {
				t.TakenBy = append(t.TakenBy, f.ID)
			}
		}
	}
}

// buildMembers fills the Members of the packages of d: the ids of their
// entities but the fields, which a struct lists in its Fields. d.Entities is
// sorted, so every list is too.
func buildMembers(d *model.Docs) {
	members := make(map[string][]string)
	for _, e := range d.Entities {
		if e.Package != "" && e.Kind != model.KindField {
			members[e.Package] = append(members[e.Package], e.ID)
		}
	}
	for _, p := range d.Packages {
		p.Members = members[p.ID]
	}
}

// buildNoNils gives an empty list to every list of d that is nil and is not
// optional, so that it encodes as [] and not as null (section 7.2 of
// specs/docs.md).
func buildNoNils(d *model.Docs) {
	d.Packages = buildNonNil(d.Packages)
	d.Entities = buildNonNil(d.Entities)
	d.Topics = buildNonNil(d.Topics)
	for _, p := range d.Packages {
		p.Doc = buildNonNil(p.Doc)
		p.Members = buildNonNil(p.Members)
	}
	for _, e := range d.Entities {
		e.Doc = buildNonNil(e.Doc)
		for _, o := range e.Overloads {
			o.Params = buildNonNil(o.Params)
			o.Returns = buildNonNil(o.Returns)
		}
		for _, x := range e.Errors {
			x.Doc = buildNonNil(x.Doc)
		}
	}
	for _, t := range d.Topics {
		t.Related = buildNonNil(t.Related)
		t.Headings = buildNonNil(t.Headings)
		t.Doc = buildNonNil(t.Doc)
	}
}

func buildNonNil[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}

// buildSortDiags returns diags without the duplicates (the same file, line,
// severity and message) and sorted by file and then by line. Diagnostics of one
// line stay in the order in which they were found.
func buildSortDiags(diags []Diag) []Diag {
	seen := make(map[Diag]bool, len(diags))
	out := make([]Diag, 0, len(diags))
	for _, d := range diags {
		if !seen[d] {
			seen[d] = true
			out = append(out, d)
		}
	}
	slices.SortStableFunc(out, func(a, b Diag) int {
		return buildCompareSources(a.Pos, b.Pos)
	})
	return out
}

// buildCompareSources orders places by file and then by line.
func buildCompareSources(a, b model.Source) int {
	return cmp.Or(cmp.Compare(a.File, b.File), cmp.Compare(a.Line, b.Line))
}
