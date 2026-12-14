package svggen

import "testing"

func themeInputs(accents ...string) []ThemeColorInput {
	names := []string{"accent1", "accent2", "accent3", "accent4", "accent5", "accent6"}
	out := []ThemeColorInput{{Name: "dk1", RGB: "#000000"}, {Name: "lt1", RGB: "#FFFFFF"}}
	for i, hex := range accents {
		out = append(out, ThemeColorInput{Name: names[i], RGB: hex})
	}
	return out
}

// On a single-hue brand theme the nearest accent to "green" and to "red" was
// the same orange, so a gauge's good and bad bands, a Gantt's progress and
// today line, and a status matrix drew their success and error roles in one
// colour (go-slide-creator-38go8). Unnamed roles now need an accent within
// semanticHueTolerance of green / red; otherwise one non-hue convention
// applies and the pair always differs.
func TestSemanticAccentsNeverCollapseOnSingleHueTheme(t *testing.T) {
	brand := []string{"#FD5108", "#FE7C39", "#FFAA72", "#A1A8B3", "#B5BCC4", "#CBD1D6"}
	guide := StyleGuideFromSpec(StyleSpec{ThemeColors: themeInputs(brand...)})
	p := guide.Palette
	if p.Success == p.Error {
		t.Fatalf("Success and Error are both %s on a single-hue theme", p.Success.Hex())
	}
	if want := MustParseColor("#FD5108"); p.Success != want {
		t.Errorf("Success = %s, want the solid brand accent %s", p.Success.Hex(), want.Hex())
	}
	if want := MustParseColor("#000000"); p.Error != want {
		t.Errorf("Error = %s, want the text ink %s", p.Error.Hex(), want.Hex())
	}
}

func TestSemanticAccentsUseHueMatchedAccentsWhenTheyExist(t *testing.T) {
	// Orange, green, red, blue: every role has an accent within tolerance.
	guide := StyleGuideFromSpec(StyleSpec{ThemeColors: themeInputs("#E07B00", "#2E9E4F", "#C8102E", "#1F4E79")})
	p := guide.Palette
	if got, want := p.Success.Hex(), MustParseColor("#2E9E4F").Hex(); got != want {
		t.Errorf("Success = %s, want the green accent %s", got, want)
	}
	if got, want := p.Error.Hex(), MustParseColor("#C8102E").Hex(); got != want {
		t.Errorf("Error = %s, want the red accent %s", got, want)
	}
}

func TestSemanticAccentsKeepTemplateNamedSlots(t *testing.T) {
	// A template that names its positive / negative slots is honoured, even
	// when the slots are hue-unrelated and equal: it is the author's choice.
	guide := StyleGuideFromSpec(StyleSpec{
		ThemeColors:     themeInputs("#FD5108", "#FE7C39", "#FFAA72"),
		SemanticAccents: SemanticAccentSpec{Positive: "accent1", Negative: "accent2"},
	})
	p := guide.Palette
	if p.Success.Hex() != MustParseColor("#FD5108").Hex() || p.Error.Hex() != MustParseColor("#FE7C39").Hex() {
		t.Errorf("named roles not honoured: Success=%s Error=%s", p.Success.Hex(), p.Error.Hex())
	}
}

func TestSemanticAccentsGreyAccentIsNotARole(t *testing.T) {
	// A grey accent has hue 0 and would match "red" by hue alone.
	guide := StyleGuideFromSpec(StyleSpec{ThemeColors: themeInputs("#0B5394", "#808080", "#999999")})
	if p := guide.Palette; p.Error == MustParseColor("#808080") || p.Error == MustParseColor("#999999") {
		t.Errorf("Error = %s, a grey, picked as the negative role", p.Error.Hex())
	}
}
