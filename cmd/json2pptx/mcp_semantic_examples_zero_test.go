package main

import (
	"context"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
)

// exampleDraftKinds carry an example that cannot validate without a resource
// the example cannot ship: image kinds omit the picture (their summary says the
// example is a draft) and stencil names a pack the template has to supply.
var exampleDraftKinds = map[string]bool{
	"image_case": true, "image_hero": true, "photo_grid": true, "stencil": true,
}

// exampleTemplateOwnedCodes are findings about the template itself (its
// colours, its layout artwork, its body size, its picture backgrounds), raised
// whatever the slide says, so no example can avoid them.
var exampleTemplateOwnedCodes = map[string]bool{
	"INPUT.contrast_predicted":          true,
	"INPUT.CHROME_COLLISION":            true,
	"INPUT.TEXT_OVER_IMAGE_UNVERIFIED":  true,
	"INPUT.TEXT_SIZE_OFF_TARGET":        true,
	"INPUT.SIBLING_SIZE_MISMATCH":       true,
	"INPUT.contrast_autofixed":          true,
	"INPUT.TEXT_SIZE_NORMALIZED_NOTICE": true,
	// Announces that the template has its own layout for the kind's role (a
	// quote card), the engine's default routing, not a defect of the example.
	"INPUT.SEMANTIC_LAYOUT_ROUTE": true,
	// Names the fonts this host lacks (a Mac without Gill Sans), not the slide.
	"INPUT.FONT_SUBSTITUTED_IN_PREVIEW": true,
}

// TestListSlideKindsExamplesRaiseNoFindings holds every example list_slide_kinds
// hands out to the bar its description sets ("copy-ready"): sent as a one-slide
// deck, it validates with no finding at all (info included) on each shipped
// template, apart from the draft kinds and findings the template owns. A new
// example, a new kind or a new template that breaks this fails here, not in an
// agent's deck (go-slide-creator-qjk6z).
func TestListSlideKindsExamplesRaiseNoFindings(t *testing.T) {
	ctx := context.Background()
	res, err := handleListSlideKinds(ctx, makeRequest(map[string]any{}))
	if err != nil {
		t.Fatal(err)
	}
	var cat struct {
		SlideKinds []slideKindListEntry `json:"slide_kinds"`
	}
	structuredInto(t, res.StructuredContent, &cat)
	var names []any
	for _, k := range cat.SlideKinds {
		if !exampleDraftKinds[k.Kind] {
			names = append(names, k.Kind)
		}
	}
	if len(names) < 40 {
		t.Fatalf("catalogue lists only %d kinds", len(names))
	}
	res, err = handleListSlideKinds(ctx, makeRequest(map[string]any{"kinds": names}))
	if err != nil {
		t.Fatal(err)
	}
	var full struct {
		SlideKinds []slideKindListEntry `json:"slide_kinds"`
	}
	structuredInto(t, res.StructuredContent, &full)
	var tpls []string
	for _, n := range shippedTemplateNames(t) {
		if n != "p-style" { // a local, never-shipped template
			tpls = append(tpls, n)
		}
	}
	if testing.Short() {
		// Every shipped template takes minutes under -race; the short run keeps two
		// (midnight-blue and harbor-artwork) and the corpus job runs them all.
		tpls = []string{"midnight-blue", "harbor-artwork"}
	}
	for _, k := range full.SlideKinds {
		if k.Example == nil {
			t.Errorf("kind %s has no example", k.Kind)
			continue
		}
		for _, tpl := range tpls {
			spec := map[string]any{
				"meta":   map[string]any{"title": "Example check", "template": tpl},
				"slides": []any{k.Example},
			}
			res, err := testValidateDeckSpec(ctx, makeRequest(map[string]any{"spec": spec, "template": tpl}))
			if err != nil {
				t.Fatal(err)
			}
			var env diagnostics.FindingEnvelope
			structuredInto(t, res.StructuredContent, &env)
			var got []string
			for _, f := range env.Findings {
				if !exampleTemplateOwnedCodes[f.Code] {
					got = append(got, f.Code+" ("+string(f.Severity)+"): "+f.Message)
				}
			}
			if len(got) > 0 {
				t.Errorf("%s example on %s: %s", k.Kind, tpl, strings.Join(got, "; "))
			}
		}
	}
}
