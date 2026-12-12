package patterns

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/jsonschema"
	"github.com/sebahrens/json2pptx/internal/types"
	"github.com/sebahrens/json2pptx/svggen"
)

// iowa-like palette: black ink, gold brand accent1, grey accent2, white paper.
func iowaLikeContext(canvas string) ExpandContext {
	return ExpandContext{
		Theme: types.ThemeInfo{Colors: themeOf(
			"dk1", "#000000", "dk2", "#62666A", "lt1", "#FFFFFF", "lt2", "#BBBBBC",
			"accent1", "#FFCD00", "accent2", "#616669", "accent3", "#BBBCBC", "accent4", "#00A9E0")},
		CanvasHex: canvas,
	}
}

// A light brand accent on a white page is the brand, not a fill to swap for
// the grey that happens to read better (go-slide-creator-saxwr, iowa-32).
func TestDefaultAccentKeepsALightBrandColourOnPaper(t *testing.T) {
	for _, canvas := range []string{"", "#FFFFFF"} {
		if got := iowaLikeContext(canvas).DefaultAccent(); got != "accent1" {
			t.Errorf("canvas %q: default accent = %s, want the gold accent1", canvas, got)
		}
	}
}

func neutralShape(ctx ExpandContext, pct int) (*jsonschema.ShapeSpecInput, fillTone) {
	shape := &jsonschema.ShapeSpecInput{Geometry: "rect", Fill: neutralFillJSON(pct)}
	neutraliseInkTints(ctx, shape)
	tone, _ := parseFillTone(shape.Fill)
	return shape, tone
}

// A saturated navy dk1 does not turn a neutral tint into periwinkle; a black
// dk1 keeps its bytes.
func TestNeutralTintsStayGreyOnASaturatedInk(t *testing.T) {
	navy := glasgowLikeContext("")
	for _, pct := range []int{NeutralTint4, NeutralTint8, NeutralTint16, 40} {
		shape, tone := neutralShape(navy, pct)
		c, ok := effectiveFillColor(navy, tone)
		if !ok {
			t.Fatalf("pct %d: tint %s does not resolve", pct, shape.Fill)
		}
		if got := chroma(c); got > 3 {
			t.Errorf("pct %d: neutral tint %s resolves to %s, channel spread %d (not a grey)", pct, shape.Fill, c.Hex(), got)
		}
	}

	// No achromatic dk2 / tx2: the grey is a hex of dk1's lightness.
	noGrey := ExpandContext{Theme: types.ThemeInfo{Colors: themeOf("dk1", "#011451", "dk2", "#1B2A4A", "lt1", "#FFFFFF")}}
	shape, _ := neutralShape(noGrey, NeutralTint16)
	var hex string
	if err := json.Unmarshal(shape.Fill, &hex); err != nil || !strings.HasPrefix(hex, "#") {
		t.Fatalf("fill = %s, want a grey hex", shape.Fill)
	}
	if c := svggen.MustParseColor(hex); chroma(c) != 0 {
		t.Errorf("fallback grey %s is not neutral", hex)
	}

	for _, ctx := range []ExpandContext{iowaLikeContext(""), {Theme: types.ThemeInfo{Colors: themeOf("dk1", "#000000", "dk2", "#1B2A4A", "lt1", "#FFFFFF")}}} {
		want := neutralFillJSON(NeutralTint16)
		shape, _ := neutralShape(ctx, NeutralTint16)
		if string(shape.Fill) != string(want) {
			t.Errorf("black dk1: fill changed from %s to %s", want, shape.Fill)
		}
	}
}

// Harvey balls are drawn in a light ink on a dark layout, and keep the dark
// ink on paper and on a light highlighted row.
func TestHarveyInkFollowsTheLayoutBackground(t *testing.T) {
	dark := glasgowLikeContext("#011451")
	if got := dark.symbolInkOn(fillTone{Color: "none"}, "dk2"); got != "lt1" {
		t.Errorf("ink on a navy layout = %s, want lt1", got)
	}
	if got := dark.symbolInkOn(fillTone{Color: "accent2", LumMod: 10000, LumOff: 90000}, "dk2"); got == "lt1" {
		t.Errorf("ink on a light highlighted row = %s, want a dark ink", got)
	}
	svg, _ := thSymbolSVG(dark, thNormalizedScore{kind: thScaleHarvey, level: 4}, "lt1", nil)
	if strings.Contains(svg, `fill="#000000"`) || !strings.Contains(svg, `fill="#011451"`) {
		t.Errorf("ball on a navy page should be white ink over a page-coloured disc: %s", svg)
	}
	for _, canvas := range []string{"", "#FFFFFF"} {
		light := glasgowLikeContext(canvas)
		if got := light.symbolInkOn(fillTone{Color: "none"}, "dk2"); got != "dk2" {
			t.Errorf("canvas %q: ink = %s, want dk2 unchanged", canvas, got)
		}
	}
}

// The takeaway bar takes the template's primary fill, the colour the slide
// band the generator draws takes, so one deck draws one bar colour.
func TestTakeawayDefaultAccentIsThePrimaryFill(t *testing.T) {
	coral := ExpandContext{Theme: types.ThemeInfo{Colors: themeOf(
		"dk1", "#000000", "dk2", "#3E2723", "lt1", "#FFFFFF",
		"accent1", "#E64A19", "accent2", "#5D4037", "accent3", "#8D6E63")}}
	want := PrimaryFill(coral.Theme.Colors)
	if got := (TakeawaySpec{Text: "so what"}).accent(coral); got != want {
		t.Errorf("takeaway accent = %s, want the primary fill %s", got, want)
	}
}
