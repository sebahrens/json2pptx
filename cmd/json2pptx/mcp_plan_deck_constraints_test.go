package main

import (
	"encoding/json"
	"maps"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/deckplan"
	"github.com/sebahrens/json2pptx/internal/semantic"
)

func TestPlanDeckMandatoryPatternsAreExplicit(t *testing.T) {
	mc := newTestMC(t)
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		args map[string]any
	}{
		{"named template", map[string]any{"template": "studio-rail", "slide_budget": 10.0}},
		{"private template, tight budget", map[string]any{"template_path": "templates/studio-rail.pptx", "base_dir": root, "slide_budget": 3.0}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			args := maps.Clone(tc.args)
			args["brief"] = "Growth strategy for the board with an update on acquisition and retention"
			args["must_include"] = []any{"bmc-canvas"}
			args["format"] = "deckspec"
			res := mustCall(t, mc.handlePlanDeck, args)
			for _, want := range []string{"UNSUPPORTED", "must_include", "bmc-canvas"} {
				if !res.IsError || !strings.Contains(textContent(res), want) {
					t.Fatalf("expected actionable unsupported response for %q: %s", want, textContent(res))
				}
			}

			args["format"] = "raw"
			raw := callPlanDeck(t, mc, args)
			if !slices.ContainsFunc(raw.Slides, func(slide deckplan.Slide) bool {
				return slide.RecommendedPattern == "bmc-canvas" && len(slide.Skeleton) > 0
			}) {
				t.Errorf("raw plan omitted required pattern: %+v", raw.Slides)
			}
		})
	}
}

func TestPlanDeckAcceptsMandatoryPatternInCompiledDraft(t *testing.T) {
	mc := newTestMC(t)
	args := map[string]any{
		"brief":  "Audit scope. Facts: scope was 5 domains, 48 key controls, 1,160 samples tested across 9 applications. Ask: approve option 2 and a steering committee chaired by the CRO.",
		"format": "deckspec", "slide_budget": 3.0, "template": "studio-rail", "must_include": []any{"next-steps"},
	}
	res := mustCall(t, mc.handlePlanDeck, args)
	if res.IsError {
		t.Fatal(textContent(res))
	}
	var plan deckplan.DeckSpecPlan
	structuredInto(t, res.StructuredContent, &plan)
	data, err := json.Marshal(plan.DeckSpec)
	if err != nil {
		t.Fatal(err)
	}
	spec, diags := semantic.ParseJSON(data)
	if spec == nil {
		t.Fatalf("cannot parse draft: %v", diags)
	}
	compiled, _, err := semantic.Compile(spec, semantic.CompileOptions{Strict: semantic.StrictnessOff})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(compiled.Slides, func(slide SlideInput) bool {
		return slide.Pattern != nil && slide.Pattern.Name == "next-steps"
	}) {
		t.Fatalf("compiled draft omitted the mandatory pattern: %s", data)
	}
}

func TestPlanDeckSpecAnnotatesTemplateSupport(t *testing.T) {
	mc := newTestMC(t)
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		args map[string]any
	}{
		{"named", map[string]any{"template": "studio-rail"}},
		{"private", map[string]any{"template_path": byoFixture, "base_dir": root}},
		{"none", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			args := map[string]any{
				"brief":  "Board update on SMB churn. Slides: title, architecture, closing.",
				"format": "deckspec", "slide_budget": 4.0,
			}
			maps.Copy(args, tc.args)
			res := mustCall(t, mc.handlePlanDeck, args)
			if res.IsError {
				t.Fatal(textContent(res))
			}
			var spec deckplan.DeckSpecPlan
			structuredInto(t, res.StructuredContent, &spec)
			if len(spec.Slots) < 2 {
				t.Fatalf("expected a cover and content slots: %+v", spec.Slots)
			}
			var unknown bool
			for _, slot := range spec.Slots {
				if tc.args == nil {
					if slot.TemplateSupport != nil {
						t.Errorf("unexpected support on template-agnostic slot %s", slot.Path)
					}
					continue
				}
				if slot.TemplateSupport == nil || len(slot.TemplateSupport.Reasons) == 0 {
					t.Fatalf("missing template support or reason on %s: %+v", slot.Path, slot.TemplateSupport)
				}
				unknown = unknown || slot.TemplateSupport.Status == "unknown"
			}
			if tc.args != nil {
				args["format"] = "raw"
				raw := callPlanDeck(t, mc, args)
				if got, want := spec.Slots[0].TemplateSupport, raw.Slides[0].TemplateSupport; !reflect.DeepEqual(got, want) {
					t.Errorf("DeckSpec cover support %+v differs from raw cover %+v", got, want)
				}
				if !unknown {
					t.Error("expected unknown support for the incomplete architecture slot")
				}
			}
		})
	}
}
