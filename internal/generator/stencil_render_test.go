package generator

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/stencil"
	"github.com/sebahrens/json2pptx/internal/stencil/stenciltest"
)

// stencilTemplate copies midnight-blue into a temp dir and, when withPack,
// writes the in-memory sample stencil pack next to it.
func stencilTemplate(t *testing.T, withPack bool) string {
	t.Helper()
	src, err := os.ReadFile(filepath.Join("..", "..", "templates", "midnight-blue.pptx"))
	if err != nil {
		t.Fatal(err)
	}
	tpl := filepath.Join(t.TempDir(), "brand.pptx")
	if err := os.WriteFile(tpl, src, 0o600); err != nil {
		t.Fatal(err)
	}
	if withPack {
		pack := stenciltest.Build([]stenciltest.Slide{stenciltest.ProcessStencil(), stenciltest.NodesStencil()})
		if err := os.WriteFile(stencil.PackPathFor(tpl), pack, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return tpl
}

func readParts(t *testing.T, data []byte) map[string]string {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	parts := map[string]string{}
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(rc)
		_ = rc.Close()
		parts[f.Name] = string(b)
	}
	return parts
}

func generateStencilDeck(t *testing.T, tpl string, slides []SlideSpec) (map[string]string, []byte, error) {
	t.Helper()
	outPath := filepath.Join(t.TempDir(), "out.pptx")
	_, err := Generate(context.Background(), GenerationRequest{
		TemplatePath: tpl, OutputPath: outPath, Slides: slides, ExcludeTemplateSlides: true,
	})
	if err != nil {
		return nil, nil, err
	}
	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	return readParts(t, data), data, nil
}

func stencilSteps(n int) []any {
	var out []any
	for i := 0; i < n; i++ {
		out = append(out, map[string]any{"heading": "Heading " + string(rune('A'+i)), "body": "Body text for step"})
	}
	return out
}

func stencilTestSlide(title string, ins *StencilInsert) SlideSpec {
	return SlideSpec{
		LayoutID: "slideLayout2",
		Content:  []ContentItem{{PlaceholderID: "title", Type: ContentText, Value: title}},
		Stencil:  ins,
	}
}

var cNvPrIDPattern = regexp.MustCompile(`<p:cNvPr id="([0-9]+)"`)

func TestGenerate_StencilClonesShapesAndMedia(t *testing.T) {
	tpl := stencilTemplate(t, true)
	nodes := map[string]any{"center": map[string]any{"label": "Hub"}}
	var nodeVals []any
	for i := 0; i < 6; i++ {
		nodeVals = append(nodeVals, map[string]any{"label": "Node"})
	}
	nodes["nodes"] = nodeVals

	parts, data, err := generateStencilDeck(t, tpl, []SlideSpec{
		stencilTestSlide("Four steps", &StencilInsert{ID: "process-4", Values: map[string]any{"steps": stencilSteps(4)}}),
		stencilTestSlide("Three steps", &StencilInsert{ID: "process-4", Values: map[string]any{"steps": stencilSteps(3)}}),
		stencilTestSlide("Six nodes", &StencilInsert{ID: "nodes-6", Values: nodes}),
	})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if v, err := pptx.NewValidator(data); err != nil {
		t.Fatal(err)
	} else if err := v.Validate(); err != nil {
		t.Errorf("output fails structural validation: %v", err)
	}
	if rep, err := pptx.ValidateOutputBytes(data); err != nil {
		t.Fatal(err)
	} else if !rep.IsValid() {
		t.Errorf("output validator blocking findings: %+v", rep.Blocking())
	}

	for n, wantItems := range map[int]int{1: 4, 2: 3, 3: 0} {
		slide := parts["ppt/slides/slide"+string(rune('0'+n))+".xml"]
		if strings.Contains(slide, "Step 1 heading") || strings.Contains(slide, "Stencil title") {
			t.Errorf("slide %d leaks stencil sample text", n)
		}
		if got := strings.Count(slide, `name="item:steps[`); got != wantItems {
			t.Errorf("slide %d has %d item groups, want %d", n, got, wantItems)
		}
		seen := map[string]bool{}
		for _, m := range cNvPrIDPattern.FindAllStringSubmatch(slide, -1) {
			if seen[m[1]] {
				t.Errorf("slide %d: duplicate shape id %s", n, m[1])
			}
			seen[m[1]] = true
		}
	}
	s1 := parts["ppt/slides/slide1.xml"]
	for _, want := range []string{"Heading A", "Heading D", `sz="1400" b="1"`, `<a:pPr algn="ctr"/>`} {
		if !strings.Contains(s1, want) {
			t.Errorf("slide 1 missing %q", want)
		}
	}
	if !strings.Contains(parts["ppt/slides/slide3.xml"], "Hub") {
		t.Error("slide 3 missing centre label")
	}

	// The stencil picture resolves to a carried media part; both stencil
	// slides share one media file (hash de-duplication).
	rels1 := parts["ppt/slides/_rels/slide1.xml.rels"]
	m := regexp.MustCompile(`r:embed="(rId[0-9]+)"`).FindStringSubmatch(s1)
	if m == nil {
		t.Fatal("slide 1 has no cloned picture")
	}
	target := regexp.MustCompile(`Id="` + m[1] + `"[^>]*Target="\.\./media/([^"]+)"`).FindStringSubmatch(rels1)
	if target == nil {
		t.Fatalf("picture rel %s does not resolve in %s", m[1], rels1)
	}
	if _, ok := parts["ppt/media/"+target[1]]; !ok {
		t.Errorf("media %s not written", target[1])
	}
	rels2 := parts["ppt/slides/_rels/slide2.xml.rels"]
	if !strings.Contains(rels2, "../media/"+target[1]) {
		t.Errorf("slide 2 does not share media %s: %s", target[1], rels2)
	}
	pngs := 0
	for name := range parts {
		if strings.HasPrefix(name, "ppt/media/") && strings.HasSuffix(name, ".png") {
			pngs++
		}
	}
	if baseline := countTemplatePNGs(t); pngs != baseline+1 {
		t.Errorf("png parts = %d, want template's %d + 1 shared stencil picture", pngs, baseline)
	}
}

func countTemplatePNGs(t *testing.T) int {
	t.Helper()
	// An unrelated deck from the same template: its media is the baseline.
	parts, _, err := generateStencilDeck(t, stencilTemplate(t, false), []SlideSpec{stencilTestSlide("Plain", nil)})
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for name := range parts {
		if strings.HasPrefix(name, "ppt/media/") && strings.HasSuffix(name, ".png") {
			n++
		}
	}
	return n
}

func TestGenerate_StencilErrors(t *testing.T) {
	withPack := stencilTemplate(t, true)
	noPack := stencilTemplate(t, false)
	cases := []struct {
		name string
		tpl  string
		ins  *StencilInsert
		want string
	}{
		{"no pack", noPack, &StencilInsert{ID: "process-4"}, "no stencil pack"},
		{"unknown id", withPack, &StencilInsert{ID: "nope"}, "process-4, nodes-6"},
		{"too many items", withPack, &StencilInsert{ID: "process-4", Values: map[string]any{"steps": stencilSteps(5)}}, "at most 4"},
		{"missing slot", withPack, &StencilInsert{ID: "process-4", Values: map[string]any{"steps": []any{map[string]any{"heading": "x"}}}}, "steps[0].body"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, _, err := generateStencilDeck(t, tc.tpl, []SlideSpec{stencilTestSlide("T", tc.ins)})
			if err == nil || !strings.Contains(err.Error(), tc.want) || !strings.Contains(err.Error(), "slide 1") {
				t.Errorf("error = %v, want slide 1 error mentioning %q", err, tc.want)
			}
		})
	}
}

// A deck that uses no stencil is unaffected by a stencil pack next to its template.
func TestGenerate_NoStencilOutputUnchanged(t *testing.T) {
	spec := func() []SlideSpec {
		return []SlideSpec{stencilTestSlide("Plain", nil), stencilTestSlide("Plain two", nil)}
	}
	a, _, err := generateStencilDeck(t, stencilTemplate(t, false), spec())
	if err != nil {
		t.Fatal(err)
	}
	b, _, err := generateStencilDeck(t, stencilTemplate(t, true), spec())
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(a, b) {
		t.Error("a stencil pack next to the template changed the output of a deck that uses none")
	}
}
