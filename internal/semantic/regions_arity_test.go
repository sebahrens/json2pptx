package semantic

import (
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
)

// A main arrangement takes a main pane and one side pane (go-slide-creator-602db):
// the side pane fills its column or band.
func TestCompileRegions_MainArrangementsTakeTwoRegions(t *testing.T) {
	for _, arrangement := range []string{"main_left", "main_right", "main_top", "main_bottom"} {
		t.Run(arrangement, func(t *testing.T) {
			body := chartStatTimeline()
			body["arrangement"] = arrangement
			body["regions"] = body["regions"].([]any)[:2]
			delete(region(body, 1), "size_pct")
			slide, _ := compileRegionsOK(t, body)
			if slide.ShapeGrid == nil {
				t.Fatal("no grid")
			}
			if ds := Validate(regionsSpec(body), StrictnessWarn); hasErrorAt(ds, "slides[0].regions") {
				t.Fatalf("two regions must validate: %v", ds)
			}
		})
	}
}

// A milestone a timeline region cannot read is reported at its path, not
// dropped at render (go-slide-creator-9gk34).
func TestValidateRegions_TimelineDroppedContentIsReported(t *testing.T) {
	body := chartStatTimeline()
	region(body, 2)["milestones"].([]any)[1].(map[string]any)["date"] = []any{"Nov", "Dec"}
	ds := Validate(regionsSpec(body), StrictnessWarn)
	if !hasErrorAt(ds, "slides[0].regions[2].milestones[1].date") {
		t.Fatalf("want an error at the milestone's date, got %v", ds)
	}
}

// The arity and share messages point at the arrangement that expresses the
// split and say which regions a sum counts.
func TestValidateRegions_ArityAndShareMessagesGuide(t *testing.T) {
	msgAt := func(body map[string]any) string {
		for _, d := range Validate(regionsSpec(body), StrictnessWarn) {
			if d.Path == "slides[0].regions" && d.Severity == diagnostics.SeverityError {
				return d.Message
			}
		}
		return ""
	}
	body := chartStatTimeline()
	body["arrangement"] = "main_left_3"
	body["regions"] = body["regions"].([]any)[:2]
	if m := msgAt(body); !strings.Contains(m, "columns") || !strings.Contains(m, "size_pct") || !strings.Contains(m, "exactly 4") {
		t.Fatalf("two regions in a four-region arrangement should point to columns + size_pct: %q", m)
	}
	body = chartStatTimeline()
	region(body, 1)["size_pct"] = 40
	region(body, 2)["size_pct"] = 40
	m := msgAt(body)
	if !strings.Contains(m, "regions[1..]") || !strings.Contains(m, "regions[0]") {
		t.Fatalf("a stack sum message must say which regions it counts: %q", m)
	}
}
