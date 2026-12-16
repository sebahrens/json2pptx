package examine

import (
	"slices"
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// A designer template's dark covers and closings are listed per family, so an
// agent knows `variant: dark` has a page to move to (go-slide-creator-qcknr).
func TestBuildCanonicalCoverage_ListsDarkCoverLayouts(t *testing.T) {
	layouts := []types.LayoutMetadata{
		{ID: "slideLayout1", Name: "Cover Light", CanonicalType: types.CanonicalLayoutTitleSlide, BackgroundHex: "FFFFFF"},
		{ID: "slideLayout2", Name: "Cover Dark", CanonicalType: types.CanonicalLayoutTitleSlide, BackgroundHex: "#101820"},
		{ID: "slideLayout3", Name: "Busy Dark", CanonicalType: types.CanonicalLayoutTitleSlide, BackgroundHex: "101820", BusyBackground: true},
		{ID: "slideLayout4", Name: "Thanks Dark", CanonicalType: types.CanonicalLayoutClosing, BackgroundHex: "000000"},
		{ID: "slideLayout5", Name: "Body Dark", CanonicalType: types.CanonicalLayoutOneContent, BackgroundHex: "000000"},
	}
	cov, _ := buildCanonicalCoverage(layouts)
	if got := cov[string(types.LayoutFamilyTitleSlide)].DarkLayouts; !slices.Equal(got, []string{"Cover Dark"}) {
		t.Errorf("title-slide dark layouts = %v, want [Cover Dark]", got)
	}
	if got := cov[string(types.LayoutFamilyQAClosing)].DarkLayouts; !slices.Equal(got, []string{"Thanks Dark"}) {
		t.Errorf("closing dark layouts = %v", got)
	}
	if got := cov[string(types.LayoutFamilyOneContent)].DarkLayouts; got != nil {
		t.Errorf("content family lists dark layouts: %v", got)
	}
}
