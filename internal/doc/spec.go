package doc

import (
	"cmp"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/dcaiafa/bag3l/internal/doc/model"
	"github.com/dcaiafa/bag3l/internal/stub/ast"
	parser "github.com/dcaiafa/bag3l/internal/stub/parser2"
	"github.com/dcaiafa/bag3l/internal/token"
)

// Spec is what one .stubgen spec declares and documents, before the specs of
// the repository are put together. Names that refer to other declarations (the
// Type of a TypeRef, a See, the Type of an ErrorDoc) are as the spec writes
// them: resolving them is for whoever has every spec.
type Spec struct {
	Package *model.Package
	// Entities are in the order of the declarations; a struct is followed by
	// its fields. The constructor of a type that the package owns is not one of
	// them: its overloads are the type's.
	Entities []*model.Entity
	Types    []*SpecType
}

// SpecType is a `type` declaration: a stubgen name for a Go type.
type SpecType struct {
	Name   string // The stubgen name ("Duration").
	GoPkg  string // The Go import path; "" when the Go type is the spec's own.
	GoName string
	Pos    model.Source

	// Entity is the KindType entity of the declaration, with its doc and its
	// tags, and with the overloads and the errors of its constructor. It is in
	// Spec.Entities only when GoPkg is "", that is, when this package owns the
	// type; otherwise whoever resolves the specs decides what to do with it.
	Entity *model.Entity
}

// LoadSpec parses src, the spec file of the package pkgID, and returns what it
// declares and documents. file is the path of the spec (relative to the
// repository root, with "/"), which the positions of the diagnostics and of
// the model carry; pkgID is the path of the package under lib/ ("str",
// "encoding/json"), and the entities have the ids pkgID.name.
//
// A func with the name of a type whose Go type is the spec's own is the
// constructor of that type, and so is, in global, a func with the name of a
// constant whose type is Type. A constructor has no doc of its own: every doc
// comment on it is the note of its overload. A constant of global whose type is
// Type is documented by its page of docs/types, so a doc comment on it is an
// error.
//
// It reports a spec that does not parse, and every problem of a doc comment
// (section 8.2 of specs/docs.md): a summary without a period, a tag that is
// unknown or misplaced, a @param that names no parameter, a default that cannot
// be derived and has no @default. It does not run the checks of the generator
// on the spec (a type that is not declared, a name declared twice). The Spec is
// never nil: for a spec that does not parse it has no entity, and a Package
// that is only the id and the file.
//
// The diagnostics are in the order of their lines.
func LoadSpec(file, pkgID string, src []byte) (*Spec, []Diag) {
	return specNewLoader(file, pkgID).Load(src)
}

// specLogger is the errlogger.ErrLogger that the parser of the spec reports
// to: it keeps what it is told as diagnostics.
type specLogger struct {
	file  string
	diags []Diag
}

// specNewLogger returns a logger for the spec file.
func specNewLogger(file string) *specLogger {
	return &specLogger{file: file}
}

// Diags returns what the logger has been told, as diagnostics.
func (l *specLogger) Diags() []Diag {
	return l.diags
}

func (l *specLogger) Failf(pos token.Pos, msg string, args ...interface{}) {
	l.diags = append(l.diags, Diag{
		Pos:      model.Source{File: l.file, Line: pos.Line},
		Severity: Error,
		Msg:      fmt.Sprintf(msg, args...),
	})
}

func (l *specLogger) Detailf(pos token.Pos, msg string, args ...interface{}) {
	l.Failf(pos, msg, args...)
}

// specLoader builds a Spec from the AST of a spec file.
type specLoader struct {
	file  string
	pkgID string
	spec  *Spec
	diags []Diag

	funcs     map[string]*specFunc // By name.
	funcOrder []*specFunc          // In the order of the first overload of each.
	langTypes map[string]bool      // The names of the types of the language.
}

// specNewLoader returns a loader for the spec file of the package pkgID. A
// loader loads one spec.
func specNewLoader(file, pkgID string) *specLoader {
	return &specLoader{
		file:  file,
		pkgID: pkgID,
		spec: &Spec{
			Package:  &model.Package{ID: pkgID, Doc: []*model.Block{}, Members: []string{}, Source: model.Source{File: file, Line: 1}},
			Entities: []*model.Entity{},
			Types:    []*SpecType{},
		},
		funcs:     make(map[string]*specFunc),
		langTypes: make(map[string]bool),
	}
}

// Load parses src and returns what it declares and documents, and the
// diagnostics in the order of their lines.
func (l *specLoader) Load(src []byte) (*Spec, []Diag) {
	l.load(src)
	slices.SortStableFunc(l.diags, func(a, b Diag) int {
		return cmp.Compare(a.Pos.Line, b.Pos.Line)
	})
	return l.spec, l.diags
}

// specFunc is a function or a constructor: the overloads that have its name, in
// source order.
type specFunc struct {
	Entity *model.Entity
	Decls  []*ast.FuncDecl
}

// specOverload is an overload of a function while the doc of the function is
// being applied to it.
type specOverload struct {
	Decl     *ast.FuncDecl
	Overload *model.Overload
	Params   []*specParam

	// Own is what the note of the overload says of itself, which the doc of the
	// function must not override: "param x", "return" and "default x".
	Own map[string]bool
}

// specParam is a parameter of an overload while its doc is being applied.
type specParam struct {
	Param *model.Param
	Decl  *ast.FuncParam

	// Underivable is set when the parameter has a default that cannot be derived
	// from the spec, which needs a @default tag. Given is set when one gave it.
	Underivable bool
	Given       bool
}

// Named returns the parameters of the overload that are called name.
func (o *specOverload) Named(name string) []*specParam {
	var ps []*specParam
	for _, p := range o.Params {
		if p.Param.Name == name {
			ps = append(ps, p)
		}
	}
	return ps
}

// Give sets the default of the parameter to doc, the prose that a @default tag
// says (D7 of specs/doc_cli.md). Default stays nil: it is for a default that is
// derived, and a parameter that needs a @default has none.
func (p *specParam) Give(doc []*model.Inline) {
	p.Param.DefaultDoc = doc
	p.Given = true
}

func (l *specLoader) load(src []byte) {
	logger := specNewLogger(l.file)
	unit, err := parser.Parse(l.file, src, logger)
	l.diags = append(l.diags, logger.Diags()...)
	if err != nil || unit == nil {
		if len(logger.Diags()) == 0 {
			msg := "the spec does not parse"
			if err != nil {
				msg = err.Error()
			}
			l.errorf(1, "%s", msg)
		}
		return
	}

	l.loadPackage(unit)
	for _, decl := range unit.Decls {
		switch d := decl.(type) {
		case *ast.ConstDecl:
			l.loadConst(d)
		case *ast.TypeDecl:
			l.loadType(d)
		case *ast.StructDecl:
			l.loadStruct(d)
		case *ast.FuncDecl:
			l.addFunc(d)
		}
	}
	for _, f := range l.funcOrder {
		l.loadCallable(f)
	}
}

func (l *specLoader) source(pos token.Pos) model.Source {
	return model.Source{File: l.file, Line: pos.Line}
}

func (l *specLoader) errorf(line int, format string, args ...any) {
	l.diags = append(l.diags, commentError(l.file, line, format, args...))
}

// comment takes a doc comment apart, and keeps what it reports.
func (l *specLoader) comment(doc *ast.Doc, target commentTarget) *commentDoc {
	c, diags := commentParse(l.file, doc, target)
	l.diags = append(l.diags, diags...)
	return c
}

func (l *specLoader) loadPackage(u *ast.Unit) {
	p := l.spec.Package
	p.Source = l.source(u.Pos)
	if u.Doc == nil {
		return
	}
	c := l.comment(u.Doc, commentPackage)
	p.Documented = true
	p.Summary = c.Summary
	p.Doc = c.Body
	for _, t := range c.Tags {
		switch t.Name {
		case tagSee:
			p.See = append(p.See, t.List...)
		case tagKeywords:
			p.Keywords = append(p.Keywords, t.List...)
		case tagDeprecated:
			p.Deprecated = t.Inlines
		}
	}
}

// entity returns the entity of the given kind that a declaration declares, with
// the id owner.name, and what its doc comment gives: the summary, the body, and
// the tags that every entity can have. doc is nil when there is none.
func (l *specLoader) entity(kind, owner, name string, pos token.Pos, doc *ast.Doc, target commentTarget) *model.Entity {
	e := &model.Entity{
		ID:      owner + "." + name,
		Kind:    kind,
		Package: l.pkgID,
		Name:    name,
		Doc:     []*model.Block{},
		Source:  l.source(pos),
	}
	if doc == nil {
		return e
	}
	c := l.comment(doc, target)
	e.Documented = true
	e.Summary = c.Summary
	e.Doc = c.Body
	for _, t := range c.Tags {
		l.entityTag(e, t)
	}
	return e
}

// entityTag applies a tag that every entity can have.
func (l *specLoader) entityTag(e *model.Entity, t *commentTag) {
	switch t.Name {
	case tagSee:
		e.See = append(e.See, t.List...)
	case tagKeywords:
		e.Keywords = append(e.Keywords, t.List...)
	case tagDeprecated:
		e.Deprecated = t.Inlines
	case tagTypename:
		e.TypeName = t.Arg
	}
}

func specTypeRef(r *ast.TypeRef) *model.TypeRef {
	return &model.TypeRef{Type: r.ID.Str, Nullable: r.Nilable}
}

func (l *specLoader) loadConst(d *ast.ConstDecl) {
	typ := specTypeRef(d.TypeRef)
	doc := d.Doc
	if buildIsLanguageType(l.pkgID, typ) {
		l.langTypes[d.ID.Str] = true
		if doc != nil {
			l.errorf(d.Pos.Line, "the type %s is documented in docs/types/%s.md", d.ID.Str, d.ID.Str)
			doc = nil // What else is wrong with it does not matter.
		}
	}
	e := l.entity(model.KindConst, l.pkgID, d.ID.Str, d.Pos, doc, commentConst)
	e.Type = typ
	l.spec.Entities = append(l.spec.Entities, e)
}

// loadType makes the entity of a type declaration. Every one has it, but only
// the type that is the spec's own is an entity of this package.
func (l *specLoader) loadType(d *ast.TypeDecl) {
	e := l.entity(model.KindType, l.pkgID, d.ID.Str, d.Pos, d.Doc, commentType)
	t := &SpecType{
		Name:   d.ID.Str,
		GoPkg:  d.GoType.Package.Str,
		GoName: d.GoType.ID.Str,
		Pos:    e.Source,
		Entity: e,
	}
	l.spec.Types = append(l.spec.Types, t)
	if t.GoPkg == "" {
		l.spec.Entities = append(l.spec.Entities, e)
	}
}

func (l *specLoader) loadStruct(d *ast.StructDecl) {
	s := l.entity(model.KindStruct, l.pkgID, d.Name, d.Pos, d.Doc, commentStruct)
	l.spec.Entities = append(l.spec.Entities, s)
	for _, f := range d.Fields {
		e := l.entity(model.KindField, s.ID, f.Name, f.Pos, f.Doc, commentField)
		e.Type = specTypeRef(f.Type)
		s.Fields = append(s.Fields, e.ID)
		l.spec.Entities = append(l.spec.Entities, e)
	}
}

// addFunc adds an overload to its function, which it creates if this is the
// first one. The function is loaded when all the declarations of the spec are
// known.
func (l *specLoader) addFunc(d *ast.FuncDecl) {
	name := d.ID.Str
	f := l.funcs[name]
	if f == nil {
		f = &specFunc{Entity: &model.Entity{
			ID:        l.pkgID + "." + name,
			Kind:      model.KindFunc,
			Package:   l.pkgID,
			Name:      name,
			Doc:       []*model.Block{},
			Overloads: []*model.Overload{},
			Source:    l.source(d.Pos),
		}}
		l.funcs[name] = f
		l.funcOrder = append(l.funcOrder, f)
		l.spec.Entities = append(l.spec.Entities, f.Entity)
	}
	f.Decls = append(f.Decls, d)
}

// loadCallable loads the overloads of one name, which are a function or a
// constructor. The constructor of a type of the spec gives its overloads and its
// errors to the type, and is no entity. That of a type of the language stays
// one, since the page of its type is not in the spec.
func (l *specLoader) loadCallable(f *specFunc) {
	name := f.Entity.Name
	typ := l.ownType(name)
	switch {
	case typ != nil:
		l.loadConstructor(f)
		typ.Entity.Overloads = f.Entity.Overloads
		typ.Entity.Errors = f.Entity.Errors
		l.spec.Entities = slices.DeleteFunc(l.spec.Entities, func(e *model.Entity) bool { return e == f.Entity })
	case l.langTypes[name]:
		l.loadConstructor(f)
	default:
		l.loadFunc(f)
	}
}

// ownType returns the declaration of the type that has the name and whose Go
// type is the spec's own, or nil.
func (l *specLoader) ownType(name string) *SpecType {
	i := slices.IndexFunc(l.spec.Types, func(t *SpecType) bool { return t.GoPkg == "" && t.Name == name })
	if i < 0 {
		return nil
	}
	return l.spec.Types[i]
}

// loadFunc builds the overloads of f and applies its docs (section 4.2 of
// specs/docs.md): the doc of the first overload that has one is the function's,
// and a doc on a later one is that overload's note. The tags of the notes are
// applied first, so that the function's cannot override them.
func (l *specLoader) loadFunc(f *specFunc) {
	e := f.Entity
	ovs := l.newOverloads(f)

	var fdoc *commentDoc
	for i, d := range f.Decls {
		switch {
		case d.Doc == nil:
		case fdoc == nil:
			fdoc = l.comment(d.Doc, commentFunc)
		default:
			l.loadNote(e, ovs[i], d.Doc, commentNote)
		}
	}

	if fdoc != nil {
		e.Documented = true
		e.Summary = fdoc.Summary
		e.Doc = fdoc.Body
		for _, t := range fdoc.Tags {
			switch t.Name {
			case tagParam:
				l.funcParam(ovs, t)
			case tagReturn:
				for _, o := range ovs {
					if !o.Own["return"] {
						o.Overload.Return = specCloneInlines(t.Inlines)
					}
				}
			case tagError:
				e.Errors = append(e.Errors, &model.ErrorDoc{Type: t.Arg, Doc: t.Inlines, Pos: e.Source})
			case tagDefault:
				l.funcDefault(ovs, t)
			default:
				l.entityTag(e, t)
			}
		}
	}

	l.checkDefaults(ovs)
}

// loadConstructor builds the overloads of the constructor f and applies their
// docs, each of which is the note of its overload.
func (l *specLoader) loadConstructor(f *specFunc) {
	ovs := l.newOverloads(f)
	for i, d := range f.Decls {
		if d.Doc != nil {
			l.loadNote(f.Entity, ovs[i], d.Doc, commentConstructorNote)
		}
	}
	l.checkDefaults(ovs)
}

// newOverloads returns the overloads of f, which it also gives to the entity of
// f.
func (l *specLoader) newOverloads(f *specFunc) []*specOverload {
	ovs := make([]*specOverload, len(f.Decls))
	for i, d := range f.Decls {
		ovs[i] = l.newOverload(d)
		f.Entity.Overloads = append(f.Entity.Overloads, ovs[i].Overload)
	}
	return ovs
}

// loadNote applies doc, the note of the overload o. An @error, which only the
// note of a constructor can have, is one of the errors of e. Overloads that say
// the same of an error type say it once.
func (l *specLoader) loadNote(e *model.Entity, o *specOverload, doc *ast.Doc, target commentTarget) {
	note := l.comment(doc, target)
	o.Overload.Note = note.Body
	for _, t := range note.Tags {
		if t.Name != tagError {
			l.noteTag(o, t)
			continue
		}
		raised := &model.ErrorDoc{Type: t.Arg, Doc: t.Inlines, Pos: o.Overload.Source}
		said := slices.ContainsFunc(e.Errors, func(x *model.ErrorDoc) bool { return specSameError(x, raised) })
		if !said {
			e.Errors = append(e.Errors, raised)
		}
	}
}

// specSameError reports whether a and b say the same of the same error type.
// Where their text is in the spec does not matter.
func specSameError(a, b *model.ErrorDoc) bool {
	return a.Type == b.Type && specJSON(a.Doc) == specJSON(b.Doc)
}

// specJSON returns the JSON of inlines, which has what they say and not their
// positions.
func specJSON(inlines []*model.Inline) string {
	b, err := json.Marshal(inlines)
	if err != nil {
		panic(err) // The parser makes no inline that cannot be encoded.
	}
	return string(b)
}

// checkDefaults reports the parameters of ovs whose default cannot be derived
// and that no @default documents.
func (l *specLoader) checkDefaults(ovs []*specOverload) {
	for _, o := range ovs {
		for _, p := range o.Params {
			if p.Underivable && !p.Given {
				l.errorf(p.Decl.ID.Pos.Line,
					"the default of parameter %s of %s cannot be derived from the spec: document it with @default %s TEXT",
					p.Param.Name, o.Overload.Signature, p.Param.Name)
			}
		}
	}
}

// newOverload returns the overload that d declares, with what is derived from
// the declaration: the signature, the parameters and their defaults, and the
// returns.
func (l *specLoader) newOverload(d *ast.FuncDecl) *specOverload {
	o := &specOverload{
		Decl: d,
		Overload: &model.Overload{
			Signature:      specSignature(d),
			Params:         []*model.Param{},
			Returns:        []*model.TypeRef{},
			VariadicReturn: d.VarRet,
			Source:         l.source(d.Pos),
		},
		Own: make(map[string]bool),
	}
	for _, pd := range d.Params {
		p := &model.Param{Name: pd.ID.Str, Type: specTypeRef(pd.Type), Variadic: pd.VarArg}
		sp := &specParam{Param: p, Decl: pd}
		if pd.DefaultValue != nil {
			text, ok := specDerivedDefault(pd.DefaultValue.Expr)
			if ok {
				p.Default = &text
			} else {
				sp.Underivable = true
			}
		}
		o.Params = append(o.Params, sp)
		o.Overload.Params = append(o.Overload.Params, p)
	}
	for _, r := range d.Rets {
		o.Overload.Returns = append(o.Overload.Returns, specTypeRef(r))
	}
	return o
}

// specSignature returns the declaration of an overload as written, without
// func and without the defaults: name(p1 T1, p2 ...T2?) R, or (R1, R2), or
// ...Any.
func specSignature(d *ast.FuncDecl) string {
	var b strings.Builder
	b.WriteString(d.ID.Str)
	b.WriteByte('(')
	for i, p := range d.Params {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString(p.ID.Str)
		b.WriteByte(' ')
		if p.VarArg {
			b.WriteString("...")
		}
		b.WriteString(specTypeText(p.Type))
	}
	b.WriteByte(')')
	switch {
	case d.VarRet && len(d.Rets) > 0:
		b.WriteString(" ..." + specTypeText(d.Rets[0]))
	case len(d.Rets) == 1:
		b.WriteString(" " + specTypeText(d.Rets[0]))
	case len(d.Rets) > 1:
		texts := make([]string, len(d.Rets))
		for i, r := range d.Rets {
			texts[i] = specTypeText(r)
		}
		b.WriteString(" (" + strings.Join(texts, ", ") + ")")
	}
	return b.String()
}

func specTypeText(r *ast.TypeRef) string {
	if r.Nilable {
		return r.ID.Str + "?"
	}
	return r.ID.Str
}

// specDerivedDefault returns how a program writes the default of a parameter
// whose expression in the spec is expr, if it can be derived (section 4.4 of
// specs/docs.md): an integer, nil, true, false, or an interpreted string whose
// escapes are only \n, \t, \" and \\. Those read the same in Go and in Bag3l.
func specDerivedDefault(expr string) (string, bool) {
	switch expr {
	case "nil", "true", "false":
		return expr, true
	}
	if specIsInt(expr) || specIsString(expr) {
		return expr, true
	}
	return "", false
}

// specIsInt reports whether s is an integer as Bag3l writes it, which may be
// negative: 0, or digits that do not start with 0.
func specIsInt(s string) bool {
	digits := strings.TrimPrefix(s, "-")
	if digits == "" || (digits[0] == '0' && len(digits) > 1) {
		return false
	}
	return strings.Trim(digits, "0123456789") == ""
}

// specIsString reports whether s is an interpreted string whose only escapes
// are \n, \t, \" and \\.
func specIsString(s string) bool {
	if len(s) < 2 || s[0] != '"' || s[len(s)-1] != '"' {
		return false
	}
	body := s[1 : len(s)-1]
	for i := 0; i < len(body); i++ {
		switch body[i] {
		case '"', '\n':
			return false
		case '\\':
			i++
			if i >= len(body) || strings.IndexByte(`nt"\`, body[i]) < 0 {
				return false
			}
		}
	}
	return true
}

// funcParam applies a @param of the doc of a function to the overloads that
// have the parameter, but those whose note has its own.
func (l *specLoader) funcParam(ovs []*specOverload, t *commentTag) {
	found := false
	for _, o := range ovs {
		for _, p := range o.Named(t.Arg) {
			found = true
			if !o.Own["param "+t.Arg] {
				p.Param.Doc = specCloneInlines(t.Inlines)
			}
		}
	}
	if !found {
		l.errorf(t.Line, "@param %s: no overload has a parameter %s", t.Arg, t.Arg)
	}
}

// funcDefault applies a @default of the doc of a function to the overloads that
// have the parameter with a default that cannot be derived, but those whose note
// has its own. Each overload gets a copy of the prose, as funcParam does.
func (l *specLoader) funcDefault(ovs []*specOverload, t *commentTag) {
	found := false
	for _, o := range ovs {
		for _, p := range o.Named(t.Arg) {
			if !p.Underivable {
				continue
			}
			found = true
			if !o.Own["default "+t.Arg] {
				p.Give(specCloneInlines(t.Inlines))
			}
		}
	}
	if !found {
		l.errorf(t.Line, "@default %s: no overload has a parameter %s with a default that cannot be derived", t.Arg, t.Arg)
	}
}

// noteTag applies a tag of the note of an overload to that overload.
func (l *specLoader) noteTag(o *specOverload, t *commentTag) {
	switch t.Name {
	case tagParam:
		ps := o.Named(t.Arg)
		if len(ps) == 0 {
			l.errorf(t.Line, "@param %s: %s has no parameter %s", t.Arg, o.Overload.Signature, t.Arg)
		}
		for _, p := range ps {
			p.Param.Doc = t.Inlines
		}
		o.Own["param "+t.Arg] = true
	case tagReturn:
		o.Overload.Return = t.Inlines
		o.Own["return"] = true
	case tagDefault:
		ps := o.Named(t.Arg)
		if len(ps) == 0 {
			l.errorf(t.Line, "@default %s: %s has no parameter %s", t.Arg, o.Overload.Signature, t.Arg)
		}
		for _, p := range ps {
			switch {
			case p.Decl.DefaultValue == nil:
				l.errorf(t.Line, "@default %s: parameter %s has no default", t.Arg, t.Arg)
			case !p.Underivable:
				l.errorf(t.Line, "@default %s: the default of %s is derived from the spec (%s): remove the tag",
					t.Arg, t.Arg, *p.Param.Default)
			default:
				p.Give(t.Inlines)
			}
		}
		o.Own["default "+t.Arg] = true
	}
}

// specCloneInlines returns a copy of inlines, so that the doc of a parameter
// that applies to several overloads is not shared by them.
func specCloneInlines(inlines []*model.Inline) []*model.Inline {
	out := make([]*model.Inline, len(inlines))
	for i, in := range inlines {
		c := *in
		if in.C != nil {
			c.C = specCloneInlines(in.C)
		}
		out[i] = &c
	}
	return out
}
