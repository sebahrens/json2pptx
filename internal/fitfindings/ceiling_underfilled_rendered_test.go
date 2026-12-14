package fitfindings

import (
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/pptx"
)

// The finding never says the type is "at the ceiling" when it renders smaller:
// it states the rendered size and that shorter items let the type step up.
func TestCeilingUnderfilledNamesRenderedTypeBelowTheCeiling(t *testing.T) {
	safe := pptx.RectEmu{X: 0, Y: 1000000, CX: 10800000, CY: 4400000}
	centred := []pptx.RectEmu{{X: 0, Y: 1000000 + 1320000, CX: 10800000, CY: 1760000}}
	f := ceilingUnderfilledFinding(centred, safe, &deckinput.SlideInput{}, 0, "", "comfortable", 20, 12)
	if f == nil {
		t.Fatal("not reported")
	}
	if strings.Contains(f.Message, "at the ceiling") || strings.Contains(f.Message, "already") {
		t.Errorf("claims the ceiling although the type renders at 12pt: %s", f.Message)
	}
	for _, want := range []string{"at 12pt type", "18pt"} {
		if !strings.Contains(f.Message, want) {
			t.Errorf("message lacks %q: %s", want, f.Message)
		}
	}
	if hint, _ := f.Fix.Params["hint"].(string); !strings.Contains(hint, "step up") {
		t.Errorf("hint does not name the concrete fix: %q", hint)
	}
}
