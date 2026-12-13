package generator

import (
	"strings"
	"testing"
)

// A body size the template itself declares is not off target when the engine
// keeps it unshrunk (go-slide-creator-7kpcz): 24pt is the ceiling a short list
// grows to under the comfortable / presentation scales, 12pt is a box drawn
// for smaller text. A size above the template's, or one autofit shrank, still
// is.
func TestNewBodySizeFindingKeepsTemplateNativeSizes(t *testing.T) {
	policy := BodySizePolicy{TargetHPt: 1800, MinHPt: 1600, MaxHPt: 2000}
	cases := []struct {
		name               string
		source, base, fill int
		wantReview         bool
	}{
		{"template 24pt kept by a sparse list", 2400, 2400, 100000, false},
		{"template 12pt kept unshrunk", 1200, 1200, 100000, false},
		{"template 12pt shrunk by autofit", 1200, 1200, 60000, true},
		{"raised above the template's own size", 1400, 2200, 100000, true},
		{"normalised and shrunk below the range", 2400, 1800, 80000, true},
	}
	for _, tc := range cases {
		f := NewBodySizeFinding("/slides/0/content/1", tc.source, tc.base, policy, tc.fill)
		gotReview := f != nil && f.Action == "review"
		if gotReview != tc.wantReview {
			t.Errorf("%s: review finding = %v, want %v (%+v)", tc.name, gotReview, tc.wantReview, f)
		}
	}
}

// A placeholder whose layout declares noAutofit renders at its size: the
// preflight predicts no shrink for it, so no readability or body-size review
// is reported for text the renderer never shrinks.
func TestPreflightPredictsNoShrinkForNoAutofitPlaceholder(t *testing.T) {
	in := TextAutofitPreflightInput{
		Path:          "/slides/2/content/1",
		Paragraphs:    []string{"Network, fleet and people"},
		WidthEMU:      10561418,
		HeightEMU:     433955,
		FontSizeHPt:   1800,
		NormalizeBody: true,
		// A tall master space-before is what pushes one line past the box.
		ExtraSpacingPt: 14,
	}
	hasShrinkVerdict := func(fs []string) bool {
		for _, m := range fs {
			if strings.Contains(m, "predicted autofit") || strings.Contains(m, "outside the") {
				return true
			}
		}
		return false
	}
	messages := func(in TextAutofitPreflightInput) []string {
		var out []string
		for _, f := range DetectTextAutofitPreflight(in) {
			out = append(out, f.Message)
		}
		return out
	}
	in.NoAutofit = false
	if before := messages(in); !hasShrinkVerdict(before) {
		t.Skipf("fixture no longer predicts a shrink on a placeholder that does autofit: %v", before)
	}
	in.NoAutofit = true
	if after := messages(in); hasShrinkVerdict(after) {
		t.Errorf("a noAutofit placeholder is never shrunk, yet the preflight predicts it: %v", after)
	}
}
