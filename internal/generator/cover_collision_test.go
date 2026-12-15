package generator

import (
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/pptx"
)

func coverPH(typ, name string, x, y, w, h int64, text string) shapeXML {
	t := transformXML{Offset: offsetXML{X: x, Y: y}, Extent: extentXML{CX: w, CY: h}}
	s := shapeXML{
		NonVisualProperties: nonVisualPropertiesXML{NvPr: nvPrXML{Placeholder: &placeholderXML{Type: typ}}},
		ShapeProperties:     shapePropertiesXML{Transform: &t},
		TextBody:            &textBodyXML{Paragraphs: []paragraphXML{{Runs: []runXML{{Text: text}}}}},
	}
	s.NonVisualProperties.ConnectionNonVisual.Name = name
	return s
}

// A subtitle that wraps long outgrows its box into the byline slot set right
// under it; the slot moves down instead of overprinting
// (go-slide-creator-4gpoz).
func TestBylineSlotMovesBelowWrappedSubtitle(t *testing.T) {
	long := strings.Repeat("A programme board paper on the readiness of every workstream ", 4)
	slotTop := int64(2500000)
	shapes := []shapeXML{
		coverPH("title", "Title 1", 381000, 1000000, 5000000, 1200000, "Decision on the plan"),
		coverPH("subTitle", "Subtitle 2", 381000, 2200000, 5000000, 300000, long),
		coverPH("body", "Presenter and date", 381000, slotTop, 5000000, 400000, "Click to add text"),
	}
	ctx := &singlePassContext{SlideContext: SlideContext{slideWidth: 12192000, slideHeight: 6858000}}
	spec := SlideSpec{Byline: "Steering committee · 14 January 2027"}
	slot := fillBylineSlotShape(shapes, spec.Byline)
	if slot == nil {
		t.Fatal("named slot not used")
	}
	if w := ctx.bylineSlotClearOfSubtitle(shapes, slot, spec); w != "" {
		t.Fatalf("unexpected warning %q", w)
	}
	_, subBottom := subtitleTextExtentFree(&shapes[1], long, "", 12)
	if got := slot.ShapeProperties.Transform.Offset.Y; got < subBottom || got <= slotTop {
		t.Errorf("slot top %d did not clear the subtitle text (bottom %d) from %d", got, subBottom, slotTop)
	}
}

// A byline slot the subtitle does not reach stays where the layout put it.
func TestBylineSlotStaysWhenSubtitleIsShort(t *testing.T) {
	shapes := []shapeXML{
		coverPH("title", "Title 1", 381000, 1000000, 5000000, 1200000, "Decision"),
		coverPH("subTitle", "Subtitle 2", 381000, 2200000, 5000000, 600000, "Programme board"),
		coverPH("body", "Presenter", 381000, 4000000, 5000000, 400000, "x"),
	}
	ctx := &singlePassContext{SlideContext: SlideContext{slideWidth: 12192000, slideHeight: 6858000}}
	slot := fillBylineSlotShape(shapes, "Jane")
	ctx.bylineSlotClearOfSubtitle(shapes, slot, SlideSpec{})
	if got := slot.ShapeProperties.Transform.Offset.Y; got != 4000000 {
		t.Errorf("slot moved to %d", got)
	}
}

// A byline textbox that would land on another text placeholder moves below it,
// and is dropped when nothing is left below.
func TestBylineBoxClearsSiblingPlaceholder(t *testing.T) {
	shapes := []shapeXML{
		coverPH("title", "Title 1", 381000, 1000000, 5000000, 1200000, "Decision"),
		coverPH("subTitle", "Subtitle 2", 381000, 2200000, 5000000, 600000, "Programme board"),
		coverPH("body", "Text Placeholder 3", 381000, 2900000, 5000000, 800000, "Agenda note"),
	}
	ctx := &singlePassContext{SlideContext: SlideContext{slideWidth: 12192000, slideHeight: 6858000}}
	b := &coverByline{rect: pptx.RectEmu{X: 381000, Y: 3000000, CX: 5000000, CY: 300000}}
	got := ctx.bylineClearOfSiblings(shapes, b)
	if got == nil || got.rect.Y < 3700000 {
		t.Fatalf("byline not moved below the sibling: %+v", got)
	}
	shapes[2] = coverPH("body", "Text Placeholder 3", 381000, 2900000, 5000000, 3600000, "Tall note")
	if ctx.bylineClearOfSiblings(shapes, &coverByline{rect: pptx.RectEmu{X: 381000, Y: 3000000, CX: 5000000, CY: 300000}}) != nil {
		t.Error("byline kept although nothing is left below the sibling")
	}
}
