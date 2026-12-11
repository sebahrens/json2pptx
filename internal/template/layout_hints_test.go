package template

import (
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

func hintLayouts() []types.LayoutMetadata {
	ph := func(id string, ty types.PlaceholderType, idx, maxChars int) types.PlaceholderInfo {
		return types.PlaceholderInfo{ID: id, Type: ty, Index: idx, MaxChars: maxChars}
	}
	return []types.LayoutMetadata{
		{ID: "slideLayout1", Name: "Title Slide"},
		{ID: "slideLayout2", Name: "Stat Boxes 3 ", Placeholders: []types.PlaceholderInfo{
			ph("title", types.PlaceholderTitle, 0, 80),
			ph("body", types.PlaceholderBody, 11, 300),
			ph("body_2", types.PlaceholderBody, 12, 100),
		}},
		{ID: "slideLayout3", Name: "Content", Placeholders: []types.PlaceholderInfo{
			ph("title", types.PlaceholderTitle, 0, 80),
			ph("body", types.PlaceholderBody, 1, 900),
		}},
		{ID: "slideLayout4", Name: "Content Photo", Placeholders: []types.PlaceholderInfo{
			ph("title", types.PlaceholderTitle, 0, 80),
			ph("body", types.PlaceholderBody, 1, 400),
		}},
	}
}

// TestApplyMetadataHints_MaxCharsReachesPlaceholders pins mzr23.
func TestApplyMetadataHints_MaxCharsReachesPlaceholders(t *testing.T) {
	layouts := hintLayouts()
	ApplyMetadataHints(layouts, &types.TemplateMetadata{LayoutHints: map[string]types.LayoutHint{
		"slideLayout3": {MaxChars: 120},
		"stat boxes 3": {MaxChars: 400, Slots: map[string]types.LayoutSlotHint{"stat_1.caption": {Idx: 12, MaxChars: 25}}},
	}})
	if got := layouts[2].Placeholders[1].MaxChars; got != 120 {
		t.Errorf("single body max_chars = %d, want 120", got)
	}
	if got := layouts[2].Placeholders[0].MaxChars; got != 80 {
		t.Errorf("title capacity changed to %d", got)
	}
	if layouts[2].Capacity.MaxChars != 120 {
		t.Errorf("layout capacity = %d, want 120", layouts[2].Capacity.MaxChars)
	}
	// Two bodies share 400 in proportion to 300:100; the slot then overrides.
	if got := layouts[1].Placeholders[1].MaxChars; got != 300 {
		t.Errorf("first body = %d, want 300", got)
	}
	if got := layouts[1].Placeholders[2].MaxChars; got != 25 {
		t.Errorf("slot max_chars = %d, want 25", got)
	}
	if layouts[3].Placeholders[1].MaxChars != 400 {
		t.Error("a layout without a hint must keep its computed capacity")
	}
}

func TestApplyMetadataHints_AttachesHintAndResolvesSlots(t *testing.T) {
	layouts := hintLayouts()
	ApplyMetadataHints(layouts, &types.TemplateMetadata{LayoutHints: map[string]types.LayoutHint{
		"Stat Boxes 3": {Aliases: []string{"stats-3"}, IntendedUse: "three headline numbers",
			Slots: map[string]types.LayoutSlotHint{"stat_1.value": {Idx: 11, Role: "value"}}},
	}})
	l := &layouts[1]
	if l.Hint == nil || l.Hint.IntendedUse != "three headline numbers" {
		t.Fatalf("hint not attached by display name ignoring case/whitespace: %+v", l.Hint)
	}
	if id, ok := l.SlotPlaceholderID("stat_1.value"); !ok || id != "body" {
		t.Errorf("slot = (%q, %v), want body", id, ok)
	}
	if _, ok := l.SlotPlaceholderID("nope"); ok {
		t.Error("unknown slot resolved")
	}
	if layouts[0].Hint != nil {
		t.Error("hint leaked to another layout")
	}
}

func hintErrors(hints map[string]types.LayoutHint) []string {
	res := &ValidationResult{Valid: true}
	validateLayoutHintsAgainstLayouts(&types.TemplateMetadata{LayoutHints: hints}, hintLayouts(), res)
	return res.Errors
}

func TestValidateLayoutHintsAgainstLayouts(t *testing.T) {
	good := map[string]types.LayoutHint{
		"slideLayout3": {Family: "content", Aliases: []string{"plain"}},
		"slideLayout4": {Family: "content", VariantOf: "plain", Variant: &types.LayoutVariant{Image: "right", Tone: "light"}},
		"Stat Boxes 3": {Slots: map[string]types.LayoutSlotHint{"v": {Idx: 11}}},
	}
	if errs := hintErrors(good); len(errs) != 0 {
		t.Fatalf("valid hints rejected: %v", errs)
	}
	cases := map[string]struct {
		hints map[string]types.LayoutHint
		want  string
	}{
		"stale key":             {map[string]types.LayoutHint{"slideLayout99": {}}, "matches no layout"},
		"two keys one layout":   {map[string]types.LayoutHint{"slideLayout3": {}, "content": {}}, "both address"},
		"canonical alias":       {map[string]types.LayoutHint{"slideLayout3": {Aliases: []string{"Content"}}}, "canonical layout id"},
		"slideLayout alias":     {map[string]types.LayoutHint{"slideLayout3": {Aliases: []string{"slideLayout4"}}}, "slideLayoutN"},
		"portable alias":        {map[string]types.LayoutHint{"slideLayout3": {Aliases: []string{"2-col"}}}, "canonical layout id"},
		"duplicate alias":       {map[string]types.LayoutHint{"slideLayout3": {Aliases: []string{"x"}}, "slideLayout4": {Aliases: []string{"X"}}}, "already used"},
		"unknown slot idx":      {map[string]types.LayoutHint{"slideLayout3": {Slots: map[string]types.LayoutSlotHint{"a": {Idx: 42}}}}, "does not have"},
		"duplicate slot idx":    {map[string]types.LayoutHint{"slideLayout3": {Slots: map[string]types.LayoutSlotHint{"a": {Idx: 1}, "b": {Idx: 1}}}}, "both label idx"},
		"bad selection":         {map[string]types.LayoutHint{"slideLayout3": {Selection: "sometimes"}}, "invalid selection"},
		"bad variant image":     {map[string]types.LayoutHint{"slideLayout3": {Variant: &types.LayoutVariant{Image: "up"}}}, "variant.image"},
		"unknown variant_of":    {map[string]types.LayoutHint{"slideLayout4": {VariantOf: "ghost"}}, "matches no layout or alias"},
		"variant of itself":     {map[string]types.LayoutHint{"slideLayout4": {VariantOf: "slideLayout4"}}, "variant of itself"},
		"variant_of cycle":      {map[string]types.LayoutHint{"slideLayout3": {VariantOf: "slideLayout4"}, "slideLayout4": {VariantOf: "slideLayout3"}}, "cycle"},
		"family without a base": {map[string]types.LayoutHint{"slideLayout4": {Family: "content", VariantOf: "slideLayout3"}}, "no base layout"},
	}
	for name, c := range cases {
		errs := hintErrors(c.hints)
		if !strings.Contains(strings.Join(errs, "\n"), c.want) {
			t.Errorf("%s: errors %v do not mention %q", name, errs, c.want)
		}
	}
}
