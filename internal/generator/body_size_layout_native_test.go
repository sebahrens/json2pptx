package generator

import (
	"slices"
	"testing"

	"github.com/sebahrens/json2pptx/internal/patterns"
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
// is reported for text the renderer never shrinks
// (go-slide-creator-k6o1f: the fixture must predict a shrink without the flag,
// or this test says nothing about the NoAutofit branch of the preflight).
func TestPreflightPredictsNoShrinkForNoAutofitPlaceholder(t *testing.T) {
	para := "Delivery milestone reached two weeks ahead of the baseline plan this quarter"
	in := TextAutofitPreflightInput{
		Path:          "/slides/2/content/1",
		Paragraphs:    []string{para, para, para},
		WidthEMU:      6000000,
		HeightEMU:     1200000,
		FontSizeHPt:   1800,
		NormalizeBody: true,
	}
	codes := func(in TextAutofitPreflightInput) []string {
		var out []string
		for _, f := range DetectTextAutofitPreflight(in) {
			out = append(out, f.Code)
		}
		return out
	}
	in.NoAutofit = false
	if before := codes(in); !slices.Contains(before, patterns.ErrCodeTextSizeOffTarget) {
		t.Fatalf("fixture must predict a shrink on a placeholder that does autofit, got %v", before)
	}
	in.NoAutofit = true
	if after := codes(in); len(after) != 0 {
		t.Errorf("a noAutofit placeholder is never shrunk, yet the preflight reports %v", after)
	}
}
