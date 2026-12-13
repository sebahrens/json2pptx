package generator

import (
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// A theme whose dk1 is a pale grey makes a template table style's body ink
// unreadable on its own light tints: the body ink is replaced by a template
// ink that reads on every body fill (go-slide-creator-ijyao).
func TestTemplateBodyTextOverride(t *testing.T) {
	theme := &types.ThemeInfo{Colors: []types.ThemeColor{
		{Name: "dk1", RGB: "#95A5A6"}, {Name: "lt1", RGB: "#FFFFFF"}, {Name: "dk2", RGB: "#2C3E50"},
		{Name: "lt2", RGB: "#F2F2F2"}, {Name: "accent1", RGB: "#2980B9"},
	}}
	tints := []string{
		`<a:solidFill><a:schemeClr val="accent1"><a:tint val="20000"/></a:schemeClr></a:solidFill>`,
		`<a:solidFill><a:schemeClr val="accent1"><a:tint val="40000"/></a:schemeClr></a:solidFill>`,
	}
	t.Run("pale ink on light tints is replaced", func(t *testing.T) {
		got := templateBodyTextOverride(TableRenderConfig{Theme: theme, styleBodyText: "dk1", styleBodyFills: tints})
		if !strings.Contains(got, `val="dk2"`) {
			t.Fatalf("override = %q, want the dk2 ink", got)
		}
	})
	t.Run("readable ink is left to the style", func(t *testing.T) {
		dark := &types.ThemeInfo{Colors: []types.ThemeColor{{Name: "dk1", RGB: "#000000"}, {Name: "lt1", RGB: "#FFFFFF"}, {Name: "accent1", RGB: "#2980B9"}}}
		if got := templateBodyTextOverride(TableRenderConfig{Theme: dark, styleBodyText: "dk1", styleBodyFills: tints}); got != "" {
			t.Fatalf("override = %q, want none", got)
		}
	})
	t.Run("unknown style colours defer", func(t *testing.T) {
		if got := templateBodyTextOverride(TableRenderConfig{Theme: theme}); got != "" {
			t.Fatalf("override = %q, want none", got)
		}
	})
}
