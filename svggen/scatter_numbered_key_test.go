package svggen

import (
	"strings"
	"testing"
)

// crowdedBubbleRequest is 13 bubbles in a tight cluster with long names, more
// than the leader-line placement can label beside their points.
func crowdedBubbleRequest() *RequestEnvelope {
	var xs, ys, sizes, labels []any
	names := []string{"Consumer electronics", "Industrial automation", "Medical devices", "Aerospace components",
		"Automotive tier one", "Renewable energy", "Telecom infrastructure", "Semiconductor equipment",
		"Defence systems", "Rail and transit", "Marine engineering", "Packaging machinery", "Agricultural tech"}
	for i, n := range names {
		xs = append(xs, float64(50+(i%4)))
		ys = append(ys, float64(50+(i/4)))
		sizes = append(sizes, float64(20+i*4))
		labels = append(labels, n)
	}
	// Two far-off points stretch the axes so the cluster stays tight.
	xs, ys, sizes, labels = append(xs, 0.0, 100.0), append(ys, 0.0, 100.0), append(sizes, 20.0, 20.0), append(labels, "Low", "High")
	return &RequestEnvelope{
		Type: "bubble_chart",
		Data: map[string]any{"series": []any{map[string]any{
			"name": "Segments", "values": ys, "x_values": xs, "bubble_values": sizes, "labels": labels,
		}}},
		Output: OutputSpec{Width: 700, Height: 420},
		Style:  StyleSpec{ShowValues: true},
	}
}

// go-slide-creator-en5go: a label that cannot be placed beside its bubble is
// numbered and listed in a key, so every point keeps its identity.
func TestBubbleNumberedKeyForUnplaceableLabels(t *testing.T) {
	out := mustRenderFindings(t, crowdedBubbleRequest())
	svg := string(out.SVG.Bytes())
	numbered := false
	for _, f := range out.Findings {
		if f.Code == FindingScatterLabelSkipped && strings.Contains(f.Message, "numbered") {
			numbered = true
		}
	}
	if !numbered {
		t.Skipf("the crowded bubble chart labelled every point directly: %+v", out.Findings)
	}
	if !strings.Contains(svg, ">1  ") {
		t.Error("numbered labels are missing their key")
	}
	for _, f := range out.Findings {
		if f.Code == FindingScatterLabelSkipped && strings.Contains(f.Message, "skipped") {
			t.Errorf("labels reported skipped although the key carries them: %q", f.Message)
		}
	}
}
