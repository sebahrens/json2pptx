package main

import (
	"archive/zip"
	"io"
	"regexp"
	"strings"
	"testing"
)

// go-slide-creator-qqaeu: a non-breaking space an agent writes (in the spec or
// in a patch value) reaches the rendered slide. An agent used one to cure a
// lone last word (TITLE_ORPHAN) and read ordinary spaces back.
func TestNonBreakingSpacesSurviveThePatchAndRenderPath(t *testing.T) {
	mc := newTestMC(t, withDeckHandles())
	spec := `{"meta":{"title":"NBSP","template":"midnight-blue"},"slides":[
 {"kind":"title","title":"Cover"},
 {"kind":"kpi_snapshot","title":"Revenue grew strongly","kpis":[{"value":"118%","label":"Net retention"},{"value":"$4M","label":"ARR"}]},
 {"kind":"pillars","title":"Three pillars","pillars":[{"title":"Risk governance","body":["a"]},{"title":"Controls and mitigation","body":["b"]},{"title":"Third one","body":["c"]}]}]}`
	validated := deckSpecEnvelope(t, mustCall(t, mc.handleValidateDeckSpec, map[string]any{"spec": spec}))
	patch := []any{
		map[string]any{"op": "replace", "path": "/slides/2/pillars/1/title", "value": "Controls and mitigation"},
		map[string]any{"op": "replace", "path": "/slides/1/title", "value": "Revenue grew 12% to $50M"},
	}
	var render renderDeckSpecResponse
	structuredInto(t, mustCall(t, mc.handleRenderDeckSpec, map[string]any{"deck_id": validated.DeckID, "patch": patch}).StructuredContent, &render)
	if !render.Success {
		t.Fatalf("render failed: %+v", render)
	}
	zr, err := zip.OpenReader(render.PptxPath)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	text := regexp.MustCompile(`<a:t>([^<]*)</a:t>`)
	var all []string
	for _, f := range zr.File {
		if !strings.HasPrefix(f.Name, "ppt/slides/slide") || !strings.HasSuffix(f.Name, ".xml") {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(rc)
		rc.Close()
		for _, m := range text.FindAllStringSubmatch(string(b), -1) {
			all = append(all, m[1])
		}
	}
	joined := strings.Join(all, "|")
	for _, want := range []string{"Controls and mitigation", "Revenue grew 12% to $50M"} {
		if !strings.Contains(joined, want) {
			t.Errorf("the rendered deck lost the non-breaking spaces of %q: %q", want, joined)
		}
	}
}
