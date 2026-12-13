package model

import (
	"encoding/json"
	"fmt"
)

// This file decodes the tagged unions of section 7.3 of specs/docs.md, the
// inverse of the MarshalJSON methods of model.go (section 4.4 of
// specs/doc_cli.md). They need code, where the rest of the model is decoded by
// the tags of its fields: a key that is absent means what its "t" says, and a
// "t" that is unknown is an error. The decoder calls these methods for each
// block and each inline that it meets, at any depth, but not for a null: a
// null where a block or an inline is expected, which MarshalJSON never writes,
// is decoded as a nil pointer.

// UnmarshalJSON reads the JSON that MarshalJSON writes. It reads the keys that
// section 7.3 of specs/docs.md gives to the "t" of the block, as MarshalJSON
// writes them; the fields that the kind does not use are zero in b. A key of
// another kind, which MarshalJSON does not write, is decoded and dropped, so
// it is still an error when it has the wrong type.
//
// The "start" of a list is the number of its first item: an ordered list that
// has no "start" starts at 1, which MarshalJSON leaves out, and a bullet list
// has Start 0. A "code" block that has no "output" has a nil Output, and one
// with an empty "output" has a pointer to "". Pos is not in the JSON, so it is
// zero.
//
// A "t" that is none of the kinds of the section is an error that names it,
// wherever it is in the tree: the blocks and inlines that b holds are read by
// their own UnmarshalJSON. When there is an error b is not changed.
func (b *Block) UnmarshalJSON(data []byte) error {
	// plain has the fields of Block and the tags of its fields, and no method:
	// decoding into a Block would call this method again, forever.
	type plain Block
	v := plain{Start: 1} // What an ordered list that has no "start" starts at.
	err := json.Unmarshal(data, &v)
	if err != nil {
		return err
	}
	switch v.T {
	case BlockPara:
		*b = Block{T: v.T, C: v.C}
	case BlockHeading:
		*b = Block{T: v.T, Level: v.Level, Anchor: v.Anchor, C: v.C}
	case BlockCode:
		*b = Block{T: v.T, Lang: v.Lang, Text: v.Text, Output: v.Output}
	case BlockList:
		start := 0 // A bullet list has no start.
		if v.Ordered {
			start = v.Start
		}
		*b = Block{T: v.T, Ordered: v.Ordered, Start: start, Items: v.Items}
	case BlockTable:
		*b = Block{T: v.T, Head: v.Head, Rows: v.Rows}
	default:
		return fmt.Errorf("unknown block type %q", v.T)
	}
	return nil
}

// UnmarshalJSON reads the JSON that MarshalJSON writes. It reads the keys that
// section 7.3 of specs/docs.md gives to the "t" of the inline, as MarshalJSON
// writes them; the fields that the kind does not use are zero in in, and a key
// of another kind is decoded and dropped, as for a Block. Pos is not in the
// JSON, so it is zero.
//
// A "t" that is none of the kinds of the section is an error that names it,
// wherever it is in the tree: the inlines that in holds are read by their own
// UnmarshalJSON. When there is an error in is not changed.
func (in *Inline) UnmarshalJSON(data []byte) error {
	// plain has the fields of Inline and the tags of its fields, and no method:
	// decoding into an Inline would call this method again, forever.
	type plain Inline
	var v plain
	err := json.Unmarshal(data, &v)
	if err != nil {
		return err
	}
	switch v.T {
	case InlineText, InlineCode:
		*in = Inline{T: v.T, S: v.S}
	case InlineEm, InlineStrong:
		*in = Inline{T: v.T, C: v.C}
	case InlineRef:
		*in = Inline{T: v.T, ID: v.ID, C: v.C}
	case InlineURL:
		*in = Inline{T: v.T, Href: v.Href, C: v.C}
	default:
		return fmt.Errorf("unknown inline type %q", v.T)
	}
	return nil
}
