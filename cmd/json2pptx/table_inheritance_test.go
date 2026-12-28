package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/testutil"
)

// Exercise the real CLI runner and MCP conversion, not just the shared table
// emitter: a missed resolver at either boundary produces bad tables.
func TestTemplateTableInheritanceAcrossGenerationSurfaces(t *testing.T) {
	path := testutil.TableStyleTemplate(t, true)
	table := `{"headers":["Phase","Deliverable","Days"],"rows":[["Week 1","Discovery","8"],["Week 1","Design","9"],["Week 2","Build","10"],["Week 2","Review","11"],["Week 3","Test","12"],["Week 3","Train","13"],["Week 4","Launch","14"],["Week 4","Support","15"]]}`
	grid := `{"columns":1,"rows":[{"cells":[{"table":` + table + `}]}]}`
	title := `{"placeholder_id":"title","type":"text","text_value":"Delivery schedule"}`
	cases := []struct{ name, slide, defaults string }{
		{"placeholder", `{"slide_type":"content","content":[` + title + `,{"placeholder_id":"body","type":"table","table_value":` + table + `}]}`, ``},
		{"grid", `{"slide_type":"content","content":[` + title + `],"shape_grid":` + grid + `}`, ``},
		{"nested", `{"slide_type":"content","content":[` + title + `],"shape_grid":{"columns":1,"rows":[{"cells":[{"grid":` + grid + `}]}]}}`, ``},
		{"deck defaults", `{"slide_type":"content","content":[` + title + `],"shape_grid":` + grid + `}`, `,"defaults":{"table_style":{"style_id":"@template-default","use_table_style":true}}`},
		{"explicit brand", `{"slide_type":"content","content":[` + title + `,{"placeholder_id":"body","type":"table","table_value":` + strings.TrimSuffix(table, `}`) + `,"style":{"style_id":"` + testutil.BrandTableStyleID + `","use_table_style":true}}}]}`, ``},
	}
	cases = append(cases, struct{ name, slide, defaults string }{"lowercase brand GUID", strings.ReplaceAll(cases[4].slide, testutil.BrandTableStyleID, strings.ToLower(testutil.BrandTableStyleID)), ""})

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			raw := fmt.Sprintf(`{"template":"brand-table","output_filename":"table.pptx","slides":[%s]%s}`, tc.slide, tc.defaults)
			var input PresentationInput
			if err := json.Unmarshal([]byte(raw), &input); err != nil {
				t.Fatal(err)
			}
			applyDefaults(&input)
			dir := t.TempDir()
			inputPath := filepath.Join(dir, "input.json")
			if err := os.WriteFile(inputPath, []byte(raw), 0600); err != nil {
				t.Fatal(err)
			}
			validation := validateJSONFile(inputPath, filepath.Dir(path), "", true, "strict")
			if !validation.Valid {
				t.Fatalf("validation rejects brand table: %v", validation.Errors)
			}
			result, cleanup, err := RunPresentation(context.Background(), &input, RenderOptions{OutputDir: dir, TemplatesDir: filepath.Dir(path), StrictFit: "strict", OutputValidation: "strict"})
			defer cleanup()
			if err != nil {
				t.Fatalf("runner: %v", err)
			}
			assertBrandTableOutput(t, result.OutputPath, 9, tc.name)
			var deck map[string]any
			if err := json.Unmarshal([]byte(raw), &deck); err != nil {
				t.Fatal(err)
			}
			mc := newTestMC(t)
			mc.templatesDir = filepath.Dir(path)
			answer, err := mc.handleGenerate(context.Background(), makeRequest(map[string]any{"presentation": deck, "strict_fit": "strict", "fit_report": true}))
			if err != nil {
				t.Fatal(err)
			}
			if answer.IsError {
				t.Fatalf("MCP: %s", textContent(answer))
			}
			var output JSONOutput
			if err := json.Unmarshal([]byte(textContent(answer)), &output); err != nil {
				t.Fatal(err)
			}
			assertBrandTableOutput(t, output.OutputPath, 9, tc.name)
		})
	}
}

func assertBrandTableOutput(t *testing.T, path string, wantRows int, surface string) {
	t.Helper()
	parts := map[string]string{
		"ppt/slides/slide1.xml": testutil.SlideXML(t, path, 1),
		"ppt/tableStyles.xml":   testutil.ReadZipEntryString(t, path, "ppt/tableStyles.xml"),
	}
	slide := parts["ppt/slides/slide1.xml"]
	start := strings.Index(slide, "<p:graphicFrame>")
	end := strings.Index(slide, "</p:graphicFrame>")
	if start < 0 || end < start {
		t.Fatal("no table")
	}
	frame := slide[start:end]
	if !strings.Contains(frame, `<a:tableStyleId>`+testutil.BrandTableStyleID+`</a:tableStyleId>`) {
		t.Fatal("template default was not used")
	}
	for _, masked := range []string{`<a:ln`, `<a:noFill`, `<a:solidFill`, `b="0"`, `b="1"`} {
		if strings.Contains(frame, masked) {
			t.Errorf("style masked by %s", masked)
		}
	}
	// A table in a body placeholder follows the source template's 20pt body
	// face (20pt cells; 18.33pt headers, written as whole 18pt); a grid cell keeps the compact 12/12.
	headerSz, cellSz := `sz="1200"`, `sz="1200"`
	if strings.Contains(surface, "placeholder") || strings.Contains(surface, "brand") {
		headerSz, cellSz = `sz="1800"`, `sz="2000"`
	}
	if !strings.Contains(frame, cellSz) || !strings.Contains(frame, headerSz) {
		t.Errorf("%s: table typography changed (want %s and %s)", surface, cellSz, headerSz)
	}
	// 18pt is also the legacy engine default, so it masks the style only
	// where no header is written at it.
	if headerSz != `sz="1800"` && strings.Contains(frame, `sz="1800"`) {
		t.Errorf("style masked by the legacy 18pt default")
	}
	if strings.Count(frame, "<a:tr ") != wantRows {
		t.Errorf("table lost rows: %d", strings.Count(frame, "<a:tr "))
	}
	if !strings.Contains(parts["ppt/tableStyles.xml"], `styleName="Brand Table 3"`) || !strings.Contains(parts["ppt/tableStyles.xml"], `<a:firstRow>`) {
		t.Error("brand definition lost")
	}
}

func TestGridTemplateDefaultWithoutDefinitionUsesFallback(t *testing.T) {
	path := testutil.TableStyleTemplate(t, false)
	var input PresentationInput
	raw := `{"template":"brand-table","output_filename":"fallback.pptx","slides":[{"slide_type":"content","content":[{"placeholder_id":"title","type":"text","text_value":"Schedule"}],"shape_grid":{"columns":1,"rows":[{"cells":[{"table":{"headers":["Phase","Days"],"rows":[["Discovery","8"],["Build","12"]]}}]}]}}]}`
	if err := json.Unmarshal([]byte(raw), &input); err != nil {
		t.Fatal(err)
	}
	result, cleanup, err := RunPresentation(context.Background(), &input, RenderOptions{TemplatesDir: filepath.Dir(path), OutputDir: t.TempDir(), StrictFit: "strict", OutputValidation: "strict"})
	defer cleanup()
	if err != nil {
		t.Fatal(err)
	}
	slide := slideXMLParts(t, result.OutputPath)["ppt/slides/slide1.xml"]
	if !strings.Contains(slide, `<a:tableStyleId>`+testutil.BrandTableStyleID+`</a:tableStyleId>`) || !strings.Contains(slide, `<a:lnB w="12700"`) || !strings.Contains(slide, `sz="1200"`) || !strings.Contains(slide, `sz="1200" b="1"`) {
		t.Fatal("undefined grid style did not get compact readable fallback")
	}
}

func TestValidateTableStyleIDAcceptsGUIDCaseVariants(t *testing.T) {
	for _, id := range []string{testutil.BrandTableStyleID, strings.ToLower(testutil.BrandTableStyleID)} {
		table := &TableInput{Style: &TableStyleInput{StyleID: id}}
		if finding := validateTableStyleID(table, "/slides/0/content/0/table_value", 0, map[string]string{testutil.BrandTableStyleID: "Brand Table 3"}, []string{testutil.BrandTableStyleID}); finding != nil {
			t.Errorf("valid GUID variant %s warned: %+v", id, finding)
		}
	}
}
