package fitfindings

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/types"
)

// go-slide-creator-qqaeu: a topic title is not flagged as "not an action
// title" where the title box cannot hold an action headline of about eight
// words; the same title on a roomy box still is.
func TestTitleNotActionRelaxedWhereTheBoxHoldsFewWords(t *testing.T) {
	layoutWith := func(id string, width int64) types.LayoutMetadata {
		return types.LayoutMetadata{ID: id, Name: id, Placeholders: []types.PlaceholderInfo{{
			ID: "title", Type: types.PlaceholderTitle, FontSize: 3200,
			Bounds: types.BoundingBox{Width: width, Height: 1280160},
		}}}
	}
	narrow, wide := layoutWith("narrow", 3600000), layoutWith("wide", 11000000)
	topic := "Eight shared categories cover all risk"
	slideOn := func(layoutID string) deckinput.SlideInput {
		v := topic
		body := []string{"Risks group into eight categories"}
		return deckinput.SlideInput{LayoutID: layoutID, SlideType: "content", Content: []deckinput.ContentInput{
			{PlaceholderID: "title", Type: "text", TextValue: &v},
			{PlaceholderID: "body", Type: "bullets", BulletsValue: &body},
		}}
	}
	topic = "Sector exposure map" // no verb, no number
	layouts := []types.LayoutMetadata{narrow, wide}

	if n := TitleBudgetChars(&narrow.Placeholders[0]); n <= 0 || n >= titleActionMinBoxChars {
		t.Fatalf("setup: narrow box holds %d chars, want a positive count under %d", n, titleActionMinBoxChars)
	}
	if n := TitleBudgetChars(&wide.Placeholders[0]); n < titleActionMinBoxChars {
		t.Fatalf("setup: wide box holds %d chars, want at least %d", n, titleActionMinBoxChars)
	}
	in := &deckinput.PresentationInput{Slides: []deckinput.SlideInput{slideOn("narrow"), slideOn("wide"), slideOn("wide")}}
	got := CollectTitleNotActionFindings(in, layouts)
	for _, f := range got {
		if f.Path == "/slides/0/content/0" {
			t.Errorf("title box holds few words but the topic title was flagged: %s", f.Message)
		}
	}
	flaggedWide := false
	for _, f := range got {
		flaggedWide = flaggedWide || f.Path == "/slides/1/content/0"
	}
	if !flaggedWide {
		t.Errorf("a roomy title box must keep the finding; got %+v", got)
	}
}
