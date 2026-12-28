package main

import (
	"archive/zip"
	"io"
	"math"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// Generated decks carry whole-point font sizes only, in native text and in
// embedded chart SVGs: never 12.83pt or 28.58pt (go-slide-creator-s1w7q).
func TestGeneratedFontSizesAreWholePoints(t *testing.T) {
	templatesDir, err := filepath.Abs("../../templates")
	if err != nil {
		t.Fatal(err)
	}
	title := func(text string) map[string]any {
		return map[string]any{"placeholder_id": "title", "type": "text", "text_value": text}
	}
	row := []any{"North America enterprise", "1,204", "1,388", "+15%", "$4.2M", "On track", "Expand partner-led motion"}
	rows := []any{}
	for range 9 {
		rows = append(rows, row)
	}
	cell := func(text string) map[string]any {
		return map[string]any{"shape": map[string]any{"geometry": "rect", "fill": "lt2", "text": map[string]any{"content": text}}}
	}
	slides := map[string]map[string]any{
		"long title": {"slide_type": "content", "content": []any{
			title("Enterprise retention improved in every region, but onboarding delays still cost the company two renewal points a quarter"),
			map[string]any{"placeholder_id": "body", "type": "bullets", "bullets_value": []any{"Retention up", "Onboarding slow"}},
		}},
		"dense table": {"slide_type": "content", "content": []any{
			title("Regional performance"),
			map[string]any{"placeholder_id": "body", "type": "table", "table_value": map[string]any{
				"headers": []any{"Region", "FY25", "FY26", "Change", "Pipeline", "Status", "Next step"}, "rows": rows,
			}},
		}},
		"shape grid": {"slide_type": "blank", "content": []any{title("Three priorities")}, "shape_grid": map[string]any{
			"columns": 3, "rows": []any{map[string]any{"cells": []any{
				cell("Stabilise the platform before the peak season begins"),
				cell("Internationalisation"),
				cell("Grow partners"),
			}}},
		}},
		"chart": {"slide_type": "chart", "content": []any{
			title("Revenue by region"),
			map[string]any{"placeholder_id": "body", "type": "chart", "chart_value": map[string]any{
				"type": "bar_chart", "data": map[string]any{"North": 12, "South": 9, "East": 14, "West": 7},
			}},
		}},
	}
	sz := regexp.MustCompile(`<a:(?:rPr|defRPr|endParaRPr)\b[^>]*?\ssz="(\d+)"`)
	svgSize := regexp.MustCompile(`font-size[:=]"?\s*([\d.]+)`)
	for _, tpl := range []string{"studio-rail", "harbor-artwork"} {
		for name, slide := range slides {
			t.Run(tpl+"/"+name, func(t *testing.T) {
				z, err := zip.OpenReader(generateDeckForChromeTest(t, templatesDir, tpl, slide))
				if err != nil {
					t.Fatal(err)
				}
				defer func() { _ = z.Close() }()
				seen := 0
				for _, f := range z.File {
					isSlide := strings.HasPrefix(f.Name, "ppt/slides/slide") && strings.HasSuffix(f.Name, ".xml")
					if !isSlide && !strings.HasSuffix(f.Name, ".svg") {
						continue
					}
					rc, err := f.Open()
					if err != nil {
						t.Fatal(err)
					}
					data, err := io.ReadAll(rc)
					_ = rc.Close()
					if err != nil {
						t.Fatal(err)
					}
					if isSlide {
						for _, m := range sz.FindAllSubmatch(data, -1) {
							seen++
							if v, _ := strconv.Atoi(string(m[1])); v%100 != 0 {
								t.Errorf("%s: sz=%d is not a whole point", f.Name, v)
							}
						}
						continue
					}
					for _, m := range svgSize.FindAllSubmatch(data, -1) {
						seen++
						px, _ := strconv.ParseFloat(string(m[1]), 64)
						if pt := px * 0.75; math.Abs(pt-math.Round(pt)) > 0.001 {
							t.Errorf("%s: font-size %vpx is %.3fpt, not a whole point", f.Name, px, pt)
						}
					}
				}
				if seen == 0 {
					t.Error("no font sizes found; the guard checked nothing")
				}
			})
		}
	}
}
