package main

import (
	"context"
	"regexp"
	"strconv"
	"testing"

	"github.com/sebahrens/json2pptx/internal/fitfindings"
	"github.com/sebahrens/json2pptx/internal/testutil"
)

var (
	titleSpRE = regexp.MustCompile(`(?s)<p:sp>.*?</p:sp>`)
	titlePhRE = regexp.MustCompile(`<p:ph[^>]*type="title"`)
	titleSzRE = regexp.MustCompile(`<a:rPr[^>]*\bsz="(\d+)"`)
)

// go-slide-creator-0amle: validate predicts the one size generation writes for
// every title of a layout family. One long title shrinks; the short titles of
// the same layout follow it, and the size the measured check reports equals
// the sz written into every title's slide XML.
func TestPredictedTitleFamilySizeMatchesGenerated(t *testing.T) {
	for _, tmpl := range []string{"midnight-blue", "atlas-multimaster"} {
		t.Run(tmpl, func(t *testing.T) {
			titles := []string{"Four decisions today", wrappedTitle, "Rollout runs in four stages", "Owners and next steps"}
			input := &PresentationInput{Template: tmpl}
			for _, title := range titles {
				title := title
				input.Slides = append(input.Slides, SlideInput{
					SlideType: "content",
					Content: []ContentInput{
						{PlaceholderID: "title", Type: "text", TextValue: &title},
						{PlaceholderID: "body", Type: "bullets", BulletsValue: &[]string{"One", "Two", "Three"}},
					},
				})
			}

			layouts := predictedTestLayouts(t, tmpl)
			// One layout family: pin every slide to the layout the selector
			// gives the first one, so a short title is not routed elsewhere.
			family := fitfindings.PredictSlideLayouts(input, layouts)[0]
			for i := range input.Slides {
				input.Slides[i].LayoutID = family.ID
			}
			predicted := fitfindings.PredictedTitleSizesHPt(input, layouts)
			if len(predicted) != len(titles) {
				t.Fatalf("predicted sizes = %v, want one per title", predicted)
			}
			shared := predicted[0]
			for i := range titles {
				if predicted[i] != shared {
					t.Fatalf("predicted sizes differ across one family: %v", predicted)
				}
			}

			if ph := fitfindings.TitlePlaceholderIn(family, "title"); ph == nil || shared >= ph.FontSize {
				t.Fatalf("shared size %d is not below the layout title size: the long title did not shrink", shared)
			}

			result, cleanup, err := RunPresentation(context.Background(), input, RenderOptions{
				OutputDir: t.TempDir(), TemplatesDir: testutil.TemplatesDir(), StrictFit: "off", OutputValidation: "off",
			})
			if cleanup != nil {
				defer cleanup()
			}
			if err != nil {
				t.Fatal(err)
			}
			sizes := make([]int, len(titles))
			for i := range titles {
				xml := testutil.ReadZipEntryString(t, result.OutputPath, "ppt/slides/slide"+strconv.Itoa(i+1)+".xml")
				for _, sp := range titleSpRE.FindAllString(xml, -1) {
					if !titlePhRE.MatchString(sp) {
						continue
					}
					m := titleSzRE.FindStringSubmatch(sp)
					if m == nil {
						t.Fatalf("slide %d: title carries no written size (the family size must be written)", i+1)
					}
					sizes[i], _ = strconv.Atoi(m[1])
				}
			}
			for i, sz := range sizes {
				if sz != shared {
					t.Errorf("slide %d: generated title size %d, validate predicted %d (all generated: %v)", i+1, sz, shared, sizes)
				}
			}
		})
	}
}
