package pptx

import (
	"fmt"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/testutil"
)

func geometryReport(t *testing.T, sldSz, slideShapes string) *Report {
	t.Helper()
	files := validPPTXFiles()
	files["ppt/presentation.xml"] = strings.Replace(files["ppt/presentation.xml"], `<p:sldIdLst>`, sldSz+`<p:sldIdLst>`, 1)
	if slideShapes != "" {
		files["ppt/slides/slide1.xml"] = strings.Replace(files["ppt/slides/slide1.xml"], `</p:spTree>`, slideShapes+`</p:spTree>`, 1)
	}
	report, err := ValidateOutputBytes(testutil.ZipBytes(t, files))
	if err != nil {
		t.Fatal(err)
	}
	return report
}

// TestOutputValidator_SlideSizeRange: a p:sldSz outside 914400..51206400 EMU is
// blocking (go-slide-creator-0fqtf).
func TestOutputValidator_SlideSizeRange(t *testing.T) {
	for _, tc := range []struct {
		cx, cy  int64
		flagged bool
	}{
		{12192000, 6858000, false},
		{-12192000, -6858000, true},
		{0, 0, true},
		{12192000, 60000000, true},
	} {
		report := geometryReport(t, fmt.Sprintf(`<p:sldSz cx="%d" cy="%d"/>`, tc.cx, tc.cy), "")
		f, ok := findingCodes(report)["OPC_SLIDE_SIZE_INVALID"]
		if ok != tc.flagged || (ok && f.Severity != SeverityBlocking) {
			t.Errorf("%dx%d: flagged=%v (%+v), want %v blocking", tc.cx, tc.cy, ok, f, tc.flagged)
		}
	}
}

// TestOutputValidator_ChromeOffSlide: a page-number box that lies beyond the
// slide's right edge is flagged (go-slide-creator-h29nd).
func TestOutputValidator_ChromeOffSlide(t *testing.T) {
	sp := func(x int64) string {
		return fmt.Sprintf(`<p:sp><p:nvSpPr><p:cNvPr id="9" name="Footer Right"/><p:cNvSpPr/><p:nvPr><p:ph type="sldNum" idx="12"/></p:nvPr></p:nvSpPr><p:spPr><a:xfrm><a:off x="%d" y="4000000"/><a:ext cx="3200400" cy="365125"/></a:xfrm></p:spPr></p:sp>`, x)
	}
	size := `<p:sldSz cx="9144000" cy="6858000"/>`
	if f, ok := findingCodes(geometryReport(t, size, sp(5000000)))["OOXML_CHROME_OFF_SLIDE"]; ok {
		t.Errorf("a box inside the slide flagged: %+v", f)
	}
	f, ok := findingCodes(geometryReport(t, size, sp(8610600)))["OOXML_CHROME_OFF_SLIDE"]
	if !ok || f.Severity != SeverityWarning || f.SlideIndex != 0 {
		t.Errorf("a box beyond the right edge must be flagged as a warning on slide 0, got %+v (found=%v)", f, ok)
	}
}
