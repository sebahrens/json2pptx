package generator

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/types"
)

const navPt = int64(types.EMUPerPoint)

func TestLayoutNavigatorFitsRightAligned(t *testing.T) {
	left, right := int64(1000000), int64(1000000)+400*navPt
	y, h := 100*navPt, 9*navPt
	p, ok := layoutNavigator(left, right, y, h, 4, 2, "Propose", 40*navPt)
	if !ok {
		t.Fatal("a 4-item navigator did not fit 400pt")
	}
	if len(p.segments) != 4 || p.current != 2 || p.label != "Propose" {
		t.Fatalf("plan = %+v", p)
	}
	last := p.segments[3]
	if last.X+last.CX != right {
		t.Errorf("strip ends at %d, want the right edge %d", last.X+last.CX, right)
	}
	b := p.bounds()
	if b.X < left || b.X+b.CX > right || b.Y < y || b.Y+b.CY > y+h {
		t.Errorf("bounds %+v leave the band [%d,%d] x [%d,%d]", b, left, right, y, y+h)
	}
	for _, s := range p.segments {
		if s.CY*2 < 4*navPt || s.CY > h {
			t.Errorf("segment height %d out of the band", s.CY)
		}
	}
}

// The label is the first thing dropped, then the strip narrows, then nothing
// is drawn: never a strip that spills past the room.
func TestLayoutNavigatorDegrades(t *testing.T) {
	y, h := 100*navPt, 9*navPt
	left := int64(0)
	full := 4*18*navPt + 3*3*navPt // wide strip, 4 items
	withLabel := full + 8*navPt + 40*navPt
	if p, ok := layoutNavigator(left, withLabel, y, h, 4, 0, "Qualify", 40*navPt); !ok || p.label == "" {
		t.Errorf("label dropped though it fits: ok=%v %+v", ok, p)
	}
	if p, ok := layoutNavigator(left, withLabel-navPt, y, h, 4, 0, "Qualify", 40*navPt); !ok || p.label != "" || p.segments[0].CX != 18*navPt {
		t.Errorf("without room for the label want the wide strip alone: ok=%v %+v", ok, p)
	}
	narrow := 4*10*navPt + 3*3*navPt
	if p, ok := layoutNavigator(left, narrow, y, h, 4, 0, "Qualify", 40*navPt); !ok || p.segments[0].CX != 10*navPt {
		t.Errorf("want the narrow strip: ok=%v %+v", ok, p)
	}
	if _, ok := layoutNavigator(left, narrow-navPt, y, h, 4, 0, "Qualify", 40*navPt); ok {
		t.Error("drew a strip into less room than it needs")
	}
	if _, ok := layoutNavigator(left, 1<<30, y, 3*navPt, 4, 0, "", 0); ok {
		t.Error("drew a strip taller than the band")
	}
	for _, n := range []int{2, 8} {
		if _, ok := layoutNavigator(left, 1<<30, y, h, n, 0, "", 0); ok {
			t.Errorf("drew a navigator of %d items", n)
		}
	}
}

func navShape(name string, placeholder *placeholderXML, x, y, cx, cy int64) shapeXML {
	return shapeXML{
		NonVisualProperties: nonVisualPropertiesXML{
			ConnectionNonVisual: connectionNonVisualXML{ID: 9, Name: name},
			NvPr:                nvPrXML{Placeholder: placeholder},
		},
		ShapeProperties: shapePropertiesXML{Transform: &transformXML{Offset: offsetXML{X: x, Y: y}, Extent: extentXML{CX: cx, CY: cy}}},
	}
}

// The placement guard: the strip must clear the title, the content, a beside
// panel and the takeaway band; the page-sized background and the band's own
// shapes do not count.
func TestNavigatorClear(t *testing.T) {
	const w, h = int64(12192000), int64(6858000)
	strip := pptx.RectEmu{X: 7000000, Y: 300000, CX: 2000000, CY: 114300}
	title := navShape("Title", &placeholderXML{Type: "title"}, 500000, 500000, 8000000, 800000)
	body := navShape("Content", &placeholderXML{Type: "body"}, 500000, 1500000, 6000000, 4000000)
	panel := navShape("Beside Panel", nil, 7000000, 1500000, 3000000, 2000000)
	band := navShape("Takeaway", nil, 500000, 5800000, 9000000, 500000)
	bg := navShape("Background", nil, 0, 0, w, h)
	tracker := navShape("Section Tracker", nil, 500000, 300000, 8000000, 114300)

	if !navigatorClear(strip, []shapeXML{title, body, panel, band, bg, tracker}, w, h) {
		t.Error("a strip above the title was refused")
	}
	for name, s := range map[string]shapeXML{
		"title":   navShape("Title", &placeholderXML{Type: "title"}, 500000, 350000, 8000000, 800000),
		"content": navShape("Content", &placeholderXML{Type: "body"}, 6500000, 250000, 4000000, 600000),
		"panel":   navShape("Beside Panel", nil, 7000000, 200000, 3000000, 2000000),
		"band":    navShape("Takeaway", nil, 6000000, 100000, 5000000, 500000),
	} {
		if navigatorClear(strip, []shapeXML{s}, w, h) {
			t.Errorf("a strip overlapping the %s was allowed", name)
		}
	}
}
