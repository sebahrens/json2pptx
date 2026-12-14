package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/mark3labs/mcp-go/server"

	"github.com/sebahrens/json2pptx/internal/layoutlabel"
	"github.com/sebahrens/json2pptx/internal/types"
)

// unlabelledTemplateDir writes a copy of a shipped template whose "One Content"
// and "Two Content" layouts are named "83" and "Layout 12", as a template
// exported from a design tool names them, and returns its directory and name.
func unlabelledTemplateDir(t *testing.T) (dir, name string) {
	t.Helper()
	src, err := zip.OpenReader(filepath.Join("..", "..", "templates", "midnight-blue.pptx"))
	if err != nil {
		t.Fatal(err)
	}
	defer src.Close()
	rename := map[string]string{"One Content": "83", "Two Content": "Layout 12"}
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
		if strings.HasPrefix(f.Name, "ppt/slideLayouts/slideLayout") && strings.HasSuffix(f.Name, ".xml") {
			data = regexp.MustCompile(`<p:cSld name="([^"]*)"`).ReplaceAllFunc(data, func(m []byte) []byte {
				old := regexp.MustCompile(`name="([^"]*)"`).FindSubmatch(m)[1]
				if to, ok := rename[string(old)]; ok {
					return []byte(`<p:cSld name="` + to + `"`)
				}
				return m
			})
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
	if err := os.WriteFile(filepath.Join(dir, "numbered.pptx"), buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir, "numbered"
}

func examineIndex(t *testing.T, s *server.MCPServer, args map[string]any) map[string]layoutIndexEntry {
	t.Helper()
	res := callToolViaServer(t, s, "examine_template", args)
	var out struct {
		LayoutIndex []layoutIndexEntry `json:"layout_index"`
	}
	if err := json.Unmarshal(structuredBytes(t, res), &out); err != nil {
		t.Fatal(err)
	}
	byID := map[string]layoutIndexEntry{}
	for _, e := range out.LayoutIndex {
		byID[e.ID] = e
	}
	return byID
}

// The engine names an unlabelled layout from what it measured, until an agent
// describes it (go-slide-creator-dgxkb).
func TestExamineTemplateShowsMeasuredDescriptionForUnlabelledLayouts(t *testing.T) {
	dir, name := unlabelledTemplateDir(t)
	s := newMCPServer(newTestMC(t, withoutCache(), withTemplatesDir(dir)))
	idx := examineIndex(t, s, map[string]any{"template_name": name, "fields": "index"})
	var numbered []layoutIndexEntry
	for _, e := range idx {
		if e.OriginalName == "83" || e.OriginalName == "Layout 12" {
			numbered = append(numbered, e)
		}
	}
	if len(numbered) != 2 {
		t.Fatalf("want the two renamed layouts described, got %+v", idx)
	}
	for _, e := range numbered {
		if !strings.Contains(e.Name, "ground") || !strings.Contains(e.Name, "("+e.ID+")") {
			t.Errorf("name %q is not a measured description with the id", e.Name)
		}
	}
	for _, e := range idx {
		if e.OriginalName == "" && strings.Contains(e.Name, "ground,") {
			t.Errorf("a properly named layout %q was renamed", e.Name)
		}
	}
}

// The first validate of a deck on a template with unlabelled layouts carries the
// ask: the ids, the measured facts, a sheet path and the call.
func TestTemplateHintsAskToDescribeUnlabelledLayouts(t *testing.T) {
	old := layoutLabelSheet
	layoutLabelSheet = func(string, *types.TemplateAnalysis, []layoutlabel.Unlabelled) (string, string) {
		return "/cache/sheet.png", ""
	}
	t.Cleanup(func() { layoutLabelSheet = old })
	dir, name := unlabelledTemplateDir(t)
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
	if first.TemplateHints == nil || first.TemplateHints.LayoutLabels == nil {
		t.Fatalf("no layout_labels in template_hints: %+v", first.TemplateHints)
	}
	ask := first.TemplateHints.LayoutLabels
	if ask.Sheet != "/cache/sheet.png" {
		t.Errorf("sheet = %q", ask.Sheet)
	}
	got := map[string]layoutLabelFacts{}
	for _, l := range ask.Layouts {
		got[l.Name] = l
	}
	for _, n := range []string{"83", "Layout 12"} {
		l, ok := got[n]
		if !ok {
			t.Fatalf("layout %q not asked about: %+v", n, ask.Layouts)
		}
		if l.Why != "generic" || l.Ground == "" || l.Placeholders == "" || l.Measured == "" {
			t.Errorf("facts of %q incomplete: %+v", n, l)
		}
	}
	if _, ok := got["Title Slide"]; ok {
		t.Error("a properly named layout is asked about")
	}
	args, _ := ask.Call["args"].(map[string]any)
	if ask.Call["tool"] != "examine_template" || args["template_name"] != name {
		t.Errorf("call = %+v", ask.Call)
	}
	if !strings.Contains(ask.Use, "description per layout") {
		t.Errorf("use = %q", ask.Use)
	}
}

// With no way to draw the sheet the ask still goes out, with the facts and the
// reason there is no image.
func TestLayoutLabelAskSaysWhenNoSheetCouldBeDrawn(t *testing.T) {
	old := layoutLabelSheet
	layoutLabelSheet = func(string, *types.TemplateAnalysis, []layoutlabel.Unlabelled) (string, string) {
		return "", "no sheet: LibreOffice is not installed"
	}
	t.Cleanup(func() { layoutLabelSheet = old })
	dir, name := unlabelledTemplateDir(t)
	s := newMCPServer(newTestMC(t, withoutCache(), withTemplatesDir(dir)))
	res := callToolViaServer(t, s, "get_started", map[string]any{"task": "brief", "template": name})
	var gs getStartedResponse
	if err := json.Unmarshal(structuredBytes(t, res), &gs); err != nil {
		t.Fatal(err)
	}
	if gs.Template == nil || gs.Template.LayoutLabels == nil {
		t.Fatalf("no layout_labels: %+v", gs.Template)
	}
	ask := gs.Template.LayoutLabels
	if ask.Sheet != "" || !strings.Contains(ask.SheetNote, "LibreOffice") || len(ask.Layouts) < 2 {
		t.Errorf("ask without a sheet = %+v", ask)
	}
	if !strings.Contains(ask.Use, "Judge from the measured facts") {
		t.Errorf("use = %q", ask.Use)
	}
}

// A description is checked against the measured layout, stored beside the
// template, and replaces the name; the next ask leaves the layout out.
func TestExamineTemplateStoresVisionDescriptions(t *testing.T) {
	old := layoutLabelSheet
	layoutLabelSheet = func(string, *types.TemplateAnalysis, []layoutlabel.Unlabelled) (string, string) { return "", "none" }
	t.Cleanup(func() { layoutLabelSheet = old })
	dir, name := unlabelledTemplateDir(t)
	s := newMCPServer(newTestMC(t, withoutCache(), withTemplatesDir(dir)))
	idx := examineIndex(t, s, map[string]any{"template_name": name, "fields": "index"})
	var oneID, twoID string
	for _, e := range idx {
		switch e.OriginalName {
		case "83":
			oneID = e.ID
		case "Layout 12":
			twoID = e.ID
		}
	}
	res := callToolViaServer(t, s, "examine_template", map[string]any{
		"template_name": name, "fields": "index",
		"layout_descriptions": []any{
			map[string]any{"layout_id": oneID, "description": "dark page, white title and bullets"},
			map[string]any{"layout_id": twoID, "description": "full-bleed photo, title only"},
			map[string]any{"layout_id": "slideLayout404", "description": "x"},
		},
	})
	var out struct {
		Descriptions layoutDescriptionResult `json:"layout_descriptions"`
	}
	if err := json.Unmarshal(structuredBytes(t, res), &out); err != nil {
		t.Fatal(err)
	}
	// The fixture's One Content page is light: "dark page" is refuted by the
	// measurement, and "photo" by the absence of any picture.
	if len(out.Descriptions.Accepted) != 0 || len(out.Descriptions.Rejected) != 3 {
		t.Fatalf("outcome = %+v", out.Descriptions)
	}
	reasons := map[string]string{}
	for _, r := range out.Descriptions.Rejected {
		reasons[r.LayoutID] = r.Reason
	}
	if !strings.Contains(reasons[oneID], "dark") || !strings.Contains(reasons[twoID], "no picture") || !strings.Contains(reasons["slideLayout404"], "no layout") {
		t.Errorf("reasons = %+v", reasons)
	}
	if _, err := os.Stat(filepath.Join(dir, name+".metadata.json")); err == nil {
		t.Error("a sidecar was written for rejected descriptions only")
	}

	res = callToolViaServer(t, s, "examine_template", map[string]any{
		"template_name": name, "fields": "index",
		"layout_descriptions": []any{
			map[string]any{"layout_id": oneID, "description": "light page, title over one wide text column"},
			map[string]any{"layout_id": twoID, "description": "  light page with two text columns  "},
		},
	})
	out.Descriptions = layoutDescriptionResult{}
	if err := json.Unmarshal(structuredBytes(t, res), &out); err != nil {
		t.Fatal(err)
	}
	if len(out.Descriptions.Accepted) != 2 || len(out.Descriptions.Rejected) != 0 || !strings.HasSuffix(out.Descriptions.StoredIn, name+".metadata.json") {
		t.Fatalf("outcome = %+v", out.Descriptions)
	}
	raw, err := os.ReadFile(filepath.Join(dir, name+".metadata.json"))
	if err != nil || !strings.Contains(string(raw), `"intended_use_source": "vision"`) || !strings.Contains(string(raw), "light page with two text columns") {
		t.Fatalf("sidecar = %s, %v", raw, err)
	}

	idx = examineIndex(t, s, map[string]any{"template_name": name, "fields": "index"})
	if e := idx[oneID]; e.Name != "light page, title over one wide text column ("+oneID+")" || e.OriginalName != "83" {
		t.Errorf("described layout = %+v", e)
	}
	alias := out.Descriptions.Accepted[0].Alias
	if got := examineIndex(t, s, map[string]any{"template_name": name, "fields": "index", "layouts": []any{alias}}); len(got) != 1 || got[oneID].ID == "" {
		t.Errorf("the alias %q does not pick the layout: %+v", alias, got)
	}

	// The next ask leaves the described layouts out.
	if h := readTemplateBriefHints(name, filepath.Join(dir, name+".pptx")); h != nil && h.LayoutLabels != nil {
		for _, l := range h.LayoutLabels.Layouts {
			if l.ID == oneID || l.ID == twoID {
				t.Errorf("described layout %s asked about again", l.ID)
			}
		}
	}
}
