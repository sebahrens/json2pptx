package main

import (
	"html"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/testutil"
)

// The service ownership journey requires the divider question verbatim. Both
// placement choices must keep it visible in the PPTX, including when it wraps.
func TestServiceOwnershipDividerQuestionJourney(t *testing.T) {
	const question = "Who owns the case when the customer calls back after service has been restored and the original team has gone offline?"
	const template = "harbor-artwork"
	mc := newTestMC(t, withDeckHandles())

	discovery := listSlideKindBudgets(t, map[string]any{"kinds": []any{"section"}, "fields": []any{"brief"}, "template": template})
	if len(discovery.SlideKinds) != 1 || !strings.Contains(discovery.SlideKinds[0].Summary, "verbatim") || !strings.Contains(discovery.SlideKinds[0].Summary, "question") {
		t.Fatalf("section discovery must explain the lossless placement choices: %+v", discovery)
	}

	for _, tc := range []struct {
		name    string
		divider map[string]any
	}{
		{"wrapped title", map[string]any{"kind": "section", "title": question}},
		{"question field", map[string]any{"kind": "section", "title": "Service ownership", "question": question}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			spec := map[string]any{
				"meta": map[string]any{"title": "Service Ownership Handover", "template": template},
				"slides": []any{
					map[string]any{"kind": "title", "title": "Service Ownership"},
					tc.divider,
				},
			}
			verdict := deckSpecVerdicts(t, mc, map[string]any{"spec": spec, "template": template})
			assertFindingParity(t, template, verdict)
			if !verdict.Validate.OK || verdict.Render.PptxPath == "" {
				t.Fatalf("divider did not validate and render: %+v / %+v", verdict.Validate.Findings, verdict.Render)
			}
			slides := guideDeckSlideText(t, verdict.Render.PptxPath)
			if len(slides) != 2 {
				t.Fatalf("expected two slides, got %d", len(slides))
			}
			text := strings.Join(strings.Fields(html.UnescapeString(slides[1])), " ")
			if !strings.Contains(text, question) {
				t.Errorf("divider text = %q, want %q", text, question)
			}
			for _, finding := range verdict.Validate.Findings {
				if finding.Code != "INPUT.title_wraps" || finding.Path == nil || *finding.Path != "/slides/1/title" {
					continue
				}
				if (finding.Blocking != nil && *finding.Blocking) || finding.NextToolCall != nil || !strings.Contains(finding.Message, "verbatim") || !strings.Contains(finding.Message, "question field") {
					t.Errorf("expected lossless, non-blocking wrap advice: %+v", finding)
				}
				return
			}
			if tc.name == "wrapped title" {
				t.Errorf("expected Harbor wrap finding: %+v", verdict.Validate.Findings)
			}
		})
	}
}

// The Atlas service recovery deck supplied the verbatim question in both
// fields on its divider. The same question is also valid under a short title.
func TestAtlasDividerRendersVerbatimQuestionOnce(t *testing.T) {
	const question = "Who will take responsibility when a customer calls back after the original response team has finished its shift?"
	const template = "atlas-multimaster"
	mc := newTestMC(t, withDeckHandles())

	for _, tc := range []struct{ name, title string }{
		{"repeated question", question},
		{"distinct title", "Callback ownership"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			spec := map[string]any{
				"meta": map[string]any{"title": "Service Recovery Review", "template": template},
				"slides": []any{
					map[string]any{"kind": "title", "title": "Service Recovery Review"},
					map[string]any{"kind": "section", "title": tc.title, "question": question},
				},
			}
			verdict := deckSpecVerdicts(t, mc, map[string]any{"spec": spec, "template": template})
			assertFindingParity(t, template, verdict)
			if !verdict.Validate.OK || verdict.Render.PptxPath == "" {
				t.Fatalf("divider did not validate and render: %+v / %+v", verdict.Validate.Findings, verdict.Render)
			}
			slides := guideDeckSlideText(t, verdict.Render.PptxPath)
			if len(slides) != 2 {
				t.Fatalf("expected two slides, got %d", len(slides))
			}
			text := strings.Join(strings.Fields(html.UnescapeString(slides[1])), " ")
			if strings.Count(text, question) != 1 || !strings.Contains(text, tc.title) {
				t.Errorf("expected the full question once and the title on the divider, got %q", text)
			}
		})
	}
}

// Studio Rail narrows the insets of its divider title to give a word room
// at the readable floor. Validation should judge that same text width.
func TestStudioRailDividerTitleFitsWithNarrowerInsets(t *testing.T) {
	const template = "studio-rail"
	mc := newTestMC(t, withDeckHandles())
	spec := map[string]any{
		"meta": map[string]any{"title": "Service Recovery Review", "template": template},
		"slides": []any{
			map[string]any{"kind": "title", "title": "Service Recovery Review"},
			map[string]any{"kind": "section", "title": "Rollout"},
		},
	}
	verdict := deckSpecVerdicts(t, mc, map[string]any{"spec": spec, "template": template})
	assertFindingParity(t, template, verdict)
	if !verdict.Validate.OK || verdict.Render.PptxPath == "" {
		t.Fatalf("divider did not validate and render: %+v / %+v", verdict.Validate.Findings, verdict.Render)
	}
	for _, finding := range verdict.Validate.Findings {
		if strings.Contains(finding.Code, "TITLE_TRUNCATED") {
			t.Errorf("Rollout fits the divider's final text area: %+v", finding)
		}
	}
	slides := guideDeckSlideText(t, verdict.Render.PptxPath)
	if len(slides) != 2 || !strings.Contains(slides[1], "Rollout") {
		t.Fatalf("rendered deck is missing Rollout on the divider: %q", slides)
	}
	slideXML := testutil.SlideXML(t, verdict.Render.PptxPath, 2)
	if !strings.Contains(slideXML, `lIns="0" rIns="0"`) {
		t.Error("expected the rendered divider to give the title the full box width")
	}
}
