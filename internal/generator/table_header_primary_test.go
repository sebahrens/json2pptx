package generator

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// The engine-default table header is filled with the template's primary fill, the
// accent every pattern on the deck paints with, not a literal accent1 that on
// some themes is the Office blue nothing else on the deck uses
// (go-slide-creator-qslw4).
func TestEngineDefaultTableHeaderUsesThePrimaryFill(t *testing.T) {
	officeBlue := &types.ThemeInfo{Colors: []types.ThemeColor{
		{Name: "dk1", RGB: "#000000"}, {Name: "lt1", RGB: "#FFFFFF"},
		{Name: "accent1", RGB: "#4F81BD"}, // 3.9:1 against white: not a body-text fill
		{Name: "accent2", RGB: "#C0504D"}, // 4.6:1: the primary fill
	}}
	cfg := TableRenderConfig{engineDefault: true, Theme: officeBlue}
	if got := effectiveHeaderBackground(cfg); got != "accent2" {
		t.Errorf("default header fill = %q, want accent2 (the template's primary fill)", got)
	}
	// A theme whose accent1 carries white text keeps it.
	navy := &types.ThemeInfo{Colors: []types.ThemeColor{{Name: "accent1", RGB: "#1F3A6E"}, {Name: "accent2", RGB: "#C0504D"}}}
	if got := effectiveHeaderBackground(TableRenderConfig{engineDefault: true, Theme: navy}); got != "accent1" {
		t.Errorf("default header fill on a navy accent1 = %q, want accent1", got)
	}
	// No theme: accent1, as before. An authored fill and an authored "none" win.
	if got := effectiveHeaderBackground(TableRenderConfig{engineDefault: true}); got != "accent1" {
		t.Errorf("default header fill without a theme = %q, want accent1", got)
	}
	cfg.Style.HeaderBackground = "accent3"
	if got := effectiveHeaderBackground(cfg); got != "accent3" {
		t.Errorf("authored header fill = %q, want accent3", got)
	}
	cfg.Style.HeaderBackground = "none"
	if got := effectiveHeaderBackground(cfg); got != "none" {
		t.Errorf("authored none = %q, want none", got)
	}
}
