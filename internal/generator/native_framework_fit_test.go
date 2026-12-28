package generator

import (
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/types"
)

func TestNativeFrameworkSparseContentShrinksAndReports(t *testing.T) {
	bounds := types.BoundingBox{X: 100000, Y: 200000, Width: 10515600, Height: 5200000}
	cases := []struct {
		kind   string
		panels []nativePanelData
		meta   houseDiagramMeta
	}{
		{"swot", []nativePanelData{{title: "Strengths", body: "- Fast"}, {title: "Weaknesses", body: "- Slow"}, {title: "Opportunities", body: "- New"}, {title: "Threats", body: "- Cost"}}, houseDiagramMeta{}},
		{"pestel", []nativePanelData{{title: "Political", body: "- Policy"}, {title: "Economic", body: "- Growth"}, {title: "Social", body: "- Trust"}, {title: "Technology", body: "- AI"}, {title: "Environment", body: "- Energy"}, {title: "Legal", body: "- Rules"}}, houseDiagramMeta{}},
		{"kpi_dashboard", []nativePanelData{{title: "Revenue", value: "$21M", body: "+17%"}, {title: "Customers", value: "1,250", body: "+8%"}, {title: "NPS", value: "72", body: "+5"}, {title: "Churn", value: "2.1%", body: "-0.3%"}}, houseDiagramMeta{}},
		{"house_diagram", []nativePanelData{{title: "Vision"}, {title: "Growth", body: "- Improve"}, {title: "Quality", body: "- Maintain"}, {title: "People", body: "- Develop"}, {title: "Values"}}, houseDiagramMeta{floors: []houseFloorMeta{{floorType: "parallel", sectionCount: 3}}}},
	}
	for _, tc := range cases {
		t.Run(tc.kind, func(t *testing.T) {
			got, f := fitNativeFrameworkAt(tc.kind, bounds, tc.panels, tc.meta, "", nativeDiagramSite{slideIndex: 1, path: "/slides/1/content/3"})
			// go-slide-creator-2ul0b: SWOT and PESTEL fill the region; the
			// other frameworks are content-sized.
			if fills := tc.kind == "swot" || tc.kind == "pestel"; fills && got != bounds {
				t.Fatalf("diagram does not fill its region: %+v, want %+v", got, bounds)
			} else if !fills && (got.Height >= bounds.Height || got.Height <= 0) {
				t.Fatalf("diagram not content-sized: height=%d, original=%d", got.Height, bounds.Height)
			}
			// go-slide-creator-e17xy: hung from the placeholder top (the body
			// line), not centred as a floating band.
			if got.Width != bounds.Width || got.X != bounds.X || got.Y != bounds.Y {
				t.Fatalf("diagram not top-anchored within original width: %+v", got)
			}
			if f == nil {
				t.Fatalf("want one sparse finding, got %+v", f)
			}
			if f.Code != patterns.ErrCodeSparseLayout || f.Pattern != tc.kind || f.Path != "/slides/1/content/3" || f.Fix == nil || f.Fix.Kind != "add_detail_or_resize" {
				t.Fatalf("wrong actionable finding: %+v", f)
			}
		})
	}
}

func TestNativeFrameworkDenseContentKeepsBoundsAndNoSparseFinding(t *testing.T) {
	bounds := types.BoundingBox{X: 100000, Y: 200000, Width: 10515600, Height: 3600000}
	dense := strings.Repeat("- A substantial point about operational priorities and expected outcomes\n", 22)
	cases := []struct {
		kind   string
		panels []nativePanelData
		meta   houseDiagramMeta
	}{
		{"swot", []nativePanelData{{title: "Strengths", body: dense}, {title: "Weaknesses", body: "Short"}, {title: "Opportunities", body: "Short"}, {title: "Threats", body: "Short"}}, houseDiagramMeta{}},
		{"pestel", []nativePanelData{{title: "Political", body: dense}, {title: "Economic", body: "Short"}, {title: "Social", body: "Short"}, {title: "Technology", body: "Short"}, {title: "Environment", body: "Short"}, {title: "Legal", body: "Short"}}, houseDiagramMeta{}},
		{"kpi_dashboard", []nativePanelData{{title: "Revenue", value: strings.Repeat("very long metric ", 80), body: "Increasing"}}, houseDiagramMeta{}},
		{"house_diagram", []nativePanelData{{title: "Vision"}, {title: "Growth", body: dense}, {title: "Values"}}, houseDiagramMeta{floors: []houseFloorMeta{{floorType: "single", sectionCount: 1}}}},
	}
	for _, tc := range cases {
		t.Run(tc.kind, func(t *testing.T) {
			got, f := fitNativeFrameworkAt(tc.kind, bounds, tc.panels, tc.meta, "", nativeDiagramSite{slideIndex: 0, path: "/slides/0/content/0"})
			if got != bounds {
				t.Errorf("dense diagram shrank: got %+v, want %+v", got, bounds)
			}
			if f != nil {
				t.Errorf("dense diagram reported sparse: %+v", f)
			}
		})
	}
}

func TestNativeFrameworkInvalidBoundsPreserved(t *testing.T) {
	bounds := types.BoundingBox{Width: 0, Height: 100}
	got, f := fitNativeFrameworkAt("pestel", bounds, []nativePanelData{{title: "Political"}}, houseDiagramMeta{}, "", nativeDiagramSite{slideIndex: 0, path: "/slides/0/content/0"})
	if got != bounds {
		t.Fatalf("invalid bounds changed: %+v", got)
	}
	if f != nil {
		t.Fatalf("invalid bounds emitted findings: %+v", f)
	}
}

func TestNativeFrameworkEmptyKPIReportsSparse(t *testing.T) {
	bounds := types.BoundingBox{Width: 8000000, Height: 4000000}
	got, f := fitNativeFrameworkAt("kpi_dashboard", bounds, []nativePanelData{{}}, houseDiagramMeta{}, "", nativeDiagramSite{slideIndex: 0, path: "/slides/0/content/0"})
	if got.Height >= bounds.Height {
		t.Fatalf("empty KPI did not shrink: %+v", got)
	}
	if f == nil || f.Code != patterns.ErrCodeSparseLayout || f.OverflowRatio != 0 {
		t.Fatalf("empty KPI did not produce zero-ink sparse finding: %+v", f)
	}
}

func TestNativeFrameworkSkewedContentUsesAverageInk(t *testing.T) {
	// One busy quadrant must not mask three near-empty ones. The painted card
	// height follows the busiest quadrant, but sparse detection estimates
	// visible text area across all four equally wide quadrants.
	bounds := types.BoundingBox{Width: 8000000, Height: 4200000}
	panels := []nativePanelData{
		{title: "Strengths", body: strings.Repeat("- Detailed strength supporting the strategy\n", 5)},
		{title: "Weaknesses"}, {title: "Opportunities"}, {title: "Threats"},
	}
	_, f := fitNativeFrameworkAt("swot", bounds, panels, houseDiagramMeta{}, "", nativeDiagramSite{slideIndex: 0, path: "/slides/0/content/0"})
	if f == nil || f.OverflowRatio >= sparseLayoutThreshold {
		t.Fatalf("skewed diagram should report sparse ink, got %+v", f)
	}
}

func TestNativeFrameworkPESTELTwoBulletsPreserveBodyFont(t *testing.T) {
	// Regression: sizing from line count alone made two 11pt bullets fit only
	// after PowerPoint autofit reduced them to 8.6pt. Include their 6pt
	// paragraph spacing and indentation in the geometry budget.
	panels := []nativePanelData{
		{title: "Political", body: "- Trade policies\n- Government stability"},
		{title: "Economic", body: "- Interest rates\n- Inflation trends"},
		{title: "Social", body: "- Remote work adoption\n- Demographic shifts"},
		{title: "Technological", body: "- AI advancement\n- Cloud computing"},
		{title: "Environmental", body: "- Carbon regulations\n- Sustainability demand"},
		{title: "Legal", body: "- Data privacy laws\n- IP protection"},
	}
	bounds := types.BoundingBox{Width: 10803850, Height: 3600000}
	fit, _ := fitNativeFrameworkAt("pestel", bounds, panels, houseDiagramMeta{}, "", nativeDiagramSite{slideIndex: 0, path: "/slides/0/content/1"})
	cellW := (fit.Width - 2*pestelGap) / 3
	cellH := (fit.Height - pestelGap) / 2
	headerH := int64(float64(cellH) * pestelHeaderHeightRatio)
	for _, p := range panels {
		headerH = max(headerH, taxonomyTitleHeight(p.title, cellW, pestelBodyInset, pestelHeaderFontSize, ""))
	}
	bodyH := cellH - headerH
	for _, p := range panels {
		width := measureWidthEMU(cellW, pestelBodyInset, pestelBodyInset) - 24*int64(types.EMUPerPoint)
		textH := panelTextHeightEMU(panelBodyParagraphTexts(p.body, pestelBodyFontSize), "", width, pestelBodyFontSize, panelBulletSpaceAfter)
		if bodyH < textH+2*pestelBodyInset {
			t.Errorf("%s body allows %d EMU, needs %d at authored 11pt", p.title, bodyH, textH+2*pestelBodyInset)
		}
	}
}

// go-slide-creator-2ul0b: a grid with room sets its text one step up; one
// without keeps the 14/12pt pair.
func TestFrameworkGridsGrowTypeOnlyWithRoom(t *testing.T) {
	bounds := types.BoundingBox{Width: 10881360, Height: 4800000}
	for _, tc := range []struct {
		bullets    int
		head, body int
	}{{2, 1600, 1400}, {9, 1400, 1200}} {
		body := strings.TrimSpace(strings.Repeat("- A substantial point about operational priorities\n", tc.bullets))
		var panels []nativePanelData
		for _, title := range []string{"Political", "Economic", "Social", "Technology", "Environment", "Legal"} {
			panels = append(panels, nativePanelData{title: title, body: body})
		}
		if head, got := swotTypeSizes(panels[:4], (bounds.Width-swotGap)/2, (bounds.Height-swotGap)/2); head != tc.head || got != tc.body {
			t.Errorf("swot with %d bullets: sizes %d/%d, want %d/%d", tc.bullets, head, got, tc.head, tc.body)
		}
		if l := layoutPESTEL(panels, bounds, ""); l.headerSize != tc.head || l.bodySize != tc.body {
			t.Errorf("pestel with %d bullets: sizes %d/%d, want %d/%d", tc.bullets, l.headerSize, l.bodySize, tc.head, tc.body)
		}
	}
}
