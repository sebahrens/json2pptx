package main

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
)

func TestScopedQuarterPlanJourney(t *testing.T) {
	const fixture = `{
		"meta":{"title":"Investment review","template":"atlas-multimaster","chart_output":"native"},
		"slides":[{"kind":"chart_insight","title":"Revenue grew to $48m in Q4",
		"chart":{"type":%q,"value_format":{"prefix":"$","suffix":"m"},
		"data":{"categories":["Q1","Q2","Q3",%q],"series":[
		{"name":%q,"values":[34,40,44,48]},{"name":%q,"values":%s}]}},
		"insights":["Quarterly revenue grew steadily."]}]}`
	for _, tc := range []struct {
		name, chart, lastCategory, actualName, seriesName, values string
		wantReview                                                bool
	}{
		{"haiku-finance", "bar", "Q4", "Actual", "Q4 Plan", "[0,0,0,42]", true},
		{"haiku-finance-2", "line", "Q4 Actual", "Revenue", "Q4 Plan", "[42,42,42,42]", true},
		{"gemini-finance", "bar", "Q4", "Actual Revenue", "Q4 Plan", "[0,0,0,42]", true},
		{"gemini-finance-2", "column", "Q4", "Actual Revenue", "Q4 Plan", "[0,0,0,42]", true},
		{"qualified units", "bar", "Q4", "Actual Revenue", "Q4 plan ($m)", "[0,0,0,42]", true},
		{"trailing quarter", "bar", "Q4", "Actual Revenue", "Plan Q4", "[0,0,0,42]", true},
		{"budget", "bar", "Q4", "Actual Revenue", "Q4 budget", "[0,0,0,42]", true},
		{"annual benchmark", "bar", "Q4", "Actual Revenue", "Annual plan", "[42,42,42,42]", false},
		{"measured zeros", "bar", "Q4", "Actual Revenue", "Measured revenue", "[0,0,0,42]", false},
		{"line gaps", "line", "Q4", "Actual Revenue", "Q4 Plan", "[null,null,null,42]", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var spec map[string]any
			raw := fmt.Sprintf(fixture, tc.chart, tc.lastCategory, tc.actualName, tc.seriesName, tc.values)
			if err := json.Unmarshal([]byte(raw), &spec); err != nil {
				t.Fatal(err)
			}
			mc := newTestMC(t)
			args := map[string]any{"spec": spec}
			result := deckSpecEnvelope(t, mustCall(t, mc.handleValidateDeckSpec, args))
			const code = "INPUT.CHART_SCOPED_PLAN_OBSERVATIONS"
			at := slices.IndexFunc(result.Findings, func(f diagnostics.Finding) bool { return f.Code == code })
			if (at >= 0) != tc.wantReview || (tc.chart != "column" && !result.OK) {
				t.Fatalf("expected review=%t, got %+v", tc.wantReview, result.Findings)
			}
			if at >= 0 {
				finding := result.Findings[at]
				const path = "/slides/0/chart/data/series/1/values"
				if finding.Path == nil || *finding.Path != path ||
					!strings.Contains(finding.Message, "Q1, Q2, Q3") ||
					!strings.Contains(finding.Message, "42") ||
					!strings.Contains(finding.Message, "visible insight") {
					t.Errorf("review failed to identify the conflicting observations and repair: %+v", finding)
				}
			}
			if tc.name != "gemini-finance" && tc.name != "measured zeros" {
				return
			}
			before := renderDeckSpec(t, mc, args)
			if reviewed := slices.ContainsFunc(before.Diagnostics, func(d semanticDiagnostic) bool {
				return strings.EqualFold(d.Code, diagnostics.CodeChartScopedPlanObservations) &&
					strings.Contains(d.Message, "visible insight")
			}); reviewed != tc.wantReview {
				t.Errorf("expected render review=%t, got %+v", tc.wantReview, before.Diagnostics)
			}
			beforeChart := readZipText(t, before.PptxPath, "ppt/charts/chart")
			if !strings.Contains(beforeChart, "<c:v>0</c:v>") || !strings.Contains(beforeChart, tc.seriesName) {
				t.Fatal("native render modified the authored observations")
			}
			if !tc.wantReview {
				return
			}

			// Apply the author-facing repair explicitly. Keep units and scope on
			// the slide and only measured actuals in the editable chart.
			slide := spec["slides"].([]any)[0].(map[string]any)
			data := slide["chart"].(map[string]any)["data"].(map[string]any)
			data["series"] = data["series"].([]any)[:1]
			const target = "Q4 revenue plan was $42m."
			slide["insights"] = []any{target}
			repaired := renderDeckSpec(t, mc, args)
			xml := string(readDeckSlide(t, repaired.PptxPath, 1))
			if !strings.Contains(xml, target) || !strings.Contains(xml, "<c:chart") {
				t.Fatal("repaired slide lacks the visible target or the editable chart")
			}
			chartXML := readZipText(t, repaired.PptxPath, "ppt/charts/chart")
			if strings.Count(chartXML, "<c:ser>") != 1 || !strings.Contains(chartXML, "<c:v>48</c:v>") {
				t.Fatal("repaired native chart does not contain only the actual series")
			}
			if rels := readZipText(t, repaired.PptxPath, "ppt/charts/_rels/"); !strings.Contains(rels, "../embeddings/") {
				t.Fatal("repaired native chart is missing its workbook relationship")
			}
			if book := readZipText(t, repaired.PptxPath, "ppt/embeddings/"); !strings.HasPrefix(book, "PK") {
				t.Fatal("repaired native chart lacks its embedded workbook")
			}
		})
	}
}
