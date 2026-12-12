package main

import (
	"context"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
)

// go-slide-creator-xfquz: a headshot path that does not exist is a finding that
// names the path, not a silent fall back to initials.
func TestValidateDeckSpecReportsMissingHeadshot(t *testing.T) {
	spec := strings.Join([]string{
		"meta:", "  title: T", "  template: midnight-blue",
		"slides:",
		"  - kind: team",
		"    title: Three leaders carry the programme",
		"    members:",
		"      - {name: Ann Lee, role: CEO, photo: headshots/ann-lee.png}",
		"      - {name: Bob Ray, role: CTO}",
		"      - {name: Cy Do, role: CFO}",
	}, "\n")
	res, err := testValidateDeckSpec(context.Background(), makeRequest(map[string]any{"spec": spec}))
	if err != nil {
		t.Fatal(err)
	}
	var env diagnostics.FindingEnvelope
	structuredInto(t, res.StructuredContent, &env)
	for _, f := range env.Findings {
		if strings.Contains(f.Message, "headshots/ann-lee.png") {
			return
		}
	}
	t.Fatalf("no finding names the missing headshot; findings: %+v", env.Findings)
}
