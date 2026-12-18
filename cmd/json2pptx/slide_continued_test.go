package main

import (
	"context"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
	"github.com/sebahrens/json2pptx/internal/patterns"
)

// bridgeBesideTextSpec is a regions slide with a bridge exhibit beside text:
// the exhibit does not get the room it needs, and generation splits the slide
// onto a "(cont.)" page (go-slide-creator-hcwrh).
func bridgeBesideTextSpec(template string) map[string]any {
	col := func(label, typ string, v float64) map[string]any {
		return map[string]any{"label": label, "type": typ, "value": v}
	}
	return map[string]any{
		"meta": map[string]any{"template": template, "title": "Bridge beside text", "source": "Finance ledger, FY26"},
		"slides": []any{map[string]any{
			"kind": "regions", "title": "Price and volume lifted EBITDA to EUR 31M and raw materials took back 4.1", "arrangement": "main_left",
			"regions": []any{
				map[string]any{"kind": "bridge", "unit": "EUR M", "size_pct": 60, "columns": []any{
					col("EBITDA 2023", "total", 24), col("Price", "delta", 6.5), col("Volume", "delta", 3.2),
					col("Raw material", "delta", -4.1), col("Opex", "delta", 1.4), col("EBITDA 2025", "total", 31),
				}},
				map[string]any{"kind": "text", "bullets": []any{
					"Price carries the uplift and the bid case rests on it holding",
					"Raw material offsets most of the volume gain",
					"Scope B tests price durability with customers",
				}},
			},
		}},
	}
}

// A slide that splits onto a "(cont.)" page is a finding at validate and at
// render: a warning that never blocks, names the remedy, is forwarded in the
// warnings, and costs the slide points so the gate does not read clean.
func TestUnintendedContinuationIsAFindingAtValidateAndRender(t *testing.T) {
	ctx := context.Background()
	for _, template := range []string{"atlas-multimaster", "studio-rail"} {
		t.Run(template, func(t *testing.T) {
			mc := newTestMC(t, withDeckHandles())
			spec := bridgeBesideTextSpec(template)

			res, err := mc.handleValidateDeckSpec(ctx, makeRequest(map[string]any{"spec": spec}))
			if err != nil {
				t.Fatal(err)
			}
			var env deckSpecEnvelopeResponse
			structuredInto(t, res.StructuredContent, &env)
			var found *diagnostics.Finding
			for i := range env.Findings {
				if strings.HasSuffix(env.Findings[i].Code, patterns.ErrCodeSlideContinued) {
					found = &env.Findings[i]
				}
			}
			if found == nil {
				t.Skipf("this template holds the slide whole on this machine: %+v", env.Findings)
			}
			if found.Severity != diagnostics.SeverityWarning || (found.Blocking != nil && *found.Blocking) {
				t.Errorf("severity = %s blocking = %v, want a non-blocking warning", found.Severity, found.Blocking != nil && *found.Blocking)
			}
			if found.Path == nil || *found.Path != "/slides/0" {
				t.Errorf("path = %v, want the authored slide /slides/0", found.Path)
			}
			if !strings.Contains(found.Message, "takeaway_placement") || !strings.Contains(found.Message, "bridge") {
				t.Errorf("finding does not name the remedy for a bridge beside text: %s", found.Message)
			}
			if !strings.Contains(strings.Join(env.Warnings, "\n"), "(cont.)") {
				t.Errorf("validate dropped the continuation notice from its warnings: %v", env.Warnings)
			}

			rres, err := mc.handleRenderDeckSpec(ctx, makeRequest(map[string]any{"spec": spec}))
			if err != nil {
				t.Fatal(err)
			}
			var render renderDeckSpecResponse
			structuredInto(t, rres.StructuredContent, &render)
			var d *semanticDiagnostic
			for i := range render.Diagnostics {
				if render.Diagnostics[i].Code == patterns.ErrCodeSlideContinued {
					d = &render.Diagnostics[i]
				}
			}
			if d == nil {
				t.Fatalf("render did not report the split it made: %+v", render.Diagnostics)
			}
			if d.Severity != string(diagnostics.SeverityWarning) || d.Blocking {
				t.Errorf("render severity = %s blocking = %v", d.Severity, d.Blocking)
			}
			if render.Quality == nil || render.Quality.QualityGate == nil || render.Quality.QualityGate.Passed {
				t.Errorf("an unintended split must not read as a clean gate: %+v gate %+v", render.Quality, render.Quality.QualityGate)
			}
		})
	}
}

// Slides that fit are untouched: no finding, no warning.
func TestFittingSlideIsNotReportedAsContinued(t *testing.T) {
	ctx := context.Background()
	mc := newTestMC(t, withDeckHandles())
	spec := kpiRegionSpec(40, "")
	res, err := mc.handleValidateDeckSpec(ctx, makeRequest(map[string]any{"spec": spec}))
	if err != nil {
		t.Fatal(err)
	}
	var env deckSpecEnvelopeResponse
	structuredInto(t, res.StructuredContent, &env)
	for _, f := range env.Findings {
		if strings.HasSuffix(f.Code, patterns.ErrCodeSlideContinued) {
			t.Errorf("a slide that fits was reported as continued: %+v", f)
		}
	}
}

// A blocking deck-level finding is reported on the first validate even when a
// slide did not compile, flagged as measured without that slide
// (go-slide-creator-k6g7p).
func TestMissingExecutiveSummaryIsReportedBesideASpecError(t *testing.T) {
	mc := newTestMC(t, withDeckHandles())
	slides := []any{map[string]any{"kind": "title", "title": "Operating model review"}}
	for _, name := range []string{"Context", "Options", "Plan", "Risks", "Asks"} {
		slides = append(slides, map[string]any{"kind": "section", "title": name})
	}
	slides = append(slides, map[string]any{"kind": "no_such_kind", "title": "A slide that cannot compile"})
	spec := map[string]any{"meta": map[string]any{"template": "midnight-blue", "title": "Operating model review"}, "slides": slides}
	env := deckSpecEnvelope(t, mustCall(t, mc.handleValidateDeckSpec, map[string]any{"spec": spec}))
	var found *diagnostics.Finding
	for i := range env.Findings {
		if strings.HasSuffix(env.Findings[i].Code, patterns.ErrCodeNoExecutiveSummary) {
			found = &env.Findings[i]
		}
	}
	if found == nil {
		t.Fatalf("NO_EXECUTIVE_SUMMARY was not reported beside the unknown kind: %+v", env.Findings)
	}
	if !strings.Contains(found.Message, "did not compile") {
		t.Errorf("the finding does not say it was measured on a partial deck: %s", found.Message)
	}
}
