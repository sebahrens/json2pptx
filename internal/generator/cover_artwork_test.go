package generator

import (
	"context"
	"encoding/xml"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/testutil"
)

// A cover's byline and subtitle stop short of the layout's painted artwork even
// when the artwork is a ring whose bounding box spans most of the slide height,
// which the footer-obstacle pass reads as a background (go-slide-creator-kq5rs).
func TestCoverTextClearOfRingArtwork(t *testing.T) {
	path := filepath.Join("..", "..", "templates", "harbor-artwork.pptx")
	titleID, _ := coverLayouts(t, path)
	if titleID == "" {
		t.Skip("template has no title layout")
	}
	output := filepath.Join(t.TempDir(), "cover.pptx")
	if _, err := Generate(context.Background(), GenerationRequest{
		TemplatePath: path, OutputPath: output, ExcludeTemplateSlides: true,
		Slides: []SlideSpec{{LayoutID: titleID, Byline: "Programme Board, Electronic Patient Record programme, St Cuthbert's Hospital and the regional partners · Programme Director", Content: []ContentItem{
			{PlaceholderID: "title", Type: ContentTitleSlideTitle, Value: "Are we ready to go live?"},
			{PlaceholderID: "subtitle", Type: ContentTitleSlideTitle, Value: "Readiness review and decisions required"},
		}}},
	}); err != nil {
		t.Fatal(err)
	}
	var shapes []eyebrowWireShape
	for name, data := range testutil.ReadZipPrefix(t, output, "ppt/slides/slide") {
		if !strings.HasSuffix(name, ".xml") {
			continue
		}
		var slide eyebrowWireSlide
		if err := xml.Unmarshal(data, &slide); err != nil {
			t.Fatal(err)
		}
		shapes = slide.Shapes
	}
	const ringLeft = 6949440 // the ring starts at 7.6in
	byline := coverShape(shapes, "Cover Byline")
	if byline == nil {
		t.Fatal("no cover byline drawn")
	}
	if right := byline.Xfrm.Off.X + byline.Xfrm.Ext.CX; right > ringLeft {
		t.Errorf("byline ends at %d EMU, past the ring at %d", right, ringLeft)
	}
	// The title box is narrowed as well, not only the lines under it.
	for _, name := range []string{"title", "subtitle"} {
		s := coverShape(shapes, name)
		if s == nil {
			t.Fatalf("no cover %s drawn", name)
		}
		if right := s.Xfrm.Off.X + s.Xfrm.Ext.CX; right > ringLeft {
			t.Errorf("%s ends at %d EMU, past the ring at %d", name, right, ringLeft)
		}
	}
}
