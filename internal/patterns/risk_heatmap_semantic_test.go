package patterns

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// The bands are a ramp of the template's declared negative accent, not of
// accent1: warm-coral declares accent2 (go-slide-creator-9hjyt). Without a
// declaration they stay a ramp of the default accent.
func TestRiskHeatmapBandsFollowTheSemanticNegativeAccent(t *testing.T) {
	p, _ := Default().Get(rhmName)
	v := p.(Exemplar).ExemplarValues()
	for name, c := range map[string]struct {
		metadata     *types.TemplateMetadata
		want, absent string
	}{
		"warm-coral": {&types.TemplateMetadata{SemanticAccents: map[string]string{"positive": "accent4", "negative": "accent2", "neutral": "accent5"}}, "accent2", "accent1"},
		"undeclared": {nil, "accent1", "accent2"},
	} {
		ctx := testThemeCtx()
		ctx.Metadata, ctx.Theme.SemanticAccents = c.metadata, nil
		raw, err := json.Marshal(mustExpand(t, p, ctx, v, nil))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(raw), c.want) || strings.Contains(string(raw), c.absent) {
			t.Errorf("%s: bands want %s and no %s", name, c.want, c.absent)
		}
	}
}
