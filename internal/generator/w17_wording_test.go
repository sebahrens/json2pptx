package generator

import (
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/patterns"
)

// The info about a normalised body size says what the slide gets and that the
// template is unchanged: it must not read as the engine shrinking the template.
func TestBodySizeNoticeDoesNotReadAsShrinkingTheTemplate(t *testing.T) {
	policy := BodySizePolicy{MinHPt: 1400, MaxHPt: 2800, TargetHPt: 2000}
	f := NewBodySizeFinding("/slides/6/items", 1800, 2000, policy, 100000)
	if f == nil || f.Code != patterns.ErrCodeTextSizeOffTarget || f.Action != "info" {
		t.Fatalf("finding = %+v", f)
	}
	for _, want := range []string{"normalised to 20.0pt", "template's body size (18.0pt) is unchanged", "no edit is needed"} {
		if !strings.Contains(f.Message, want) {
			t.Errorf("message lacks %q: %s", want, f.Message)
		}
	}
	if strings.HasPrefix(f.Message, "template body size") {
		t.Errorf("message opens as a change to the template: %s", f.Message)
	}
}

// SUBTITLE_WRAPS states the measured size and offers the one-line wording
// instead of only saying the subtitle wraps.
func TestSubtitleWrapsOffersTheOneLineWording(t *testing.T) {
	f := patterns.SubtitleWraps("/slides/0/subtitle", 1, 2, 24, "Proposal to the Executive Committee")
	for _, want := range []string{"needs 2 lines at 24pt", "about 35 characters", `"Proposal to the Executive Committee"`} {
		if !strings.Contains(f.Message, want) {
			t.Errorf("message lacks %q: %s", want, f.Message)
		}
	}
	if f.Fix == nil || f.Fix.Params["max_chars"] != 35 {
		t.Errorf("fix params = %+v", f.Fix)
	}
}
