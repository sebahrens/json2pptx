package generator

import (
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/types"
	"github.com/sebahrens/json2pptx/svggen"
)

func TestDetectContrastPreflight_HexPair(t *testing.T) {
	pairs := []ContrastPreflightPair{
		{
			Path:       "/slides/0/shape_grid/rows/0/cells/0/shape/text",
			Foreground: "#FFFFFF",
			Background: "#FFE8D4", // pale background — white text fails contrast
			Source:     "shape_grid",
		},
	}
	findings := DetectContrastPreflight(pairs, nil)

	if len(findings) != 1 {
		t.Fatalf("expected 1 finding, got %d", len(findings))
	}
	f := findings[0]
	if f.Code != patterns.ErrCodeContrastPredicted {
		t.Errorf("code = %q, want %q", f.Code, patterns.ErrCodeContrastPredicted)
	}
	if f.Action != "info" {
		t.Errorf("action = %q, want info", f.Action)
	}
	if f.Fix == nil || f.Fix.Kind != "replace_color" {
		t.Errorf("fix should be replace_color, got %v", f.Fix)
	}
	if f.Fix.Params["source"] != "shape_grid" {
		t.Errorf("expected source=shape_grid, got %v", f.Fix.Params["source"])
	}
	if _, ok := f.Fix.Params["predicted_replacement"]; !ok {
		t.Errorf("fix params should include predicted_replacement")
	}
	if f.Fix.Params["from"] != "#FFFFFF" || f.Fix.Params["to"] != f.Fix.Params["predicted_replacement"] ||
		f.Fix.Params["target"] != "text" || f.Fix.Params["path"] != pairs[0].Path {
		t.Errorf("fix must be directly executable against authored text: %+v", f.Fix.Params)
	}
}

func TestDetectContrastPreflight_GradientDoesNotClaimSingleColorRepair(t *testing.T) {
	findings := DetectContrastPreflight([]ContrastPreflightPair{{
		Path: "/slides/0/content/1", Foreground: "#FFFFFF",
		Backgrounds: []string{"#00023A", "#A53F51", "#E89756"},
		Gradient:    true, Source: "placeholder_fill", TextPt: 24,
	}}, nil)
	if len(findings) != 1 {
		t.Fatalf("gradient findings = %+v, want one", findings)
	}
	f := findings[0]
	if f.Code != patterns.ErrCodeContrastUnresolved || f.Action != "refuse" || f.Fix != nil {
		t.Fatalf("gradient must block without a fake text replacement: %+v", f)
	}
	if !strings.Contains(f.Message, "#E89756") || !strings.Contains(f.Message, "required 3.0:1") {
		t.Errorf("finding lost worst-stop evidence: %s", f.Message)
	}
}

func TestDetectContrastPreflight_TranslucentGradientTextIsUnresolved(t *testing.T) {
	findings := DetectContrastPreflight([]ContrastPreflightPair{{
		Path: "/slides/0/content/0", Foreground: "#FFFFFF",
		ForegroundMods: types.BackgroundColorModifiers{HasAlpha: true, Alpha: 50000},
		Backgrounds:    []string{"#000000", "#111111"}, Gradient: true,
	}}, nil)
	if len(findings) != 1 || findings[0].Code != patterns.ErrCodeContrastUnresolved || findings[0].Action != "refuse" {
		t.Fatalf("alpha varies against gradient; do not emit a safe verdict: %+v", findings)
	}
}

func TestDetectContrastPreflight_InterpolatedColorCanFailWhenStopsPass(t *testing.T) {
	black := svggen.MustParseColor("#000000")
	for _, stop := range []string{"#ED0000", "#008800"} {
		if ratio := black.ContrastWith(svggen.MustParseColor(stop)); ratio < 4.5 {
			t.Fatalf("test endpoint %s is not readable: %.2f", stop, ratio)
		}
	}
	findings := DetectContrastPreflight([]ContrastPreflightPair{{
		Path: "/slides/0/content/0", Foreground: "#000000",
		Backgrounds: []string{"#ED0000", "#008800"}, Gradient: true,
	}}, nil)
	if len(findings) != 1 || findings[0].Code != patterns.ErrCodeContrastUnresolved {
		t.Fatalf("unreadable interpolated middle was missed: %+v", findings)
	}
	if strings.Contains(findings[0].Message, "#ED0000") || strings.Contains(findings[0].Message, "#008800") {
		t.Errorf("finding should name an interior color, not a readable endpoint: %s", findings[0].Message)
	}
}

func TestDetectContrastPreflight_SchemeColorResolution(t *testing.T) {
	themeColors := []types.ThemeColor{
		{Name: "lt1", RGB: "#FFFFFF"},
		{Name: "accent3", RGB: "#FFE8D4"}, // pale — white text on this fails contrast
	}
	pairs := []ContrastPreflightPair{
		{
			Path:       "/slides/0/shape_grid/rows/0/cells/0/shape/text",
			Foreground: "lt1",
			Background: "accent3",
		},
	}
	findings := DetectContrastPreflight(pairs, themeColors)

	if len(findings) != 1 {
		t.Fatalf("expected 1 finding for low-contrast scheme pair, got %d", len(findings))
	}
}

func TestDetectContrastPreflight_ModifiedTemplateForeground(t *testing.T) {
	theme := []types.ThemeColor{{Name: "lt1", RGB: "#FFFFFF"}, {Name: "dk2", RGB: "#44546A"}}
	for _, tc := range []struct {
		name, foreground string
		mods             types.BackgroundColorModifiers
		wantOriginal     string
		wantFinding      bool
	}{
		{"light scheme modifier", "bg1", types.BackgroundColorModifiers{LumMod: 95000, HasLumMod: true}, "#F2F2F2", true},
		{"dark scheme modifier", "bg1", types.BackgroundColorModifiers{LumMod: 40000, HasLumMod: true}, "", false},
		{"zero luminance becomes black", "bg1", types.BackgroundColorModifiers{LumMod: 0, HasLumMod: true}, "", false},
		{"transparent text", "bg1", types.BackgroundColorModifiers{Alpha: 0, HasAlpha: true}, "#FFFFFF", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			findings := DetectContrastPreflight([]ContrastPreflightPair{{
				Path: "/slides/0/content/0", Foreground: tc.foreground, ForegroundMods: tc.mods,
				Background: "#FFFFFF", Source: "slide_background", AuthorBackground: true,
			}}, theme)
			if (len(findings) == 1) != tc.wantFinding {
				t.Fatalf("findings = %+v, want finding = %t", findings, tc.wantFinding)
			}
			if tc.wantFinding && !strings.Contains(findings[0].Message, tc.wantOriginal+" → ") {
				t.Errorf("visible foreground missing from finding: %q", findings[0].Message)
			}
		})
	}
}

func TestDetectContrastPreflight_DerivedGridHasNoUnreachableRepair(t *testing.T) {
	findings := DetectContrastPreflight([]ContrastPreflightPair{{
		Path:       "/slides/0/pattern/rows/0/cells/0/shape/text",
		Foreground: "#FFFFFF",
		Background: "#FFE8D4",
		Source:     "derived_shape_grid",
	}}, nil)
	if len(findings) != 1 || findings[0].Fix != nil {
		t.Fatalf("derived pattern grid must predict contrast without an unexecutable repair: %+v", findings)
	}
}

func TestDetectContrastPreflight_HighContrastNoFinding(t *testing.T) {
	pairs := []ContrastPreflightPair{
		{
			Foreground: "#000000",
			Background: "#FFFFFF",
		},
	}
	findings := DetectContrastPreflight(pairs, nil)
	if len(findings) != 0 {
		t.Errorf("expected no findings for black-on-white, got %d", len(findings))
	}
}

func TestDetectContrastPreflight_UnresolvableSchemeSkipped(t *testing.T) {
	pairs := []ContrastPreflightPair{
		{
			Foreground: "accent99",
			Background: "#FFFFFF",
		},
	}
	findings := DetectContrastPreflight(pairs, nil)
	if len(findings) != 0 {
		t.Errorf("expected no findings for unresolved scheme, got %d", len(findings))
	}
}

func TestDetectContrastPreflight_Empty(t *testing.T) {
	if findings := DetectContrastPreflight(nil, nil); findings != nil {
		t.Errorf("expected nil for empty pairs, got %v", findings)
	}
}

// renderTimeShapeGridSwap runs the render-time shape-grid contrast pass on a
// minimal shape with an sRGB text color over an sRGB fill and returns the
// single ContrastSwap it produces (or fails the test).
func renderTimeShapeGridSwap(t *testing.T, fillHex, textHex string, themeColors []types.ThemeColor) ContrastSwap {
	t.Helper()
	shape := []byte(
		`<p:sp><p:spPr><a:solidFill><a:srgbClr val="` + fillHex + `"/></a:solidFill></p:spPr>` +
			`<p:txBody><a:p><a:r><a:rPr><a:solidFill><a:srgbClr val="` + textHex + `"/></a:solidFill></a:rPr>` +
			`<a:t>Hi</a:t></a:r></a:p></p:txBody></p:sp>`)
	_, swaps := fixShapeXMLContrast(shape, themeColors, nil, slideCanvas{})
	if len(swaps) != 1 {
		t.Fatalf("expected exactly 1 render-time swap, got %d (%v)", len(swaps), swaps)
	}
	return swaps[0]
}

// TestContrastPreflight_WhiteOnLightAccentMatchesRender is the core regression:
// white text on a light accent must be predicted as the same flipped color the
// renderer produces (dk1), not the muddy mid-gray EnsureContrast yields.
func TestContrastPreflight_WhiteOnLightAccentMatchesRender(t *testing.T) {
	themeColors := []types.ThemeColor{
		{Name: "dk1", RGB: "#1A1A1A"},
		{Name: "lt1", RGB: "#FFFFFF"},
		{Name: "accent3", RGB: "#FFE8D4"},
	}

	swap := renderTimeShapeGridSwap(t, "FFE8D4", "FFFFFF", themeColors)

	findings := DetectContrastPreflight([]ContrastPreflightPair{{
		Foreground: "#FFFFFF",
		Background: "#FFE8D4",
		Source:     "shape_grid",
	}}, themeColors)
	if len(findings) != 1 {
		t.Fatalf("expected 1 preflight finding, got %d", len(findings))
	}

	predicted := findings[0].Fix.Params["predicted_replacement"]
	if predicted != swap.ReplacedColor {
		t.Errorf("predicted replacement %v != render-time swap %q", predicted, swap.ReplacedColor)
	}
	// White is a pure neutral, so the renderer flips to dk1 rather than lerping.
	if predicted != "#1A1A1A" {
		t.Errorf("expected flip to dk1 #1A1A1A, got %v", predicted)
	}
	if mode := findings[0].Fix.Params["replacement_mode"]; mode != contrastModeFlip {
		t.Errorf("replacement_mode = %v, want %q", mode, contrastModeFlip)
	}
}

// TestContrastPreflight_NonNeutralLowContrastMatchesRender: a non-neutral
// low-contrast shape-grid foreground snaps to the palette (not a lerped tint)
// in both the renderer and the predictor, and they must agree
// (go-slide-creator-z668n).
func TestContrastPreflight_NonNeutralLowContrastMatchesRender(t *testing.T) {
	themeColors := []types.ThemeColor{
		{Name: "dk1", RGB: "#1A1A1A"},
		{Name: "lt1", RGB: "#FFFFFF"},
	}

	swap := renderTimeShapeGridSwap(t, "FFFFFF", "CCCCCC", themeColors)

	findings := DetectContrastPreflight([]ContrastPreflightPair{{
		Foreground: "#CCCCCC",
		Background: "#FFFFFF",
		Source:     "shape_grid",
	}}, themeColors)
	if len(findings) != 1 {
		t.Fatalf("expected 1 preflight finding, got %d", len(findings))
	}

	predicted := findings[0].Fix.Params["predicted_replacement"]
	if predicted != swap.ReplacedColor {
		t.Errorf("predicted replacement %v != render-time swap %q", predicted, swap.ReplacedColor)
	}
	if predicted != "#1A1A1A" {
		t.Errorf("expected palette dk1 #1A1A1A, got %v", predicted)
	}
	if mode := findings[0].Fix.Params["replacement_mode"]; mode != contrastModeFlip {
		t.Errorf("replacement_mode = %v, want %q", mode, contrastModeFlip)
	}
}

// TestContrastPreflight_NeutralSchemeForegroundFlips verifies that a pure-neutral
// foreground authored as a scheme name (lt1) is classified as a flip just like
// the literal hex form — the preflight must match the render-time scheme path.
func TestContrastPreflight_NeutralSchemeForegroundFlips(t *testing.T) {
	themeColors := []types.ThemeColor{
		{Name: "dk1", RGB: "#1A1A1A"},
		{Name: "lt1", RGB: "#FFFFFF"},
		{Name: "accent3", RGB: "#FFE8D4"},
	}
	findings := DetectContrastPreflight([]ContrastPreflightPair{{
		Foreground: "lt1",
		Background: "accent3",
		Source:     "shape_grid",
	}}, themeColors)
	if len(findings) != 1 {
		t.Fatalf("expected 1 finding, got %d", len(findings))
	}
	if mode := findings[0].Fix.Params["replacement_mode"]; mode != contrastModeFlip {
		t.Errorf("replacement_mode = %v, want %q", mode, contrastModeFlip)
	}
	if predicted := findings[0].Fix.Params["predicted_replacement"]; predicted != "#1A1A1A" {
		t.Errorf("expected flip to dk1 #1A1A1A, got %v", predicted)
	}
}
