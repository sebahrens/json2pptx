package template

import (
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// A data_palette whose neighbours are near-identical colours is warned about
// at template-check time (go-slide-creator-q8ny1), before charts fall back to
// the tonal ladder at generation time.
func TestDataPaletteSeparationChecks(t *testing.T) {
	theme := types.ThemeInfo{Colors: []types.ThemeColor{
		{Name: "accent1", RGB: "#FD5108"}, {Name: "accent2", RGB: "#1F4E79"},
		{Name: "accent3", RGB: "#2E8B57"}, {Name: "accent4", RGB: "#A1A8B3"},
		{Name: "accent5", RGB: "#B5BCC4"}, {Name: "accent6", RGB: "#CBD1D6"},
	}}
	t.Run("close_neighbours_warn", func(t *testing.T) {
		md := &types.TemplateMetadata{DataPalette: []string{"accent1", "accent4", "accent5", "accent6"}}
		got := dataPaletteSeparationChecks(md, theme)
		if len(got) != 1 || got[0].Status != ConformanceStatusWarn || !strings.Contains(got[0].Detail, "chart.palette_indistinguishable") {
			t.Fatalf("checks = %+v, want one WARN naming chart.palette_indistinguishable", got)
		}
	})
	t.Run("separable_palette_is_quiet", func(t *testing.T) {
		md := &types.TemplateMetadata{DataPalette: []string{"accent1", "accent2", "accent3", "accent4"}}
		if got := dataPaletteSeparationChecks(md, theme); len(got) != 0 {
			t.Fatalf("checks = %+v, want none", got)
		}
	})
	t.Run("no_palette_is_quiet", func(t *testing.T) {
		if got := dataPaletteSeparationChecks(&types.TemplateMetadata{}, theme); len(got) != 0 {
			t.Fatalf("checks = %+v, want none", got)
		}
		if got := dataPaletteSeparationChecks(nil, theme); len(got) != 0 {
			t.Fatalf("nil metadata: checks = %+v, want none", got)
		}
	})
}
