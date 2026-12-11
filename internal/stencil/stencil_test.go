package stencil

import (
	"encoding/xml"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/stencil/stenciltest"
)

func loadFixture(t *testing.T, slides ...stenciltest.Slide) *Pack {
	t.Helper()
	p, err := LoadPack(stenciltest.Build(slides))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func codes(issues []Issue) map[string]int {
	m := map[string]int{}
	for _, i := range issues {
		m[i.Code]++
	}
	return m
}

func TestLoadSamplePack(t *testing.T) {
	p := loadFixture(t, stenciltest.ProcessStencil(), stenciltest.NodesStencil())
	if got := strings.Join(p.IDs(), ","); got != "process-4,nodes-6" {
		t.Fatalf("ids = %s", got)
	}
	if HasErrors(p.Issues) {
		t.Fatalf("sample pack has errors: %v", p.Issues)
	}
	s, _ := p.Get("process-4")
	if s.Kind != "process" || s.Description == "" {
		t.Errorf("metadata not read: %+v", s.Describe())
	}
	if len(s.Slots) != 8 {
		t.Errorf("slots = %d, want 8", len(s.Slots))
	}
	if len(s.Collections) != 1 || s.Collections[0].Count != 4 || !s.Collections[0].Droppable || !s.Collections[0].Grouped {
		t.Errorf("collections = %+v", s.Collections)
	}
	if s.Slots[0].Sample != "Step 1 heading" || s.Slots[0].Item != "steps[0]" {
		t.Errorf("slot 0 = %+v", s.Slots[0])
	}
	n, _ := p.Get("nodes-6")
	if len(n.Collections) != 1 || n.Collections[0].Count != 6 || n.Collections[0].Droppable {
		t.Errorf("nodes collections = %+v", n.Collections)
	}
}

func TestValidateReportsBrokenPack(t *testing.T) {
	bad := stenciltest.Slide{
		Name:  "broken",
		Notes: "stencil: broken\ndroppable: ghosts",
		Shapes: stenciltest.Text(2, "slot:a.b", "x", `<a:solidFill><a:srgbClr val="FF0000"/></a:solidFill>`) +
			stenciltest.Text(3, "slot:a.b", "y", stenciltest.SchemeFill) +
			stenciltest.Text(4, "slot:bad path!", "z", stenciltest.SchemeFill) +
			stenciltest.Text(5, "slot:steps[0].t", "z", stenciltest.SchemeFill) +
			stenciltest.Text(6, "slot:steps[2].t", "z", stenciltest.SchemeFill) +
			stenciltest.Picture(7, "Gone", "rId9") +
			stenciltest.Picture(8, "Dangling", "rId3") +
			stenciltest.Picture(9, "Chart", "rId4"),
		Rels: []stenciltest.Rel{
			{ID: "rId3", Type: stenciltest.ImageRel, Target: "../media/missing.png"},
			{ID: "rId4", Type: stenciltest.ChartRel, Target: "../charts/chart1.xml"},
		},
	}
	dup := stenciltest.NodesStencil()
	dup2 := stenciltest.NodesStencil()
	p := loadFixture(t, bad, dup, dup2)
	c := codes(p.Issues)
	for _, want := range []string{
		CodeSlotDuplicate, CodeSlotPathInvalid, CodeSRGBColor, CodeItemGap, CodeDroppableUnknown,
		CodeRelMissing, CodeRelTargetMissing, CodeRelUnsupported, CodeIDDuplicate,
	} {
		if c[want] == 0 {
			t.Errorf("missing finding %s in %v", want, p.Issues)
		}
	}
	for _, i := range p.Issues {
		if i.Code == CodeSRGBColor && i.Severity != SeverityWarning {
			t.Errorf("srgb must be a warning, got %s", i.Severity)
		}
	}
	s, _ := p.Get("broken")
	if _, err := s.Render(map[string]any{}); err == nil {
		t.Error("rendering an invalid stencil must fail")
	}
}

func TestSlotOutsideItemGroup(t *testing.T) {
	sl := stenciltest.Slide{Name: "outside", Notes: "stencil: outside",
		Shapes: stenciltest.Group(10, "item:steps[0]", stenciltest.Text(11, "slot:steps[0].a", "a", stenciltest.SchemeFill)) +
			stenciltest.Text(12, "slot:steps[0].b", "b", stenciltest.SchemeFill)}
	p := loadFixture(t, sl)
	if codes(p.Issues)[CodeItemSlotOutside] != 1 {
		t.Errorf("issues = %v", p.Issues)
	}
}

func TestRenderFillsSlotsAndDropsItems(t *testing.T) {
	p := loadFixture(t, stenciltest.ProcessStencil())
	s, _ := p.Get("process-4")
	r, err := s.Render(map[string]any{"steps": []any{
		map[string]any{"heading": "Plan & scope", "body": "line one\nline two"},
		map[string]any{"heading": "Build", "body": "b"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	out := string(joinShapes(r.Instantiate(500, func(m Media) string { return "rId7" })))
	if strings.Contains(out, "Step 1 heading") || strings.Contains(out, "Stencil title") {
		t.Errorf("sample text or placeholder leaked:\n%s", out)
	}
	if !strings.Contains(out, "Plan &amp; scope") || !strings.Contains(out, "line two") {
		t.Errorf("values missing:\n%s", out)
	}
	if strings.Contains(out, "item:steps[2]") || strings.Contains(out, "item:steps[3]") {
		t.Errorf("dropped items still present")
	}
	if !strings.Contains(out, "item:steps[1]") {
		t.Errorf("kept item missing")
	}
	// Run properties of the slot are kept on every new run.
	if strings.Count(out, `sz="1400" b="1"`) < 5 { // 2 headings + 2 body paragraphs + second body line
		t.Errorf("run properties not preserved:\n%s", out)
	}
	if !strings.Contains(out, `<a:pPr algn="ctr"/>`) {
		t.Errorf("paragraph properties not preserved")
	}
	// Valid XML once wrapped, ids unique, picture rel remapped, connector to dropped shape removed.
	wrapped := `<root xmlns:a="a" xmlns:p="p" xmlns:r="r">` + out + `</root>`
	if err := xml.Unmarshal([]byte(wrapped), new(struct{})); err != nil {
		t.Fatalf("rendered shapes are not well-formed: %v", err)
	}
	ids := map[string]bool{}
	for _, m := range cNvPrIDRe.FindAllStringSubmatch(out, -1) {
		if ids[m[2]] {
			t.Errorf("duplicate shape id %s", m[2])
		}
		ids[m[2]] = true
	}
	if !strings.Contains(out, `r:embed="rId7"`) {
		t.Errorf("rel not remapped")
	}
	if got := len(r.Media); got != 1 || r.Media[0].Ext != "png" || r.Media[0].Hash == "" {
		t.Errorf("media = %+v", r.Media)
	}
	if strings.Count(out, "<p:cxnSp>") != 1 {
		t.Errorf("connectors glued to dropped steps must be removed, got %d", strings.Count(out, "<p:cxnSp>"))
	}
}

func joinShapes(b [][]byte) []byte {
	var out []byte
	for _, s := range b {
		out = append(out, s...)
	}
	return out
}

func TestRenderRejectsBadValues(t *testing.T) {
	p := loadFixture(t, stenciltest.ProcessStencil(), stenciltest.NodesStencil())
	proc, _ := p.Get("process-4")
	nodes, _ := p.Get("nodes-6")

	steps := func(n int) []any {
		var a []any
		for i := 0; i < n; i++ {
			a = append(a, map[string]any{"heading": "h", "body": "b"})
		}
		return a
	}
	_, err := proc.Render(map[string]any{"steps": steps(5)})
	expectProblem(t, err, "at most 4")
	_, err = proc.Render(map[string]any{"steps": []any{map[string]any{"heading": "h"}}})
	expectProblem(t, err, "steps[0].body")
	_, err = proc.Render(map[string]any{"steps": steps(2), "extra": "x"})
	expectProblem(t, err, "values.extra matches no slot")
	_, err = proc.Render(map[string]any{})
	expectProblem(t, err, "values.steps is required")

	// Not droppable: too few items is an error.
	_, err = nodes.Render(map[string]any{"center": map[string]any{"label": "c"}, "nodes": []any{map[string]any{"label": "n"}}})
	expectProblem(t, err, "not droppable")
	var nodeVals []any
	for i := 0; i < 6; i++ {
		nodeVals = append(nodeVals, map[string]any{"label": "n"})
	}
	r, err := nodes.Render(map[string]any{"center": map[string]any{"label": "c"}, "nodes": nodeVals})
	if err != nil {
		t.Fatal(err)
	}
	if r.ShapeCount() != 7 || len(r.Media) != 0 {
		t.Errorf("shapes = %d media = %d", r.ShapeCount(), len(r.Media))
	}
}

func expectProblem(t *testing.T, err error, want string) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("error = %v, want it to mention %q", err, want)
	}
}

func TestNamespaceDeclarationsTravelWithFragments(t *testing.T) {
	sl := stenciltest.NodesStencil()
	sl.ExtraNS = map[string]string{"a16": "http://schemas.microsoft.com/office/drawing/2014/main"}
	sl.Shapes = strings.Replace(sl.Shapes, `<p:cNvSpPr/>`, `<p:cNvSpPr/>`, 1)
	sl.Shapes = strings.Replace(sl.Shapes, `name="slot:center.label"/>`, `name="slot:center.label"><a:extLst><a:ext uri="{FF2B5EF4-FFF2-40B4-BE49-F238E27FC236}"><a16:creationId id="{1}"/></a:ext></a:extLst></p:cNvPr>`, 1)
	p := loadFixture(t, sl)
	s, _ := p.Get("nodes-6")
	var nodeVals []any
	for i := 0; i < 6; i++ {
		nodeVals = append(nodeVals, map[string]any{"label": "n"})
	}
	r, err := s.Render(map[string]any{"center": map[string]any{"label": "c"}, "nodes": nodeVals})
	if err != nil {
		t.Fatal(err)
	}
	out := string(joinShapes(r.Instantiate(100, nil)))
	if !strings.Contains(out, `xmlns:a16="http://schemas.microsoft.com/office/drawing/2014/main"`) {
		t.Errorf("a16 namespace not declared on the fragment that uses it")
	}
}

func TestPackPathFor(t *testing.T) {
	if got := PackPathFor("/x/acme.pptx"); got != "/x/acme.stencils.pptx" {
		t.Errorf("got %s", got)
	}
}
