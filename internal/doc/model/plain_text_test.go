package model_test

import (
	"testing"

	"github.com/dcaiafa/bag3l/internal/doc/model"
	"github.com/stretchr/testify/require"
)

func TestPlainText(t *testing.T) {
	text := func(s string) *model.Inline { return &model.Inline{T: model.InlineText, S: s} }

	// The inlines of: `code` **bold _em_** [error.new] [see][str.to_upper]
	// [Go](https://go.dev) \*x
	inlines := []*model.Inline{
		{T: model.InlineCode, S: "code"},
		text(" "),
		{T: model.InlineStrong, C: []*model.Inline{text("bold "), {T: model.InlineEm, C: []*model.Inline{text("em")}}}},
		text(" "),
		{T: model.InlineRef, ID: "error.new"},
		text(" "),
		{T: model.InlineRef, ID: "str.to_upper", C: []*model.Inline{text("see")}},
		text(" "),
		{T: model.InlineURL, Href: "https://go.dev", C: []*model.Inline{text("Go")}},
		text(" *x"),
	}
	require.Equal(t, "code bold em error.new see Go *x", model.PlainText(inlines))
	require.Equal(t, "", model.PlainText(nil))
}
