package generator

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/testutil"
	"github.com/sebahrens/json2pptx/internal/textfit"
)

// A divider title whose face is host-dependent (a designer template's Lora in
// its narrow rail box) split ordinary words mid-word, as BOTTLENEC / K AND and
// COMMITTIN / G TO SCALE did at 43.5pt: the longest-word guard measured the
// title in its Liberation Sans stand-in with a 3% margin
// (go-slide-creator-akues). studio-rail's divider is a 1.6in rail, the
// narrowest shipped title box, so only short words fit at the 28pt floor.
var dividerTitles = map[string]string{
	"Test the plan and scale it up": "scale",
	"Prove the model before scale":  "before",
}

func generateRailDivider(t *testing.T, title string) (string, []patterns.FitFinding) {
	t.Helper()
	tpl := "../../templates/studio-rail.pptx"
	if _, err := os.Stat(tpl); err != nil {
		t.Skipf("studio-rail template not found: %v", err)
	}
	out := filepath.Join(t.TempDir(), "divider.pptx")
	result, _, err := generateSinglePass(context.Background(), GenerationRequest{
		TemplatePath: tpl, OutputPath: out, ExcludeTemplateSlides: true,
		Slides: []SlideSpec{{LayoutID: "slideLayout4", Content: []ContentItem{
			{PlaceholderID: "title", Type: ContentSectionTitle, Value: title},
			{PlaceholderID: "section_number", Type: ContentSectionTitle, Value: "01"},
		}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return out, result.FitFindings
}

func TestRailDividerKeepsLongestWordWhole(t *testing.T) {
	sizeRE := regexp.MustCompile(`<a:rPr[^>]*\bsz="(\d+)"`)
	lstSizeRE := regexp.MustCompile(`<a:defRPr[^>]*\bsz="(\d+)"`)
	for title, word := range dividerTitles {
		t.Run(word, func(t *testing.T) {
			out, findings := generateRailDivider(t, title)
			for _, f := range findings {
				if f.Code == patterns.ErrCodeTitleTruncated {
					t.Fatalf("divider title refused, want it to fit at >= 28pt: %+v", f)
				}
			}
			slide := testutil.ReadZipEntryString(t, out, "ppt/slides/slide1.xml")
			titleXML := slide[:strings.Index(slide, `name="Section Number"`)]
			m := sizeRE.FindStringSubmatch(titleXML)
			if m == nil {
				// In authored case the title fits at the inherited size: no
				// autofit run size is written, so the inherited one applies.
				m = lstSizeRE.FindStringSubmatch(titleXML)
			}
			if m == nil {
				t.Fatal("divider title has no explicit run or list size")
			}
			sz, _ := strconv.Atoi(m[1])
			if sz < SectionTitleMinHPt {
				t.Fatalf("divider title at %d hpt, below the %d floor", sz, SectionTitleMinHPt)
			}
			// The line width the box gives its text (default insets, no
			// margins) must hold the authored-case, tracked word with the
			// renderer slack the shape writer leaves a host-dependent face.
			const boxW, insets = 1463040, 2 * 91440
			need, ok := pptx.WordLineNeedEMU(word, "Lora", float64(sz)/100, false, 150)
			if !ok {
				t.Skip("no measurement font")
			}
			if need > boxW-insets {
				t.Errorf("%s needs %d EMU at %d hpt, the line holds %d", word, need, sz, boxW-insets)
			}
		})
	}
}

// TestRailDividerRenderedLineBoundaries renders the divider and checks
// that the rendered lines keep BOTTLENECK and COMMITTING whole, rather than
// trusting the written font size.
func TestRailDividerRenderedLineBoundaries(t *testing.T) {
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
	for title, word := range dividerTitles {
		t.Run(word, func(t *testing.T) {
			out, _ := generateRailDivider(t, title)
			dir := filepath.Dir(out)
			cmd := exec.Command(soffice, "-env:UserInstallation=file://"+filepath.Join(dir, "lo"), "--headless", "--convert-to", "pdf", "--outdir", dir, out) // #nosec G204 -- soffice from PATH converting a test-owned temp file.
			if b, err := cmd.CombinedOutput(); err != nil {
				t.Skipf("soffice failed: %v: %s", err, b)
			}
			text, err := exec.Command(pdftotext, "-layout", filepath.Join(dir, "divider.pdf"), "-").Output() // #nosec G204 -- pdftotext from PATH reading a test-owned temp file.
			if err != nil {
				t.Fatal(err)
			}
			whole := false
			for _, line := range strings.Split(string(text), "\n") {
				for _, w := range strings.Fields(line) {
					if strings.EqualFold(w, word) {
						whole = true
					}
				}
			}
			if !whole {
				t.Errorf("rendered divider lines do not keep %s on one line:\n%s", word, text)
			}
		})
	}
}

// A renderer without the designer face (CI's LibreOffice has no Lora) draws the
// divider title in a wider stand-in, up to 16% wider than its metrics: "before"
// fitted the 1.6in rail by 1.5pt and wrapped as "befor" / "e". The floor holds
// the size, so the title's side insets give the room: the written text area
// must hold the widest word in Liberation Sans Bold with StandInWordFitSlack.
func TestRailDividerTextAreaHoldsStandInWord(t *testing.T) {
	out, _ := generateRailDivider(t, "Prove the model before scale")
	slide := testutil.ReadZipEntryString(t, out, "ppt/slides/slide1.xml")
	titleXML := slide[:strings.Index(slide, `name="Section Number"`)]
	m := regexp.MustCompile(`<a:bodyPr[^>]*\blIns="(\d+)"[^>]*\brIns="(\d+)"`).FindStringSubmatch(titleXML)
	if m == nil {
		t.Fatalf("divider title keeps the default insets although the stand-in word needs more room:\n%s", titleXML)
	}
	l, _ := strconv.Atoi(m[1])
	r, _ := strconv.Atoi(m[2])
	raw, err := textfit.MeasureStyledLineWidth("before", "Liberation Sans", 28, true)
	if err != nil {
		t.Skip("no measurement font")
	}
	need := int(float64(raw) * pptx.StandInWordFitSlack)
	if got := 1463040 - l - r; got < need {
		t.Errorf("text area %d EMU < stand-in need %d EMU for \"before\"", got, need)
	}
}

func TestDetectSectionTitleFloorRefusesUnbreakableWord(t *testing.T) {
	in := TitleFitInput{
		WidthEMU: 4179570, HeightEMU: 3377354, FontName: "Lora",
		Style: template.InheritedTextStyle{SizeHPt: 5400, CapsAll: true, SpcHPt: 150},
	}
	in.Title = "Diagnose the bottleneck and choose the model"
	if f := DetectSectionTitleFloor("/slides/0/content/0", in); f != nil {
		t.Fatalf("ordinary divider words fit at 28pt: %+v", f)
	}
	in.Title = "The Donaudampfschifffahrtsgesellschaft plan"
	f := DetectSectionTitleFloor("/slides/0/content/0", in)
	if f == nil || f.Code != patterns.ErrCodeTitleTruncated || f.Action != "shrink_or_split" {
		t.Fatalf("a word wider than the divider at 28pt must be reported: %+v", f)
	}
	if !strings.Contains(f.Message, "DONAUDAMPFSCHIFFFAHRTSGESELLSCHAFT") {
		t.Errorf("refusal must name the word that breaks: %q", f.Message)
	}
	if got := f.Fix.Params["max_chars"]; got != len("The") {
		t.Errorf("max_chars = %v, want the text before the word (3)", got)
	}
}
