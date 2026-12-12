package generator

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/sebahrens/json2pptx/internal/patterns"
)

func rawBox(id int, y, cy int64) []byte {
	return []byte(fmt.Sprintf(`<p:sp xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"><p:nvSpPr><p:cNvPr id="%d" name="Exhibit row"/><p:cNvSpPr/><p:nvPr/></p:nvSpPr><p:spPr><a:xfrm><a:off x="1000000" y="%d"/><a:ext cx="6000000" cy="%d"/></a:xfrm><a:prstGeom prst="rect"><a:avLst/></a:prstGeom><a:solidFill><a:srgbClr val="808080"/></a:solidFill></p:spPr></p:sp>`, id, y, cy))
}

// Drawn content that reaches into the footer band is reported once per slide
// (go-slide-creator-jw11a); content above it is silent.
func TestContentOverChromeFinding(t *testing.T) {
	for _, tc := range []struct {
		name   string
		y, cy  int64
		expect bool
	}{
		{"clear of the footer", 1800000, 2000000, false},
		{"crosses the footer band", 4800000, 1900000, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result, err := Generate(context.Background(), GenerationRequest{
				TemplatePath: "../../templates/midnight-blue.pptx", OutputPath: filepath.Join(t.TempDir(), "o.pptx"), ExcludeTemplateSlides: true,
				Footer: &FooterConfig{Enabled: true, LeftText: "Chrome sentinel"},
				Slides: []SlideSpec{{LayoutID: "slideLayout2", RawShapeXML: [][]byte{rawBox(900, tc.y, tc.cy)}}},
			})
			if err != nil {
				t.Fatal(err)
			}
			if got := hasFinding(result.FitFindings, patterns.ErrCodeContentOverChrome, ""); got != tc.expect {
				t.Fatalf("CONTENT_OVER_CHROME reported=%v, want %v (findings %+v)", got, tc.expect, result.FitFindings)
			}
		})
	}
}
