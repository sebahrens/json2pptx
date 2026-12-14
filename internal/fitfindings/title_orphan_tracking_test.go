package fitfindings

import (
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/types"
)

// A tracked title (letter spacing spc, modern's 3pt) wraps earlier than its
// bare glyph widths say: the one-word last line the plain measure reports is
// not what the renderer draws (W14ORPHAN: modern's 63-character executive
// summary title ends "recovers €9.6M", two words, though untracked it ends on
// "€9.6M" alone).
func TestHeadingOrphanHonoursLetterSpacing(t *testing.T) {
	m := NewGeomMeasurer(nil)
	plain := GeomParagraph{Text: "Alpha Beta Gamma Delta", SizePt: 28}
	width := m.WidthPt("Alpha Beta Gamma", 28, false) + 1

	if got := HeadingOrphanReason(m, plain, width); got != headingOrphanReasonWord {
		t.Fatalf("untracked: reason = %q, want the one-word last line", got)
	}
	tracked := plain
	tracked.TrackingPt = 3
	if got := HeadingOrphanReason(m, tracked, width); got != "" {
		t.Errorf("tracked at 3pt wraps as [Alpha Beta][Gamma Delta]; got reason %q", got)
	}
}

// The finding itself carries the one-step repair: params.suggested_title.
func TestNativeTitleOrphanFindingCarriesSuggestedTitle(t *testing.T) {
	m := NewGeomMeasurer(nil)
	const sizePt = 28.0
	width := m.WidthPt("Alpha Beta Gamma", sizePt, false) + 1
	ph := &types.PlaceholderInfo{
		Type: types.PlaceholderTitle, FontFamily: "Zzz Unavailable Face", FontSize: int(sizePt * 100),
		Bounds: types.BoundingBox{Width: int64(width * types.EMUPerPoint), Height: int64(200 * types.EMUPerPoint)},
	}
	text := "Alpha Beta Gamma Delta"
	item := &deckinput.ContentInput{Type: "text", PlaceholderID: "title", TextValue: &text}
	_, f := nativeTitleLayoutReview(item, ph, "/slides/1/title")
	if f == nil {
		t.Fatal("no TITLE_ORPHAN for a one-word last line")
	}
	if got, _ := f.Fix.Params["suggested_title"].(string); got != "Alpha Beta Gamma Delta" {
		t.Errorf("suggested_title = %q, params %v", got, f.Fix.Params)
	}
}

// The suggestion is the heading with a non-breaking space where the wrap went
// wrong, and it is only offered when the join repairs the wrap.
func TestHeadingOrphanSuggestionJoinsTheWordsThatWrapBadly(t *testing.T) {
	m := NewGeomMeasurer(nil)
	p := GeomParagraph{Text: "Alpha Beta Gamma Delta", SizePt: 28}
	width := m.WidthPt("Alpha Beta Gamma", 28, false) + 1
	got := HeadingOrphanSuggestion(m, p, width)
	if want := "Alpha Beta Gamma Delta"; got != want {
		t.Fatalf("suggestion = %q, want %q", got, want)
	}
	if r := HeadingOrphanReason(m, GeomParagraph{Text: got, SizePt: 28}, width); r != "" {
		t.Errorf("the suggested heading still reports %q", r)
	}

	unit := GeomParagraph{Text: "Spend rose 23 percent in Q3 today", SizePt: 28}
	uw := m.WidthPt("Spend rose 23", 28, false) + 1
	if r := HeadingOrphanReason(m, unit, uw); r != headingOrphanReasonUnit {
		t.Fatalf("setup: reason = %q, want the number/unit break", r)
	}
	if got := HeadingOrphanSuggestion(m, unit, uw); !strings.Contains(got, "23 percent") {
		t.Errorf("suggestion = %q, want 23 and percent joined", got)
	}

	if got := HeadingOrphanSuggestion(m, GeomParagraph{Text: "Alpha Beta\nGamma Delta", SizePt: 28}, width); got != "" {
		t.Errorf("a two-paragraph heading got suggestion %q", got)
	}
	if got := HeadingOrphanSuggestion(m, GeomParagraph{Text: "Alpha Beta", SizePt: 28}, 1000); got != "" {
		t.Errorf("a heading with no bad wrap got suggestion %q", got)
	}
}
