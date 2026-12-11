package template

import (
	"encoding/xml"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// testSP builds one placeholder shape for a synthetic layout.
func testSP(id int, name, ph string, x int) string {
	return fmt.Sprintf(`<p:sp><p:nvSpPr><p:cNvPr id="%d" name="%s"/><p:cNvSpPr/><p:nvPr><p:ph %s/></p:nvPr></p:nvSpPr><p:spPr><a:xfrm><a:off x="%d" y="100"/><a:ext cx="100" cy="100"/></a:xfrm></p:spPr></p:sp>`, id, name, ph, x)
}

func testLayoutXML(layoutName string, shapes ...string) []byte {
	return []byte(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
		`<p:sldLayout xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main">` +
		`<p:cSld name="` + layoutName + `"><p:spTree><p:nvGrpSpPr><p:cNvPr id="1" name=""/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr><p:grpSpPr/>` +
		strings.Join(shapes, "") + `</p:spTree></p:cSld></p:sldLayout>`)
}

func parseTestLayout(t *testing.T, raw []byte) slideLayoutXML {
	t.Helper()
	var l slideLayoutXML
	if err := xml.Unmarshal(raw, &l); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	return l
}

// testMetadata builds layout metadata the way parsing does: one entry per
// placeholder shape, in document order, with the shape's raw name as ID.
func testMetadata(l slideLayoutXML) types.LayoutMetadata {
	var meta types.LayoutMetadata
	for _, sh := range l.CommonSlideData.ShapeTree.Shapes {
		if ph := sh.NonVisualProperties.Placeholder; ph != nil {
			meta.Placeholders = append(meta.Placeholders, types.PlaceholderInfo{
				ID: sh.NonVisualProperties.ConnectionNonVisual.Name, Type: determinePlaceholderType(ph.Type),
			})
		}
	}
	return meta
}

// normalizeAndCompare normalises raw the way the analysis does and asserts XML
// names equal metadata IDs, the layout and root names are untouched and a
// second normalisation is a no-op. It returns the normalised bytes.
func normalizeAndCompare(t *testing.T, raw []byte) []byte {
	t.Helper()
	before := parseTestLayout(t, raw)
	meta := testMetadata(before)
	res := NormalizePlaceholderNames(before.CommonSlideData.ShapeTree.Shapes)
	updateLayoutPlaceholderIDs(&meta, res)
	out := ApplyNormalizationToBytes(raw, res)

	after := parseTestLayout(t, out)
	if after.CommonSlideData.Name != before.CommonSlideData.Name {
		t.Errorf("cSld name changed: %q -> %q", before.CommonSlideData.Name, after.CommonSlideData.Name)
	}
	if !strings.Contains(string(out), `<p:cNvPr id="1" name=""/>`) {
		t.Errorf("root group cNvPr was modified:\n%s", out)
	}
	i := 0
	for _, sh := range after.CommonSlideData.ShapeTree.Shapes {
		if sh.NonVisualProperties.Placeholder == nil {
			continue
		}
		if got, want := sh.NonVisualProperties.ConnectionNonVisual.Name, meta.Placeholders[i].ID; got != want {
			t.Errorf("placeholder %d: XML name %q != metadata ID %q", i, got, want)
		}
		i++
	}

	again, changed := NormalizeLayoutBytes(out)
	if changed || string(again) != string(out) {
		t.Errorf("normalising twice is not idempotent (changed=%v)", changed)
	}
	return out
}

func shapeNames(t *testing.T, raw []byte) []string {
	t.Helper()
	var names []string
	for _, sh := range parseTestLayout(t, raw).CommonSlideData.ShapeTree.Shapes {
		names = append(names, sh.NonVisualProperties.ConnectionNonVisual.Name)
	}
	return names
}

func TestNormalize_DuplicateNamesReversedDocumentOrder(t *testing.T) {
	// Four placeholders share a name and sit right-to-left in document order.
	raw := testLayoutXML("Four Columns",
		testSP(2, "Content Placeholder 9", `type="body" idx="14"`, 3000),
		testSP(3, "Content Placeholder 9", `type="body" idx="13"`, 2000),
		testSP(4, "Content Placeholder 9", `type="body" idx="12"`, 1000),
		testSP(5, "Content Placeholder 9", `type="body" idx="11"`, 0),
	)
	out := normalizeAndCompare(t, raw)
	got := shapeNames(t, out)
	want := []string{"body_4", "body_3", "body_2", "body"}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("shape names = %v, want %v", got, want)
		}
	}
}

func TestNormalize_EmptyNameAndLayoutNamedLikePlaceholder(t *testing.T) {
	raw := testLayoutXML("Agenda",
		testSP(2, "", `type="title"`, 0),
		testSP(3, "Agenda", `type="body" idx="1"`, 500),
	)
	out := normalizeAndCompare(t, raw)
	if got := shapeNames(t, out); got[0] != "title" || got[1] != "body" {
		t.Errorf("shape names = %v, want [title body]", got)
	}
	if !strings.Contains(string(out), `<p:cSld name="Agenda">`) {
		t.Errorf("layout name was renamed:\n%s", out)
	}
}

func TestNormalize_EscapedName(t *testing.T) {
	raw := testLayoutXML("Notes",
		testSP(2, "Text &amp; Notes", `type="body" idx="1"`, 0),
	)
	out := normalizeAndCompare(t, raw)
	if got := shapeNames(t, out); got[0] != "body" {
		t.Errorf("shape names = %v, want [body]", got)
	}
}

func TestNormalize_ImplicitBodyTypeInjectedByIdentity(t *testing.T) {
	// Two implicit bodies with the same name must each get their own type.
	raw := testLayoutXML("Implicit",
		testSP(2, "Text Placeholder 1", `idx="1"`, 0),
		testSP(3, "Text Placeholder 1", `idx="10"`, 900),
	)
	out := normalizeAndCompare(t, raw)
	if n := strings.Count(string(out), `<p:ph type="body" idx=`); n != 2 {
		t.Errorf("type=body injected %d times, want 2:\n%s", n, out)
	}
}

func TestNormalize_TableChartAndObjGetCanonicalNames(t *testing.T) {
	raw := testLayoutXML("Mixed",
		testSP(2, "Title 1", `type="title"`, 0),
		testSP(3, "Table Placeholder 3", `type="tbl" idx="13"`, 0),
		testSP(4, "Chart Placeholder 4", `type="chart" idx="14"`, 2000),
		testSP(5, "Chart Placeholder 5", `type="chart" idx="15"`, 1000),
		testSP(6, "Content Placeholder 2", `type="obj" idx="1"`, 4000),
		testSP(7, "Content Placeholder 2", `type="obj" idx="2"`, 3000),
	)
	out := normalizeAndCompare(t, raw)
	got := strings.Join(shapeNames(t, out), ",")
	want := "title,table,chart_2,chart,body_2,body"
	if got != want {
		t.Errorf("shape names = %s, want %s", got, want)
	}
	if strings.Contains(string(out), `type="body"`) {
		t.Errorf("explicit obj placeholders must keep their type:\n%s", out)
	}
}

func TestNormalizeSyntheticLayouts_TwoColumnGetsPortableIDs(t *testing.T) {
	path := filepath.Join("..", "..", "templates", "midnight-blue.pptx")
	reader, err := OpenTemplate(path)
	if err != nil {
		t.Fatalf("open template: %v", err)
	}
	defer func() { _ = reader.Close() }()
	layouts, err := ParseLayouts(reader)
	if err != nil {
		t.Fatalf("parse layouts: %v", err)
	}
	var kept []types.LayoutMetadata
	for _, l := range layouts {
		drop := false
		for _, tag := range l.Tags {
			drop = drop || tag == "two-column"
		}
		if !drop {
			kept = append(kept, l)
		}
	}
	analysis := &types.TemplateAnalysis{TemplatePath: path, Layouts: kept}
	SynthesizeIfNeeded(reader, analysis)
	if analysis.Synthesis == nil {
		t.Fatal("expected synthesis")
	}
	NormalizeSyntheticLayouts(analysis.Layouts, analysis.Synthesis.SyntheticFiles)

	checked := 0
	for _, l := range analysis.Layouts {
		synthetic := false
		for _, id := range analysis.Synthesis.LayoutIDs {
			synthetic = synthetic || id == l.ID
		}
		twoCol := false
		for _, tag := range l.Tags {
			twoCol = twoCol || tag == "two-column"
		}
		if !synthetic || !twoCol {
			continue
		}
		checked++
		var ids []string
		for _, ph := range l.Placeholders {
			ids = append(ids, ph.ID)
		}
		if got := strings.Join(ids, ","); got != "title,body,body_2" {
			t.Errorf("%s metadata IDs = %s, want title,body,body_2", l.ID, got)
		}
		xmlNames := shapeNames(t, analysis.Synthesis.SyntheticFiles["ppt/slideLayouts/"+l.ID+".xml"])
		if got := strings.Join(xmlNames, ","); got != "title,body,body_2" {
			t.Errorf("%s XML names = %s, want title,body,body_2", l.ID, got)
		}
	}
	if checked == 0 {
		t.Fatal("no synthesised two-column layout was checked")
	}
}
