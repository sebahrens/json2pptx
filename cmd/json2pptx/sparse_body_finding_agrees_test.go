package main

import (
	"path/filepath"
	"testing"

	"github.com/sebahrens/json2pptx/internal/patterns"
)

// go-slide-creator-a527w: VERTICAL_IMBALANCE judges the body the engine
// produces. Under the default (comfortable) type scale the generator grows a
// short bullet list to the template body size and centres it, so a list that
// fills under half of its placeholder is not reported as top-heavy; under the
// raw default scale (no growth, no centring) the finding stays.
func TestEngineCentredBulletsRaiseNoVerticalImbalance(t *testing.T) {
	bullets := []string{"Review every change in pairs", "Release small and often", "Keep one source of truth",
		"Retire what nobody uses each quarter", "Write down every decision and why"}
	title := "Five habits keep the platform healthy"
	for _, name := range []string{"midnight-blue", "atlas-multimaster", "harbor-artwork", "warm-coral"} {
		t.Run(name, func(t *testing.T) {
			a := loadTemplateAnalysis(t, name)
			imbalance := func(scale string, n int) int {
				b := bullets[:n]
				in := &PresentationInput{TypeScale: scale, Slides: []SlideInput{{LayoutID: "content", Content: []ContentInput{
					{PlaceholderID: "title", Type: "text", TextValue: &title},
					{PlaceholderID: "body", Type: "bullets", BulletsValue: &b},
				}}}}
				resolveCanonicalLayoutIDs(in.Slides, a.Layouts)
				got := 0
				for _, f := range collectSparsePlaceholderFindings(in, a.Layouts, 0) {
					if f.Code == patterns.ErrCodeVerticalImbalance {
						got++
					}
				}
				return got
			}
			if imbalance("", 5) == 0 {
				t.Fatalf("raw scale: five bullets stay top-hung and must report VERTICAL_IMBALANCE")
			}
			for _, n := range []int{3, 4, 5} {
				if got := imbalance("comfortable", n); got != 0 {
					t.Errorf("%d bullets under comfortable: the engine centres them, got %d VERTICAL_IMBALANCE", n, got)
				}
			}
		})
	}
}

// A short table is grown by the engine's table pass; the default output of a
// three-bullet list and of a short table raises no VERTICAL_IMBALANCE.
func TestEngineDefaultShortBodiesRaiseNoVerticalImbalance(t *testing.T) {
	for _, name := range []string{"midnight-blue", "studio-rail"} {
		t.Run(name, func(t *testing.T) {
			tctx, err := loadPreviewTemplate(filepath.Join("..", "..", "templates", name+".pptx"))
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = tctx.reader.Close() }()
			in := geomSlides(t, `[
{"layout_id":"content","content":[{"placeholder_id":"title","type":"text","value":"Three habits keep the platform healthy"},
 {"placeholder_id":"body","type":"bullets","value":["Review every change in pairs","Release small and often","Keep one source of truth"]}]},
{"layout_id":"content","content":[{"placeholder_id":"title","type":"text","value":"Two options differ on cost"},
 {"placeholder_id":"body","type":"table","value":{"headers":["Option","Cost","Time"],"rows":[["Build","4.0M","12 months"],["Buy","2.5M","6 months"]]}}]}]`)
			in.TypeScale = "comfortable"
			resolveCanonicalLayoutIDs(in.Slides, tctx.layouts)
			for _, f := range collectFitFindings(in, tctx.layouts, tctx.slideWidth, tctx.slideHeight, nil) {
				if f.Code == patterns.ErrCodeVerticalImbalance {
					t.Errorf("%s: %s", f.Path, f.Message)
				}
			}
		})
	}
}
