package main

import (
	"context"
	"encoding/xml"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sebahrens/json2pptx/internal/render"
)

// The unit-level checks use OOXML and the measured finding. This opt-in
// regression verifies the same slides in the headless preview renderer.
func TestRailHeadlinePreviewGeometry(t *testing.T) {
	if os.Getenv("JSON2PPTX_RAIL_PREVIEW") == "" {
		t.Skip("set JSON2PPTX_RAIL_PREVIEW=1 to check LibreOffice text positions")
	}
	pdftotext, err := exec.LookPath("pdftotext")
	if err != nil {
		t.Fatal(err)
	}
	pilot := railHeadlineFixture(t)
	approval, err := os.ReadFile(filepath.Join("testdata", "rail-headlines", "approval.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	mc := newTestMC(t)
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Second)
	defer cancel()
	pilotTitle := "The pilot cut cycle time by three days"
	for _, tc := range []struct {
		name, spec, title  string
		side               bool
		minLines, maxLines int
	}{
		{"pinned rail", pinnedRailHeadline(pilot, "Content Tall Rail"), pilotTitle, true, 6, 8},
		{"automatic", pilot, pilotTitle, false, 1, 1},
		{"pinned top", pinnedRailHeadline(pilot, "Content Top Title"), pilotTitle, false, 1, 1},
		{"short rail", strings.Replace(pilot, pilotTitle, "Pilot cuts delays", 1), "Pilot cuts delays", true, 2, 3},
		{"approval", string(approval), "Approve the pilot expansion", false, 1, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result := renderDeckSpecCall(t, mc, map[string]any{"spec": tc.spec})
			pdf := filepath.Join(t.TempDir(), "slide.pdf")
			if err := render.ExportPDFContext(ctx, result.PptxPath, pdf); err != nil {
				t.Fatal(err)
			}
			raw, err := exec.CommandContext(ctx, pdftotext, "-bbox-layout", pdf, "-").Output() //nolint:gosec // discovered Poppler executable and local test output
			if err != nil {
				t.Fatal(err)
			}
			var page struct {
				Lines []railPreviewLine `xml:"body>doc>page>flow>block>line"`
			}
			if err := xml.Unmarshal(raw, &page); err != nil {
				t.Fatal(err)
			}
			var headline []string
			for _, line := range page.Lines {
				if (tc.side && line.X < 160 && line.Y < 300) || (!tc.side && line.Y < 100) {
					headline = append(headline, line.text())
				}
			}
			if len(headline) < tc.minLines || len(headline) > tc.maxLines || strings.Join(headline, " ") != tc.title {
				t.Fatalf("unexpected headline line groups: %v, page: %+v", headline, page.Lines)
			}
			if tc.name == "approval" {
				assertApprovalPreviewGeometry(t, page.Lines)
				return
			}
			before := railPreviewText(t, page.Lines, "10 days")
			during := railPreviewText(t, page.Lines, "7 days")
			reduction := railPreviewText(t, page.Lines, "30%")
			source := railPreviewText(t, page.Lines, "Source: Pilot operations log")
			if during.X-before.X < 150 || reduction.X-during.X < 150 ||
				math.Abs(before.Y-during.Y) > 5 || math.Abs(before.Y-reduction.Y) > 5 || source.Y-reduction.Y < 100 {
				t.Fatalf("metrics and source lost their body alignment: %v %v %v %v", before, during, reduction, source)
			}
		})
	}
}

type railPreviewLine struct {
	X     float64  `xml:"xMin,attr"`
	Y     float64  `xml:"yMin,attr"`
	EndY  float64  `xml:"yMax,attr"`
	Words []string `xml:"word"`
}

func (l railPreviewLine) text() string { return strings.Join(l.Words, " ") }

func railPreviewText(t *testing.T, lines []railPreviewLine, text string) railPreviewLine {
	t.Helper()
	for _, line := range lines {
		if line.text() == text {
			return line
		}
	}
	t.Fatalf("missing preview text %q in %v", text, lines)
	return railPreviewLine{}
}

func assertApprovalPreviewGeometry(t *testing.T, lines []railPreviewLine) {
	t.Helper()
	decision := railPreviewText(t, lines, "Approve expansion to two sites")
	action := railPreviewText(t, lines, "Run the next pilot")
	details := railPreviewText(t, lines, "Jordan Lee · 15 March")
	if decision.X < 180 || math.Abs(decision.X-action.X) > 18 || math.Abs(action.X-details.X) > 18 ||
		action.Y-decision.Y < 120 || action.Y-decision.Y > 250 || details.Y <= action.Y ||
		action.EndY-action.Y < 1.15*(details.EndY-details.Y) {
		t.Fatalf("approval and action lost their body balance or type hierarchy: %v %v %v", decision, action, details)
	}
}
