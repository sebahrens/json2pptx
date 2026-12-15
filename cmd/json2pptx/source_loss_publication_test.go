package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/testutil"
)

func TestHandleGenerateRuntimeSourceLossRetainsStructuredRepair(t *testing.T) {
	t.Parallel()
	bullets := make([]any, 10)
	for i := range bullets {
		bullets[i] = fmt.Sprintf("P%02d %s", i, strings.Repeat("Required ownership and reporting evidence. ", 24))
	}
	readabilityBullets := make([]any, 9)
	for i := range readabilityBullets {
		readabilityBullets[i] = fmt.Sprintf("R%02d %s", i, strings.Repeat("Required ownership and reporting evidence. ", 10))
	}
	for _, kind := range []string{"table", "bullets", "readability"} {
		for _, mode := range []string{"", "warn", "off"} {
			t.Run(fmt.Sprintf("%s/mode=%q", kind, mode), func(t *testing.T) {
				dir := t.TempDir()
				output := filepath.Join(dir, "deck.pptx")
				if err := os.WriteFile(output, []byte("existing-deck"), 0600); err != nil {
					t.Fatal(err)
				}
				mc := newTestMC(t, withTemplatesDir(testutil.TemplatesDir()), withOutputDir(dir))
				rows := make([]any, 80)
				for i := range rows {
					rows[i] = []any{fmt.Sprintf("REQUIRED-R%02d", i), "Owner", "Status"}
				}
				item := map[string]any{"placeholder_id": "body", "type": "table", "table_value": map[string]any{"headers": []any{"Evidence", "Owner", "Status"}, "rows": rows}}
				code := patterns.ErrCodeTableRowsTruncated
				if kind == "bullets" {
					item = map[string]any{"placeholder_id": "body", "type": "bullets", "value": bullets}
					code = patterns.ErrCodeTextTrimmed
				}
				tpl, layout := "midnight-blue", "slideLayout2"
				if kind == "readability" {
					item = map[string]any{"placeholder_id": "body", "type": "bullets", "value": readabilityBullets}
					code = patterns.ErrCodeReadabilityTrimmed
					// A paragraph is trimmed for readability only when the body
					// shrinks under 62.5% yet stays above the readable floor: a
					// window midnight-blue's 20pt body steps over (it refuses as
					// TEXT_BELOW_READABLE_MIN instead), and atlas-multimaster's
					// 18pt body falls inside.
					tpl, layout = "atlas-multimaster", "content"
				}
				params := map[string]any{"output_filename": "deck.pptx", "presentation": map[string]any{"template": tpl, "slides": []any{map[string]any{"layout_id": layout, "content": []any{item}}}}}
				if mode != "" {
					params["strict_fit"] = mode
				}
				result, err := mc.handleGenerate(context.Background(), makeRequest(params))
				if err != nil {
					t.Fatal(err)
				}
				if kind == "table" {
					// Since go-slide-creator-vbs4p (62169d1cb) a table the frame cannot
					// hold continues on "(cont.)" slides and loses no row (only strict
					// fit refuses it; TestMCPGenerateStrictFit covers that).
					if result.IsError {
						t.Fatalf("a long table must continue, not refuse: %s", firstText(result))
					}
					slideXML := readZipText(t, output, "ppt/slides/slide")
					for i := range rows {
						if !strings.Contains(slideXML, fmt.Sprintf("REQUIRED-R%02d", i)) {
							t.Fatalf("row %d was lost from the continued table", i)
						}
					}
					return
				}
				requireStructuredError(t, result, code)
				envelope := structuredErrorEnvelope(t, result)
				if len(envelope.Diagnostics) != 1 || envelope.Diagnostics[0].Path != "/slides/0/content/0" || envelope.Diagnostics[0].Fix == nil {
					t.Fatalf("source-loss repair/path missing: %+v", envelope.Diagnostics)
				}
				if envelope.Diagnostics[0].Fix.Kind != string(diagnostics.ActionSplitSlide) || envelope.Diagnostics[0].Fix.Params["kind"] != "split_bullets" || envelope.Diagnostics[0].Fix.Params["max_items"] != float64(1) {
					t.Fatalf("MCP lost source-preserving paragraph repair: %+v", envelope.Diagnostics[0].Fix)
				}
				data, err := os.ReadFile(output)
				if err != nil || string(data) != "existing-deck" {
					t.Fatalf("refusal replaced destination: %q %v", data, err)
				}
				files, err := os.ReadDir(dir)
				if err != nil || len(files) != 1 {
					t.Fatalf("refusal leaked artifacts: %v %v", files, err)
				}
			})
		}
	}
}
