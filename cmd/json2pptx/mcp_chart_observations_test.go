package main

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
)

func TestChartAltTextAcrossRevisions(t *testing.T) {
	const original = `
{"meta":{"title":"Pilot expansion","template":"studio-rail"},"slides":[{"kind":"title","title":"Pilot expansion","subtitle":"Board decision deck"},{"kind":"kpi_snapshot","title":"The pilot cut cycle time by three days","kpis":[{"label":"Before","value":"10 days"},{"label":"During","value":"7 days"},{"label":"Reduction","value":"30%"}],"source":"Operations pilot log"},{"kind":"chart_insight","title":"Weekly completed cases increased through the pilot","chart":{"type":"bar","data":{"labels":["W1","W2","W3","W4"],"series":[{"name":"Completed cases","values":[42,48,51,63]}]}},"insight":"Weekly throughput rose from 42 to 63 completed cases.","source":"Operations pilot log"},{"kind":"closing","title":"Jordan Lee will lead the two-site expansion","bullets":["Decision: approve expansion to two sites.","Action: run next pilot — Jordan Lee, 15 March."]}]}
`
	for _, key := range []string{"labels", "categories"} {
		t.Run(key, func(t *testing.T) {
			mc := newTestMC(t, withDeckHandles())
			var spec map[string]any
			if err := json.Unmarshal([]byte(strings.Replace(original, `"labels"`, `"`+key+`"`, 1)), &spec); err != nil {
				t.Fatal(err)
			}
			validated := deckSpecEnvelope(t, mustCall(t, mc.handleValidateDeckSpec, map[string]any{"spec": spec}))
			first := renderDeckSpec(t, mc, map[string]any{"deck_id": validated.DeckID})
			wantFacts := "4 categories, 1 series (Completed cases), values from 42 to 63."
			checkFacts := func(r renderDeckSpecResponse) {
				t.Helper()
				if xml := string(readDeckSlide(t, r.PptxPath, 3)); !strings.Contains(xml, wantFacts) {
					t.Errorf("slide 3 missing alt text %q", wantFacts)
				}
			}
			checkFacts(first)
			again := renderDeckSpec(t, mc, map[string]any{"deck_id": first.DeckID})
			checkFacts(again)
			if len(again.ChangedSlides) != 0 {
				t.Errorf("repeated render changed slides %v", again.ChangedSlides)
			}

			patched := renderDeckSpec(t, mc, map[string]any{"deck_id": first.DeckID, "patch": []any{
				map[string]any{"op": "replace", "path": "/slides/3/title", "value": "Morgan Chen will lead the two-site expansion"},
				map[string]any{"op": "replace", "path": "/slides/3/bullets/1", "value": "Action: run next pilot — Morgan Chen, 22 March."},
			}})
			checkFacts(patched)
			if !equalInts(patched.ChangedSlides, []int{3}) {
				t.Errorf("closing edit changed slides %v, want [3]", patched.ChangedSlides)
			}

			const authored = "Completed cases increased by 21 during the pilot."
			altEdit := renderDeckSpec(t, mc, map[string]any{"deck_id": first.DeckID, "patch": []any{
				map[string]any{"op": "add", "path": "/slides/2/chart/alt", "value": authored},
			}})
			if !equalInts(altEdit.ChangedSlides, []int{2}) || !strings.Contains(string(readDeckSlide(t, altEdit.PptxPath, 3)), authored) {
				t.Errorf("alt-text edit changed slides %v, want authored description on slide 3", altEdit.ChangedSlides)
			}
		})
	}
}

func TestChartNullAndZeroObservations(t *testing.T) {
	for _, chart := range []string{"bar", "line"} {
		for _, output := range []string{"picture", "native"} {
			t.Run(chart+"/"+output, func(t *testing.T) {
				mc := newTestMC(t)
				fixture := func(value any) map[string]any {
					meta := map[string]any{"title": "Annual volume", "template": "atlas-multimaster"}
					if output == "native" {
						meta["chart_output"] = output
					}
					return map[string]any{"spec": map[string]any{"meta": meta, "slides": []any{
						map[string]any{"kind": "chart_insight", "title": "Volume reached 48 in Q4", "chart": map[string]any{
							"type": chart, "data": map[string]any{
								"categories": []string{"Q1", "Q2", "Q3", "Q4"}, "data_labels": true,
								"series": []any{
									map[string]any{"name": "Actual", "values": []int{34, 40, 44, 48}},
									map[string]any{"name": "Q4 plan", "values": []any{value, value, value, 42}},
								},
							},
						}},
					}}}
				}
				zeroArgs := fixture(0)
				zeroCheck := deckSpecEnvelope(t, mustCall(t, mc.handleValidateDeckSpec, zeroArgs))
				if !zeroCheck.OK {
					t.Fatalf("zero fixture failed validation: %+v", zeroCheck)
				}
				zero := renderDeckSpec(t, mc, zeroArgs)
				if output == "native" {
					xml := readZipText(t, zero.PptxPath, "ppt/charts/chart")
					if !strings.Contains(xml, `<c:pt idx="0"><c:v>0</c:v></c:pt>`) {
						t.Error("native chart cache lost the explicit zero")
					}
				}
				nullArgs := fixture(nil)
				nullCheck := deckSpecEnvelope(t, mustCall(t, mc.handleValidateDeckSpec, nullArgs))
				if chart == "bar" {
					const path = "/slides/0/chart/data/series/1/values/0"
					if nullCheck.OK || !slices.ContainsFunc(nullCheck.Findings, func(f diagnostics.Finding) bool {
						return f.Path != nil && *f.Path == path && f.Code == "INPUT.CHART_VALUE_NOT_NUMERIC" &&
							strings.Contains(f.Message, "missing periods with zeros") && strings.Contains(f.Message, "visible slide insight")
					}) {
						t.Errorf("missing bar observation should identify %s, got %+v", path, nullCheck.Findings)
					}
					res, err := mc.handleRenderDeckSpec(context.Background(), makeRequest(nullArgs))
					if err != nil {
						t.Fatal(err)
					}
					var rejected renderDeckSpecResponse
					structuredInto(t, res.StructuredContent, &rejected)
					if rejected.Success || rejected.PptxPath != "" {
						t.Errorf("bar with a missing observation rendered: %+v", rejected)
					}
					return
				}
				if !nullCheck.OK {
					t.Fatalf("line gap failed validation: %+v", nullCheck)
				}
				gap := renderDeckSpec(t, mc, nullArgs)
				if output == "native" {
					const path = "data.series[1].values[0]"
					if !strings.Contains(strings.ToLower(fmt.Sprint(gap.Diagnostics)), "chart_native_fallback") ||
						!strings.Contains(fmt.Sprint(gap.Diagnostics), path) ||
						!strings.Contains(fmt.Sprint(gap.Diagnostics), "missing periods with zeros") ||
						!strings.Contains(fmt.Sprint(gap.Diagnostics), "visible slide insight") {
						t.Errorf("native line gap fallback should identify %s, got %+v", path, gap.Diagnostics)
					}
				}
				if xml := string(readDeckSlide(t, gap.PptxPath, 1)); !strings.Contains(xml, "values from 34 to 48") || !strings.Contains(xml, "<p:pic>") {
					t.Error("line with missing observations should render as a picture with no zero in its measured range")
				}
			})
		}
	}
}
