package main

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/examine"
	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/testutil/bigtemplate"
)

// examine_template over a 66-layout, two-master template: a complete report,
// an index projection that stays small, and paging that covers every layout
// exactly once (go-slide-creator-34943, iefpx).
func TestBigTemplateExamineIndexAndPaging(t *testing.T) {
	fx := bigtemplate.MustBuild(t, bigtemplate.DefaultOptions())
	path := fx.WriteFile(t, "big.pptx")
	reader, err := template.OpenTemplate(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = reader.Close() }()
	report, err := examine.Examine(reader, examine.Options{TemplatePath: path})
	if err != nil {
		t.Fatal(err)
	}

	if got := len(report.Layouts); got != 66 {
		t.Fatalf("report has %d layouts, want 66", got)
	}
	if got := len(report.Masters); got != 2 {
		t.Errorf("report has %d masters, want 2", got)
	}
	ids := map[string]bool{}
	for _, l := range report.Layouts {
		if ids[l.ID] {
			t.Errorf("layout %s appears twice in the report", l.ID)
		}
		ids[l.ID] = true
	}
	for _, spec := range fx.Layouts {
		if !ids[spec.ID] {
			t.Errorf("report lacks %s (%s)", spec.ID, spec.Name)
		}
	}

	size := func(v any) int {
		raw, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return len(raw)
	}

	t.Run("index projection carries every layout in a small payload", func(t *testing.T) {
		index := projectExamineLayouts(report, layoutSelector{}, true, false, 0, 0)
		if len(index.LayoutIndex) != 66 || len(index.Layouts) != 0 {
			t.Fatalf("index rows = %d, layouts = %d", len(index.LayoutIndex), len(index.Layouts))
		}
		full := size(projectExamineLayouts(report, layoutSelector{}, false, false, 0, 0))
		got := size(index)
		t.Logf("examine_template over 66 layouts: full %d bytes, index %d bytes", full, got)
		if got > full/2 {
			t.Errorf("index payload is %d bytes against %d full: it should drop most of the weight", got, full)
		}
		if got > 40<<10 {
			t.Errorf("index payload is %d bytes for 66 layouts; budget 40 KiB", got)
		}
	})

	t.Run("pages cover every layout once and end without a cursor", func(t *testing.T) {
		seen := map[string]int{}
		offset, pages := 0, 0
		for {
			page := projectExamineLayouts(report, layoutSelector{}, true, true, offset, 20)
			pages++
			if page.LayoutPage == nil || page.LayoutPage.Total != 66 {
				t.Fatalf("page total = %+v", page.LayoutPage)
			}
			for _, row := range page.LayoutIndex {
				seen[row.ID]++
			}
			if page.LayoutPage.NextCursor == "" {
				break
			}
			offset += 20
			if pages > 10 {
				t.Fatal("paging does not terminate")
			}
		}
		if pages != 4 || len(seen) != 66 {
			t.Errorf("%d pages, %d distinct layouts; want 4 pages and 66 layouts", pages, len(seen))
		}
		for id, n := range seen {
			if n != 1 {
				t.Errorf("%s appears %d times across pages", id, n)
			}
		}
	})

	t.Run("selectors address duplicated display names and tags", func(t *testing.T) {
		sel := layoutSelector{contains: "stat hero"}
		got := projectExamineLayouts(report, sel, true, false, 0, 0)
		if len(got.LayoutIndex) != 2 {
			t.Errorf("name_contains 'stat hero' matched %d layouts, want the 2 (one per master)", len(got.LayoutIndex))
		}
		for _, row := range got.LayoutIndex {
			if !strings.EqualFold(strings.TrimSpace(row.OriginalName), "Stat Hero") {
				t.Errorf("unexpected row %+v", row)
			}
		}
	})
}
