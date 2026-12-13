package fitfindings

import (
	"encoding/json"
	"testing"

	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/patterns"
)

// go-slide-creator-dychf: an untitled pattern canvas on blank-canvas is not
// taken for a title slide, so MISSING_TITLE fires as it does for slide_type blank.
func TestMissingTitleOnUntitledPatternCanvas(t *testing.T) {
	const kpi = `"pattern":{"name":"kpi-3up","values":[{"big":"12%","small":"Revenue growth"},{"big":"31%","small":"Gross margin"},{"big":"2%","small":"Monthly churn"}]}`
	var in deckinput.PresentationInput
	raw := `{"slides":[{"layout_id":"blank-canvas",` + kpi + `},{"slide_type":"blank",` + kpi + `},{"layout_id":"blank-canvas","headline":"Growth held",` + kpi + `}]}`
	if err := json.Unmarshal([]byte(raw), &in); err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, f := range CollectSlideSubstanceFindings(&in) {
		if f.Code == patterns.ErrCodeMissingTitle {
			got[f.Path] = true
		}
	}
	if !got["/slides/0"] || !got["/slides/1"] || got["/slides/2"] {
		t.Errorf("MISSING_TITLE paths = %v, want /slides/0 and /slides/1 only", got)
	}
}
