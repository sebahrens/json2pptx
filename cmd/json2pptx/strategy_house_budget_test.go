package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/testutil"
)

func houseDeckJSON(pillars, bullets, chars int, roof bool) string {
	bullet := ""
	words := strings.Fields("build regional delivery capability with partners across every major market while keeping service levels high and costs under control")
	for i := 0; ; i++ {
		next := strings.TrimSpace(bullet + " " + words[i%len(words)])
		if len(next) > chars {
			break
		}
		bullet = next
	}
	body := make([]string, bullets)
	for i := range body {
		body[i] = `"` + bullet + `"`
	}
	ps := make([]string, pillars)
	for i := range ps {
		ps[i] = `{"title":"Pillar theme","body":[` + strings.Join(body, ",") + `]}`
	}
	badges := ""
	if roof {
		badges = `,"roof_badges":["Growth","Trust"]`
	}
	return `{"template":"midnight-blue","slides":[{"layout_id":"blank-title","content":[{"placeholder_id":"title","type":"text","text_value":"Six pillars carry the strategy"}],"pattern":{"name":"strategy-house","values":{"objective":"Become the most trusted partner in Europe by 2030","pillars":[` + strings.Join(ps, ",") + `],"foundation":"People, data and a common operating model"` + badges + `}}}]}`
}

func renderHouse(t *testing.T, deck string) error {
	t.Helper()
	_, err := renderHouseDeck(t, deck)
	return err
}

func renderHouseDeck(t *testing.T, deck string) (*PresentationInput, error) {
	t.Helper()
	dir := t.TempDir()
	input := filepath.Join(dir, "in.json")
	if err := os.WriteFile(input, []byte(deck), 0o600); err != nil {
		t.Fatal(err)
	}
	return runJSONModeDeck(jsonModeRun{JSONPath: input, JSONOutputPath: filepath.Join(dir, "r.json"), TemplatesDir: testutil.TemplatesDir(), OutputDir: dir, StrictFit: "off", OutputValidation: "strict"})
}

// TestSixPillarHouseHasOneRuleForOneSize covers go-slide-creator-tqis1: a
// pillar's bullets are body copy however short, so a six-pillar house is not
// shipped at 10.3pt as info when the same size is refused at 44 characters,
// and the budgets keep the copy they accept at the readable floor.
func TestSixPillarHouseHasOneRuleForOneSize(t *testing.T) {
	t.Parallel()
	// The reviewer's pair: 40 and 44 characters in five bullets would shrink
	// to the same 10.3pt on one slide. Since REFUSALS (62169d1cb) content that
	// does not fit at a readable size continues on a "(cont.)" slide instead of
	// being refused: one rule for both sizes, nothing dropped, nothing below the
	// floor. Refusal or continuation both hold it; one shrunk slide does not.
	for _, chars := range []int{40, 44} {
		deck, err := renderHouseDeck(t, houseDeckJSON(6, 5, chars, false))
		if err != nil {
			continue
		}
		if len(deck.Slides) < 2 || !isContinuationSlide(&deck.Slides[len(deck.Slides)-1]) {
			t.Errorf("six pillars of 5 x %d characters were published on %d slide(s) without a continuation: shrunk below the readable floor", chars, len(deck.Slides))
		}
	}
	// Copy within the budget is written at the floor: not refused.
	for _, roof := range []bool{false, true} {
		for bullets := 1; bullets <= 5; bullets++ {
			budget := patterns.StrategyHouseBulletBudget(patterns.HouseMaxPillars, bullets, roof)
			if err := renderHouse(t, houseDeckJSON(6, bullets, budget, roof)); err != nil {
				t.Errorf("six pillars, %d bullets of %d characters (roof %v) are within the budget but refused: %v", bullets, budget, roof, err)
			}
		}
	}
	// Five pillars at their own budget stay readable too.
	for bullets := 1; bullets <= 5; bullets++ {
		budget := patterns.StrategyHouseBulletBudget(5, bullets, false)
		if err := renderHouse(t, houseDeckJSON(5, bullets, budget, false)); err != nil {
			t.Errorf("five pillars, %d bullets of %d characters are within the budget but refused: %v", bullets, budget, err)
		}
	}
}

// TestStrategyHouseGuideCoversSixPillars covers go-slide-creator-4o5sf: the
// text_budget_guide lists every pillar count the pattern allows and states the
// per-bullet figure BODY_TOO_LONG names.
func TestStrategyHouseGuideCoversSixPillars(t *testing.T) {
	pat, ok := patterns.Default().Get("strategy-house")
	if !ok {
		t.Fatal("strategy-house not registered")
	}
	guide := computeTextBudgetGuide(pat)
	if guide == nil {
		t.Fatal("no guide")
	}
	seen := map[int]int{}
	for _, c := range guide.Configurations {
		seen[c.Columns] = c.BodyMaxChars
	}
	for cols := 3; cols <= patterns.HouseMaxPillars; cols++ {
		want := patterns.StrategyHouseBulletBudget(cols, patterns.StrategyHouseGuideBullets, false)
		if got, ok := seen[cols]; !ok || got != want {
			t.Errorf("guide for %d pillars: body_max_chars %d (listed %v), want %d", cols, got, ok, want)
		}
	}
}
