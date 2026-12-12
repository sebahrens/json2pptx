package main

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const chartOutputDeck = `{
  "template": "midnight-blue",
  "slides": [
    {"slide_type": "chart", "content": [
      {"placeholder_id": "title", "type": "text", "text_value": "Revenue grows every quarter"},
      {"placeholder_id": "body", "type": "chart", "chart_value": {"type": "bar", "title": "Revenue ($M)",
        "data": {"Q1": 12.0, "Q2": 14.5, "Q3": 15.2}}}]}
  ]
}`

func chartPartNames(t *testing.T, pptxPath string) []string {
	t.Helper()
	zr, err := zip.OpenReader(pptxPath)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	var names []string
	for _, f := range zr.File {
		if strings.HasPrefix(f.Name, "ppt/charts/") || strings.HasPrefix(f.Name, "ppt/embeddings/") {
			names = append(names, f.Name)
		}
	}
	return names
}

// TestChartOutputNative_EndToEnd generates a deck through the JSON path with
// the deck field and with the CLI override, and checks the default stays a
// picture (go-slide-creator-x6csu).
func TestChartOutputNative_EndToEnd(t *testing.T) {
	cases := []struct {
		name       string
		deckField  string // chart_output in the JSON
		override   string // --chart-output
		wantNative bool
	}{
		{"default is a picture", "", "", false},
		{"explicit picture", "picture", "", false},
		{"json field native", "native", "", true},
		{"cli override native", "", "native", true},
		{"cli override wins", "native", "picture", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			body := chartOutputDeck
			if tc.deckField != "" {
				body = strings.Replace(body, `"template": "midnight-blue",`, `"template": "midnight-blue", "chart_output": "`+tc.deckField+`",`, 1)
			}
			input := filepath.Join(dir, "deck.json")
			if err := os.WriteFile(input, []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
			out := filepath.Join(dir, "out.pptx")
			if _, err := runJSONModeDeck(jsonModeRun{
				JSONPath: input, JSONOutputPath: filepath.Join(dir, "result.json"), TemplatesDir: "../../templates", OutputDir: out,
				StrictFit: "off", OutputValidation: "strict", Options: generationOptions{ChartOutput: tc.override},
			}); err != nil {
				t.Fatalf("generate: %v", err)
			}
			names := chartPartNames(t, out)
			if tc.wantNative && len(names) != 3 {
				t.Errorf("expected chart, chart rels and workbook parts, got %v", names)
			}
			if !tc.wantNative && len(names) != 0 {
				t.Errorf("picture output carries %v", names)
			}
		})
	}
}

func TestChartOutputEnum(t *testing.T) {
	if errs := checkDeckEnumValues(&PresentationInput{ChartOutput: "native"}); len(errs) != 0 {
		t.Errorf("native rejected: %v", errs)
	}
	if errs := checkDeckEnumValues(&PresentationInput{ChartOutput: "interactive"}); len(errs) != 1 {
		t.Errorf("expected one enum error for chart_output interactive, got %v", errs)
	}
}
