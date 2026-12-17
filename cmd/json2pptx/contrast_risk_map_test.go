package main

import (
	"context"
	"encoding/json"
	"regexp"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/testutil"
	"github.com/sebahrens/json2pptx/svggen"
)

func TestAtlasRiskMapUsesReadableImplicitText(t *testing.T) {
	const template = "atlas-multimaster"
	const label = "Likelihood vs impact risk map"
	for _, tc := range []struct {
		name string
		text string
	}{
		{"sized", `{"content":"Likelihood vs impact risk map","size":20}`},
		{"default size", `{"content":"Likelihood vs impact risk map"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const explicit = "Explicit white"
			grid := ShapeGridInput{
				Columns: json.RawMessage("2"),
				Rows: []GridRowInput{
					{Cells: []*GridCellInput{
						{Shape: &ShapeSpecInput{Geometry: "rect", Fill: json.RawMessage(`"dk2"`), Text: json.RawMessage(tc.text)}},
						{Shape: &ShapeSpecInput{Geometry: "rect", Fill: json.RawMessage(`"dk2"`), Text: json.RawMessage(`{"content":"Explicit white","color":"#FFFFFF"}`)}},
					}},
					{Cells: []*GridCellInput{
						{Shape: &ShapeSpecInput{Geometry: "rect", Fill: json.RawMessage(`"lt2"`), Text: json.RawMessage(`{"content":"Outage"}`)}},
						{Shape: &ShapeSpecInput{Geometry: "rect", Fill: json.RawMessage(`"lt2"`), Text: json.RawMessage(`{"content":"Migration"}`)}},
					}},
				},
			}
			title := "Outage, delay and migration sit in different risk positions"
			input := &PresentationInput{Template: template, OutputFilename: "risk-map.pptx", Slides: []SlideInput{{
				LayoutID: "blank-title", Content: []ContentInput{{PlaceholderID: "title", Type: "text", TextValue: &title}}, ShapeGrid: &grid,
			}}}
			applyDefaults(input)
			templatesDir := testutil.TemplatesDir()
			layouts, theme, width, height := fitReportGeometry(template, templatesDir)
			if layouts == nil || theme == nil {
				t.Fatal("cannot analyze the Atlas fixture")
			}
			resolveCanonicalLayoutIDs(input.Slides, layouts)
			predicted, err := contrastDecisionsFromFindings(contrastPredictions(collectFitFindings(input, layouts, width, height, theme)))
			if err != nil {
				t.Fatal(err)
			}
			result, cleanup, err := RunPresentation(context.Background(), input, RenderOptions{
				OutputDir: t.TempDir(), TemplatesDir: templatesDir, StrictFit: "off", OutputValidation: "strict",
			})
			if cleanup != nil {
				defer cleanup()
			}
			if err != nil {
				t.Fatal(err)
			}

			swaps := result.GenResult.ContrastSwaps
			var writtenInk, cellFill string
			for _, swap := range swaps {
				if swap.OriginalColor == "#000000" && swap.AuthoredPath() == "/slides/0/shape_grid/rows/0/cells/0/shape/text" {
					writtenInk, cellFill = swap.ReplacedColor, swap.BackgroundColor
				}
			}
			if writtenInk == "" {
				t.Fatalf("expected an implicit ink correction at the risk-map label: %+v", swaps)
			}
			decision := contrastDecision{Slide: 0, Original: "#000000", Replacement: writtenInk, Background: cellFill}
			if !predicted[decision] {
				t.Errorf("validate did not predict the rendered contrast decision %+v: %+v", decision, predicted)
			}
			if ratio := svggen.MustParseColor(writtenInk).ContrastWith(svggen.MustParseColor(cellFill)); ratio < svggen.WCAGAANormal {
				t.Errorf("risk-map label contrast = %.2f, want at least %.1f", ratio, svggen.WCAGAANormal)
			}
			slideXML := testutil.SlideXML(t, result.OutputPath, 1)
			runs := map[string]string{}
			for _, match := range regexp.MustCompile(`(?s)<a:r>(.*?)</a:r>`).FindAllStringSubmatch(slideXML, -1) {
				props, text, ok := strings.Cut(match[1], "<a:t>")
				if ok {
					runs[strings.TrimSuffix(text, "</a:t>")] = props
				}
			}
			for _, check := range []struct{ text, ink string }{{label, writtenInk}, {explicit, "#FFFFFF"}, {"Outage", ""}} {
				props, found := runs[check.text]
				if !found {
					t.Errorf("missing risk-map text %q", check.text)
					continue
				}
				if check.ink == "" {
					if strings.Contains(props, "<a:solidFill>") {
						t.Errorf("unexpected rewriting of the readable implicit ink for %q: %s", check.text, props)
					}
				} else if !strings.Contains(props, `<a:srgbClr val="`+strings.TrimPrefix(check.ink, "#")+`"/>`) {
					t.Errorf("risk-map run %q should have color %s: %s", check.text, check.ink, props)
				}
			}
		})
	}
}
