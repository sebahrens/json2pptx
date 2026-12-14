package main

import (
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/testutil/bigtemplate"
)

// Generation over the large designer-template fixture (go-slide-creator-34943):
// 66 layouts on two masters with sections, a custom show, sample slides with
// media and an orphan image. In-process, no LibreOffice.

func bigText(id, value string) map[string]any {
	return map[string]any{"placeholder_id": id, "type": "text", "text_value": value}
}

// renderBig renders a deck over the fixture with strict output validation and
// returns the result plus the generated package read into memory.
func renderBig(t *testing.T, fx *bigtemplate.Fixture, slides []map[string]any, extra map[string]any, opts ...func(*RenderOptions)) (RenderResult, *bigPackage) {
	t.Helper()
	deck := map[string]any{"template": "big", "output_filename": "big-out.pptx", "slides": slides}
	for k, v := range extra {
		deck[k] = v
	}
	raw, err := json.Marshal(deck)
	if err != nil {
		t.Fatal(err)
	}
	var input PresentationInput
	if err := json.Unmarshal(raw, &input); err != nil {
		t.Fatal(err)
	}
	ro := RenderOptions{OutputDir: t.TempDir(), ResolvedTemplatePath: fx.WriteFile(t, "big.pptx"), StrictFit: "off"}
	for _, o := range opts {
		o(&ro)
	}
	res, cleanup, err := RunPresentation(context.Background(), &input, ro)
	if cleanup != nil {
		defer cleanup()
	}
	if err != nil {
		t.Fatalf("generation over the big template failed: %v", err)
	}
	data, err := os.ReadFile(res.OutputPath)
	if err != nil {
		t.Fatal(err)
	}
	return res, readBigPackage(t, data)
}

func writeBigPNG(t *testing.T, dir string) string {
	t.Helper()
	im := image.NewRGBA(image.Rect(0, 0, 40, 30))
	for x := 0; x < 40; x++ {
		for y := 0; y < 30; y++ {
			im.Set(x, y, color.RGBA{R: uint8(x * 6), G: uint8(y * 8), B: 100, A: 255})
		}
	}
	path := filepath.Join(dir, "photo.png")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, im); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

// assertCleanBigPackage is the output-validity contract: no dangling
// relationships, orphan media, duplicate ids, or template sample leakage.
func assertCleanBigPackage(t *testing.T, fx *bigtemplate.Fixture, pkg *bigPackage) {
	t.Helper()
	if bad := pkg.danglingRels(t); len(bad) > 0 {
		t.Errorf("dangling relationships: %v", bad)
	}
	if bad := pkg.duplicateShapeIDs(t); len(bad) > 0 {
		t.Errorf("duplicate shape ids: %v", bad)
	}
	if fx.Options.SampleSlides {
		if orphans := pkg.orphanMedia(t); len(orphans) > 0 {
			t.Errorf("orphan media parts: %v", orphans)
		}
		hashes := pkg.mediaHashes()
		for _, h := range fx.SampleMediaHashes {
			if name, leaked := hashes[h]; leaked {
				t.Errorf("template sample media leaked into the deck as %s", name)
			}
		}
		for _, text := range fx.SampleSlideTexts {
			for name, data := range pkg.files {
				if strings.HasPrefix(name, "ppt/slides/") && strings.Contains(string(data), text) {
					t.Errorf("template sample slide text %q leaked into %s", text, name)
				}
			}
		}
	}
	pres := string(pkg.files["ppt/presentation.xml"])
	for _, stale := range []string{"sectionLst", "p14:sldId", "custShow"} {
		if strings.Contains(pres, stale) {
			t.Errorf("presentation.xml still carries %s from the template's sample slides", stale)
		}
	}
	if view := string(pkg.files["ppt/viewProps.xml"]); strings.Contains(view, "sldLst") && strings.Contains(view, "r:id") {
		t.Errorf("viewProps.xml still references removed slides: %.200s", view)
	}
}

func TestBigTemplateEveryLayoutGenerates(t *testing.T) {
	fx := bigtemplate.MustBuild(t, bigtemplate.DefaultOptions())

	// One slide per layout; every text placeholder is filled by idx:N with a
	// token unique to the slide and the box.
	var slides []map[string]any
	unfilled := 0
	for i, l := range fx.Layouts {
		var content []map[string]any
		for _, p := range l.Placeholders {
			token := fmt.Sprintf("S%02d-%d", i+1, p.Idx)
			switch p.Type {
			case "title", "ctrTitle":
				content = append(content, bigText("title", fmt.Sprintf("S%02d-title", i+1)))
			case "subTitle":
				content = append(content, bigText("subtitle", token))
			case "body":
				if l.Name != "Section Divider" { // a section slide's body takes the section number
					content = append(content, bigText(fmt.Sprintf("idx:%d", p.Idx), token))
				}
			case "pic", "tbl", "chart":
				unfilled++
			case "dt", "ftr", "sldNum":
			default: // implicit obj
				content = append(content, bigText(fmt.Sprintf("idx:%d", p.Idx), token))
			}
		}
		slides = append(slides, map[string]any{"layout_id": l.ID, "content": content})
	}

	res, pkg := renderBig(t, fx, slides, nil)
	if res.GenResult.SlideCount != len(fx.Layouts) {
		t.Fatalf("generated %d slides for %d layouts", res.GenResult.SlideCount, len(fx.Layouts))
	}
	for _, f := range res.OutputValidationFindings {
		t.Errorf("output validation finding %s %s: %s", f.Code, f.Path, f.Message)
	}

	t.Run("every canonical id fills the box it names", func(t *testing.T) {
		for i, l := range fx.Layouts {
			shapes := slideShapes(t, pkg.files[fmt.Sprintf("ppt/slides/slide%d.xml", i+1)])
			for _, p := range l.Placeholders {
				switch p.Type {
				case "title", "ctrTitle":
					found := false
					for _, s := range shapes {
						if s.IsPh && (s.PhType == "title" || s.PhType == "ctrTitle") && strings.Contains(s.Text, fmt.Sprintf("S%02d-title", i+1)) {
							found = true
						}
					}
					if !found {
						t.Errorf("slide %d (%s): title text is not in a title placeholder", i+1, l.Name)
					}
				case "body", "subTitle", "":
					if l.Name == "Section Divider" && p.Type == "body" {
						continue
					}
					s := findPh(shapes, "", fmt.Sprint(p.Idx))
					if p.Idx == 0 || s == nil || !strings.Contains(s.Text, fmt.Sprintf("S%02d-%d", i+1, p.Idx)) {
						t.Errorf("slide %d (%s): idx %d (%q) did not receive its text; shape %+v", i+1, l.Name, p.Idx, p.Name, s)
					}
				}
			}
		}
	})

	t.Run("unfilled picture, table and chart slots are dropped with a finding", func(t *testing.T) {
		got := 0
		for _, f := range res.GenResult.FitFindings {
			if f.Code == "PLACEHOLDER_UNFILLED" {
				// One finding per slide and slot kind counts its empty slots
				// (go-slide-creator-g5v2f).
				n, _ := f.Fix.Params["unfilled"].(int)
				got += n
			}
		}
		if got != unfilled {
			t.Errorf("PLACEHOLDER_UNFILLED slots reported = %d, want %d (every unfilled pic/tbl/chart slot, grouped per slide and kind)", got, unfilled)
		}
		for i := range fx.Layouts {
			part := fmt.Sprintf("ppt/slides/slide%d.xml", i+1)
			for _, s := range slideShapes(t, pkg.files[part]) {
				if s.IsPh && (s.PhType == "pic" || s.PhType == "tbl" || s.PhType == "chart") {
					t.Errorf("%s keeps an empty %s placeholder %q", part, s.PhType, s.Name)
				}
			}
			if at := strings.Index(string(pkg.files[part]), "Click"); at >= 0 {
				t.Errorf("%s (%s) ships a layout prompt as text: ...%.200s", part, fx.Layouts[i].Name, string(pkg.files[part])[max(0, at-120):])
			}
		}
	})

	t.Run("package is clean", func(t *testing.T) {
		assertCleanBigPackage(t, fx, pkg)
		if got := len(pkg.names); got == 0 {
			t.Fatal("empty package")
		}
		hashes := pkg.mediaHashes()
		for _, h := range fx.KeptMediaHashes {
			if _, ok := hashes[h]; !ok {
				t.Errorf("the layout-owned background image was pruned")
			}
		}
		slideParts, layoutParts := 0, 0
		for _, name := range pkg.names {
			switch {
			case strings.HasPrefix(name, "ppt/slides/slide") && strings.HasSuffix(name, ".xml"):
				slideParts++
			case strings.HasPrefix(name, "ppt/slideLayouts/slideLayout") && strings.HasSuffix(name, ".xml"):
				layoutParts++
			}
		}
		if slideParts != len(fx.Layouts) {
			t.Errorf("%d slide parts, want %d (template sample slides must not survive)", slideParts, len(fx.Layouts))
		}
		if layoutParts < len(fx.Layouts) {
			t.Errorf("%d layout parts, want at least %d", layoutParts, len(fx.Layouts))
		}
	})
}

// Address layouts and placeholders the ways an author can, and check the
// content lands in the right box with picture identity and geometry kept.
func TestBigTemplatePlaceholderAddressing(t *testing.T) {
	fx := bigtemplate.MustBuild(t, bigtemplate.DefaultOptions())
	dir := t.TempDir()
	photo := writeBigPNG(t, dir)
	image := func(id string) map[string]any {
		return map[string]any{"placeholder_id": id, "type": "image", "image_value": map[string]any{"path": photo, "alt": "A photo"}}
	}
	slides := []map[string]any{
		/*1*/ {"layout_id": "Picture Left", "content": []any{bigText("title", "S1"), bigText("body", "S1-body"), image("image")}},
		/*2*/ {"layout_id": "photo-left", "content": []any{bigText("title", "S2"), bigText("idx:11", "S2-idx")}},
		/*3*/ {"layout_id": fx.ByKey("picture-rotated").ID, "content": []any{bigText("title", "S3"), bigText("body", "S3-body"), image("image")}},
		/*4*/ {"layout_id": "Circle Photo", "content": []any{bigText("title", "S4"), bigText("body", "S4-body"), image("image")}},
		/*5*/ {"layout_id": "Table + Text", "content": []any{bigText("title", "S5"), bigText("body", "S5-body"),
			map[string]any{"placeholder_id": "table", "type": "table", "table_value": map[string]any{"headers": []string{"a", "b"}, "rows": [][]string{{"1", "2"}}}}}},
		/*6*/ {"layout_id": "Chart + Text", "content": []any{bigText("title", "S6"), bigText("body", "S6-body"),
			map[string]any{"placeholder_id": "chart", "type": "chart", "chart_value": map[string]any{"type": "bar", "alt": "Bars a and b", "data": map[string]any{"a": 1, "b": 2}}}}},
		/*7*/ {"layout_id": "3 Columns Dark", "content": []any{bigText("title", "S7"), bigText("body", "S7-1"), bigText("body_2", "S7-2"), bigText("body_3", "S7-3")}},
		/*8*/ {"layout_id": "content", "content": []any{bigText("title", "S8"), bigText("body", "S8-body")}},
		/*9*/ {"layout_id": "Stat 3-up", "content": []any{bigText("title", "S9"), bigText("idx:10", "S9-value"), bigText("body_2", "S9-caption")}},
		/*10*/ {"layout_id": "stat-3up", "content": []any{bigText("title", "S10"), bigText("stat_1.value", "S10-value"), bigText("stat_1.caption", "S10-caption")}},
	}
	res, pkg := renderBig(t, fx, slides, nil, func(o *RenderOptions) { o.AllowedImagePaths = []string{dir} })
	shapes := func(n int) []bigShape {
		return slideShapes(t, pkg.files[fmt.Sprintf("ppt/slides/slide%d.xml", n)])
	}
	mustText := func(t *testing.T, slide int, phType, idx, want string) {
		t.Helper()
		s := findPh(shapes(slide), phType, idx)
		if s == nil || !strings.Contains(s.Text, want) {
			t.Errorf("slide %d: placeholder %s/%s should hold %q, got %+v", slide, phType, idx, want, s)
		}
	}

	t.Run("display name and alias address the picture layout; body_N skips the picture slot", func(t *testing.T) {
		mustText(t, 1, "body", "11", "S1-body")
		mustText(t, 2, "body", "11", "S2-idx")
		if findPh(shapes(1), "pic", "10") == nil {
			t.Error("slide 1: the filled picture lost its placeholder identity (type pic idx 10)")
		}
	})

	t.Run("an unfilled picture slot is dropped, not left as a prompt", func(t *testing.T) {
		if s := findPh(shapes(2), "pic", "10"); s != nil {
			t.Errorf("slide 2 keeps an empty picture placeholder: %+v", s)
		}
		found := false
		for _, f := range res.GenResult.FitFindings {
			if f.Code == "PLACEHOLDER_UNFILLED" && strings.Contains(f.Message, "slide 2") {
				found = true
			}
		}
		if !found {
			t.Error("no PLACEHOLDER_UNFILLED finding for slide 2")
		}
	})

	t.Run("rotated and masked picture placeholders keep rotation and shape", func(t *testing.T) {
		pic := findPh(shapes(3), "pic", "10")
		if pic == nil || pic.Rot != "300000" {
			t.Errorf("slide 3: rotated picture placeholder lost its rotation: %+v", pic)
		}
		if circle := findPh(shapes(4), "pic", "10"); circle == nil || circle.Geom != "ellipse" {
			t.Errorf("slide 4: circle-masked picture lost its ellipse geometry: %+v", circle)
		}
	})

	t.Run("canonical table and chart ids fill the table and chart slots", func(t *testing.T) {
		mustText(t, 5, "body", "11", "S5-body")
		mustText(t, 6, "body", "11", "S6-body")
		layoutTable, layoutChart := fx.ByKey("table-text").Placeholders[1], fx.ByKey("chart-text").Placeholders[1]
		inBox := func(s bigShape, p bigtemplate.PHSpec) bool {
			cx, cy := s.X+s.W/2, s.Y+s.H/2
			const slack = 600000 // the engine insets content beside a master's decorative stripe
			return cx >= p.X-slack && cx <= p.X+p.W+slack && cy >= p.Y-slack && cy <= p.Y+p.H+slack
		}
		var table, chart *bigShape
		for _, s := range shapes(5) {
			if s.Kind == "graphicFrame" {
				s := s
				table = &s
			}
		}
		for _, s := range shapes(6) {
			if s.Kind == "pic" || s.Kind == "graphicFrame" {
				s := s
				chart = &s
			}
		}
		if table == nil || !inBox(*table, layoutTable) {
			t.Errorf("slide 5: table is not in the layout's table box %+v: %+v", layoutTable, table)
		}
		if chart == nil || !inBox(*chart, layoutChart) {
			t.Errorf("slide 6: chart is not in the layout's chart box %+v: %+v", layoutChart, chart)
		}
	})

	t.Run("body_N counts the duplicated-name columns in order", func(t *testing.T) {
		mustText(t, 7, "body", "10", "S7-1")
		mustText(t, 7, "body", "11", "S7-2")
		mustText(t, 7, "body", "12", "S7-3")
	})

	t.Run("canonical id picks the catalog base layout", func(t *testing.T) {
		mustText(t, 8, "body", "1", "S8-body")
	})

	t.Run("idx:N and body_N on a stat layout with duplicated names", func(t *testing.T) {
		mustText(t, 9, "body", "10", "S9-value")
		mustText(t, 9, "body", "11", "S9-caption")
	})

	t.Run("layout_hints slot names address placeholders", func(t *testing.T) {
		mustText(t, 10, "body", "10", "S10-value")
		mustText(t, 10, "body", "11", "S10-caption")
	})

	assertCleanBigPackage(t, fx, pkg)
}

// Layout-level footer placeholders carry their own geometry.
func TestBigTemplateLayoutLevelFooters(t *testing.T) {
	fx := bigtemplate.MustBuild(t, bigtemplate.DefaultOptions())
	slides := []map[string]any{{"layout_id": "Content With Footer", "content": []any{bigText("title", "S1"), bigText("body", "S1-body")}}}
	_, pkg := renderBig(t, fx, slides, map[string]any{"footer": map[string]any{"enabled": true, "left_text": "FOOT-LEFT"}})
	var footer *bigShape
	for _, s := range slideShapes(t, pkg.files["ppt/slides/slide1.xml"]) {
		if strings.Contains(s.Text, "FOOT-LEFT") {
			s := s
			footer = &s
		}
	}
	if footer == nil {
		t.Fatal("footer text was not drawn")
	}
	layoutFooter := fx.ByKey("content-footers").Placeholders[3] // ftr placeholder
	if layoutFooter.Type != "ftr" {
		t.Fatalf("fixture drift: placeholder 3 is %q", layoutFooter.Type)
	}
	bigtemplate.KnownDefect(t, "43ylo", footer.Y == layoutFooter.Y,
		"footer drawn at y=%d, the master's position, not the layout's own footer placeholder at y=%d", footer.Y, layoutFooter.Y)
}

// Each trait of the fixture is switchable, so a failure can be pinned to one.
func TestBigTemplateTraitsRenderInIsolation(t *testing.T) {
	base := bigtemplate.DefaultOptions()
	cases := map[string]func(o *bigtemplate.Options){
		"nothing but layouts": func(o *bigtemplate.Options) {
			o.SampleSlides, o.Sections, o.CustomShow, o.OrphanMedia, o.SecondMaster = false, false, false, false, false
		},
		"sample slides sections":     func(o *bigtemplate.Options) { o.CustomShow, o.OrphanMedia = false, false },
		"sample slides custom show":  func(o *bigtemplate.Options) { o.Sections, o.OrphanMedia = false, false },
		"sample slides orphan media": func(o *bigtemplate.Options) { o.Sections, o.CustomShow = false, false },
		"ninety layouts":             func(o *bigtemplate.Options) { o.Layouts = 90 },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			o := base
			mutate(&o)
			fx := bigtemplate.MustBuild(t, o)
			slides := []map[string]any{
				{"layout_id": "title", "content": []any{bigText("title", "S1"), bigText("subtitle", "S1-sub")}},
				{"layout_id": "content", "content": []any{bigText("title", "S2"), bigText("body", "S2-body")}},
				{"layout_id": "two-column", "content": []any{bigText("title", "S3"), bigText("body", "S3-a"), bigText("body_2", "S3-b")}},
			}
			res, pkg := renderBig(t, fx, slides, nil)
			if res.GenResult.SlideCount != 3 {
				t.Errorf("generated %d slides, want 3", res.GenResult.SlideCount)
			}
			assertCleanBigPackage(t, fx, pkg)
		})
	}
}
