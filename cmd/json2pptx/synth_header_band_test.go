package main

import (
	"context"
	"encoding/json"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/testutil"
)

// A title on a synthesized layout reads on the band under it and keeps clear
// of the logo, whether the band is drawn by the base layout or by its master
// (go-slide-creator-29xk2): the dark master title ink is replaced by one that
// reads on the navy header, and the title box starts right of the logo.
func TestSynthesizedTitleReadsOnHeaderBandAndClearsLogo(t *testing.T) {
	for _, where := range []string{"layout", "master"} {
		t.Run(where, func(t *testing.T) {
			slides := []map[string]any{
				{"layout_id": "content", "content": []any{bigText("title", "BAND-TITLE"), bigText("body", "BAND-BODY")}},
				{"layout_id": "blank-title", "content": []any{bigText("title", "BAND-CANVAS")}},
			}
			raw, err := json.Marshal(map[string]any{"template": "blank", "output_filename": "band-out.pptx", "slides": slides})
			if err != nil {
				t.Fatal(err)
			}
			var input PresentationInput
			if err := json.Unmarshal(raw, &input); err != nil {
				t.Fatal(err)
			}
			res, cleanup, err := RunPresentation(context.Background(), &input, RenderOptions{
				OutputDir: t.TempDir(), StrictFit: "off",
				ResolvedTemplatePath: testutil.BlankTemplate(t, testutil.BlankTemplateOptions{HeaderBand: where, HeaderLogo: true, MasterPlaceholders: true}),
			})
			if cleanup != nil {
				defer cleanup()
			}
			if err != nil {
				t.Fatalf("render: %v", err)
			}
			data, err := os.ReadFile(res.OutputPath)
			if err != nil {
				t.Fatal(err)
			}
			pkg := readBigPackage(t, data)
			const slideW, slideH = 12192000, 6858000
			logoRight := int64(slideW/30 + slideW/12)
			offRe := regexp.MustCompile(`<a:off x="(\d+)" y="(\d+)"`)
			for _, n := range []string{"ppt/slides/slide1.xml", "ppt/slides/slide2.xml"} {
				xml := string(pkg.files[n])
				sp := ""
				for _, part := range strings.Split(xml, "<p:sp>") {
					if strings.Contains(part, `<p:ph type="title"`) {
						sp = part
					}
				}
				if sp == "" {
					t.Fatalf("%s: no title shape", n)
				}
				if !strings.Contains(sp, `srgbClr val="FFFFFF"`) {
					t.Errorf("%s: the title ink is not white on the navy band:\n%s", n, sp)
				}
				m := offRe.FindStringSubmatch(sp)
				if m == nil {
					t.Fatalf("%s: the title carries no position", n)
				}
				if x, _ := strconv.ParseInt(m[1], 10, 64); x < logoRight {
					t.Errorf("%s: the title starts at %d, under the logo that ends at %d", n, x, logoRight)
				}
			}
		})
	}
}
