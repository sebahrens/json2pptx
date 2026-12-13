package generator

import (
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/tokens"
)

// A token with break opportunities is several words: a renderer wraps a URL at
// its hyphens and slashes (not before a digit), so one such token never shrinks
// or refuses a body (go-slide-creator-g7kut). A title keeps the plain tokens.
func TestWholeWordsSplitAtBreakOpportunities(t *testing.T) {
	body := titleWordStyle{segments: true}
	got := wholeWords("see https://www.iea.org/reports/world-energy-2026/summary now", body)
	want := []string{"see", "https://", "www.iea.org/", "reports/", "world-", "energy-2026/", "summary", "now"}
	if len(got) != len(want) {
		t.Fatalf("segments = %q, want %q", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("segment %d = %q, want %q", i, got[i], want[i])
		}
	}
	if w := wholeWords("a-b first.last@example.com", titleWordStyle{}); len(w) != 2 {
		t.Errorf("a title splits only at whitespace, got %q", w)
	}
	if w := wholeWords("first.last@example.com - 7", body); len(w) != 1 {
		t.Errorf("a dot or @ is no break opportunity, and a single glyph (a lone hyphen, the chip's \"7\") cannot break inside, got %q", w)
	}
}

func bodyRoleShape(width int64, bodyInner string, paras ...string) *shapeXML {
	sh := wordShape(paras[0], width, 3000000, bodyInner, "")
	for _, p := range paras[1:] {
		sh.TextBody.Paragraphs = append(sh.TextBody.Paragraphs, paragraphXML{Runs: []runXML{{
			Text: p, RunProperties: &runPropertiesXML{Lang: "en-US", FontSize: "2000"},
		}}})
	}
	return sh
}

func wordFindingCodes(fs []patterns.FitFinding) []string {
	var out []string
	for _, f := range fs {
		out = append(out, f.Code+"@"+f.Path)
	}
	return out
}

// One long URL in a multi-paragraph body neither shrinks the body nor is
// reported: it wraps at its hyphens and slashes (go-slide-creator-g7kut).
func TestBodyLongURLDoesNotShrinkBody(t *testing.T) {
	const url = "IEA World Energy Outlook 2026, https://www.iea.org/reports/world-energy-outlook-2026/executive-summary"
	for name, inner := range map[string]string{"autofit": "<a:normAutofit/>", "pinned": "<a:noAutofit/>"} {
		t.Run(name, func(t *testing.T) {
			sh := bodyRoleShape(4700000, inner, url, "Eurostat energy statistics", "Company annual report")
			var findings []patterns.FitFinding
			applySmartAutofitWithOptions(sh, withFindingsCollector(&findings, "/b"), withReadabilityPolicy(tokens.ViewingModePresentation, tokens.TextRoleBody))
			if sz := firstRunHPt(t, sh); sz != 2000 {
				t.Errorf("the body was shrunk to %d hpt for one URL", sz)
			}
			for _, f := range findings {
				if f.Code == patterns.ErrCodePlaceholderOverflow || f.Code == patterns.ErrCodeTextBelowReadableMin {
					t.Errorf("unexpected finding %v", wordFindingCodes(findings))
				}
			}
		})
	}
}

// A truly unbreakable token wider than the box shrinks the body only as far as
// the readable floor, then breaks and is reported by name; a pinned box gets the
// same size and finding as an autofit one, and is never baked below the floor
// silently (go-slide-creator-41vcz).
func TestUnbreakableTokenStopsAtReadableFloor(t *testing.T) {
	const word = "Donaudampfschifffahrtsgesellschaftskapitaenspatentinhaberverordnungsentwurf"
	var sizes [2]int
	for i, inner := range []string{"<a:normAutofit/>", "<a:noAutofit/>"} {
		sh := bodyRoleShape(4700000, inner, "Intro line", word, "Closing line")
		var findings []patterns.FitFinding
		applySmartAutofitWithOptions(sh, withFindingsCollector(&findings, "/b"), withReadabilityPolicy(tokens.ViewingModePresentation, tokens.TextRoleBody))
		sizes[i] = firstRunHPt(t, sh)
		if floor := FramedMinReadableHPt(tokens.ViewingModePresentation, tokens.TextRoleBody, 0); sizes[i] < floor {
			t.Errorf("%s: written at %d hpt, below the readable floor %d (%v)", inner, sizes[i], floor, wordFindingCodes(findings))
		}
		var named bool
		for _, f := range findings {
			if f.Code == patterns.ErrCodeTextBelowReadableMin {
				t.Errorf("%s: a baked size must not be judged unreadable: %s", inner, f.Message)
			}
			if f.Code == patterns.ErrCodePlaceholderOverflow && strings.Contains(f.Message, word) {
				named = true
			}
		}
		if !named {
			t.Errorf("%s: no placeholder_overflow naming the token: %v", inner, wordFindingCodes(findings))
		}
	}
	if sizes[0] != sizes[1] {
		t.Errorf("pinned %d hpt vs autofit %d hpt: the verdicts differ", sizes[1], sizes[0])
	}
}

// validate (the preflight) predicts the same word finding as the render.
func TestPreflightPredictsUnbreakableToken(t *testing.T) {
	in := TextAutofitPreflightInput{
		Path: "/slides/0/content/1", WidthEMU: 4700000, HeightEMU: 3000000, FontSizeHPt: 2000, FontName: "Calibri",
		Paragraphs: []string{"Intro", "Donaudampfschifffahrtsgesellschaftskapitaenspatentinhaberverordnungsentwurf"},
		TextRole:   tokens.TextRoleBody, ViewingMode: tokens.ViewingModePresentation, NoAutofit: true,
	}
	var got bool
	for _, f := range DetectTextAutofitPreflight(in) {
		got = got || f.Code == patterns.ErrCodePlaceholderOverflow
	}
	if !got {
		t.Error("a pinned box with an unbreakable token predicts no placeholder_overflow")
	}
	in.Paragraphs = []string{"https://www.iea.org/reports/world-energy-outlook-2026/executive-summary"}
	for _, f := range DetectTextAutofitPreflight(in) {
		if f.Code == patterns.ErrCodePlaceholderOverflow {
			t.Errorf("a breakable URL predicts %s", f.Message)
		}
	}
}
