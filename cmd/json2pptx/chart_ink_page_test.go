package main

import (
	"archive/zip"
	"encoding/json"
	"io"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/types"
)

// A chart drawn on a slide takes its ink from the page of that slide's layout
// (go-slide-creator-dfy95). The grid chart path read the template-level colour
// map, so a layout on a second master that renames bg1 differently, but whose
// theme repeats the first master's colours, drew light ink on a light page.

// A layout whose master shares the template's colours and fonts but not its
// colour map renders with its own map.
func TestGridContextFollowsTheLayoutColourMapOfASharedPalette(t *testing.T) {
	colors := []types.ThemeColor{{Name: "dk1", RGB: "#000000"}, {Name: "lt1", RGB: "#FFFFFF"}, {Name: "dk2", RGB: "#111111"}, {Name: "lt2", RGB: "#EEEEEE"}}
	dark := map[string]string{"bg1": "dk1", "tx1": "lt1", "bg2": "dk2", "tx2": "lt2"}
	light := map[string]string{"bg1": "lt1", "tx1": "dk1", "bg2": "lt2", "tx2": "dk2"}
	layouts := []types.LayoutMetadata{
		{ID: "slideLayout1", Theme: types.ThemeInfo{Colors: colors, ColorMap: dark}},
		{ID: "slideLayout2", Theme: types.ThemeInfo{Colors: colors, ColorMap: light}},
	}
	base := &GridDiagramContext{ThemeColors: colors, ColorMap: dark}
	if got := base.forLayout(layouts, "slideLayout1", nil).ColorMap["bg1"]; got != "dk1" {
		t.Errorf("dark layout: bg1 = %q, want dk1", got)
	}
	if got := base.forLayout(layouts, "slideLayout2", nil).ColorMap["bg1"]; got != "lt1" {
		t.Errorf("light layout on a shared palette: bg1 = %q, want lt1 (the layout's own map)", got)
	}
}

var (
	chartInkSVGRE = regexp.MustCompile(`(?:fill|stroke):(#[0-9a-fA-F]{3,6})\b`)
	chartInkRelRE = regexp.MustCompile(`Target="\.\./([^"]+)"`)
)

// Chart text and axis ink never equals, or nears, the page it sits on, on every
// shipped template, for a chart region, a chart slide and an insight split.
func TestChartInkReadsAgainstThePageOnShippedTemplates(t *testing.T) {
	spec := chartInkProbeSpec(t)
	for _, name := range []string{"midnight-blue", "warm-coral", "studio-rail", "atlas-multimaster", "harbor-artwork"} {
		t.Run(name, func(t *testing.T) {
			out := filepath.Join(t.TempDir(), "r.pptx")
			stdout, stderr, code := cliRun(t, nil, "semantic", "render", spec, "--template", name,
				"--templates-dir", "../../templates", "--out", out, "--format", "json", "--output-validation", "warn")
			if code != 0 {
				t.Fatalf("render exited %d: %s%s", code, stdout, stderr)
			}
			checkChartInkAgainstPages(t, out)
		})
	}
}

func chartInkProbeSpec(t *testing.T) string {
	t.Helper()
	chart := map[string]any{"type": "bar", "data": map[string]any{
		"categories":  []any{"FY22", "FY23", "FY24", "FY25"},
		"series":      []any{map[string]any{"name": "Cost per line (EUR)", "values": []any{0.84, 0.89, 0.97, 1.06}}},
		"data_labels": true,
		"annotations": []any{map[string]any{"kind": "reference_line", "label": "Benchmark EUR 0.78", "value": 0.78}},
	}}
	deck := map[string]any{
		"meta": map[string]any{"title": "Warehouse automation programme", "source": "Operations memo"},
		"slides": []any{
			map[string]any{"kind": "regions", "title": "Cost per line has risen every year and now sits EUR 0.28 above benchmark", "arrangement": "main_left", "regions": []any{
				map[string]any{"kind": "chart", "size_pct": 65, "heading": "Cost per order line (EUR)", "chart": chart},
				map[string]any{"kind": "stat", "size_pct": 45, "value": "+26%", "label": "Cost per line, FY22 to FY25", "context": "EUR 0.84 to EUR 1.06", "unit": ""},
				map[string]any{"kind": "text", "size_pct": 55, "heading": "What the chart shows", "bullets": []any{"FY22 0.84, FY23 0.89, FY24 0.97, FY25 1.06.", "Order lines grew 41% while headcount grew 52%."}},
			}, "source": "Operations memo"},
			map[string]any{"kind": "chart_insight", "title": "Cost per line rose 26% in three years", "chart": chart, "source": "Operations memo"},
		},
	}
	b, err := json.Marshal(deck)
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(t.TempDir(), "deck.json")
	if err := os.WriteFile(p, b, 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func checkChartInkAgainstPages(t *testing.T, pptx string) {
	t.Helper()
	zr, err := zip.OpenReader(pptx)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	read := func(name string) []byte {
		for _, f := range zr.File {
			if f.Name == name {
				rc, err := f.Open()
				if err != nil {
					t.Fatal(err)
				}
				defer rc.Close()
				b, _ := io.ReadAll(rc)
				return b
			}
		}
		return nil
	}
	reader, err := template.OpenTemplate(pptx)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	theme := template.ParseTheme(reader)
	layouts, err := template.ParseLayouts(reader)
	if err != nil {
		t.Fatal(err)
	}
	checked := 0
	for i := 1; ; i++ {
		rels := read("ppt/slides/_rels/slide" + strconv.Itoa(i) + ".xml.rels")
		if rels == nil {
			break
		}
		layoutID, svgs := "", []string{}
		for _, m := range chartInkRelRE.FindAllStringSubmatch(string(rels), -1) {
			switch {
			case strings.HasPrefix(m[1], "slideLayouts/"):
				layoutID = strings.TrimSuffix(strings.TrimPrefix(m[1], "slideLayouts/"), ".xml")
			case strings.HasSuffix(m[1], ".svg"):
				svgs = append(svgs, "ppt/"+m[1])
			}
		}
		if layoutID == "" || len(svgs) == 0 {
			continue
		}
		own := theme.ForLayoutID(layouts, layoutID)
		layoutXML := read("ppt/slideLayouts/" + layoutID + ".xml")
		master, err := template.MasterPathForLayout(func(n string) ([]byte, error) { return read(n), nil }, layoutID)
		if err != nil {
			t.Fatal(err)
		}
		canvas := template.ResolveCanvas(layoutXML, read(master), 0, 0)
		if canvas.Kind != template.BackgroundSolid {
			continue
		}
		page := template.ResolveBackgroundRefHexWithMods(canvas.Ref, canvas.Mods, own.Colors)
		for _, svg := range svgs {
			for _, m := range chartInkSVGRE.FindAllStringSubmatch(string(read(svg)), -1) {
				checked++
				if r := hexContrast(m[1], page); r < 3 {
					t.Errorf("slide %d (%s): chart ink %s on page %s has contrast %.2f (<3)", i, layoutID, m[1], page, r)
				}
			}
		}
	}
	if checked == 0 {
		t.Skip("no chart ink on a solid page to check")
	}
}

func hexContrast(a, b string) float64 {
	la, lb := hexRelLum(a), hexRelLum(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

func hexRelLum(h string) float64 {
	h = strings.TrimPrefix(h, "#")
	if len(h) == 3 {
		h = string([]byte{h[0], h[0], h[1], h[1], h[2], h[2]})
	}
	if len(h) != 6 {
		return 0
	}
	ch := func(s string) float64 {
		v := 0.0
		for _, c := range s {
			v *= 16
			switch {
			case c >= '0' && c <= '9':
				v += float64(c - '0')
			case c >= 'a' && c <= 'f':
				v += float64(c-'a') + 10
			case c >= 'A' && c <= 'F':
				v += float64(c-'A') + 10
			}
		}
		v /= 255
		if v <= 0.03928 {
			return v / 12.92
		}
		return math.Pow((v+0.055)/1.055, 2.4)
	}
	return 0.2126*ch(h[0:2]) + 0.7152*ch(h[2:4]) + 0.0722*ch(h[4:6])
}
