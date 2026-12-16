package main

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/testutil"
	"github.com/sebahrens/json2pptx/internal/types"
)

func transparentGridSlide(background *BackgroundInput, fill, textColor string) SlideInput {
	return SlideInput{
		Background: background,
		ShapeGrid: &ShapeGridInput{Rows: []GridRowInput{{Cells: []*GridCellInput{{
			Shape: &ShapeSpecInput{
				Geometry: "rect",
				Fill:     json.RawMessage(fill),
				Text:     json.RawMessage(`{"content":"Caption","color":"` + textColor + `","size":12}`),
			},
		}}}}},
	}
}

func TestParagraphFormContrastIgnoresUnusedOuterColor(t *testing.T) {
	theme := []types.ThemeColor{{Name: "lt1", RGB: "#FFFFFF"}}
	for _, tc := range []struct {
		name           string
		paragraphColor string
		wantFindings   int
	}{
		{"readable paragraph", "#111111", 0},
		{"unreadable paragraph", "#FFFFFF", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			slide := transparentGridSlide(nil, `"#FFFFFF"`, "#FFFFFF")
			slide.ShapeGrid.Rows[0].Cells[0].Shape.Text = json.RawMessage(`{"color":"#FFFFFF","paragraphs":[{"content":"Visible","color":"` + tc.paragraphColor + `","size":12}]}`)
			findings := contrastPredictions(collectContrastPreflightFindingsAt(&PresentationInput{Slides: []SlideInput{slide}}, nil, &types.ThemeInfo{Colors: theme}, 0, 0))
			if len(findings) != tc.wantFindings {
				t.Fatalf("got %d contrast predictions, want %d: %+v", len(findings), tc.wantFindings, findings)
			}
			if len(findings) == 1 && findings[0].Fix.Params["from"] != tc.paragraphColor {
				t.Errorf("prediction targets non-rendered outer color: %+v", findings[0].Fix)
			}
		})
	}
}

func TestTransparentGridContrastPreflightUsesEffectiveBackground(t *testing.T) {
	t.Setenv("JSON2PPTX_FITTREE", "0") // the subject is contrast at the authored text sizes, not the fit pass
	theme := []types.ThemeColor{
		{Name: "dk1", RGB: "#000000"},
		{Name: "lt1", RGB: "#FFFFFF"},
	}
	tests := []struct {
		name             string
		slide            SlideInput
		layoutBackground string
		wantBackground   string
		wantReplacement  string
	}{
		// Near-canvas text, not the canvas colour itself: an identical literal
		// colour on a transparent cell is deliberately hidden text and is left
		// alone (go-slide-creator-z668n).
		{"white slide", transparentGridSlide(&BackgroundInput{Color: "lt1"}, `"none"`, "#EEEEEE"), "", "#FFFFFF", "#000000"},
		{"dark slide", transparentGridSlide(&BackgroundInput{Color: "dk1"}, `"none"`, "#1A1A1A"), "", "#000000", "#FFFFFF"},
		{"dark layout", transparentGridSlide(nil, `"none"`, "#1A1A1A"), "#000000", "#000000", "#FFFFFF"},
		{"photo unknown", transparentGridSlide(&BackgroundInput{Image: "photo.png"}, `"none"`, "#FFFFFF"), "#000000", "", ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// The dark-page rules re-ink this grid before the pass runs, so the
			// pass has nothing left to predict; this test is about the pass.
			t.Setenv("JSON2PPTX_DARK_PAGE", "off")
			layouts := []types.LayoutMetadata{{ID: "slideLayout1", BackgroundHex: tc.layoutBackground}}
			tc.slide.LayoutID = "slideLayout1"
			in := &PresentationInput{Slides: []SlideInput{tc.slide}}
			findings := contrastPredictions(collectContrastPreflightFindingsAt(in, layouts, &types.ThemeInfo{Colors: theme}, 0, 0))
			if tc.wantBackground == "" {
				if len(findings) != 0 {
					t.Errorf("unknown photo background yielded predictions: %+v", findings)
				}
				return
			}
			if len(findings) != 1 {
				t.Fatalf("got %d contrast predictions, want 1: %+v", len(findings), findings)
			}
			if got := findings[0].Fix.Params["background_color"]; got != tc.wantBackground {
				t.Errorf("background = %v, want %s", got, tc.wantBackground)
			}
			if got := findings[0].Fix.Params["predicted_replacement"]; got != tc.wantReplacement {
				t.Errorf("replacement = %v, want %s", got, tc.wantReplacement)
			}
		})
	}
}

func TestAlphaGridContrastPreflightUsesEffectiveBackground(t *testing.T) {
	for _, tc := range []struct {
		name, background, fill, wantFill string
		wantPrediction                   bool
	}{
		{"half-dark", "#000000", `{"color":"accent1","alpha":50}`, "#172848", true},
		{"half-light", "#FFFFFF", `{"color":"accent1","alpha":50}`, "#97A8C8", false},
		{"half-photo", "", `{"color":"accent1","alpha":50}`, "", false},
		{"zero-dark", "#000000", `{"color":"accent1","alpha":0}`, "#000000", true},
		{"zero-light", "#FFFFFF", `{"color":"accent1","alpha":0}`, "#FFFFFF", false},
		{"zero-photo", "", `{"color":"accent1","alpha":0}`, "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			background := &BackgroundInput{Color: tc.background}
			if tc.background == "" {
				background = &BackgroundInput{Image: "photo.png"}
			}
			slide := transparentGridSlide(background, tc.fill, "#000000")
			findings := contrastPredictions(collectContrastPreflightFindingsAt(&PresentationInput{Slides: []SlideInput{slide}}, nil, &types.ThemeInfo{Colors: tintTestTheme}, 0, 0))
			if !tc.wantPrediction {
				if len(findings) != 0 {
					t.Errorf("unexpected predictions: %+v", findings)
				}
				return
			}
			if len(findings) != 1 {
				t.Fatalf("predictions = %+v, want one", findings)
			}
			if got := findings[0].Fix.Params["background_color"]; got != tc.wantFill {
				t.Errorf("effective fill = %v, want %s", got, tc.wantFill)
			}
			if got := findings[0].Fix.Params["predicted_replacement"]; got != "#FFFFFF" {
				t.Errorf("replacement = %v, want white", got)
			}
		})
	}
}

func TestGridContrastPreflightRespectsSlideOptOut(t *testing.T) {
	off := false
	slide := transparentGridSlide(&BackgroundInput{Color: "#FFFFFF"}, `"#FFFFFF"`, "#FFFFFF")
	slide.ContrastCheck = &off
	in := &PresentationInput{Slides: []SlideInput{slide}}
	if findings := contrastPredictions(collectContrastPreflightFindingsAt(in, nil, &types.ThemeInfo{Colors: s7wmhCmdTheme}, 0, 0)); len(findings) != 0 {
		t.Errorf("contrast_check:false predicted a shape-grid swap: %+v", findings)
	}
}

func TestTransparentGridPreflightReResolvesLayoutBackgroundAfterThemeOverride(t *testing.T) {
	slide := transparentGridSlide(nil, `"none"`, "#1A1A1A")
	slide.LayoutID = "slideLayout1"
	in := &PresentationInput{Slides: []SlideInput{slide}}
	layouts := []types.LayoutMetadata{{
		ID: "slideLayout1", BackgroundRef: "accent1", BackgroundHex: "#FFFFFF", // pre-override value
	}}
	modifiedTheme := []types.ThemeColor{
		{Name: "dk1", RGB: "#000000"}, {Name: "lt1", RGB: "#FFFFFF"},
		{Name: "accent1", RGB: "#000000"}, // effective deck theme
	}
	findings := contrastPredictions(collectContrastPreflightFindingsAt(in, layouts, &types.ThemeInfo{Colors: modifiedTheme}, 0, 0))
	if len(findings) != 1 {
		t.Fatalf("got %d predictions, want one against overridden accent1", len(findings))
	}
	if got := findings[0].Fix.Params["background_color"]; got != "#000000" {
		t.Errorf("predicted background = %v, want overridden #000000", got)
	}
}

func TestTransparentGridPreflightAppliesLayoutLumModAfterThemeOverride(t *testing.T) {
	slide := transparentGridSlide(nil, `"none"`, "#000000")
	slide.LayoutID = "slideLayout1"
	in := &PresentationInput{Slides: []SlideInput{slide}}
	layouts := []types.LayoutMetadata{{
		ID: "slideLayout1", BackgroundRef: "accent6", BackgroundHex: "#60A2F5",
		BackgroundMods: types.BackgroundColorModifiers{LumMod: 50000, HasLumMod: true},
	}}
	theme := []types.ThemeColor{
		{Name: "dk1", RGB: "#000000"}, {Name: "lt1", RGB: "#FFFFFF"},
		{Name: "accent6", RGB: "#60A2F5"},
	}
	findings := contrastPredictions(collectContrastPreflightFindingsAt(in, layouts, &types.ThemeInfo{Colors: theme}, 0, 0))
	if len(findings) != 1 {
		t.Fatalf("tinted-layout predictions = %+v, want one black-text correction", findings)
	}
	if got := findings[0].Fix.Params["background_color"]; got == "#60A2F5" || got == "" {
		t.Errorf("preflight used unmodified layout background: %v", got)
	}
	if got := findings[0].Fix.Params["predicted_replacement"]; got != "#FFFFFF" {
		t.Errorf("predicted replacement = %v, want white", got)
	}
}

func TestRunPresentationTransparentGridContrastMatchesPreflight(t *testing.T) {
	t.Setenv("JSON2PPTX_FITTREE", "0") // the subject is contrast at the authored text sizes, not the fit pass
	for _, tc := range []struct{ name, background, textColor string }{
		{"light", "#FFFFFF", "#EEEEEE"},
		{"dark", "#000000", "#1A1A1A"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			slide := transparentGridSlide(&BackgroundInput{Color: tc.background}, `"none"`, tc.textColor)
			slide.SlideType = "blank"
			input := &PresentationInput{
				Template: "midnight-blue", OutputFilename: "transparent-grid.pptx",
				Slides: []SlideInput{slide},
			}
			applyDefaults(input)
			predictions := contrastPredictions(collectContrastPreflightFindingsAt(input, nil, &types.ThemeInfo{Colors: s7wmhCmdTheme}, 0, 0))
			if len(predictions) != 1 {
				t.Fatalf("preflight predictions = %d, want 1", len(predictions))
			}
			result, cleanup, err := RunPresentation(context.Background(), input, RenderOptions{
				OutputDir: t.TempDir(), TemplatesDir: testutil.TemplatesDir(), StrictFit: "off", OutputValidation: "strict",
			})
			if cleanup != nil {
				defer cleanup()
			}
			if err != nil {
				t.Fatal(err)
			}
			var matched bool
			for _, swap := range result.GenResult.ContrastSwaps {
				if swap.Source != "shape_grid" {
					continue
				}
				if swap.BackgroundColor == tc.background && swap.ReplacedColor == predictions[0].Fix.Params["predicted_replacement"] {
					matched = true
				}
			}
			if !matched {
				t.Errorf("render swaps %+v do not match preflight replacement %v on %s", result.GenResult.ContrastSwaps, predictions[0].Fix.Params["predicted_replacement"], tc.background)
			}
		})
	}
}

func TestRunPresentationAlphaGridContrastMatchesPreflight(t *testing.T) {
	for _, tc := range []struct {
		name, fill, wantBackground string
	}{
		{"half", `{"color":"#2E5090","alpha":50}`, "#172848"},
		{"zero", `{"color":"#2E5090","alpha":0}`, "#000000"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			slide := transparentGridSlide(&BackgroundInput{Color: "#000000"}, tc.fill, "#000000")
			slide.SlideType = "blank"
			input := &PresentationInput{
				Template: "midnight-blue", OutputFilename: "alpha-grid.pptx",
				Slides: []SlideInput{slide},
			}
			applyDefaults(input)
			predictions := contrastPredictions(collectContrastPreflightFindingsAt(input, nil, &types.ThemeInfo{Colors: tintTestTheme}, 0, 0))
			if len(predictions) != 1 || predictions[0].Fix.Params["background_color"] != tc.wantBackground {
				t.Fatalf("preflight predictions = %+v, want one against %s", predictions, tc.wantBackground)
			}
			result, cleanup, err := RunPresentation(context.Background(), input, RenderOptions{
				OutputDir: t.TempDir(), TemplatesDir: testutil.TemplatesDir(), StrictFit: "off", OutputValidation: "strict",
			})
			if cleanup != nil {
				defer cleanup()
			}
			if err != nil {
				t.Fatal(err)
			}
			for _, swap := range result.GenResult.ContrastSwaps {
				if swap.Source == "shape_grid" && swap.BackgroundColor == tc.wantBackground &&
					swap.ReplacedColor == predictions[0].Fix.Params["predicted_replacement"] {
					return
				}
			}
			t.Errorf("render swaps %+v do not match preflight %+v", result.GenResult.ContrastSwaps, predictions[0])
		})
	}
}

func TestRunPresentationGridContrastOptOutHasNoSwap(t *testing.T) {
	off := false
	slide := transparentGridSlide(&BackgroundInput{Color: "#FFFFFF"}, `"none"`, "#FFFFFF")
	slide.SlideType = "blank"
	slide.ContrastCheck = &off
	input := &PresentationInput{
		Template: "midnight-blue", OutputFilename: "transparent-grid-optout.pptx",
		Slides: []SlideInput{slide},
	}
	applyDefaults(input)
	result, cleanup, err := RunPresentation(context.Background(), input, RenderOptions{
		OutputDir: t.TempDir(), TemplatesDir: testutil.TemplatesDir(), StrictFit: "off", OutputValidation: "strict",
	})
	if cleanup != nil {
		defer cleanup()
	}
	if err != nil {
		t.Fatal(err)
	}
	for _, swap := range result.GenResult.ContrastSwaps {
		if swap.Source == "shape_grid" {
			t.Errorf("contrast_check:false still generated grid swap: %+v", swap)
		}
	}
}

// Six members, not one: a lone member's role grows to 18pt regular, which is
// large text (3:1 holds for #0097A7 on white, 3.51), so neither preflight nor
// render has anything to correct. Six keep the role at the small sizes the
// 4.5:1 rule applies to (Wave 19 to 21 type growth, W22LEGACY).
func TestTeamBiosTransparentRoleContrastMatchesPreflight(t *testing.T) {
	input := &PresentationInput{
		Template: "warm-coral", OutputFilename: "team-bios-contrast.pptx",
		Slides: []SlideInput{{
			SlideType: "blank",
			Pattern: &PatternInput{
				Name:      "team-bios",
				Values:    json.RawMessage(`{"members":[{"name":"Ada Lovelace","role":"Lead analyst","bio":"Data strategy"},{"name":"Ben Okoro","role":"Lead analyst","bio":"Data strategy"},{"name":"Cy Young","role":"Lead analyst","bio":"Data strategy"},{"name":"Di Prince","role":"Lead analyst","bio":"Data strategy"},{"name":"Ed Nash","role":"Lead analyst","bio":"Data strategy"},{"name":"Fay Lane","role":"Lead analyst","bio":"Data strategy"}]}`),
				Overrides: json.RawMessage(`{"accent":"accent4"}`),
			},
		}},
	}
	applyDefaults(input)
	layouts, theme, width, height := fitReportGeometry(input.Template, testutil.TemplatesDir())
	if theme == nil {
		t.Fatal("warm-coral theme not loaded")
	}
	var predicted bool
	for _, finding := range contrastPredictions(collectFitFindings(input, layouts, width, height, theme)) {
		if strings.Contains(finding.Message, "#0097A7") && strings.Contains(finding.Message, "on #FFFFFF") {
			if finding.Fix != nil {
				t.Errorf("derived team-bios grid must not offer a raw shape_grid repair: %+v", finding.Fix)
			}
			predicted = true
		}
	}
	if !predicted {
		t.Error("fit preflight did not flag accent4 role text on the transparent card")
	}
	result, cleanup, err := RunPresentation(context.Background(), input, RenderOptions{
		OutputDir: t.TempDir(), TemplatesDir: testutil.TemplatesDir(), StrictFit: "off", OutputValidation: "strict",
	})
	if cleanup != nil {
		defer cleanup()
	}
	if err != nil {
		t.Fatal(err)
	}
	for _, swap := range result.GenResult.ContrastSwaps {
		// Peers resolve as a group: the six roles share one corrected ink, so the
		// swap is sourced shape_grid_group (internal/generator/grid_contrast_groups.go).
		if (swap.Source == "shape_grid" || swap.Source == "shape_grid_group") && swap.OriginalColor == "#0097A7" && swap.BackgroundColor == "#FFFFFF" {
			return
		}
	}
	t.Errorf("render did not correct accent4 role text on the transparent card: %+v", result.GenResult.ContrastSwaps)
}
