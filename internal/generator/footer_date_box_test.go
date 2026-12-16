package generator

import (
	"strings"
	"testing"
)

// A master with no footer placeholders gets an engine-drawn date box, so a long
// client line no longer costs the date (go-slide-creator-0zvip).

const dateBoxDate = "October 2026"

func dateBoxConfig() *FooterConfig {
	cfg := falconFooter()
	cfg.DateText = dateBoxDate
	return cfg
}

func TestFooterDateBoxOnMasterWithoutFooterPlaceholders(t *testing.T) {
	positions := resolveFooterPositionsOnSlide(nil, 12192000, 6858000)
	cfg := dateBoxConfig()
	lay := layoutFooterSlide(positions, cfg, "Arial", 1, nil, 12192000)
	if lay.dateBox == nil || lay.box == nil {
		t.Fatalf("no date box on a placeholder-less master: %+v", lay)
	}
	if lay.box.Offset.X+lay.box.Extent.CX+footerBoxGap > lay.dateBox.Offset.X {
		t.Errorf("line box [%d,+%d] runs into the date box at %d", lay.box.Offset.X, lay.box.Extent.CX, lay.dateBox.Offset.X)
	}
	if lay.pageNum != nil && lay.dateBox.Offset.X+lay.dateBox.Extent.CX > lay.pageNum.box.Offset.X {
		t.Errorf("date box overlaps the page number box")
	}
	xml := generateFooterShapesAvoiding(positions, cfg, 10, "Arial", "", 1, nil, 12192000)
	if !strings.Contains(xml, "Footer Date") || strings.Count(xml, dateBoxDate) != 1 {
		t.Errorf("want the date once, in its own shape:\n%s", xml)
	}
}

func TestFooterDateBoxKeepsDateOutOfTruncation(t *testing.T) {
	positions := resolveFooterPositionsOnSlide(nil, 12192000, 6858000)
	cfg := dateBoxConfig()
	lay := layoutFooterSlide(positions, cfg, "Arial", 1, nil, 12192000)
	if lay.dateBox == nil {
		t.Fatal("no date box")
	}
	box := footerLineBox{slideIndex: 1, widthEMU: lay.box.Extent.CX, fontName: "Arial", dateless: true}
	if fit := resolveFooterLine(cfg, []footerLineBox{box}, "Arial"); len(fit.outcomes) != 0 {
		t.Errorf("a date that has its own box must not be reported truncated: %+v", fit.outcomes)
	}
}

func TestFooterDateBoxClearsObstacles(t *testing.T) {
	positions := resolveFooterPositionsOnSlide(nil, 12192000, 6858000)
	dt := positions["type:dt"]
	// Artwork over the middle of the footer band.
	art := footerObstacle{name: "logo", box: transformXML{
		Offset: offsetXML{X: 5000000, Y: dt.Offset.Y},
		Extent: extentXML{CX: 600000, CY: dt.Extent.CY},
	}}
	lay := layoutFooterSlide(positions, dateBoxConfig(), "Arial", 1, []footerObstacle{art}, 12192000)
	for name, b := range map[string]*transformXML{"line": lay.box, "date": lay.dateBox} {
		if b != nil && footerBoxesOverlap(*b, art.box) {
			t.Errorf("%s box overlaps the artwork", name)
		}
	}
}

func TestFooterDateStaysInLineOnTemplateFooter(t *testing.T) {
	// A slot the template declares is never split: the date stays in the line.
	declared := map[string]*transformXML{
		"type:dt":     {Offset: offsetXML{X: 457200, Y: 6400000}, Extent: extentXML{CX: 3200400, CY: 365125}},
		"type:sldNum": {Offset: offsetXML{X: 8610600, Y: 6400000}, Extent: extentXML{CX: 3200400, CY: 365125}},
	}
	if lay := layoutFooterSlide(declared, dateBoxConfig(), "Arial", 1, nil, 12192000); lay.dateBox != nil {
		t.Errorf("a template-declared footer got an engine date box")
	}
}
