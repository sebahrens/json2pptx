package generator

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/textfit"
)

// A title kept at the layout's size in a short box joins the deck's title
// family, so it shrinks with a title that had to (go-slide-creator-32fzf).
func TestPinnedTitleIsRecorded(t *testing.T) {
	var got []contentTitleRecord
	shape := &shapeXML{ShapeProperties: shapePropertiesXML{Transform: &transformXML{Extent: extentXML{CX: 8000000, CY: 400000}}}}
	cfg := autofitConfig{contentTitle: &contentTitleCfg{record: func(r contentTitleRecord) { got = append(got, r) }, slideNum: 3, shapeID: 2}}
	recordPinnedTitle(shape, textfit.Params{FontSizeHPt: 3200}, &cfg)
	if len(got) != 1 || got[0].sizeHPt != 3200 || got[0].startHPt != 3200 || got[0].slideNum != 3 || got[0].boxCY != 400000 {
		t.Fatalf("records = %+v", got)
	}
}
