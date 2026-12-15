package template

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Test-only temporary templates exercise real layout/master parsing without
// adding side artwork to a shipped template.
// These are collision-geometry controls, not visual approval of a new design.
func TestSyntheticSideArtworkProfileAcrossCanvases(t *testing.T) {
	source, err := os.ReadFile(filepath.Join("..", "..", "templates", "warm-coral.pptx"))
	if err != nil {
		t.Fatal(err)
	}
	for _, canvas := range []struct {
		name string
		w, h int64
	}{
		{"wide", 12192000, 6858000},
		{"four-three", 9144000, 6858000},
		{"portrait", 6858000, 9144000},
		{"ultrawide", 16000000, 6000000},
	} {
		for _, origin := range []string{"master-shape", "layout-picture"} {
			for _, side := range []string{"left", "right"} {
				t.Run(canvas.name+"/"+origin+"/"+side, func(t *testing.T) {
					t.Parallel()
					data := rewriteZipEntry(t, source, "ppt/presentation.xml", func(xml string) string {
						old := `<p:sldSz cx="12192000" cy="6858000"/>`
						if strings.Count(xml, old) != 1 {
							t.Fatal("native canvas declaration missing or duplicated")
						}
						return strings.Replace(xml, old, fmt.Sprintf(`<p:sldSz cx="%d" cy="%d"/>`, canvas.w, canvas.h), 1)
					})
					path := filepath.Join(t.TempDir(), "synthetic-test-only.pptx")
					if err := os.WriteFile(path, data, 0600); err != nil {
						t.Fatal(err)
					}
					baseline := buildProfileAt(t, path)
					base := baseline.ChromeFrame("slideLayout5", false, false)
					width := canvas.w / 6
					x := base.Content.X
					if side == "right" {
						x = base.Content.X + base.Content.CX - width
					}
					name := "SYNTHETIC TEST ONLY side artwork"
					transform := fmt.Sprintf(`<a:xfrm><a:off x="%d" y="0"/><a:ext cx="%d" cy="%d"/></a:xfrm>`, x, width, canvas.h)
					if origin == "master-shape" {
						data = rewriteZipEntry(t, data, "ppt/slideMasters/slideMaster1.xml", func(xml string) string {
							if strings.Count(xml, "</p:spTree>") != 1 {
								t.Fatal("native master shape tree missing or duplicated")
							}
							fixture := `<p:sp><p:nvSpPr><p:cNvPr id="9001" name="` + name + `"/><p:cNvSpPr/><p:nvPr/></p:nvSpPr><p:spPr>` + transform + `<a:prstGeom prst="rect"><a:avLst/></a:prstGeom><a:solidFill><a:schemeClr val="accent1"/></a:solidFill></p:spPr></p:sp>`
							return strings.Replace(xml, "</p:spTree>", fixture+"</p:spTree>", 1)
						})
					} else {
						data = rewriteZipEntry(t, data, "ppt/slideLayouts/slideLayout5.xml", func(xml string) string {
							if strings.Contains(xml, "<p:pic>") || strings.Count(xml, "</p:spTree>") != 1 {
								t.Fatal("native Closing layout changed shape")
							}
							pic := `<p:pic><p:nvPicPr><p:cNvPr id="9002" name="` + name + `"/><p:cNvPicPr/><p:nvPr/></p:nvPicPr><p:blipFill><a:blip/><a:stretch><a:fillRect/></a:stretch></p:blipFill><p:spPr>` + transform + `<a:prstGeom prst="rect"><a:avLst/></a:prstGeom></p:spPr></p:pic>`
							return strings.Replace(xml, "</p:spTree>", pic+"</p:spTree>", 1)
						})
					}
					if err := os.WriteFile(path, data, 0600); err != nil {
						t.Fatal(err)
					}
					profile := buildProfileAt(t, path)
					if profile.TemplateHash == baseline.TemplateHash {
						t.Fatal("temporary artwork mutation did not invalidate profile cache")
					}
					layout := profile.Layout("slideLayout5")
					if layout == nil {
						t.Fatal("native Closing layout missing")
					}
					found := 0
					for _, region := range layout.DecorRegions {
						if region.Name == name {
							found++
							wantOrigin := "master"
							if origin == "layout-picture" {
								wantOrigin = "layout"
							}
							if region.Source != wantOrigin || region.X != x || region.Y != 0 || region.Width != width || region.Height != canvas.h {
								t.Fatalf("native artwork parsing lost source/geometry: %+v", region)
							}
						}
					}
					if found != 1 {
						t.Fatalf("side artwork region count=%d, want1", found)
					}
					padding := min(canvas.w, canvas.h) * 26 / 1000
					for _, bands := range []bool{false, true} {
						frame := profile.ChromeFrame("slideLayout5", bands, bands)
						wantLeft, wantRight := base.Content.X, base.Content.X+base.Content.CX
						if side == "left" {
							wantLeft = x + width + padding
						} else {
							wantRight = x - padding
						}
						if !frame.Fits || frame.Content.X != wantLeft || frame.Content.CX != wantRight-wantLeft {
							t.Fatalf("bands=%v artwork reservation incorrect: %+v; want horizontal span%d..%d", bands, frame, wantLeft, wantRight)
						}
						if bands && (frame.Takeaway.X != wantLeft || frame.Takeaway.CX != wantRight-wantLeft || frame.Source.X != wantLeft || frame.Source.CX != wantRight-wantLeft) {
							t.Fatal("source/takeaway bands do not share artwork-safe span")
						}
					}
				})
			}
		}
	}
}
