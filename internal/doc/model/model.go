// Package model holds the Go types of the JSON of section 7 of specs/docs.md:
// the documentation that internal/doc builds, docgen writes and the bag3l
// binary reads (section 4.4 of specs/doc_cli.md). It imports the standard
// library only, so that the binary can carry the model without the code that
// builds it (R3 of specs/doc_cli.md).
package model

import (
	"encoding/json"
	"fmt"
)

// Schema is the version of the JSON that Docs encodes to. It changes with any
// incompatible change of the model.
const Schema = 1

// The model is what docgen writes as JSON (section 7.2 of specs/docs.md). The
// keys of the JSON are the names of the fields in snake case. A field that is
// optional is omitted when it is empty; the fields that are not optional are
// always written, so a list that has no element is [] and never null (doc.Build
// takes care that no list is nil).

// Docs is the whole documentation.
type Docs struct {
	Schema   int        `json:"schema"`
	Packages []*Package `json:"packages"`
	Entities []*Entity  `json:"entities"`
	Topics   []*Topic   `json:"topics"`
}

// Source is a place in a source file.
type Source struct {
	File string `json:"file"` // Relative to the repository root, with "/".
	Line int    `json:"line"`
}

// Package is a Bag3l package: a directory of lib/ that holds a .stubgen spec.
type Package struct {
	ID         string    `json:"id"` // "str", "encoding/json", "global".
	Documented bool      `json:"documented"`
	Summary    string    `json:"summary"` // Plain text.
	Doc        []*Block  `json:"doc"`
	Members    []string  `json:"members"` // Entity ids, sorted.
	See        []string  `json:"see,omitempty"`
	Keywords   []string  `json:"keywords,omitempty"`
	Deprecated []*Inline `json:"deprecated,omitempty"`
	Source     Source    `json:"source"`
}

// Entity kinds.
const (
	KindFunc        = "func"
	KindConst       = "const"
	KindType        = "type"
	KindStruct      = "struct"
	KindField       = "field"
	KindBuiltinType = "builtin_type"
)

// Entity is a thing that a program can name: a function, a constant, a type, an
// option struct and its fields, or a builtin value type.
type Entity struct {
	ID         string      `json:"id"`
	Kind       string      `json:"kind"`
	Package    string      `json:"package"` // "" for a builtin type.
	Name       string      `json:"name"`
	Documented bool        `json:"documented"`
	Summary    string      `json:"summary"`
	Doc        []*Block    `json:"doc"`
	Overloads  []*Overload `json:"overloads,omitempty"` // func; type, builtin_type: of the constructor.
	Errors     []*ErrorDoc `json:"errors,omitempty"`    // As Overloads.
	Type       *TypeRef    `json:"type,omitempty"`      // const, field.
	TypeName   string      `json:"typename,omitempty"`  // type: @typename.
	TakenBy    []string    `json:"taken_by,omitempty"`  // type, struct, builtin_type: function ids.
	Fields     []string    `json:"fields,omitempty"`    // struct: field entity ids, in declaration order.
	See        []string    `json:"see,omitempty"`
	Keywords   []string    `json:"keywords,omitempty"`
	Deprecated []*Inline   `json:"deprecated,omitempty"`
	Source     Source      `json:"source"`
}

// Overload is one signature of a function or of the constructor of a type.
type Overload struct {
	Signature      string     `json:"signature"` // "replace(s Str, old Regex, rep Str) Str".
	Params         []*Param   `json:"params"`
	Returns        []*TypeRef `json:"returns"`
	VariadicReturn bool       `json:"variadic_return"`
	Return         []*Inline  `json:"return,omitempty"` // @return.
	Note           []*Block   `json:"note,omitempty"`
	Source         Source     `json:"source"`
}

// Param is a parameter of an overload. Its default is in Default or in
// DefaultDoc, never in both (section 7.2 of specs/docs.md, D7 of
// specs/doc_cli.md).
type Param struct {
	Name       string    `json:"name"`
	Type       *TypeRef  `json:"type"`
	Variadic   bool      `json:"variadic"`
	Default    *string   `json:"default,omitempty"`     // A derived default, in Bag3l text; nil: none, or DefaultDoc.
	DefaultDoc []*Inline `json:"default_doc,omitempty"` // @default: the default said in prose, which a signature cannot hold.
	Doc        []*Inline `json:"doc,omitempty"`         // @param.
}

// TypeRef is a use of a type in a signature.
type TypeRef struct {
	Type     string `json:"type"` // An entity id once resolved ("Str", "time.Duration").
	Nullable bool   `json:"nullable"`
}

// ErrorDoc is an error that a function or a constructor raises: an @error tag.
//
// Pos is the declaration that a problem with the tag is reported at. It is not
// part of the JSON.
type ErrorDoc struct {
	Type string    `json:"type"` // "error.NotFound".
	Doc  []*Inline `json:"doc"`
	Pos  Source    `json:"-"`
}

// Topic is a document about a theme rather than a symbol: a file of
// docs/topics.
type Topic struct {
	ID       string     `json:"id"` // "topic:errors".
	Title    string     `json:"title"`
	Section  string     `json:"section"` // language | library | programs | tools.
	Order    int        `json:"order"`
	Summary  string     `json:"summary"`
	Keywords []string   `json:"keywords,omitempty"`
	Related  []string   `json:"related"`
	Headings []*Heading `json:"headings"`
	Doc      []*Block   `json:"doc"`
	Source   Source     `json:"source"`
}

// Heading is a heading of a topic, which a link can target.
type Heading struct {
	Anchor string `json:"anchor"`
	Level  int    `json:"level"`
	Title  string `json:"title"`
}

// The values of Block.T, the "t" of a block (section 7.3 of specs/docs.md).
const (
	BlockPara    = "p"
	BlockHeading = "h"
	BlockCode    = "code"
	BlockList    = "list"
	BlockTable   = "table"
)

// The values of Inline.T, the "t" of an inline.
const (
	InlineText   = "text"
	InlineCode   = "code"
	InlineEm     = "em"
	InlineStrong = "strong"
	InlineRef    = "ref"
	InlineURL    = "url"
)

// Block is a block of prose: the tree of section 7.3 of specs/docs.md. T is the
// "t" of the JSON, and says which of the other fields are used:
//
//	"p"      C
//	"h"      Level, Anchor, C
//	"code"   Lang (b3, sh or text), Text, Output (the expected output of a "b3" block)
//	"list"   Ordered, Start (the number of the first item of an ordered list,
//	         and 0 for a bullet list), Items (each item is a list of blocks)
//	"table"  Head, Rows (a row is a list of cells, each a list of inlines)
//
// Pos is where the block starts. It is not part of the JSON.
//
// MarshalJSON writes the JSON, so the tags of the fields are for decoding only:
// UnmarshalJSON (unmarshal.go) reads it by them.
type Block struct {
	T       string        `json:"t"`
	Level   int           `json:"level,omitempty"`
	Anchor  string        `json:"anchor,omitempty"`
	Lang    string        `json:"lang,omitempty"`
	Text    string        `json:"text,omitempty"`
	Output  *string       `json:"output,omitempty"`
	Ordered bool          `json:"ordered,omitempty"`
	Start   int           `json:"start,omitempty"`
	Items   [][]*Block    `json:"items,omitempty"`
	Head    [][]*Inline   `json:"head,omitempty"`
	Rows    [][][]*Inline `json:"rows,omitempty"`
	C       []*Inline     `json:"c,omitempty"`
	Pos     Source        `json:"-"`
}

// MarshalJSON writes b with the keys that section 7.3 of specs/docs.md gives to
// its T, in the order of that section, and no other. A key that the section
// shows without a "?" is always written, as "", false, 0 or [] when it is
// empty; a list that is nil is [] at every depth, never null. The keys with a
// "?" are output, written when Output is not nil, and start, written when the
// list is ordered and Start is not 1. A T that is none of the kinds of the
// section is a bug of the package, and an error.
//
// The receiver is a value, so that a Block and a *Block encode alike. b is not
// changed: a nil list is replaced in a copy.
func (b Block) MarshalJSON() ([]byte, error) {
	switch b.T {
	case BlockPara:
		return json.Marshal(struct {
			T string    `json:"t"`
			C []*Inline `json:"c"`
		}{b.T, jsonList(b.C)})
	case BlockHeading:
		return json.Marshal(struct {
			T      string    `json:"t"`
			Level  int       `json:"level"`
			Anchor string    `json:"anchor"`
			C      []*Inline `json:"c"`
		}{b.T, b.Level, b.Anchor, jsonList(b.C)})
	case BlockCode:
		return json.Marshal(struct {
			T      string  `json:"t"`
			Lang   string  `json:"lang"`
			Text   string  `json:"text"`
			Output *string `json:"output,omitempty"`
		}{b.T, b.Lang, b.Text, b.Output})
	case BlockList:
		var start *int
		if b.Ordered && b.Start != 1 {
			start = &b.Start // b is a copy.
		}
		return json.Marshal(struct {
			T       string     `json:"t"`
			Ordered bool       `json:"ordered"`
			Start   *int       `json:"start,omitempty"`
			Items   [][]*Block `json:"items"`
		}{b.T, b.Ordered, start, jsonLists(b.Items)})
	case BlockTable:
		rows := make([][][]*Inline, len(b.Rows))
		for i, row := range b.Rows {
			rows[i] = jsonLists(row)
		}
		return json.Marshal(struct {
			T    string        `json:"t"`
			Head [][]*Inline   `json:"head"`
			Rows [][][]*Inline `json:"rows"`
		}{b.T, jsonLists(b.Head), rows})
	}
	return nil, fmt.Errorf("unknown block type %q", b.T)
}

// Inline is a piece of the text of a block. T is the "t" of the JSON, and says
// which of the other fields are used:
//
//	"text"    S
//	"code"    S
//	"em"      C
//	"strong"  C
//	"ref"     ID (the target as written, then the canonical id), C (empty: the
//	          link is shown as the name of its target)
//	"url"     Href, C
//
// Pos is where the inline starts. It is not part of the JSON.
//
// MarshalJSON writes the JSON, so the tags of the fields are for decoding only:
// UnmarshalJSON (unmarshal.go) reads it by them.
type Inline struct {
	T    string    `json:"t"`
	S    string    `json:"s,omitempty"`
	ID   string    `json:"id,omitempty"`
	Href string    `json:"href,omitempty"`
	C    []*Inline `json:"c,omitempty"`
	Pos  Source    `json:"-"`
}

// MarshalJSON writes in with the keys that section 7.3 of specs/docs.md gives
// to its T, in the order of that section, and no other. Every key is always
// written, as "" when it is empty, and a C that is nil is []. A T that is none
// of the kinds of the section is a bug of the package, and an error.
//
// The receiver is a value, so that an Inline and an *Inline encode alike.
func (in Inline) MarshalJSON() ([]byte, error) {
	switch in.T {
	case InlineText, InlineCode:
		return json.Marshal(struct {
			T string `json:"t"`
			S string `json:"s"`
		}{in.T, in.S})
	case InlineEm, InlineStrong:
		return json.Marshal(struct {
			T string    `json:"t"`
			C []*Inline `json:"c"`
		}{in.T, jsonList(in.C)})
	case InlineRef:
		return json.Marshal(struct {
			T  string    `json:"t"`
			ID string    `json:"id"`
			C  []*Inline `json:"c"`
		}{in.T, in.ID, jsonList(in.C)})
	case InlineURL:
		return json.Marshal(struct {
			T    string    `json:"t"`
			Href string    `json:"href"`
			C    []*Inline `json:"c"`
		}{in.T, in.Href, jsonList(in.C)})
	}
	return nil, fmt.Errorf("unknown inline type %q", in.T)
}

// jsonList returns s, or an empty list if s is nil, so that it encodes as [] and
// not as null.
func jsonList[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}

// jsonLists returns a copy of lists in which every nil list, and lists itself if
// it is nil, is an empty one. lists is not changed.
func jsonLists[T any](lists [][]T) [][]T {
	out := make([][]T, len(lists))
	for i, list := range lists {
		out[i] = jsonList(list)
	}
	return out
}
