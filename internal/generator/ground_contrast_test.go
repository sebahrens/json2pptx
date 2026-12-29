package generator

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/types"
)

func TestGroundDiffers(t *testing.T) {
	dark := template.NewGround([]byte(`<p:sldLayout/>`), []byte(`<p:sldMaster><p:cSld><p:spTree><p:sp><p:spPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="100" cy="50"/></a:xfrm><a:solidFill><a:srgbClr val="101040"/></a:solidFill></p:spPr></p:sp></p:spTree></p:cSld></p:sldMaster>`), "", "", nil, []types.ThemeColor{{Name: "lt1", RGB: "#FFFFFF"}}, 100, 100)
	on, ok := dark.Under(10, 10, 50, 20)
	if !ok || !groundDiffers(on, "#FFFFFF") {
		t.Errorf("a dark band on a white page: ok=%v tone=%s", ok, on.Color.Hex())
	}
	off, ok := dark.Under(10, 70, 50, 20)
	if !ok || groundDiffers(off, "#FFFFFF") {
		t.Errorf("the page below the band must be left to the page passes: ok=%v tone=%s", ok, off.Color.Hex())
	}
}

func TestEngineTextOnGroundKeepsOpaqueFills(t *testing.T) {
	opaque := []byte(`<p:sp><p:spPr><a:solidFill><a:srgbClr val="EEEEEE"/></a:solidFill></p:spPr></p:sp>`)
	tint := []byte(`<p:sp><p:spPr><a:solidFill><a:srgbClr val="000000"><a:alpha val="5000"/></a:srgbClr></a:solidFill></p:spPr></p:sp>`)
	if !hasOpaqueFill(opaque, nil) || hasOpaqueFill(tint, nil) {
		t.Error("only a fill that hides the ground counts as the text's own surface")
	}
}
