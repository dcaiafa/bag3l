package doc

import (
	"path"
	"slices"
	"strings"

	"github.com/dcaiafa/bag3l/internal/doc/model"
)

// This file derives the types of the signatures (section 4.4 of specs/docs.md,
// "A type's owner"): which entity each name that a spec uses for a type stands
// for.

// buildLibPrefix starts the Go import path of the Go package of a package of
// lib/: a type whose Go type is in such a package refers to a type of that
// package.
const buildLibPrefix = "github.com/dcaiafa/bag3l/lib/"

// buildGlobal is the id of the package whose members a program names without a
// package.
const buildGlobal = "global"

// buildTypeType is the type of the values that are types.
const buildTypeType = "Type"

// buildBuiltinTypes are the value types that no package declares, which every
// signature can name.
var buildBuiltinTypes = []string{
	"Any", "Bool", "Callable", "Float", "Int", "Iter", "List", "Map", "Reader", "Regex", "Str", buildTypeType, "Writer",
}

// buildPageTypes are the builtin value types that can have a page in docs/types
// (C2 of specs/docs.md): the ones that a signature names, and the ones that
// none does.
var buildPageTypes = slices.Sorted(slices.Values(
	append(slices.Clone(buildBuiltinTypes), "Func", "Iterable", "Nil", "nil")))

// buildIsLanguageType reports whether a constant of the package pkg whose type
// is typ is a type of the language, which its page of docs/types documents.
func buildIsLanguageType(pkg string, typ *model.TypeRef) bool {
	return pkg == buildGlobal && typ.Type == buildTypeType
}

// buildGoType is a Go type, as the declarations of types name it.
type buildGoType struct {
	Pkg  string
	Name string
}

// buildDeclaration is the declaration of a type in a package.
type buildDeclaration struct {
	Pkg  string
	Type *SpecType
}

// buildTypes knows what each name that a spec uses for a type stands for. The
// type of a spec is the entity that its Go type belongs to:
//
//   - A type whose Go type is its own package's (GoPkg is "") is an entity of the
//     package, and so is a struct.
//   - A type whose Go type is in lib/<p> refers to the type of <p> that has that
//     Go type as its own, and is not an entity.
//   - A type whose Go type is outside lib belongs to the package that declares it:
//     when several do, to the one that is not global, and the others refer to it.
type buildTypes struct {
	ids   map[string]map[string]string // By package id, then by name in its spec: the id of the entity.
	owned []*model.Entity
	diags []Diag
}

// newBuildTypes works out the owner of every type that specs declare.
func newBuildTypes(specs []*Spec) *buildTypes {
	t := &buildTypes{ids: make(map[string]map[string]string)}
	t.Declare(specs)
	return t
}

// Declare adds the types that specs declare.
func (t *buildTypes) Declare(specs []*Spec) {
	byPkg := make(map[string]*Spec, len(specs))
	for _, s := range specs {
		byPkg[s.Package.ID] = s
		t.addOwn(s)
	}
	t.addOutside(specs)
	for _, s := range specs {
		t.addRefs(s, byPkg)
	}
}

// Diags returns what is wrong with the declarations of the types.
func (t *buildTypes) Diags() []Diag {
	return t.diags
}

// Owned returns the entities of the types whose Go type is outside lib, which
// the package that owns each declares: LoadSpec does not put them in the
// entities of its spec.
func (t *buildTypes) Owned() []*model.Entity {
	return t.owned
}

// Resolve replaces the name that ref has, as a spec writes it, by the id of its
// entity. A builtin type stays as it is. It says whether the name is known.
func (t *buildTypes) Resolve(pkg string, ref *model.TypeRef) bool {
	id, declared := t.ids[pkg][ref.Type]
	if declared {
		ref.Type = id
		return true
	}
	return slices.Contains(buildBuiltinTypes, ref.Type)
}

// names returns what the names of the package are for, which it creates if the
// package has none yet.
func (t *buildTypes) names(pkg string) map[string]string {
	m := t.ids[pkg]
	if m == nil {
		m = make(map[string]string)
		t.ids[pkg] = m
	}
	return m
}

func (t *buildTypes) errorf(pos model.Source, format string, args ...any) {
	t.diags = append(t.diags, buildError(pos, format, args...))
}

// documentedElsewhere reports the doc comment of a type that refers to the
// type of another package: the doc is where the type is owned.
func (t *buildTypes) documentedElsewhere(st *SpecType, owner string) {
	if st.Entity.Documented {
		t.errorf(st.Pos, "the type %s is documented where it is owned, in %s: remove this doc comment", st.Name, owner)
	}
}

// addOwn adds the structs and the types whose Go type is the spec's own.
func (t *buildTypes) addOwn(s *Spec) {
	names := t.names(s.Package.ID)
	for _, e := range s.Entities {
		if e.Kind == model.KindStruct {
			names[e.Name] = e.ID
		}
	}
	for _, st := range s.Types {
		if st.GoPkg == "" {
			names[st.Name] = st.Entity.ID
		}
	}
}

// addOutside decides which package owns each Go type that is outside lib, and
// has the others refer to it.
func (t *buildTypes) addOutside(specs []*Spec) {
	var order []buildGoType // In the order of the first declaration of each.
	decls := make(map[buildGoType][]buildDeclaration)
	for _, s := range specs {
		for _, st := range s.Types {
			if st.GoPkg == "" || strings.HasPrefix(st.GoPkg, buildLibPrefix) {
				continue
			}
			g := buildGoType{Pkg: st.GoPkg, Name: st.GoName}
			_, seen := decls[g]
			if !seen {
				order = append(order, g)
			}
			decls[g] = append(decls[g], buildDeclaration{Pkg: s.Package.ID, Type: st})
		}
	}
	for _, g := range order {
		t.addOwner(g, decls[g])
	}
}

// addOwner makes the owner of the Go type g, which decls declare, and has the
// others refer to it. The owner is the declaration that is not in global, or
// the one that is if there is no other; more than one is an error.
func (t *buildTypes) addOwner(g buildGoType, decls []buildDeclaration) {
	var candidates []buildDeclaration
	for _, d := range decls {
		if d.Pkg != buildGlobal {
			candidates = append(candidates, d)
		}
	}
	if len(candidates) == 0 {
		candidates = decls
	}
	owner := candidates[0]
	for _, d := range candidates[1:] {
		t.errorf(d.Type.Pos, "the Go type %s.%s is also declared by the package %s, which owns it: only global may declare a Go type that another package owns",
			path.Base(g.Pkg), g.Name, owner.Pkg)
	}

	id := owner.Type.Entity.ID
	t.owned = append(t.owned, owner.Type.Entity)
	for _, d := range decls {
		t.names(d.Pkg)[d.Type.Name] = id
		if d.Type != owner.Type {
			t.documentedElsewhere(d.Type, id)
		}
	}
}

// addRefs adds the types of the spec whose Go type is in lib/<p>: they refer to
// the type of <p> that has that Go type as its own.
func (t *buildTypes) addRefs(s *Spec, byPkg map[string]*Spec) {
	names := t.names(s.Package.ID)
	for _, st := range s.Types {
		pkg, ok := strings.CutPrefix(st.GoPkg, buildLibPrefix)
		if !ok {
			continue
		}
		target := byPkg[pkg]
		if target == nil {
			t.errorf(st.Pos, "the type %s refers to the Go type %s.%s, but %s is not a package of lib/", st.Name, pkg, st.GoName, pkg)
			names[st.Name] = st.Name // Its uses are not wrong too.
			continue
		}
		owner := buildOwnType(target, st.GoName)
		if owner == nil {
			t.errorf(st.Pos, "the type %s refers to the Go type %s.%s, but the package %s declares no type whose Go type is its own %s",
				st.Name, pkg, st.GoName, pkg, st.GoName)
			names[st.Name] = st.Name
			continue
		}
		names[st.Name] = owner.Entity.ID
		t.documentedElsewhere(st, owner.Entity.ID)
	}
}

// buildOwnType returns the type of s whose Go type is the one of its own
// package that has the name goName, or nil.
func buildOwnType(s *Spec, goName string) *SpecType {
	for _, st := range s.Types {
		if st.GoPkg == "" && st.GoName == goName {
			return st
		}
	}
	return nil
}
