package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sebahrens/json2pptx/internal/examine"
	"github.com/sebahrens/json2pptx/internal/layoutmapstore"
	"github.com/sebahrens/json2pptx/internal/semantic"
	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/templates"
)

// The stored layout map (go-slide-creator-bmuwc): onboard-template --layout-map
// verifies entries with a probe slide and stores the clean ones beside the
// template; a DeckSpec without meta.layout_map then lands on them.

// storedMapTemplate copies a shipped template into a temp dir, where a sidecar
// may be written (never into templates/).
func storedMapTemplate(t *testing.T) string {
	t.Helper()
	data, err := templates.Embedded.ReadFile("midnight-blue.pptx")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "midnight-blue.pptx")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func writeMapFile(t *testing.T, v any) string {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "map.json")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// quoteDeck is a deck with one quote slide and the meta of an optional map.
func quoteDeck(t *testing.T, meta map[string]any) []byte {
	t.Helper()
	meta["title"] = "Stored map"
	data, err := json.Marshal(map[string]any{
		"meta": meta,
		"slides": []any{map[string]any{"kind": "quote", "title": "A customer said it best",
			"quote": "The migration took one weekend, not one quarter."}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// renderedLayoutOf compiles and renders the deck on the template file and
// returns the layout id its first slide took and the render's findings.
func renderedLayoutOf(t *testing.T, tpl string, deck []byte) (string, []semanticDiagnostic) {
	t.Helper()
	spec, pd := semantic.ParseJSON(deck)
	if pd.HasErrors() {
		t.Fatalf("parse: %v", pd)
	}
	input, cr, err := semantic.Compile(spec, semantic.CompileOptions{Strict: semantic.StrictnessWarn})
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	input.OutputFilename = "out.pptx"
	res, _, runErr := runCompiledSpecCLI("", input, cr, "", tpl, t.TempDir(), "strict", false, time.Now())
	if runErr != nil {
		t.Fatalf("render: %v", runErr)
	}
	return input.Slides[0].LayoutID, res.Diagnostics
}

func hasInfo(diags []semanticDiagnostic, sub string) bool {
	for _, d := range diags {
		if d.Severity == "info" && strings.Contains(d.Message, sub) {
			return true
		}
	}
	return false
}

func TestOnboardLayoutMapStoresVerifiedEntriesAndDeckUsesThem(t *testing.T) {
	tpl := storedMapTemplate(t)
	before, _ := renderedLayoutOf(t, tpl, quoteDeck(t, map[string]any{}))
	if before == "slideLayout3" {
		t.Fatalf("the quote slide already lands on Two Content without a map; pick another layout for this test")
	}

	mapFile := writeMapFile(t, layoutMapFile{
		LayoutMap: []semantic.LayoutMapEntry{
			{Kind: "quote", Layout: "Two Content", Slots: map[string]string{"quote": "body"}},
			{Kind: "quote", Layout: "No Such Page"},
			{Kind: "quote", Layout: "One Content", Slots: map[string]string{"quote": "no_such_box"}},
			{Kind: "stat", Layout: "Two Content", Slots: map[string]string{"value": "body", "label": "body"}},
		},
		Never: []string{"Blank", "Ghost Layout"},
	})
	var out bytes.Buffer
	if err := runOnboardLayoutMap(onboardOptions{TemplatePath: tpl, LayoutMap: mapFile, JSON: true}, &out); err != nil {
		t.Fatalf("one entry is clean, so the run succeeds: %v\n%s", err, out.String())
	}
	var res layoutMapResult
	if err := json.Unmarshal(out.Bytes(), &res); err != nil {
		t.Fatal(err)
	}
	if res.Stored != 1 || res.Rejected != 3 {
		t.Fatalf("stored %d rejected %d, want 1 and 3: %+v", res.Stored, res.Rejected, res.Entries)
	}
	for i, wantReason := range []string{"", "not a layout of this template", "no_such_box", "both fill box"} {
		v := res.Entries[i]
		if (wantReason == "") != v.Stored || !strings.Contains(v.Reason, wantReason) {
			t.Errorf("entry %d (%s -> %s): stored=%v reason=%q, want reason containing %q", i, v.Kind, v.Layout, v.Stored, v.Reason, wantReason)
		}
	}
	if len(res.Never) != 1 || res.Never[0] != "Blank" {
		t.Errorf("never = %v, want only the name that matches a layout", res.Never)
	}

	f, st, err := layoutmapstore.Load(tpl)
	if err != nil || st != layoutmapstore.Current || len(f.LayoutMap) != 1 || f.LayoutMap[0].Layout != "Two Content" {
		t.Fatalf("sidecar = %+v status %v err %v, want the one clean entry, current", f, st, err)
	}

	// A DeckSpec without meta.layout_map now lands on the stored layout, and
	// says once that the stored map applied.
	got, diags := renderedLayoutOf(t, tpl, quoteDeck(t, map[string]any{}))
	if got != "slideLayout3" {
		t.Errorf("quote slide took %q with a stored map to Two Content (slideLayout3); it took %q without", got, before)
	}
	if !hasInfo(diags, "stored layout map applies to quote") {
		t.Errorf("no info finding that the stored map applied: %+v", diags)
	}

	// An authored entry for the kind wins over the stored one.
	authored := map[string]any{"layout_map": []any{map[string]any{"kind": "quote", "layout": "One Content", "slots": map[string]any{"quote": "body"}}}}
	got, diags = renderedLayoutOf(t, tpl, quoteDeck(t, authored))
	if got != "slideLayout2" || hasInfo(diags, "stored layout map applies") {
		t.Errorf("authored entry: slide took %q (want slideLayout2), stored-map info present: %v", got, hasInfo(diags, "stored layout map applies"))
	}
}

func TestStoredLayoutMapIgnoredWhenTemplateChanged(t *testing.T) {
	// The reference render uses its own copy: template analyses are cached per
	// path, and the sidecar of the copy under test appears only afterwards.
	before, _ := renderedLayoutOf(t, storedMapTemplate(t), quoteDeck(t, map[string]any{}))
	tpl := storedMapTemplate(t)
	err := layoutmapstore.Write(tpl, &layoutmapstore.File{LayoutMap: []layoutmapstore.Entry{
		{Kind: "quote", Layout: "Two Content", Slots: map[string]string{"quote": "body"}}}})
	if err != nil {
		t.Fatal(err)
	}
	f, _, _ := layoutmapstore.Load(tpl)
	f.TemplateSHA256 = "0000"
	f.LayoutFingerprint = "0000" // the layouts differ too: a real change, not a re-save
	data, _ := json.Marshal(f)
	if err := os.WriteFile(layoutmapstore.PathFor(tpl), data, 0o644); err != nil {
		t.Fatal(err)
	}
	got, diags := renderedLayoutOf(t, tpl, quoteDeck(t, map[string]any{}))
	if got != before {
		t.Errorf("a sidecar of another template version steered the slide to %q (it takes %q without)", got, before)
	}
	if !hasInfo(diags, "verified against another version") {
		t.Errorf("no info finding that the stale sidecar was ignored: %+v", diags)
	}
	if !hasFinding(diags, "TEMPLATE_LAYOUTMAP_STALE") {
		t.Errorf("no TEMPLATE_LAYOUTMAP_STALE finding that the sidecar was ignored: %+v", diags)
	}
	for _, d := range diags {
		if d.Severity == "error" && d.Code != "QUALITY_GATE" {
			t.Errorf("a stale sidecar must never be an error: %+v", d)
		}
	}
}

func TestOnboardLayoutMapExitsNonZeroWhenNothingStored(t *testing.T) {
	tpl := storedMapTemplate(t)
	mapFile := writeMapFile(t, []semantic.LayoutMapEntry{{Kind: "quote", Layout: "No Such Page"}})
	var out bytes.Buffer
	if err := runOnboardLayoutMap(onboardOptions{TemplatePath: tpl, LayoutMap: mapFile}, &out); err == nil {
		t.Fatal("nothing was stored but the run succeeded")
	}
	if !strings.Contains(out.String(), "rejected  quote -> No Such Page") {
		t.Errorf("the output does not say which entry was rejected and why:\n%s", out.String())
	}
	if _, err := os.Stat(layoutmapstore.PathFor(tpl)); err == nil {
		t.Error("a sidecar was written although no entry was stored")
	}
}

func TestOnboardLayoutMapProbeRejectsAMappingThatOverflows(t *testing.T) {
	tpl := storedMapTemplate(t)
	analysis, err := template.Analyze(tpl, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	// A slide that cannot land on the layout (an exhibit kind that needs a
	// chart box) is rejected by the probe, not stored.
	e := semantic.LayoutMapEntry{Kind: "chart_insight", Layout: "Two Content", Slots: map[string]string{"chart": "body", "body": "body_2"}}
	if msg := probeLayoutMapEntry(e, analysis, tpl); msg == "" {
		t.Error("the probe passed an entry whose slide does not land on the layout")
	}
}

func TestOnboardLayoutMapDraftWritesExamineDraft(t *testing.T) {
	tpl := storedMapTemplate(t)
	draftPath := filepath.Join(t.TempDir(), "draft.json")
	var out bytes.Buffer
	if err := runOnboardLayoutMap(onboardOptions{TemplatePath: tpl, LayoutMapDraft: draftPath}, &out); err != nil {
		t.Fatal(err)
	}
	f, err := readLayoutMapFile(draftPath)
	if err != nil {
		t.Fatal(err)
	}
	reader, err := template.OpenTemplate(tpl)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = reader.Close() }()
	report, err := examine.Examine(reader, examine.Options{TemplatePath: tpl})
	if err != nil {
		t.Fatal(err)
	}
	if len(f.LayoutMap) != len(report.DraftLayoutMap) {
		t.Errorf("draft file has %d entries, examine_template drafts %d", len(f.LayoutMap), len(report.DraftLayoutMap))
	}
}

func TestExamineReportsStoredLayoutMapOnlyWithASidecar(t *testing.T) {
	tpl := storedMapTemplate(t)
	examineOf := func() *examine.Report {
		reader, err := template.OpenTemplate(tpl)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = reader.Close() }()
		report, err := examine.Examine(reader, examine.Options{TemplatePath: tpl})
		if err != nil {
			t.Fatal(err)
		}
		return report
	}
	raw, _ := json.Marshal(examineOf())
	if bytes.Contains(raw, []byte("stored_layout_map")) {
		t.Error("stored_layout_map present without a sidecar")
	}
	err := layoutmapstore.Write(tpl, &layoutmapstore.File{LayoutMap: []layoutmapstore.Entry{
		{Kind: "quote", Layout: "Two Content", Slots: map[string]string{"quote": "body"}}}})
	if err != nil {
		t.Fatal(err)
	}
	report := examineOf()
	if len(report.StoredLayoutMap) != 1 || report.StoredLayoutMap[0].Layout != "Two Content" {
		t.Errorf("stored_layout_map = %+v, want the stored entry", report.StoredLayoutMap)
	}
}

func TestStoredLayoutMapShowsInSlideKindListing(t *testing.T) {
	tpl := storedMapTemplate(t)
	err := layoutmapstore.Write(tpl, &layoutmapstore.File{LayoutMap: []layoutmapstore.Entry{
		{Kind: "quote", Layout: "Two Content", Slots: map[string]string{"quote": "body"}}}})
	if err != nil {
		t.Fatal(err)
	}
	analysis, err := template.Analyze(tpl, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	menu := semantic.TemplateLayoutsFor(analysis)
	semantic.ApplyStoredToMenu(&menu, analysis)
	if got := menu.ByKind["quote"]; len(got) != 1 || got[0] != "Two Content" {
		t.Errorf("quote layouts = %v, want the stored Two Content only (as an authored map would list)", got)
	}
	entry := slideKindEntries(map[string]bool{"quote": true}, nil, false, templateTextBudgets{}, &menu)[0]
	if !strings.Contains(entry.LayoutSlots, "Stored for this template: Two Content (quote=body)") {
		t.Errorf("layout_slots = %q, want it to name the stored binding", entry.LayoutSlots)
	}
}

// A re-save changes the hash, not the layouts: the stored map still steers and
// nothing is reported (go-slide-creator-48mo0).
func TestStoredLayoutMapSurvivesAResave(t *testing.T) {
	before, _ := renderedLayoutOf(t, storedMapTemplate(t), quoteDeck(t, map[string]any{}))
	tpl := storedMapTemplate(t)
	err := layoutmapstore.Write(tpl, &layoutmapstore.File{LayoutMap: []layoutmapstore.Entry{
		{Kind: "quote", Layout: "Two Content", Slots: map[string]string{"quote": "body"}}}})
	if err != nil {
		t.Fatal(err)
	}
	f, _, _ := layoutmapstore.Load(tpl)
	f.TemplateSHA256 = "0000" // another whole-file hash, same layouts
	data, _ := json.Marshal(f)
	if err := os.WriteFile(layoutmapstore.PathFor(tpl), data, 0o644); err != nil {
		t.Fatal(err)
	}
	got, diags := renderedLayoutOf(t, tpl, quoteDeck(t, map[string]any{}))
	if got == before {
		t.Errorf("a re-saved template lost its stored map: the slide still takes %q", got)
	}
	if hasFinding(diags, "TEMPLATE_LAYOUTMAP_STALE") || hasInfo(diags, "verified against another version") {
		t.Errorf("a sidecar still in force must not be reported as ignored: %+v", diags)
	}
}

func hasFinding(diags []semanticDiagnostic, code string) bool {
	for _, d := range diags {
		if d.Code == code {
			return true
		}
	}
	return false
}
