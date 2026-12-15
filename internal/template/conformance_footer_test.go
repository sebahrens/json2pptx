package template

import (
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/testutil"
	"github.com/sebahrens/json2pptx/internal/types"
)

func TestCheckFooterChromeCompleteness(t *testing.T) {
	region := func(typ string) types.ChromeRegion {
		return types.ChromeRegion{Type: typ, X: 1, Y: 1, Width: 10, Height: 2}
	}
	for _, tc := range []struct {
		name    string
		layout  types.LayoutMetadata
		status  ConformanceStatus
		missing string
	}{
		{"complete", types.LayoutMetadata{Name: "Content", FooterRegions: []types.ChromeRegion{region("dt"), region("ftr"), region("sldNum")}}, ConformanceStatusPass, ""},
		{"absent", types.LayoutMetadata{Name: "Blank"}, ConformanceStatusPass, ""},
		{"partial", types.LayoutMetadata{Name: "Content", FooterRegions: []types.ChromeRegion{region("ftr"), region("sldNum")}}, ConformanceStatusWarn, "missing dt"},
		{"missing page number", types.LayoutMetadata{Name: "Content", FooterRegions: []types.ChromeRegion{region("dt"), region("ftr")}}, ConformanceStatusWarn, "missing sldNum"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := checkFooterChromeCompleteness([]types.LayoutMetadata{tc.layout})
			if got.Status != tc.status || got.Category != "chrome" {
				t.Errorf("check = %+v, want chrome/%s", got, tc.status)
			}
			if tc.missing != "" && !strings.Contains(got.Detail, tc.missing) {
				t.Errorf("detail %q does not identify %q", got.Detail, tc.missing)
			}
		})
	}
}

func TestShippedTemplatesHaveCompleteNonOverlappingFooter(t *testing.T) {
	for _, name := range testutil.AllBuiltinTemplateNames() {
		t.Run(name, func(t *testing.T) {
			path := "../../templates/" + name + ".pptx"
			report, err := CheckConformance(path)
			if err != nil {
				t.Fatalf("check %s: %v", name, err)
			}
			// The designer templates deliberately ship warnings (multi-master
			// themes, per-layout title geometry); only failures and the footer
			// chrome check are asserted here.
			if report.FailCount() != 0 {
				t.Errorf("%s has %d conformance failures, want zero", name, report.FailCount())
			}
			foundChromeCheck := false
			for _, check := range report.Checks {
				if check.Category == "chrome" && check.Check == "Footer placeholder set complete or absent" {
					foundChromeCheck = true
					if check.Status != ConformanceStatusPass {
						t.Errorf("%s footer check = %+v", name, check)
					}
					break
				}
			}
			if !foundChromeCheck {
				t.Fatal("template-check did not report footer chrome completeness")
			}
			reader, err := OpenTemplate(path)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = reader.Close() }()
			master, err := reader.ReadFile("ppt/slideMasters/slideMaster1.xml")
			if err != nil {
				t.Fatal(err)
			}
			positions, err := ParseSlideMasterPositions(master)
			if err != nil {
				t.Fatal(err)
			}
			date, footer, number := positions["type:dt"], positions["type:ftr"], positions["type:sldNum"]
			if date == nil || footer == nil || number == nil {
				t.Fatalf("master chrome incomplete: date=%+v footer=%+v number=%+v", date, footer, number)
			}
			overlap := func(a, b *MasterTransform) bool {
				return a.OffsetX < b.OffsetX+b.ExtentCX && b.OffsetX < a.OffsetX+a.ExtentCX &&
					a.OffsetY < b.OffsetY+b.ExtentCY && b.OffsetY < a.OffsetY+a.ExtentCY
			}
			if overlap(date, footer) || overlap(footer, number) || overlap(date, number) {
				t.Errorf("master chrome overlaps: date=%+v footer=%+v number=%+v", date, footer, number)
			}
		})
	}
}
