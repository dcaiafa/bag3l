package doc

// Schema is the version of the JSON that Docs encodes to. It changes with any
// incompatible change of the model.
const Schema = 1

// The model is what docgen writes as JSON (section 7.2 of specs/docs.md). The
// keys of the JSON are the names of the fields in snake case. A field that is
// optional is omitted when it is empty; the fields that are not optional are
// always written, so a list that has no element is [] and never null (Build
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
	Overloads  []*Overload `json:"overloads,omitempty"` // func.
	Errors     []*ErrorDoc `json:"errors,omitempty"`    // func.
	Type       *TypeRef    `json:"type,omitempty"`      // const, field.
	TypeName   string      `json:"typename,omitempty"`  // type: @typename.
	TakenBy    []string    `json:"taken_by,omitempty"`  // type, struct, builtin_type: function ids.
	Fields     []string    `json:"fields,omitempty"`    // struct: field entity ids, in declaration order.
	See        []string    `json:"see,omitempty"`
	Keywords   []string    `json:"keywords,omitempty"`
	Deprecated []*Inline   `json:"deprecated,omitempty"`
	Source     Source      `json:"source"`
}

// Overload is one signature of a function.
type Overload struct {
	Signature      string     `json:"signature"` // "replace(s Str, old Regex, rep Str) Str".
	Params         []*Param   `json:"params"`
	Returns        []*TypeRef `json:"returns"`
	VariadicReturn bool       `json:"variadic_return"`
	Return         []*Inline  `json:"return,omitempty"` // @return.
	Note           []*Block   `json:"note,omitempty"`
	Source         Source     `json:"source"`
}

// Param is a parameter of an overload.
type Param struct {
	Name     string    `json:"name"`
	Type     *TypeRef  `json:"type"`
	Variadic bool      `json:"variadic"`
	Default  *string   `json:"default,omitempty"` // nil: no default; otherwise Bag3l text.
	Doc      []*Inline `json:"doc,omitempty"`     // @param.
}

// TypeRef is a use of a type in a signature.
type TypeRef struct {
	Type     string `json:"type"` // An entity id once resolved ("Str", "time.Duration").
	Nullable bool   `json:"nullable"`
}

// ErrorDoc is an error that a function raises: an @error tag.
type ErrorDoc struct {
	Type string    `json:"type"` // "error.NotFound".
	Doc  []*Inline `json:"doc"`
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
	blockPara    = "p"
	blockHeading = "h"
	blockCode    = "code"
	blockList    = "list"
	blockTable   = "table"
)

// The values of Inline.T, the "t" of an inline.
const (
	inlineText   = "text"
	inlineCode   = "code"
	inlineEm     = "em"
	inlineStrong = "strong"
	inlineRef    = "ref"
	inlineURL    = "url"
)

// Block is a block of prose: the tree of section 7.3 of specs/docs.md. T is the
// "t" of the JSON, and says which of the other fields are used:
//
//	"p"      C
//	"h"      Level, Anchor, C
//	"code"   Lang (b3, sh or text), Text, Output (the expected output of a "b3" block)
//	"list"   Ordered, Start (the number of the first item of an ordered list when
//	         it is not 1), Items (each item is a list of blocks)
//	"table"  Head, Rows (a row is a list of cells, each a list of inlines)
//
// Pos is where the block starts. It is not part of the JSON.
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
type Inline struct {
	T    string    `json:"t"`
	S    string    `json:"s,omitempty"`
	ID   string    `json:"id,omitempty"`
	Href string    `json:"href,omitempty"`
	C    []*Inline `json:"c,omitempty"`
	Pos  Source    `json:"-"`
}
