package generator

import (
	"strings"
	"testing"
)

func foldInput(subType ContentType) []ContentItem {
	return []ContentItem{
		{PlaceholderID: "title", Type: ContentTitleSlideTitle, Value: "Automate first"},
		{PlaceholderID: "subtitle", Type: subType, Value: "Steering committee"},
	}
}

// A title-only cover has no slot for the subtitle: it joins the title as a
// second line, with an info finding, instead of being refused
// (go-slide-creator-uwqwp).
func TestFoldSubtitleIntoTitleOnTitleOnlyCover(t *testing.T) {
	shapes := []shapeXML{makeShape("Title 1", "title", intPtr(0), 400000, 1000000, 8000000, 1000000)}
	ctx := &singlePassContext{}
	slide := &slideXML{}
	slide.CommonSlideData.ShapeTree.Shapes = shapes

	out := ctx.foldSubtitleIntoTitle(newPlaceholderResolver(shapes, "slideLayout14"), slide, foldInput(ContentTitleSlideTitle), "slideLayout14", 0)
	if len(out) != 1 {
		t.Fatalf("content = %d items, want the subtitle folded into the title", len(out))
	}
	if got, _ := out[0].Value.(string); got != "Automate first\nSteering committee" {
		t.Errorf("title = %q, want the subtitle as a second line", got)
	}
	if len(ctx.fitFindings) != 1 || !strings.Contains(ctx.fitFindings[0].Message, "no subtitle slot") {
		t.Errorf("findings = %+v, want one info finding naming the fold", ctx.fitFindings)
	}
}

// A body placeholder on the cover keeps serving as the subtitle slot.
func TestFoldSubtitleLeavesCoverWithSubtitleSlot(t *testing.T) {
	shapes := []shapeXML{
		makeShape("Title 1", "title", intPtr(0), 400000, 1000000, 8000000, 1000000),
		makeShape("Subtitle 2", "subTitle", intPtr(1), 400000, 2200000, 8000000, 600000),
	}
	ctx := &singlePassContext{}
	slide := &slideXML{}
	slide.CommonSlideData.ShapeTree.Shapes = shapes

	out := ctx.foldSubtitleIntoTitle(newPlaceholderResolver(shapes, "slideLayout1"), slide, foldInput(ContentTitleSlideTitle), "slideLayout1", 0)
	if len(out) != 2 || len(ctx.fitFindings) != 0 {
		t.Errorf("content = %d items, findings = %d: a cover with a subtitle slot must be left alone", len(out), len(ctx.fitFindings))
	}
}
