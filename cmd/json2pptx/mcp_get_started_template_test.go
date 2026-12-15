package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/types"
	"github.com/sebahrens/json2pptx/svggen/fontcache"
)

// brandedTemplateDir writes a copy of a shipped template whose master draws a
// company line, as a designer file would, and returns its directory and name.
func brandedTemplateDir(t *testing.T) (dir, name string) {
	t.Helper()
	src, err := zip.OpenReader(filepath.Join("..", "..", "templates", "midnight-blue.pptx"))
	if err != nil {
		t.Fatal(err)
	}
	defer src.Close()
	var buf bytes.Buffer
	out := zip.NewWriter(&buf)
	for _, f := range src.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil {
			t.Fatal(err)
		}
		if f.Name == "ppt/slideMasters/slideMaster1.xml" {
			shape := `<p:sp><p:nvSpPr><p:cNvPr id="990" name="Footer text"/><p:cNvSpPr/><p:nvPr/></p:nvSpPr><p:spPr/><p:txBody><a:bodyPr/><a:p><a:r><a:t>(c) Acme Corp 2014</a:t></a:r></a:p></p:txBody></p:sp>`
			data = bytes.Replace(data, []byte("</p:spTree>"), []byte(shape+"</p:spTree>"), 1)
		}
		w, err := out.Create(f.Name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if err := out.Close(); err != nil {
		t.Fatal(err)
	}
	dir = t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "acme.pptx"), buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir, "acme"
}

// go-slide-creator-5fap4: get_started(task: brief, template) reports the brand
// text the template draws on every slide, so the agent can tell the user.
func TestGetStartedBriefReportsBrandRisks(t *testing.T) {
	dir, name := brandedTemplateDir(t)
	s := newMCPServer(newTestMC(t, withoutCache(), withTemplatesDir(dir)))
	res := callToolViaServer(t, s, "get_started", map[string]any{"task": "brief", "template": name})
	var gs getStartedResponse
	if err := json.Unmarshal(structuredBytes(t, res), &gs); err != nil {
		t.Fatal(err)
	}
	if gs.Template == nil || len(gs.Template.BrandRisks) == 0 {
		t.Fatalf("no brand_risks for a template whose master draws a company line: %+v", gs.Template)
	}
	found := false
	for _, r := range gs.Template.BrandRisks {
		found = found || (r.Where == "master" && strings.Contains(r.Text, "Acme Corp"))
	}
	if !found || !strings.Contains(gs.Template.BrandRisksUse, "do not ask the user to decide") {
		t.Errorf("master text not reported or no instruction: %+v", gs.Template)
	}
}

// go-slide-creator-rzdmr: an agent that never passes template to get_started
// still learns what the template draws, on the first validate of its deck, and
// is not told again on the second.
func TestValidateDeckSpecCarriesTemplateHintsOnFirstValidate(t *testing.T) {
	dir, name := brandedTemplateDir(t)
	s := newMCPServer(newTestMC(t, withoutCache(), withTemplatesDir(dir), withDeckHandles()))
	spec := map[string]any{
		"meta":   map[string]any{"title": "Deck", "template": name},
		"slides": []any{map[string]any{"kind": "big_statement", "statement": "Margin is the lever"}},
	}
	var first deckSpecEnvelopeResponse
	res := callToolViaServer(t, s, "validate_deck_spec", map[string]any{"spec": spec})
	if err := json.Unmarshal(structuredBytes(t, res), &first); err != nil {
		t.Fatal(err)
	}
	if first.TemplateHints == nil || len(first.TemplateHints.BrandRisks) == 0 {
		t.Fatalf("no template_hints: %+v stored=%v rev=%d tpl=%q findings=%+v", first.TemplateHints, first.Stored, first.Revision, first.Template, first.Findings)
	}
	var second deckSpecEnvelopeResponse
	res = callToolViaServer(t, s, "validate_deck_spec", map[string]any{"deck_id": first.DeckID, "patch": []any{map[string]any{"op": "replace", "path": "/meta/title", "value": "Deck 2"}}})
	if err := json.Unmarshal(structuredBytes(t, res), &second); err != nil {
		t.Fatal(err)
	}
	if second.TemplateHints != nil {
		t.Errorf("a revision repeats the template hints: %+v", second.TemplateHints)
	}
}

// A template with nothing to say, and every other task, add no block.
func TestGetStartedTemplateBlockIsQuietWhenThereIsNothingToSay(t *testing.T) {
	s := newMCPServer(newTestMC(t, withoutCache()))
	res := callToolViaServer(t, s, "get_started", map[string]any{"task": "brief", "template": "midnight-blue"})
	var gs getStartedResponse
	if err := json.Unmarshal(structuredBytes(t, res), &gs); err != nil {
		t.Fatal(err)
	}
	if gs.Template != nil {
		t.Errorf("a clean shipped template carries a template block: %+v", gs.Template)
	}
	dir, name := brandedTemplateDir(t)
	s = newMCPServer(newTestMC(t, withoutCache(), withTemplatesDir(dir)))
	res = callToolViaServer(t, s, "get_started", map[string]any{"task": "revise", "template": name})
	gs = getStartedResponse{}
	if err := json.Unmarshal(structuredBytes(t, res), &gs); err != nil {
		t.Fatal(err)
	}
	if gs.Template != nil {
		t.Errorf("task revise carries a template block: %+v", gs.Template)
	}
}

// go-slide-creator-5fap4: a template font not installed for the preview
// renderer is one info finding per deck that says the preview, not the deck, is
// off; a font with an installed face adds nothing.
func TestPreviewFontFindingNamesTheStandIn(t *testing.T) {
	resetFontLayers(t)
	theme := types.ThemeInfo{TitleFont: "Corp Display", BodyFont: "Arial"}
	layouts := []types.LayoutMetadata{{Placeholders: []types.PlaceholderInfo{{FontFamily: "Corp Display"}, {FontFamily: "Corp Text"}}}}
	got := previewFontFindings(theme, layouts)
	if len(got) != 1 {
		t.Fatalf("findings = %+v, want exactly one per deck", got)
	}
	f := got[0]
	if f.Code != patterns.ErrCodeFontSubstitutedInPreview || f.Action != "review" {
		t.Errorf("code %q action %q", f.Code, f.Action)
	}
	for _, want := range []string{`"Corp Display"`, `"Corp Text"`, "PowerPoint shows the real font", "Not a defect"} {
		if !strings.Contains(f.Message, want) {
			t.Errorf("message %q lacks %q", f.Message, want)
		}
	}
	fontcache.SetTemplateAliases(map[string]fontcache.Alias{"corp display": {Family: "Liberation Sans", Exact: true}, "corp text": {Family: "Liberation Sans", Exact: true}})
	if again := previewFontFindings(theme, layouts); len(again) != 0 {
		t.Errorf("exact twins still reported: %+v", again)
	}
}
