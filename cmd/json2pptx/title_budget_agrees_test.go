package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/testutil"
)

// exactTitle is a title of exactly n characters built from short words.
func exactTitle(n int) string {
	const filler = "Margin grew while churn fell and the plan held across every region this year "
	text := strings.Repeat(filler, n/len(filler)+2)[:n]
	text = strings.TrimRight(text, " ")
	for len(text) < n {
		text += "x"
	}
	return text
}

// titleFindings validates a one-content-slide deck whose title is title and
// returns the blocking or title-related findings on that slide.
func titleFindings(t *testing.T, mc *mcpConfig, tmpl, kind, title string) []string {
	t.Helper()
	slide := map[string]any{"kind": kind, "title": title}
	switch kind {
	case "kpi_snapshot":
		slide["kpis"] = []any{map[string]any{"value": "118%", "label": "Net retention"}, map[string]any{"value": "$4.2M", "label": "New ARR"}}
	case "executive_summary":
		slide["points"] = []any{
			map[string]any{"lead": "Margin grew.", "support": "Gross margin rose two points."},
			map[string]any{"lead": "Churn fell.", "support": "Logo churn halved."},
		}
	}
	spec := map[string]any{
		"meta":   map[string]any{"title": "Budgets", "template": tmpl},
		"slides": []any{map[string]any{"kind": "title", "title": "Budgets"}, slide},
	}
	var out struct {
		Findings []struct {
			Code     string `json:"code"`
			Path     string `json:"path"`
			Message  string `json:"message"`
			Severity string `json:"severity"`
		} `json:"findings"`
	}
	structuredInto(t, mustCall(t, mc.handleValidateDeckSpec, map[string]any{"spec": titleSpecJSON(t, spec), "template": tmpl}).StructuredContent, &out)
	var got []string
	for _, f := range out.Findings {
		// The measurement covers physical fit. A rail can still need editorial
		// review, as exercised by TestRailHeadlineRoutesAndVerifiesRepair.
		if f.Code == "INPUT.TITLE_FRAGMENTED" && f.Severity == "info" {
			continue
		}
		if f.Code != "INPUT.TITLE_NOT_ACTION" && !strings.HasPrefix(f.Code, "GRID.") && strings.HasPrefix(f.Path, "/slides/1") && (strings.Contains(strings.ToLower(f.Code), "title") || strings.Contains(f.Path, "title")) {
			got = append(got, f.Code+" "+f.Path+": "+f.Message)
		}
	}
	return got
}

// TestTitleBudgetShownEqualsWhatValidationEnforces (go-slide-creator-41zq1):
// the title budget list_slide_kinds shows for a template is the one validation
// enforces for the layout the slide compiles onto. A title of exactly the shown
// per-line budget validates clean; one clearly past the shown total is
// reported. Runs on every shipped template, p-style when present and up to
// three local designer templates.
func TestTitleBudgetShownEqualsWhatValidationEnforces(t *testing.T) {
	dir := t.TempDir()
	names := budgetTemplates(t)
	link := func(src, name string) {
		src, _ = filepath.Abs(src)
		if err := os.Symlink(src, filepath.Join(dir, name+".pptx")); err != nil {
			t.Fatal(err)
		}
	}
	for _, n := range embeddedTemplateNames() {
		link(filepath.Join("..", "..", "templates", n+".pptx"), n)
	}
	if testutil.LocalTemplateAvailable("p-style") {
		link(filepath.Join("..", "..", "templates", "p-style.pptx"), "p-style")
	}
	e2eDir := filepath.Join("..", "..", ".claude", "e2e-templates")
	if d := os.Getenv("J2P_E2E_TEMPLATES"); d != "" {
		e2eDir = d
	}
	for _, n := range []string{"kent-126", "iowa-32", "sc-case009-56", "glasgow-39"} {
		if src, err := filepath.Abs(filepath.Join(e2eDir, n+".pptx")); err == nil {
			if _, err := os.Stat(src); err == nil {
				link(src, n)
				names = append(names, n)
			}
		}
	}
	if testing.Short() {
		names = []string{"midnight-blue", "studio-rail"}
	}
	mc := newTestMC(t, withDeckHandles(), withTemplatesDir(dir))
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			res, err := mc.handleListSlideKinds(context.Background(), makeRequest(map[string]any{"template": name, "fields": []any{"budgets"}}))
			if err != nil || res.IsError {
				t.Fatalf("list_slide_kinds: %v %+v", err, res)
			}
			var budgets slideKindBudgetsResponse
			structuredInto(t, res.StructuredContent, &budgets)
			tightestOnset := 0
			for _, kind := range []string{"kpi_snapshot", "executive_summary"} {
				b := budgets.budget(t, kind, "title")
				if got := titleFindings(t, mc, name, kind, exactTitle(b.MaxCharsPerLine)); len(got) > 0 {
					t.Errorf("%s title of exactly the shown per-line budget %d drew %v", kind, b.MaxCharsPerLine, got)
				}
				if got := titleFindings(t, mc, name, kind, exactTitle(b.MaxChars)); len(got) > 0 {
					t.Errorf("%s title of exactly the shown total budget %d drew %v", kind, b.MaxChars, got)
				}
				onset := 0
				for n := b.MaxChars; n <= b.MaxChars*3; n++ {
					if len(titleFindings(t, mc, name, kind, exactTitle(n))) > 0 {
						onset = n
						break
					}
				}
				if onset == 0 {
					t.Errorf("%s title of %d characters (budget %d) was not reported", kind, b.MaxChars*3, b.MaxChars)
				}
				if tightestOnset == 0 || (onset > 0 && onset < tightestOnset) {
					tightestOnset = onset
				}
				t.Logf("%s %s: shown max_chars=%d, validation first reports at %d", name, kind, b.MaxChars, onset)
			}
			// One number: the budget shown is not a fraction of what validation
			// enforces (kent-126 showed 34 while validation held 40).
			if shown := budgets.budget(t, "kpi_snapshot", "title").MaxChars; tightestOnset > shown*13/10+4 {
				t.Errorf("shown title budget %d, but validation first reports at %d", shown, tightestOnset)
			}
		})
	}
}

func titleSpecJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// TestTitleBudgetHoldsForFigureLedHeadlines (go-slide-creator-taek1): a title
// of exactly the shown total budget validates clean when it quotes figures,
// which are wider per character than the words the budget was first measured
// on, and the line width agrees with the total over its lines.
func TestTitleBudgetHoldsForFigureLedHeadlines(t *testing.T) {
	const filler = "Revenue grew 12% to $50M in FY26 as EMEA demand doubled, margin held at 31% and churn fell to 2% a month by June this year "
	dir := t.TempDir()
	for _, n := range []string{"midnight-blue", "studio-rail", "atlas-multimaster", "harbor-artwork", "warm-coral"} {
		src, _ := filepath.Abs(filepath.Join("..", "..", "templates", n+".pptx"))
		if err := os.Symlink(src, filepath.Join(dir, n+".pptx")); err != nil {
			t.Fatal(err)
		}
	}
	mc := newTestMC(t, withDeckHandles(), withTemplatesDir(dir))
	for _, name := range []string{"midnight-blue", "studio-rail", "atlas-multimaster", "harbor-artwork", "warm-coral"} {
		t.Run(name, func(t *testing.T) {
			res, err := mc.handleListSlideKinds(context.Background(), makeRequest(map[string]any{"template": name, "fields": []any{"budgets"}}))
			if err != nil || res.IsError {
				t.Fatalf("list_slide_kinds: %v %+v", err, res)
			}
			var budgets slideKindBudgetsResponse
			structuredInto(t, res.StructuredContent, &budgets)
			b := budgets.budget(t, "kpi_snapshot", "title")
			if b.MaxCharsPerLine*b.MaxLines < b.MaxChars-b.MaxLines || b.MaxCharsPerLine*b.MaxLines > b.MaxChars+b.MaxLines {
				t.Errorf("max_chars %d disagrees with max_chars_per_line %d x max_lines %d", b.MaxChars, b.MaxCharsPerLine, b.MaxLines)
			}
			title := strings.TrimRight(strings.Repeat(filler, b.MaxChars/len(filler)+2)[:b.MaxChars], " ,")
			if got := titleFindings(t, mc, name, "kpi_snapshot", title); len(got) > 0 {
				t.Errorf("a %d-character figure-led title (the shown budget %d) drew %v", len(title), b.MaxChars, got)
			}
		})
	}
}
