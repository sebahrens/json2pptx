package semantic

import (
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
)

// image takes a path or URL string on image_hero and on a regions image region,
// as it does on image_case and photo_grid (go-slide-creator-czhzi).
func TestImageAsStringIsAcceptedOnHeroAndRegions(t *testing.T) {
	hero := consultingVisualValues(KindImageHero, map[string]any{"headline": "Calm", "image": " pics/a.png "})
	if m, ok := hero["image"].(map[string]any); !ok || m["path"] != "pics/a.png" {
		t.Errorf("image = %#v, want {path: pics/a.png}", hero["image"])
	}
	url := consultingVisualValues(KindImageHero, map[string]any{"headline": "Calm", "image": "https://example.com/a.png"})
	if m, ok := url["image"].(map[string]any); !ok || m["url"] != "https://example.com/a.png" {
		t.Errorf("image = %#v, want {url: …}", url["image"])
	}

	specs := []SlideSpec{
		{Kind: KindImageHero, Body: map[string]any{"title": "A calm platform", "headline": "Calm", "image": "pics/a.png"}},
		{Kind: KindRegions, Body: map[string]any{
			"title": "Zurich leads the pilot on every measure we track", "arrangement": "columns",
			"regions": []any{map[string]any{"kind": "image", "image": "pics/a.png"}, map[string]any{"kind": "text", "body": "Hub"}},
		}},
	}
	for _, spec := range specs {
		ds := Validate(&DeckSpec{Meta: DeckMeta{Title: "Deck"}, Slides: []SlideSpec{spec}}, StrictnessWarn)
		if got := findingsWithCode(ds, diagnostics.CodeSemanticFieldType); len(got) > 0 {
			t.Errorf("%s: a path string for image drew %+v", spec.Kind, got)
		}
	}
}

// Examples the product hands out as copy-ready carry what the slide they model
// needs: a figure-led exhibit its source, an action title, and a picture kind
// the word "draft" where the example omits the pictures (go-slide-creator-qjk6z).
func TestKindExamplesAreCopyReady(t *testing.T) {
	for _, k := range []SlideKind{KindBulletChart, KindHeatmap} {
		if KindExample(k)["source"] == nil {
			t.Errorf("%s example has no source", k)
		}
	}
	for _, k := range []SlideKind{KindBigStatement, KindFramework, KindOrg, KindQuote, KindRoadmap, KindStat, KindTimeline} {
		title, _ := KindExample(k)["title"].(string)
		if len(strings.Fields(title)) < 5 {
			t.Errorf("%s example title %q is a topic label, not an action title", k, title)
		}
	}
	info, _ := LookupKind(KindPhotoGrid)
	if !strings.Contains(info.Summary, "draft") || !strings.Contains(info.Summary, "image") {
		t.Errorf("photo_grid summary does not say its example is a draft and name image: %q", info.Summary)
	}
}
