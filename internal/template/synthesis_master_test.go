package template

import (
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/testutil"
	"github.com/sebahrens/json2pptx/internal/types"
)

func analyzeBlank(t *testing.T, opts testutil.BlankTemplateOptions) *types.TemplateAnalysis {
	t.Helper()
	a, err := Analyze(testutil.BlankTemplate(t, opts), NewMemoryCache(0), false)
	if err != nil {
		t.Fatalf("analyze: %v", err)
	}
	return a
}

func layoutNamed(a *types.TemplateAnalysis, name string) *types.LayoutMetadata {
	for i := range a.Layouts {
		if a.Layouts[i].Name == name {
			return &a.Layouts[i]
		}
	}
	return nil
}

// A template whose only layout is blank has no content layout to clone: its
// title, section, closing, content and blank-title layouts are drawn on the
// blank layout's background and chrome (go-slide-creator-sa1q0).
func TestSynthesizeFromBlankOnlyTemplate(t *testing.T) {
	for _, tc := range []struct {
		name string
		opts testutil.BlankTemplateOptions
	}{
		{"blank only, 16:9", testutil.BlankTemplateOptions{Background: true}},
		{"blank only, 4:3", testutil.BlankTemplateOptions{Width: 9144000, Height: 6858000}},
		{"blank only, small slide", testutil.BlankTemplateOptions{Width: 5759450, Height: 3240088}},
		{"master placeholders", testutil.BlankTemplateOptions{MasterPlaceholders: true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := analyzeBlank(t, tc.opts)
			w, h := a.SlideWidth, a.SlideHeight
			for name, wantTag := range map[string]string{
				"Title Slide": "title-slide", "Title and Content": "content", "Section Header": "section-header",
				"Closing": "closing", "Blank + Title": "blank-title",
			} {
				l := layoutNamed(a, name)
				if l == nil {
					t.Fatalf("no synthesized %q layout; layouts: %v", name, a.Layouts)
				}
				if !containsTag(l.Tags, wantTag) {
					t.Errorf("%q tags = %v, want %q", name, l.Tags, wantTag)
				}
				for _, ph := range l.Placeholders {
					b := ph.Bounds
					if b.Width <= 0 || b.Height <= 0 || b.X < 0 || b.Y < 0 || b.X+b.Width > w || b.Y+b.Height > h {
						t.Errorf("%q placeholder %q bounds %+v outside the %dx%d slide", name, ph.ID, b, w, h)
					}
					if (ph.Type == types.PlaceholderTitle || ph.Type == types.PlaceholderBody) && ph.FontSize*types.EMUPerPoint/100 > int(h)/8 {
						t.Errorf("%q placeholder %q is %d/100 pt on a %d EMU high slide", name, ph.ID, ph.FontSize, h)
					}
				}
			}
			if !hasPlaceholder(layoutNamed(a, "Title Slide"), types.PlaceholderSubtitle) {
				t.Error("the synthesized title slide has no subtitle placeholder")
			}
			if !hasPlaceholder(layoutNamed(a, "Title and Content"), types.PlaceholderBody) {
				t.Error("the synthesized content layout has no body placeholder")
			}
			if a.Synthesis == nil || !a.Synthesis.FromBase || a.Synthesis.BaseLayoutID != "slideLayout1" {
				t.Fatalf("synthesis = %+v, want FromBase on slideLayout1", a.Synthesis)
			}
			for _, id := range a.Synthesis.LayoutIDs {
				if _, ok := a.Synthesis.SyntheticFiles["ppt/slideLayouts/"+id+".xml"]; !ok {
					t.Errorf("no XML for synthesized layout %s", id)
				}
			}
			// One deck-level finding names every synthesized layout.
			findings := AnalysisFindings(a)
			if len(findings) != 1 || findings[0].Code != "layout_synthesized" {
				t.Fatalf("findings = %+v, want exactly one layout_synthesized", findings)
			}
			for _, name := range []string{"Title Slide", "Section Header", "Closing", "Title and Content", "Blank + Title"} {
				if !strings.Contains(findings[0].Message, name) {
					t.Errorf("finding does not name %q: %s", name, findings[0].Message)
				}
			}
		})
	}
}

// The synthesized layouts keep the base layout's own background, and the
// master's title and body positions when it declares them.
func TestSynthesizeFromBaseKeepsBackgroundAndMasterPositions(t *testing.T) {
	a := analyzeBlank(t, testutil.BlankTemplateOptions{Background: true, MasterPlaceholders: true})
	content := layoutNamed(a, "Title and Content")
	if content == nil {
		t.Fatal("no content layout")
	}
	xml := string(a.Synthesis.SyntheticFiles["ppt/slideLayouts/"+content.ID+".xml"])
	if !strings.Contains(xml, `14284B`) {
		t.Errorf("the background of the base layout was lost:\n%s", xml)
	}
	if strings.Contains(xml, `type="blank"`) {
		t.Error("the synthesized layout still declares the blank layout type")
	}
	var title *types.PlaceholderInfo
	for i := range content.Placeholders {
		if content.Placeholders[i].Type == types.PlaceholderTitle {
			title = &content.Placeholders[i]
		}
	}
	if title == nil || title.Bounds.X != a.SlideWidth/10 || title.Bounds.Width != a.SlideWidth*8/10 {
		t.Errorf("title = %+v, want the master's position (x %d, width %d)", title, a.SlideWidth/10, a.SlideWidth*8/10)
	}
	if !content.BackgroundUnknown && content.BackgroundHex == "" && content.BackgroundRef == "" {
		t.Errorf("background metadata of the base layout was not carried: %+v", content)
	}
}

// A template that already has a content layout is cloned as before: the base
// path never runs and no layout is drawn from scratch.
func TestSynthesizeFromBaseNotUsedWithContentLayout(t *testing.T) {
	layouts := []types.LayoutMetadata{{
		ID: "slideLayout1", Name: "Title and Content", Tags: []string{"content"},
		Placeholders: []types.PlaceholderInfo{
			{ID: "title", Type: types.PlaceholderTitle, Bounds: types.BoundingBox{X: 1, Y: 1, Width: 100, Height: 100}},
			{ID: "body", Type: types.PlaceholderBody, Bounds: types.BoundingBox{X: 1, Y: 200, Width: 100, Height: 100}},
		},
	}}
	if got := findBestContentLayoutIndex(layouts); got != 0 || !hasTitlePlaceholder(layouts[0]) {
		t.Fatalf("content layout with a title must stay the synthesis base, got %d", got)
	}
}

func containsTag(tags []string, want string) bool {
	for _, tag := range tags {
		if tag == want {
			return true
		}
	}
	return false
}

func hasPlaceholder(l *types.LayoutMetadata, typ types.PlaceholderType) bool {
	if l == nil {
		return false
	}
	for _, ph := range l.Placeholders {
		if ph.Type == typ {
			return true
		}
	}
	return false
}
