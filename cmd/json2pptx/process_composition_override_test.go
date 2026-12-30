package main

import (
	"context"
	"strings"
	"testing"
)

// disputeTemplate is a shipped template whose process slide is too narrow for
// the numbered strip's five described points.
const disputeTemplate = "studio-rail"

// disputeProcessSlide is the consulting benchmark's process slide
// (go-slide-creator-vj549): five described control points whose default
// numbered strip renders below the readable floor on the template named by disputeTemplate.
func disputeProcessSlide(override map[string]any) map[string]any {
	slide := map[string]any{
		"kind":  "process",
		"title": "Five control points give each dispute one owner and an auditable path to closure",
		"steps": []any{
			map[string]any{"label": "Capture", "description": disputeDescriptions[0]},
			map[string]any{"label": "Assign", "description": disputeDescriptions[1]},
			map[string]any{"label": "Resolve", "description": disputeDescriptions[2]},
			map[string]any{"label": "Close", "description": disputeDescriptions[3]},
			map[string]any{"label": "Learn", "description": disputeDescriptions[4]},
		},
		"takeaway": "Automate routing and evidence capture; retain human approval for commercial exceptions.",
		"source":   "Illustrative Helios case; management assumptions, Oct 2026",
	}
	for k, v := range override {
		slide[k] = v
	}
	return slide
}

// The descriptions run to two lines even in the detail column: one-line
// descriptions sit beside their labels and the strip fits
// (go-slide-creator-yhzxt), and since the detail column starts a fixed gap
// after the labels it holds a longer line than it did (go-slide-creator-f064j).
var disputeDescriptions = []string{
	"Finance creates one case record, links the invoice, the contract and the delivery note, and assigns a reason code from the shared list before the case leaves intake.",
	"The market lead names a resolver within one working day and confirms the due date; cases without an owner escalate to the regional controller after 24 hours.",
	"The resolver agrees the action with the customer in writing; credits above EUR25k require a second approval from finance and a note on the case record.",
	"Finance verifies cash or credit against the ledger, closes the case and updates the recurring-cause rules and the reason-code list for the next cycle.",
	"The process owner reviews ageing, credits and recurring causes each month with the market leads, and agrees one preventive change per region with a named owner.",
}

func renderDisputeProcess(t *testing.T, mc *mcpConfig, override map[string]any) renderDeckSpecResponse {
	t.Helper()
	spec := map[string]any{
		"meta":   map[string]any{"template": disputeTemplate, "title": "Dispute control"},
		"slides": []any{disputeProcessSlide(override)},
	}
	res, err := mc.handleRenderDeckSpec(context.Background(), makeRequest(map[string]any{"spec": spec}))
	if err != nil {
		t.Fatal(err)
	}
	var render renderDeckSpecResponse
	structuredInto(t, res.StructuredContent, &render)
	return render
}

// The default strip fails on disputeTemplate; the advertised layout:content alternative
// then renders as native bullets with no pattern, keeps all five descriptions,
// and the explanation says exactly that. Before the fix the explanation said
// layout content while the render was still the refused strip.
func TestProcessContentOverrideRendersWhatItReports(t *testing.T) {
	if testing.Short() {
		t.Skip("renders a deck")
	}
	mc := newTestMC(t, withDeckHandles())

	refused := renderDisputeProcess(t, mc, nil)
	if refused.OK {
		t.Fatal("the default numbered strip was expected to be refused on " + disputeTemplate + "; the regression no longer exercises the alternative")
	}
	if !strings.Contains(refused.Error, "numbered-step-strip") {
		t.Errorf("refusal does not name the default strip: %s", refused.Error)
	}

	fixed := renderDisputeProcess(t, mc, map[string]any{"layout": "content"})
	if !fixed.OK {
		t.Fatalf("layout:content did not render: %s %+v", fixed.Error, fixed.Diagnostics)
	}
	if strings.Contains(fixed.Error, "numbered-step-strip") {
		t.Errorf("layout:content still compiled the strip: %s", fixed.Error)
	}
	if fixed.Explanation == nil || len(fixed.Explanation.Slides) != 1 {
		t.Fatalf("no explanation_summary: %+v", fixed.Explanation)
	}
	if got := fixed.Explanation.Slides[0]; got.Layout != "content" || got.Pattern != "" {
		t.Errorf("explanation = pattern %q layout %q, want no pattern on layout content", got.Pattern, got.Layout)
	}
	slides := readPPTXSlides(t, fixed.PptxPath)
	if len(slides) != 1 {
		t.Fatalf("rendered %d slides, want 1", len(slides))
	}
	for _, d := range disputeDescriptions {
		if !strings.Contains(slides[0], d) {
			t.Errorf("rendered slide lost the description %q", d)
		}
	}
}
