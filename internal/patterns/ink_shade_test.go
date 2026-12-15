package patterns

import (
	"encoding/json"
	"testing"

	"github.com/sebahrens/json2pptx/internal/jsonschema"
	"github.com/sebahrens/json2pptx/internal/types"
)

// Softened KPI peer cards keep the brand accent on the display figure (3:1
// large-text bar), darkened in hue only as far as needed; captions stay dark
// (go-slide-creator-tinsz).
func TestKPIPeerCardsKeepAccentFigure(t *testing.T) {
	p, ok := Default().Get("kpi-3up")
	if !ok {
		t.Fatal("kpi-3up not registered")
	}
	for tmpl, rgb := range midToneAccents {
		ctx := ctxWithAccent1(rgb)
		values := p.NewValues()
		raw := `[{"big":"$48M","small":"Annual revenue"},{"big":"118%","small":"Net retention"},{"big":"41d","small":"Sales cycle"}]`
		if err := json.Unmarshal([]byte(raw), values); err != nil {
			t.Fatal(err)
		}
		grid := mustExpand(t, p, ctx, values, nil)
		SoftenPeerFills(ctx, "kpi-3up", grid)
		ApplyReadableInk(ctx, grid)
		for _, cell := range grid.Rows[0].Cells {
			var text struct {
				Paragraphs []struct {
					Size  float64 `json:"size"`
					Color string  `json:"color"`
				} `json:"paragraphs"`
			}
			if err := json.Unmarshal(cell.Shape.Text, &text); err != nil {
				t.Fatal(err)
			}
			fig := text.Paragraphs[0]
			if fig.Color == "dk1" || fig.Color == "dk2" || fig.Color == "lt1" {
				t.Errorf("%s: figure ink = %s, want the accent", tmpl, fig.Color)
				continue
			}
			surface, _ := parseFillTone(cell.Shape.Fill)
			bg, _ := effectiveFillColor(ctx, surface)
			c, _ := resolveThemeColor(ctx, fig.Color)
			if r := c.ContrastWith(bg); r < 3.0 {
				t.Errorf("%s: figure %s on surface = %.2f, want >= 3", tmpl, fig.Color, r)
			}
			if text.Paragraphs[1].Color == "lt1" {
				t.Errorf("%s: caption left lt1 on the neutral surface", tmpl)
			}
		}
	}
}

// Mid-tone accents (warm-coral's primary, p-style's primary and the designer
// templates' teal and orange slots) on which white 12-13pt labels miss WCAG AA
// (go-slide-creator-v9tup review table).
var midToneAccents = map[string]string{
	"warm-coral":                "#E64A19",
	"p-style":                   "#FD5108",
	"atlas-multimaster/accent3": "#17A398",
	"harbor-artwork/accent3":    "#2BB3A3",
	"harbor-artwork/accent2":    "#F26B38",
	"atlas-multimaster/accent2": "#E4572E",
}

func ctxWithAccent1(rgb string) ExpandContext {
	ctx := themeCtx()
	for i := range ctx.Theme.Colors {
		if ctx.Theme.Colors[i].Name == "accent1" {
			ctx.Theme.Colors[i].RGB = rgb
		}
	}
	return ctx
}

// A saturated accent that lt1 misses is shaded until lt1 reads; the fixer
// never answers dk1 (pure black) while such a shade exists.
func TestAccentFillAndInkShadesInsteadOfBlack(t *testing.T) {
	for tmpl, rgb := range midToneAccents {
		for _, bar := range []float64{4.5, 3.0} {
			ctx := ctxWithAccent1(rgb)
			tone, ink := accentFillAndInk(ctx, fillTone{Color: "accent1"}, bar)
			if ink != "lt1" {
				t.Errorf("%s bar %.1f: ink = %s, want lt1 on a shaded accent", tmpl, bar, ink)
				continue
			}
			light, _ := resolveThemeColor(ctx, "lt1")
			raw, _ := effectiveFillColor(ctx, fillTone{Color: "accent1"})
			// The fill is judged at least at solidAccentInkBar whatever the
			// label's own bar, so one accent is one colour across patterns
			// (go-slide-creator-10knj).
			needsShade := light.ContrastWith(raw) < max(bar, solidAccentInkBar)
			if tone.Color != "accent1" || (tone.Shade != 0) != needsShade || (needsShade && tone.Shade < int(shadeMinKeep*100000)) {
				t.Errorf("%s bar %.1f: tone = %+v, want accent1 shaded only when lt1 misses (%v)", tmpl, bar, tone, needsShade)
			}
			fill, _ := effectiveFillColor(ctx, tone)
			if r := light.ContrastWith(fill); r < bar {
				t.Errorf("%s bar %.1f: lt1 on shaded fill = %.2f", tmpl, bar, r)
			}
		}
	}
}

// Hex fills get the shaded hex (the shape-grid resolver ignores modifiers on
// hex colours), tints and pale accents are left to the ink swap.
func TestShadeForLightInkScope(t *testing.T) {
	ctx := themeCtx()
	if tone, ok := shadeForLightInk(ctx, fillTone{Color: "#FD5108"}, 4.5); !ok || !isHexColor(tone.Color) || tone.Shade != 0 {
		t.Errorf("hex accent: got %+v ok=%v, want a shaded hex", tone, ok)
	}
	if _, ok := shadeForLightInk(ctx, fillTone{Color: "accent1", LumMod: tintLumMod, LumOff: tintLumOff}, 4.5); ok {
		t.Error("light tint must not be shaded dark")
	}
	if _, ok := shadeForLightInk(ctx, fillTone{Color: "#FFE600"}, 4.5); ok {
		t.Error("pale yellow accent must keep its surface and take dark ink")
	}
	if _, ok := shadeForLightInk(ctx, fillTone{Color: "lt2"}, 4.5); ok {
		t.Error("neutral surface must not be shaded")
	}
	if _, ok := shadeForLightInk(ctx, fillTone{Color: "accent1"}, 4.5); ok {
		t.Error("#2E5090 already reads with lt1; no shade expected")
	}
}

// ApplyReadableInk shades the fill of a pattern label written lt1 on a
// mid-tone accent and keeps the white type; a shape mixing dark and light ink
// keeps its fill and has only the light ink swapped.
func TestApplyReadableInkShadesAccentFill(t *testing.T) {
	ctx := ctxWithAccent1("#E64A19")
	label := &jsonschema.ShapeSpecInput{
		Geometry: "rect",
		Fill:     json.RawMessage(`"accent1"`),
		Text:     json.RawMessage(`{"content":"Design","size":13,"bold":true,"color":"lt1"}`),
	}
	mixed := &jsonschema.ShapeSpecInput{
		Geometry: "rect",
		Fill:     json.RawMessage(`"accent1"`),
		Text:     json.RawMessage(`{"paragraphs":[{"content":"A","color":"lt1"},{"content":"B","color":"dk2"}],"size":12}`),
	}
	grid := &jsonschema.ShapeGridInput{Rows: []jsonschema.GridRowInput{{Cells: []*jsonschema.GridCellInput{
		{Shape: label}, {Shape: mixed},
	}}}}
	ApplyReadableInk(ctx, grid)

	tone, ok := parseFillTone(label.Fill)
	if !ok || tone.Color != "accent1" || tone.Shade == 0 {
		t.Fatalf("label fill = %s, want shaded accent1", label.Fill)
	}
	var text map[string]any
	if err := json.Unmarshal(label.Text, &text); err != nil {
		t.Fatal(err)
	}
	if text["color"] != "lt1" {
		t.Errorf("label ink = %v, want lt1 kept", text["color"])
	}
	if string(mixed.Fill) != `"accent1"` {
		t.Errorf("mixed-ink shape fill = %s, want unchanged", mixed.Fill)
	}
}

// A template that sets accent_fill "brand-exact" keeps a pale accent at its
// exact colour and takes the dark ink that clears 4.5:1; without the key the
// default shade-first rule is unchanged; with it, an accent no ink clears
// still falls back to shading (go-slide-creator-dgwwd).
func TestAccentFillAndInkBrandExactOptIn(t *testing.T) {
	ctx := ctxWithAccent1("#FD5108")
	defTone, defInk := accentFillAndInk(ctx, fillTone{Color: "accent1"}, 4.5)
	if defInk != "lt1" || defTone.Shade == 0 {
		t.Fatalf("default: tone %+v ink %s, want a shaded accent with lt1", defTone, defInk)
	}

	ctx.Metadata = &types.TemplateMetadata{AccentFill: types.AccentFillBrandExact}
	tone, ink := accentFillAndInk(ctx, fillTone{Color: "accent1"}, 4.5)
	if tone != (fillTone{Color: "accent1"}) {
		t.Errorf("brand-exact tone = %+v, want the exact accent1", tone)
	}
	if ink == "lt1" {
		t.Errorf("brand-exact ink = lt1, want a dark ink")
	}
	fill, _ := effectiveFillColor(ctx, tone)
	inkRGB, _ := resolveThemeColor(ctx, ink)
	if r := inkRGB.ContrastWith(fill); r < 4.5 {
		t.Errorf("brand-exact ink %s on the exact accent = %.2f, want >= 4.5", ink, r)
	}

	// A hex accent keeps its hex too.
	if hexTone, _ := accentFillAndInk(ctx, fillTone{Color: "#FD5108"}, 4.5); hexTone.Color != "#FD5108" || hexTone.Shade != 0 {
		t.Errorf("brand-exact hex tone = %+v, want unchanged", hexTone)
	}

	// An unknown value is not an opt-in.
	ctx.Metadata = &types.TemplateMetadata{AccentFill: "other"}
	if got, _ := accentFillAndInk(ctx, fillTone{Color: "accent1"}, 4.5); got != defTone {
		t.Errorf("unknown accent_fill changed the tone: %+v vs %+v", got, defTone)
	}

	// No ink clears a mid-grey accent: brand-exact falls back to the default.
	grey := ctxWithAccent1("#767676")
	for i := range grey.Theme.Colors {
		switch grey.Theme.Colors[i].Name {
		case "lt1":
			grey.Theme.Colors[i].RGB = "#8A8A8A"
		case "dk1", "dk2":
			grey.Theme.Colors[i].RGB = "#6A6A6A"
		}
	}
	want, wantInk := accentFillAndInk(grey, fillTone{Color: "accent1"}, 4.5)
	grey.Metadata = &types.TemplateMetadata{AccentFill: types.AccentFillBrandExact}
	if got, gotInk := accentFillAndInk(grey, fillTone{Color: "accent1"}, 4.5); got != want || gotInk != wantInk {
		t.Errorf("no clearing ink: brand-exact = %+v/%s, want the default %+v/%s", got, gotInk, want, wantInk)
	}
}
