package main

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/testutil"
)

// A template that ships only a blank layout still produces a whole deck: the
// title, section, closing, content and blank-title layouts are synthesized
// from the blank layout and the master, never refused with unknown_layout_id
// (go-slide-creator-sa1q0).
func TestBlankOnlyTemplateRendersEveryStructuralSlide(t *testing.T) {
	for _, tc := range []struct {
		name string
		opts testutil.BlankTemplateOptions
	}{
		{"blank only", testutil.BlankTemplateOptions{Background: true}},
		{"master placeholders", testutil.BlankTemplateOptions{MasterPlaceholders: true}},
		{"4:3 blank only", testutil.BlankTemplateOptions{Width: 9144000, Height: 6858000}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			slides := []map[string]any{
				{"layout_id": "title", "slide_type": "title", "content": []any{bigText("title", "BLANK-TITLE"), bigText("subtitle", "BLANK-SUB")}},
				{"layout_id": "content", "content": []any{bigText("title", "BLANK-CONTENT"), bigText("body", "BLANK-BODY")}},
				{"layout_id": "section", "slide_type": "section", "content": []any{bigText("title", "BLANK-SECTION")}},
				{"layout_id": "closing", "slide_type": "title", "content": []any{bigText("title", "BLANK-CLOSING"), bigText("subtitle", "BLANK-CLOSE-SUB")}},
				{"layout_id": "blank-title", "content": []any{bigText("title", "BLANK-CANVAS")}},
				{"layout_id": "two-column", "content": []any{bigText("title", "BLANK-TWO"), bigText("body", "BLANK-A"), bigText("body_2", "BLANK-B")}},
			}
			raw, err := json.Marshal(map[string]any{"template": "blank", "output_filename": "blank-out.pptx", "slides": slides})
			if err != nil {
				t.Fatal(err)
			}
			var input PresentationInput
			if err := json.Unmarshal(raw, &input); err != nil {
				t.Fatal(err)
			}
			res, cleanup, err := RunPresentation(context.Background(), &input, RenderOptions{
				OutputDir: t.TempDir(), ResolvedTemplatePath: testutil.BlankTemplate(t, tc.opts), StrictFit: "off",
			})
			if cleanup != nil {
				defer cleanup()
			}
			if err != nil {
				t.Fatalf("a blank-only template must render the deck: %v", err)
			}
			if res.GenResult.SlideCount != len(slides) {
				t.Fatalf("generated %d slides, want %d", res.GenResult.SlideCount, len(slides))
			}
			data, err := os.ReadFile(res.OutputPath)
			if err != nil {
				t.Fatal(err)
			}
			pkg := readBigPackage(t, data)
			var text strings.Builder
			for _, name := range pkg.names {
				if strings.HasPrefix(name, "ppt/slides/slide") && strings.HasSuffix(name, ".xml") {
					text.Write(pkg.files[name])
				}
			}
			for _, want := range []string{"BLANK-TITLE", "BLANK-SUB", "BLANK-CONTENT", "BLANK-BODY", "BLANK-SECTION", "BLANK-CLOSING", "BLANK-CANVAS", "BLANK-A", "BLANK-B"} {
				if !strings.Contains(text.String(), want) {
					t.Errorf("slide text %q is missing from the deck", want)
				}
			}
			if dangling := pkg.danglingRels(t); len(dangling) != 0 {
				t.Errorf("dangling relationships: %v", dangling)
			}
		})
	}
}

// A title slide that lands on a divider layout (no subtitle slot) is not
// refused for its subtitle: it folds into the title as a second line.
func TestTitleSlideOnDividerLayoutKeepsSubtitle(t *testing.T) {
	slides := []map[string]any{{"layout_id": "section", "slide_type": "title", "content": []any{bigText("title", "COVER-T"), bigText("subtitle", "COVER-S")}}}
	raw, err := json.Marshal(map[string]any{"template": "blank", "output_filename": "blank-out.pptx", "slides": slides})
	if err != nil {
		t.Fatal(err)
	}
	var input PresentationInput
	if err := json.Unmarshal(raw, &input); err != nil {
		t.Fatal(err)
	}
	res, cleanup, err := RunPresentation(context.Background(), &input, RenderOptions{
		OutputDir: t.TempDir(), ResolvedTemplatePath: testutil.BlankTemplate(t, testutil.BlankTemplateOptions{}), StrictFit: "off",
	})
	if cleanup != nil {
		defer cleanup()
	}
	if err != nil {
		t.Fatalf("a title slide on a divider layout must render: %v", err)
	}
	data, err := os.ReadFile(res.OutputPath)
	if err != nil {
		t.Fatal(err)
	}
	pkg := readBigPackage(t, data)
	slide := string(pkg.files["ppt/slides/slide1.xml"])
	for _, want := range []string{"COVER-T", "COVER-S"} {
		if !strings.Contains(slide, want) {
			t.Errorf("%q is missing from the title slide", want)
		}
	}
}
