package main

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// A template with a native two-column layout and a synthesized Blank + Title
// reports synthesis per capability, not through one global flag
// (go-slide-creator-ofxfi).
func TestDetectCapabilitiesReportsSynthesisPerCapability(t *testing.T) {
	layouts := []types.LayoutMetadata{
		{ID: "slideLayout3", Name: "Two Content", Tags: []string{"content", "two-column"}},
		{ID: "slideLayout9", Name: "Blank + Title", Tags: []string{"title-slide", "blank-title"}},
	}
	synthesis := &types.SynthesisManifest{LayoutIDs: []string{"slideLayout9"}}
	caps := detectCapabilities(layouts, synthesis)
	if !caps.TwoColumn || caps.SynthesizedTwoColumn {
		t.Errorf("two-column = native %v synthesized %v, want native only", caps.TwoColumn, caps.SynthesizedTwoColumn)
	}
	if !caps.Synthesized || !caps.SynthesizedBlankTitle {
		t.Errorf("caps = %+v, want blank-title reported as synthesized", caps)
	}
}
