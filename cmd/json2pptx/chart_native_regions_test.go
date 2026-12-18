package main

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/patterns"
)

// regionsChartSpec is a regions slide whose chart region holds chart.
func regionsChartSpec(template string, chart map[string]any) map[string]any {
	return map[string]any{
		"meta": map[string]any{"template": template, "title": "Native charts in regions", "source": "Finance ledger, FY26", "chart_output": "native"},
		"slides": []any{map[string]any{
			"kind": "regions", "title": "Revenue grew every quarter and the run-rate follows", "arrangement": "main_left",
			"regions": []any{
				map[string]any{"kind": "chart", "size_pct": 62, "chart": chart},
				map[string]any{"kind": "text", "bullets": []any{"Q4 is up 75% on Q1", "Growth came from price and mix"}},
			},
		}},
	}
}

func chartPartCount(t *testing.T, path string) int {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, name := range readBigPackage(t, data).names {
		if strings.HasPrefix(name, "ppt/charts/chart") && strings.HasSuffix(name, ".xml") {
			n++
		}
	}
	return n
}

// meta.chart_output native reaches a chart in a regions slide: it is an
// editable chart part, as it is on a chart_insight slide (go-slide-creator-rcoe1).
func TestChartOutputNativeReachesChartRegions(t *testing.T) {
	bar := map[string]any{"type": "bar", "data": map[string]any{
		"categories": []any{"Q1", "Q2", "Q3", "Q4"},
		"series":     []any{map[string]any{"name": "Revenue", "values": []any{12, 14, 17, 21}}},
	}}
	for _, template := range []string{"atlas-multimaster", "midnight-blue"} {
		t.Run(template, func(t *testing.T) {
			mc := newTestMC(t, withDeckHandles())
			out := renderDeckSpec(t, mc, map[string]any{"spec": regionsChartSpec(template, bar)})
			if n := chartPartCount(t, out.PptxPath); n != 1 {
				t.Fatalf("chart parts = %d, want 1: a chart region stayed a picture under chart_output native (warnings %v)", n, out.Warnings)
			}
		})
	}
}

// A chart region native output cannot draw stays a picture and says why at
// validate and render, naming the region and the option, instead of staying
// silent until the review (go-slide-creator-rcoe1).
func TestChartRegionKeptAsPictureNamesTheReason(t *testing.T) {
	pie := map[string]any{"type": "pie", "data": map[string]any{
		"categories": []any{"A", "B", "C"}, "values": []any{50, 30, 20}, "highlight": "A",
	}}
	mc := newTestMC(t, withDeckHandles())
	spec := regionsChartSpec("atlas-multimaster", pie)
	res, err := mc.handleValidateDeckSpec(context.Background(), makeRequest(map[string]any{"spec": spec}))
	if err != nil {
		t.Fatal(err)
	}
	var env deckSpecEnvelopeResponse
	structuredInto(t, res.StructuredContent, &env)
	var message string
	for _, f := range env.Findings {
		if strings.HasSuffix(f.Code, strings.ToLower(patterns.ErrCodeChartNativeFallback)) || strings.HasSuffix(f.Code, patterns.ErrCodeChartNativeFallback) {
			message = f.Message
		}
	}
	if message == "" {
		t.Fatalf("validate said nothing about a chart region kept as a picture: %+v", env.Findings)
	}
	if !strings.Contains(message, "highlight") {
		t.Errorf("finding does not name the option that forced the picture: %s", message)
	}
}

// The delivery advice does not tell the author to set what is already set.
func TestDeliveryAdviceWhenNativeIsAlreadySet(t *testing.T) {
	storeRenderGateFor("rcoe1-native", nil, []int{2}, true)
	storeRenderGateFor("rcoe1-picture", nil, []int{2}, false)
	native := submitVisualReviewOutput{Status: visualReviewCompleteStatus}
	applyDeterministicGate(&native, "rcoe1-native")
	picture := submitVisualReviewOutput{Status: visualReviewCompleteStatus}
	applyDeterministicGate(&picture, "rcoe1-picture")
	if native.DeliveryAdvice == nil || picture.DeliveryAdvice == nil {
		t.Fatal("both decks have charts without Edit Data and must carry the advice")
	}
	if strings.Contains(native.DeliveryAdvice.Message, "use meta.chart_output:native") {
		t.Errorf("advice tells the author to set what is already set: %s", native.DeliveryAdvice.Message)
	}
	if !strings.Contains(native.DeliveryAdvice.Message, "already native") {
		t.Errorf("advice does not say the setting is on: %s", native.DeliveryAdvice.Message)
	}
	if !strings.Contains(picture.DeliveryAdvice.Message, "use meta.chart_output:native") {
		t.Errorf("a deck on pictures keeps the original advice: %s", picture.DeliveryAdvice.Message)
	}
}
