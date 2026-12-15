package generator

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/testutil"
)

// TestGenerate_FooterUsesLayoutPlaceholderPosition covers go-slide-creator-43ylo:
// a layout that moves the slide number draws it there, not at the master's
// slot, while the types it leaves alone keep the master's.
func TestGenerate_FooterUsesLayoutPlaceholderPosition(t *testing.T) {
	moved := `<p:sp><p:nvSpPr><p:cNvPr id="30" name="Slide Number Placeholder 29"/><p:cNvSpPr><a:spLocks noGrp="1"/></p:cNvSpPr>` +
		`<p:nvPr><p:ph type="sldNum" sz="quarter" idx="12"/></p:nvPr></p:nvSpPr>` +
		`<p:spPr><a:xfrm><a:off x="9000000" y="150000"/><a:ext cx="2000000" cy="365125"/></a:xfrm></p:spPr>` +
		`<p:txBody><a:bodyPr/><a:lstStyle/><a:p><a:fld id="{B6F15528-21DE-4FAA-801E-634DDDAF4B2B}" type="slidenum"><a:rPr lang="en-US"/><a:t>&#8249;#&#8250;</a:t></a:fld></a:p></p:txBody></p:sp>`
	tpl := templateWithLayout(t, map[string]func(string) string{
		"ppt/slideLayouts/slideLayout2.xml": insertBeforeSpTreeEnd(moved),
	})
	out := filepath.Join(t.TempDir(), "out.pptx")
	if _, err := Generate(context.Background(), GenerationRequest{
		TemplatePath:          tpl,
		OutputPath:            out,
		ExcludeTemplateSlides: true,
		Footer:                &FooterConfig{Enabled: true, LeftText: "Acme"},
		Slides: []SlideSpec{
			{LayoutID: "slideLayout2", Content: []ContentItem{{PlaceholderID: "title", Type: ContentText, Value: "One"}}},
			{LayoutID: "slideLayout2", Content: []ContentItem{{PlaceholderID: "title", Type: ContentText, Value: "Two"}}},
		},
	}); err != nil {
		t.Fatal(err)
	}
	slide := testutil.SlideXML(t, out, 2)
	// The drawn slide-number box is the shape that carries the slidenum field.
	sp := ""
	for _, part := range strings.Split(slide, "<p:sp>") {
		if strings.Contains(part, `type="slidenum"`) {
			sp = part
		}
	}
	if sp == "" {
		t.Fatalf("no slide number drawn:\n%s", slide)
	}
	// The slide's placeholder inherits the layout's slot: it declares no
	// geometry of its own, and the engine draws no second number elsewhere.
	if !strings.Contains(sp, `type="sldNum"`) || !strings.Contains(sp, `<p:spPr/>`) || strings.Contains(sp, `<a:off`) {
		t.Errorf("slide number is not the layout's inherited sldNum placeholder:\n%s", sp)
	}
	if strings.Contains(slide, "Footer Right") {
		t.Errorf("engine-drawn page number on a layout that declares sldNum")
	}

	// The content frame reasons about the same slot the footer is drawn at.
	r, err := template.OpenTemplate(tpl)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	layouts, err := template.ParseLayouts(r)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, l := range layouts {
		if l.ID != "slideLayout2" {
			continue
		}
		for _, region := range l.FooterRegions {
			if region.Type == "sldNum" {
				found = true
				if region.X != 9000000 || region.Y != 150000 {
					t.Errorf("frame sldNum region = (%d,%d), drawn at (9000000,150000)", region.X, region.Y)
				}
			}
		}
	}
	if !found {
		t.Error("layout has no sldNum footer region")
	}
}
