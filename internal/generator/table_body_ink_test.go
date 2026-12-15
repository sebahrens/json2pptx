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

// A multi-master template whose first master maps tx1 to lt1 while the
// layout's master maps it to dk1: a renderer that resolves unstyled table text
// through the first master draws it white on the white page, leaving only the
// header band visible (go-slide-creator-zy8rl). Body ink is named on the run.
func TestTableBodyInkPinnedWhenFirstMasterInvertsTx1(t *testing.T) {
	light := map[string]string{"bg1": "lt1", "tx1": "dk1", "bg2": "lt2", "tx2": "dk2"}
	dark := map[string]string{"bg1": "dk1", "tx1": "lt1", "bg2": "dk2", "tx2": "lt2"}
	table := &types.TableSpec{Headers: []string{"Who", "Decides"}, Rows: [][]types.TableCell{
		{{Content: "Owner"}, {Content: "Process design"}},
		{{Content: "CFO"}, {Content: "Policy"}},
	}}
	render := func(def map[string]string) string {
		theme := &types.ThemeInfo{
			Colors:          []types.ThemeColor{{Name: "dk1", RGB: "#000000"}, {Name: "lt1", RGB: "#FFFFFF"}, {Name: "accent1", RGB: "#4472C4"}},
			ColorMap:        light,
			DefaultColorMap: def,
		}
		res, err := GenerateTableXML(table, TableRenderConfig{Bounds: types.BoundingBox{Width: 8000000, Height: 2000000}, Theme: theme, Style: table.Style})
		if err != nil {
			t.Fatal(err)
		}
		return res.XML
	}
	bodyRun := func(xml, text string) string {
		i := strings.Index(xml, "<a:t>"+text+"</a:t>")
		if i < 0 {
			t.Fatalf("cell %q missing", text)
		}
		return xml[strings.LastIndex(xml[:i], "<a:r>"):i]
	}
	for _, text := range []string{"Owner", "Process design", "CFO", "Policy"} {
		if run := bodyRun(render(dark), text); !strings.Contains(run, `<a:schemeClr val="tx1"/>`) {
			t.Errorf("%q run %q does not name tx1 under an inverted first master", text, run)
		}
		if run := bodyRun(render(light), text); strings.Contains(run, "solidFill") {
			t.Errorf("%q run %q is inked although the master maps agree", text, run)
		}
	}
}
