package template

import (
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

func sectionStatus(checks []ConformanceCheck) (ConformanceStatus, string) {
	for _, c := range checks {
		if c.Check == "Section Divider: has Section Number placeholder" {
			return c.Status, c.Detail
		}
	}
	return "", ""
}

func sectionLayout(name string, number *types.PlaceholderInfo) types.LayoutMetadata {
	l := types.LayoutMetadata{Name: name, Tags: []string{"section-header"}, Placeholders: []types.PlaceholderInfo{
		{ID: "Title 1", Type: types.PlaceholderTitle, Bounds: types.BoundingBox{Y: 3000000, Width: 8000000, Height: 900000}},
	}}
	if number != nil {
		l.Placeholders = append(l.Placeholders, *number)
	}
	return l
}

// A number frame with PowerPoint's default name is found by role, exactly like
// the generator does (go-slide-creator-og35o).
func TestSectionNumberAcceptsRoleDetectedFrame(t *testing.T) {
	frame := &types.PlaceholderInfo{ID: "Text Placeholder 7", Type: types.PlaceholderBody, FontSize: 12000,
		Bounds: types.BoundingBox{X: 500000, Y: 500000, Width: 3000000, Height: 1800000}}
	status, detail := sectionStatus(checkSectionNumber([]types.LayoutMetadata{sectionLayout("Divider", frame)}))
	if status != ConformanceStatusPass {
		t.Errorf("status = %q (%s), want pass", status, detail)
	}
}

func TestSectionNumberAcceptsAliasName(t *testing.T) {
	frame := &types.PlaceholderInfo{ID: "section_number", Type: types.PlaceholderBody, Bounds: types.BoundingBox{Width: 3000000, Height: 900000}}
	if status, detail := sectionStatus(checkSectionNumber([]types.LayoutMetadata{sectionLayout("Divider", frame)})); status != ConformanceStatusPass {
		t.Errorf("status = %q (%s), want pass", status, detail)
	}
}

// No number frame is a WARN: generation falls back to the body placeholder.
func TestSectionNumberMissingIsWarnNotFail(t *testing.T) {
	status, detail := sectionStatus(checkSectionNumber([]types.LayoutMetadata{sectionLayout("Divider", nil)}))
	if status != ConformanceStatusWarn {
		t.Fatalf("status = %q (%s), want warn", status, detail)
	}
	if !strings.Contains(detail, "Divider") {
		t.Errorf("detail %q does not name the layout", detail)
	}
}

// Every section-header layout is judged, not the first one in zip order.
func TestSectionNumberChecksEveryDividerVariant(t *testing.T) {
	frame := &types.PlaceholderInfo{ID: "Section Number", Type: types.PlaceholderBody, Bounds: types.BoundingBox{Width: 3000000, Height: 900000}}
	for _, order := range [][]types.LayoutMetadata{
		{sectionLayout("With Number", frame), sectionLayout("Plain Divider", nil)},
		{sectionLayout("Plain Divider", nil), sectionLayout("With Number", frame)},
	} {
		status, detail := sectionStatus(checkSectionNumber(order))
		if status != ConformanceStatusWarn || !strings.Contains(detail, "Plain Divider") || strings.Contains(detail, "With Number") {
			t.Errorf("status = %q (%s), want one warn naming only Plain Divider", status, detail)
		}
	}
}
