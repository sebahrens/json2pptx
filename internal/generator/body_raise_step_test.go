package generator

import (
	"fmt"
	"strconv"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/textfit"
)

func raiseParams(heightEMU int64) textfit.Params {
	return textfit.Params{
		WidthEMU: 5000000, HeightEMU: heightEMU, FontName: "Arial", PlaceholderInsets: true,
		Paragraphs: []string{
			"Revenue in the northern region grew by nine percent while the southern region stayed flat",
			"Customer churn fell to four percent after the loyalty programme relaunch in March",
			"Operating costs rose by six percent because of energy prices and two maintenance shutdowns",
		},
	}
}

// A density raise steps down to the largest size in the target range that
// holds, instead of falling back to the template's own size at the first miss
// (go-slide-creator-2iod1).
func TestSteppedBodyRaiseTakesTheLargestSizeThatHolds(t *testing.T) {
	// Find the height at which 16pt holds but 20pt does not.
	var h int64
	for h = 1200000; h < 6000000; h += 20000 {
		p := raiseParams(h)
		p.FontSizeHPt = 1600
		if r, err := textfit.Calculate(p); err == nil && !r.Overflow && r.FontScale <= 0 {
			break
		}
	}
	p := raiseParams(h)
	got := SteppedBodyRaise(p, 1400, 2000, 1600)
	if got < 1600 || got >= 2000 {
		t.Fatalf("raise = %d hpt, want a step between the minimum 1600 and the raise 2000 (box %d EMU)", got, h)
	}
	p.FontSizeHPt = got + 100
	if r, err := textfit.Calculate(p); err == nil && !r.Overflow && r.FontScale <= 0 {
		t.Errorf("%d hpt holds as well: %d is not the largest", got+100, got)
	}
	if none := SteppedBodyRaise(raiseParams(300000), 1400, 2000, 1600); none != 1400 {
		t.Errorf("a box nothing in range holds keeps the template's 1400, got %d", none)
	}
}

// What the finding says is what the runs say: the stepped size, not the raise.
func TestBodySizeFindingReportsTheSizeWritten(t *testing.T) {
	stepped := 0
	for h := int64(1500000); h <= 3400000; h += 150000 {
		p := raiseParams(h)
		sh := bodyRoleShape(p.WidthEMU, "<a:normAutofit/>", p.Paragraphs...)
		sh.ShapeProperties.Transform.Extent.CY = h
		for i := range sh.TextBody.Paragraphs {
			sh.TextBody.Paragraphs[i].Runs[0].RunProperties.FontSize = "1400"
		}
		var findings []patterns.FitFinding
		applySmartAutofitWithOptions(sh, withFindingsCollector(&findings, "/b"), withBodyTypography())
		written := firstRunHPt(t, sh)
		// The template's 1400 holds the text in every box tall enough for it, so
		// it is the size written; a taller box does not raise it
		// (go-slide-creator-it378). Only text that overflows at 1400 is
		// normalised, and then to the policy's size.
		if written > 1400 && written < 1800 {
			t.Errorf("box %d EMU: runs written at %d, between the template's size and the policy's", h, written)
		}
		if written == 1400 {
			stepped++
		}
		for _, f := range findings {
			if f.Code != patterns.ErrCodeTextSizeOffTarget || !strings.Contains(f.Message, "normalised to") {
				continue
			}
			want := fmt.Sprintf("normalised to %.1fpt", float64(written)/100)
			if !strings.Contains(f.Message, want) {
				t.Errorf("box %d EMU: runs written at %s, finding says %q", h, strconv.Itoa(written), f.Message)
			}
		}
	}
	if stepped == 0 {
		t.Error("no box height kept the template's own size")
	}
}
