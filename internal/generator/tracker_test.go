package generator

import (
	"context"
	"encoding/xml"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestPlaceTitleTrackerTypography pins chrome.tracker's spec
// (go-slide-creator-r3gsw): 10pt authored case, +8% letter-spacing, accent1, in its own
// band 6pt above the title.
func TestPlaceTitleTrackerTypography(t *testing.T) {
	slide := &slideXML{}
	slide.CommonSlideData.ShapeTree.Shapes = []shapeXML{eyebrowTestTitle(1800000)}
	if err := (&singlePassContext{}).placeTitleTracker(slide, "Market context", "title"); err != nil {
		t.Fatal(err)
	}
	shapes := slide.CommonSlideData.ShapeTree.Shapes
	if len(shapes) != 2 {
		t.Fatalf("got %d shapes, want title plus tracker", len(shapes))
	}
	title, tracker := shapes[0], shapes[1]
	if tracker.NonVisualProperties.ConnectionNonVisual.Name != "Section Tracker" {
		t.Errorf("tracker shape name = %q", tracker.NonVisualProperties.ConnectionNonVisual.Name)
	}
	run := tracker.TextBody.Paragraphs[0].Runs[0]
	rp := run.RunProperties
	if run.Text != "Market context" || rp.FontSize != "1000" || rp.Caps != "none" || rp.Spacing != "80" || rp.Bold != "" {
		t.Errorf("tracker run = %q %+v, want 10pt authored case spc=80 regular", run.Text, rp)
	}
	if want := `<a:solidFill><a:schemeClr val="accent1"/></a:solidFill><a:latin typeface="+mn-lt"/>`; rp.Inner != want {
		t.Errorf("tracker ink = %s, want accent1 body font", rp.Inner)
	}
	gap := title.ShapeProperties.Transform.Offset.Y - (tracker.ShapeProperties.Transform.Offset.Y + tracker.ShapeProperties.Transform.Extent.CY)
	if gap != eyebrowGapEMU {
		t.Errorf("gap above title = %d EMU, want 6pt (%d)", gap, eyebrowGapEMU)
	}
	if title.ShapeProperties.Transform.Offset.Y+title.ShapeProperties.Transform.Extent.CY != 200000+1800000 {
		t.Error("the tracker band moved the title's bottom edge")
	}
}

// A title too short to give up the band keeps its height and copy: the
// tracker is optional chrome and must not fold into the title.
func TestPlaceTitleTrackerSkipsShortTitle(t *testing.T) {
	slide := &slideXML{}
	slide.CommonSlideData.ShapeTree.Shapes = []shapeXML{eyebrowTestTitle(150000)}
	if err := (&singlePassContext{}).placeTitleTracker(slide, "Market context", "title"); err != nil {
		t.Fatal(err)
	}
	shapes := slide.CommonSlideData.ShapeTree.Shapes
	if len(shapes) != 1 || len(shapes[0].TextBody.Paragraphs) != 1 {
		t.Fatalf("short title changed: %d shapes, %d paragraphs", len(shapes), len(shapes[0].TextBody.Paragraphs))
	}
}

func TestHarborTrackerRenderedClearOfLogo(t *testing.T) {
	if testing.Short() {
		t.Skip("renders with LibreOffice")
	}
	soffice, err := exec.LookPath("soffice")
	if err != nil {
		t.Skip("soffice not installed")
	}
	pdftotext, err := exec.LookPath("pdftotext")
	if err != nil {
		t.Skip("pdftotext not installed")
	}
	const question = "Who owns the case when the customer calls back after service has been restored and the original team has gone offline?"
	for _, tc := range []struct {
		name, section string
		wantTracker   bool
	}{
		{"long", question, false},
		{"short", "Service ownership", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			out := filepath.Join(dir, "tracker.pptx")
			tpl := "../../templates/harbor-artwork.pptx"
			_, sectionLayout := coverLayouts(t, tpl)
			slides := []SlideSpec{{LayoutID: sectionLayout, Content: []ContentItem{
				{PlaceholderID: "title", Type: ContentSectionTitle, Value: tc.section},
			}}}
			for i, title := range []string{"Handover process", "Current versus proposed", "Approve the handover policy"} {
				slides = append(slides, SlideSpec{LayoutID: []string{"slideLayout9", "slideLayout11", "slideLayout9"}[i], Tracker: tc.section, Content: []ContentItem{
					{PlaceholderID: "title", Type: ContentText, Value: title},
				}})
			}
			if _, err := Generate(context.Background(), GenerationRequest{TemplatePath: tpl, OutputPath: out, ExcludeTemplateSlides: true, Slides: slides}); err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command(soffice, "-env:UserInstallation=file://"+filepath.Join(dir, "lo"), "--headless", "--convert-to", "pdf", "--outdir", dir, out) // #nosec G204 -- converts a test-owned deck.
			if data, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("LibreOffice: %v: %s", err, data)
			}
			data, err := exec.Command(pdftotext, "-bbox", filepath.Join(dir, "tracker.pdf"), "-").Output() // #nosec G204 -- reads a test-owned PDF.
			if err != nil {
				t.Fatal(err)
			}
			var doc struct {
				Pages []struct {
					Words []struct {
						Text string  `xml:",chardata"`
						XMax float64 `xml:"xMax,attr"`
						YMin float64 `xml:"yMin,attr"`
					} `xml:"word"`
				} `xml:"body>doc>page"`
			}
			if err := xml.Unmarshal(data, &doc); err != nil || len(doc.Pages) != len(slides) {
				t.Fatalf("PDF word positions: %v, %d pages", err, len(doc.Pages))
			}
			for i, page := range doc.Pages {
				var words []string
				for _, word := range page.Words {
					words = append(words, word.Text)
					// Master Brand begins at x=792pt. The tracker is in the first
					// 50pt vertically and each tracker word must end before it.
					if i > 0 && word.YMin < 50 && (word.Text == "Service" || word.Text == "ownership") && word.XMax >= 792 {
						t.Errorf("slide %d tracker word %q crosses the logo at x=%g", i+1, word.Text, word.XMax)
					}
				}
				found := strings.Contains(strings.ToLower(strings.Join(words, " ")), strings.ToLower(tc.section))
				if want := i == 0 || tc.wantTracker; found != want {
					t.Errorf("slide %d contains section title = %v, want %v (%v)", i+1, found, want, words)
				}
			}
		})
	}
}
