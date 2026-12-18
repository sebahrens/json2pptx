package main

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/semantic"
)

// go-slide-creator-jbu6e (a): the template's own chrome is a note about the
// template, true of every slide, and a CLI validate reports it once for the
// deck (the MCP path also remembers it per deck_id).
func TestChromeContrastNoteIsOneFindingPerDeckOnTheCLI(t *testing.T) {
	var slides []string
	for i, title := range []string{"Where we are", "Where we go", "How we get there", "What we ask"} {
		slides = append(slides,
			`{"id":"t`+string(rune('a'+i))+`","kind":"title","title":"`+title+`","subtitle":"Proposal to the Group Executive Committee","presenter":"Finance transformation office"}`,
			`{"id":"s`+string(rune('a'+i))+`","kind":"section","title":"`+title+`"}`)
	}
	spec := `{"meta":{"title":"Operating model","template":"atlas-multimaster","navigator":false,"chrome":{"tracker":false,"section_crumb":false}},"slides":[` + strings.Join(slides, ",") + `]}`
	path := writeSpec(t, "deck.json", spec)
	out, _ := runSemanticArgs(t, "validate", "--spec", path)
	var env diagnostics.FindingEnvelope
	if err := json.Unmarshal([]byte(out), &env); err != nil {
		t.Fatalf("not an envelope: %v\n%s", err, out)
	}
	chrome := 0
	for _, f := range env.Findings {
		if strings.HasSuffix(f.Code, "contrast_autofixed") && strings.Contains(f.Message, " on chrome") {
			chrome++
		}
	}
	if chrome != 1 {
		t.Errorf("%d template-chrome contrast findings in one deck, want exactly one: %+v", chrome, env.Findings)
	}
}

// go-slide-creator-jbu6e (b): the comparison cell limit is what the pattern
// renders readably, not a smaller number. Every row count the pattern accepts
// (3 to 10) sets its text at 14pt or more on the templates and raises no
// GRID.pattern_overcrowded.
func TestComparisonCellLimitMatchesWhatRendersReadably(t *testing.T) {
	for _, name := range []string{"midnight-blue", "harbor-artwork", "atlas-multimaster"} {
		tctx, err := loadPreviewTemplate(filepath.Join("..", "..", "templates", name+".pptx"))
		if err != nil {
			t.Fatal(err)
		}
		for rows := 3; rows <= 10; rows++ {
			var rs []string
			for i := 0; i < rows; i++ {
				rs = append(rs, fmt.Sprintf(`{"left":"Local variant %d in each country","right":"One process %d everywhere"}`, i, i))
			}
			vals := `{"headers":["Today","Target"],"rows":[` + strings.Join(rs, ",") + `]}`
			in := geomSlides(t, `[{"layout_id":"content","pattern":{"name":"comparison-2col","values":`+vals+`}}]`)
			for _, f := range collectFitFindings(in, tctx.layouts, tctx.slideWidth, tctx.slideHeight, nil) {
				if f.Code == patterns.ErrCodePatternOvercrowded {
					t.Errorf("%s, %d rows: %s", name, rows, f.Message)
				}
			}
			m := measureSparseFill(t, name, sparseFillCase{name: "comparison", pattern: "comparison-2col", values: vals})
			if m.minPt < 14 {
				t.Errorf("%s, %d rows: the smallest text is %.1fpt, want at least 14pt", name, rows, m.minPt)
			}
		}
		_ = tctx.reader.Close()
	}
}

// go-slide-creator-jbu6e (d): a waiver on an advice code silences the finding.
// Every advisory the waiver list accepts leaves the findings once acknowledged
// (the waiver entry keeps the reason and counts it), a storyline waiver keeps
// its advisory, and a blocking finding is never waived through an advice code.
func TestAdvisoryWaiverSilencesTheFinding(t *testing.T) {
	for _, code := range semantic.WaivableAdvisoryCodes() {
		ir := &semantic.DeckIR{Waivers: []semantic.FindingWaiver{{Code: code, Reason: "the brief asks for it"}}}
		policy := newFindingPolicy(ir)
		have := code
		if sparseAliasCodes[code] {
			have = patterns.ErrCodeSlideUnderused // the one code a DeckSpec author sees
		}
		diags := []semanticDiagnostic{{Code: have, Severity: "warning"}, {Code: "BODY_TOO_LONG", Severity: "warning"}}
		got := policy.applyWaivers(diags)
		if len(got) != 1 || got[0].Code != "BODY_TOO_LONG" {
			t.Errorf("%s: waived advisory still listed: %+v", code, got)
		}
		if rec := policy.recorded(); len(rec) != 1 || rec[0].Findings != 1 || rec[0].Reason == "" {
			t.Errorf("%s: the waiver does not record what it silenced: %+v", code, rec)
		}
	}
	// A storyline finding the deck waives stays listed as an advisory.
	ir := &semantic.DeckIR{Waivers: []semantic.FindingWaiver{{Code: "NO_EXECUTIVE_SUMMARY", Reason: "a memo"}}}
	policy := newFindingPolicy(ir)
	got := policy.applyWaivers([]semanticDiagnostic{{Code: "NO_EXECUTIVE_SUMMARY", Severity: "error"}})
	if len(got) != 1 || got[0].Waived != "a memo" {
		t.Errorf("a waived storyline finding must stay as an advisory: %+v", got)
	}
}

// The same on the CLI: two thin adjacent slides raise SEMANTIC_RHYTHM_THIN_SLIDES,
// and the waiver that names it removes it and counts it (go-slide-creator-jbu6e).
func TestThinSlidesAdvisoryIsWaivableOnTheCLI(t *testing.T) {
	spec := func(waivers string) string {
		return `{"meta":{"title":"Hiring","template":"midnight-blue"` + waivers + `},"slides":[
		{"kind":"title","title":"Hiring"},
		{"kind":"executive_summary","title":"Hire faster by owning the candidate experience","points":["One process in every country","One owner per requisition","One scorecard for every interview"]},
		{"kind":"plain_list","title":"Why hiring is slow today","items":[{"lead":"Variants","support":"Each country runs its own"},{"lead":"Owners","support":"Nobody owns the candidate"},{"lead":"Scorecards","support":"Every panel invents one"}]},
		{"kind":"plain_list","title":"Why hiring is slow in practice","items":[{"lead":"Handoffs","support":"Six between request and offer"},{"lead":"Waits","support":"Approvals queue for days"},{"lead":"Offers","support":"Written by hand"}]},
		{"kind":"next_steps","title":"Next steps","steps":[{"action":"Name owners","owner":"HR","date":"Jan"},{"action":"Pick the scorecard","owner":"Talent","date":"Feb"}]}]}`
	}
	thin := func(out string) (listed bool, env diagnostics.FindingEnvelope) {
		if err := json.Unmarshal([]byte(out), &env); err != nil {
			t.Fatalf("not an envelope: %v\n%s", err, out)
		}
		for _, f := range env.Findings {
			if strings.HasSuffix(f.Code, "SEMANTIC_RHYTHM_THIN_SLIDES") {
				listed = true
			}
		}
		return listed, env
	}
	out, _ := runSemanticArgs(t, "validate", "--spec", writeSpec(t, "plain.json", spec("")))
	if listed, _ := thin(out); !listed {
		t.Fatalf("the unwaived deck must raise SEMANTIC_RHYTHM_THIN_SLIDES: %s", out)
	}
	waived := spec(`,"waivers":[{"code":"SEMANTIC_RHYTHM_THIN_SLIDES","reason":"the brief wants one idea per slide"}]`)
	out, _ = runSemanticArgs(t, "validate", "--spec", writeSpec(t, "waived.json", waived))
	if listed, _ := thin(out); listed {
		t.Errorf("a waived SEMANTIC_RHYTHM_THIN_SLIDES is still listed: %s", out)
	}
	if !strings.Contains(out, `"findings": 1`) {
		t.Errorf("the waiver does not count what it silenced: %s", out)
	}
}

// go-slide-creator-jbu6e (e): a deck-level storyline finding does not depend
// on the template, so a call that measures the spec on several templates
// reports NO_EXECUTIVE_SUMMARY once, not once in the envelope and once per
// template entry.
func TestNoExecutiveSummaryIsReportedOncePerResponse(t *testing.T) {
	mc := newTestMC(t, withDeckHandles())
	var slides []any
	for _, title := range []string{"Where we are", "Where we go", "How we get there", "What we ask"} {
		slides = append(slides,
			map[string]any{"kind": "title", "title": title, "subtitle": "Group Finance"},
			map[string]any{"kind": "section", "title": title})
	}
	spec := map[string]any{"meta": map[string]any{"title": "Hiring", "template": "midnight-blue"}, "slides": slides}
	env := deckSpecEnvelope(t, mustCall(t, mc.handleValidateDeckSpec, map[string]any{"spec": spec, "templates": []any{"midnight-blue", "warm-coral", "harbor-artwork"}}))
	count := 0
	for _, f := range env.Findings {
		if strings.HasSuffix(f.Code, "NO_EXECUTIVE_SUMMARY") {
			count++
		}
	}
	if count != 1 {
		codes := make([]string, 0, len(env.Findings))
		for _, f := range env.Findings {
			codes = append(codes, f.Code)
		}
		t.Fatalf("the envelope reports NO_EXECUTIVE_SUMMARY %d times, want once: %v", count, codes)
	}
	for _, r := range env.TemplateResults {
		for _, f := range r.Findings {
			if strings.HasSuffix(f.Code, "NO_EXECUTIVE_SUMMARY") {
				t.Errorf("template entry %s repeats NO_EXECUTIVE_SUMMARY: %+v", r.Template, f)
			}
		}
	}
}
