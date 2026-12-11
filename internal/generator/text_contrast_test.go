package generator

import (
	"fmt"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/slidepath"
	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/types"
	"github.com/sebahrens/json2pptx/svggen"
)

// consultingThemeColors returns consulting-style theme colors for testing.
func consultingThemeColors() []types.ThemeColor {
	return []types.ThemeColor{
		{Name: "dk1", RGB: "#000000"},
		{Name: "lt1", RGB: "#FFFFFF"},
		{Name: "dk2", RGB: "#000000"},
		{Name: "lt2", RGB: "#EBEBEB"},
		{Name: "accent1", RGB: "#FD5108"}, // brand orange
		{Name: "accent2", RGB: "#FE7C39"},
		{Name: "accent3", RGB: "#FFAA72"},
		{Name: "accent4", RGB: "#A1A8B3"},
		{Name: "accent5", RGB: "#B5BCC4"},
		{Name: "accent6", RGB: "#CBD1D6"},
	}
}

func TestEnforceTextContrastInShapeSkipsEmptyTemplateText(t *testing.T) {
	for _, tc := range []struct {
		name, value string
		wantSwaps   int
	}{
		{"empty", "", 0},
		{"whitespace", "   ", 0},
		{"populated", "Visible", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			slide := bodySlide(tc.value)
			shape := &slide.CommonSlideData.ShapeTree.Shapes[0]
			const style = `<a:lvl1pPr><a:defRPr sz="1200"><a:solidFill><a:schemeClr val="lt1"/></a:solidFill></a:defRPr></a:lvl1pPr>`
			shape.TextBody.ListStyle.Inner = style
			swaps := enforceTextContrastInShape(shape, svggen.MustParseColor("#FFFFFF"), "#FFFFFF", modernLikeTheme(), 0, nil, true)
			if len(swaps) != tc.wantSwaps {
				t.Fatalf("got %d swaps, want %d: %+v", len(swaps), tc.wantSwaps, swaps)
			}
			if tc.wantSwaps == 0 && shape.TextBody.ListStyle.Inner != style {
				t.Errorf("empty shape style was rewritten: %q", shape.TextBody.ListStyle.Inner)
			}
		})
	}
}

func TestEnforceTextContrastInShapeResolvesModifiedSchemeColor(t *testing.T) {
	for _, tc := range []struct {
		name, modifier string
		wantSwap       bool
	}{
		{"light modifier needs repair", "95000", true},
		{"dark modifier already reads", "40000", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			slide := bodySlide("Visible")
			shape := &slide.CommonSlideData.ShapeTree.Shapes[0]
			shape.TextBody.ListStyle.Inner = `<a:lvl1pPr><a:defRPr sz="1200"><a:solidFill><a:schemeClr val="bg1"><a:lumMod val="` + tc.modifier + `"/></a:schemeClr></a:solidFill></a:defRPr></a:lvl1pPr>`
			before := shape.TextBody.ListStyle.Inner
			swaps := enforceTextContrastInShape(shape, svggen.MustParseColor("#FFFFFF"), "#FFFFFF", modernLikeTheme(), 0, nil, true)
			if (len(swaps) == 1) != tc.wantSwap {
				t.Fatalf("swaps = %+v, wantSwap=%t", swaps, tc.wantSwap)
			}
			if tc.wantSwap {
				if swaps[0].RatioBefore >= 4.5 || swaps[0].RatioAfter < 4.5 {
					t.Errorf("modified foreground was not repaired to AA: %+v", swaps[0])
				}
				if strings.Contains(shape.TextBody.ListStyle.Inner, "lumMod") || !strings.Contains(shape.TextBody.ListStyle.Inner, "<a:srgbClr") {
					t.Errorf("old modifier survived the replacement: %q", shape.TextBody.ListStyle.Inner)
				}
			} else if shape.TextBody.ListStyle.Inner != before {
				t.Errorf("readable modified color was rewritten: %q", shape.TextBody.ListStyle.Inner)
			}
		})
	}
}

func TestExtractLayoutBackgroundColor(t *testing.T) {
	tests := []struct {
		name string
		xml  string
		want string
	}{
		{
			name: "sRGB solid fill background",
			xml: `<p:sldLayout xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main">
				<p:cSld name="Section Header">
					<p:bg>
						<p:bgPr>
							<a:solidFill>
								<a:srgbClr val="FFE8D4"/>
							</a:solidFill>
						</p:bgPr>
					</p:bg>
					<p:spTree/>
				</p:cSld>
			</p:sldLayout>`,
			want: "#FFE8D4",
		},
		{
			name: "scheme color background",
			xml: `<p:sldLayout xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main">
				<p:cSld>
					<p:bg>
						<p:bgPr>
							<a:solidFill>
								<a:schemeClr val="bg2"/>
							</a:solidFill>
						</p:bgPr>
					</p:bg>
					<p:spTree/>
				</p:cSld>
			</p:sldLayout>`,
			want: "#EBEBEB",
		},
		{
			name: "no background element",
			xml: `<p:sldLayout xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main">
				<p:cSld>
					<p:spTree/>
				</p:cSld>
			</p:sldLayout>`,
			want: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := template.ResolveLayoutBackgroundHex([]byte(tt.xml), consultingThemeColors())
			if got != tt.want {
				t.Errorf("template.ResolveLayoutBackgroundHex() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestTintedLayoutBackgroundKeepsReadableWhiteText(t *testing.T) {
	theme := []types.ThemeColor{{Name: "accent6", RGB: "#60A2F5"}, {Name: "lt1", RGB: "#FFFFFF"}}
	layout := []byte(`<p:sldLayout><p:cSld><p:bg><p:bgPr><a:solidFill><a:schemeClr val="accent6"><a:lumMod val="50000"/></a:schemeClr></a:solidFill></p:bgPr></p:cSld></p:sldLayout>`)
	bgHex := template.ResolveLayoutBackgroundHex(layout, theme)
	if bgHex == "#60A2F5" || bgHex == "" {
		t.Fatalf("contrast pass background = %q, want visible darkened accent", bgHex)
	}
	slide := &slideXML{CommonSlideData: commonSlideDataXML{ShapeTree: shapeTreeXML{Shapes: []shapeXML{{
		TextBody: &textBodyXML{
			ListStyle:  &listStyleXML{Inner: `<a:lvl1pPr><a:defRPr sz="3200" b="1"><a:solidFill><a:schemeClr val="bg1"/></a:solidFill></a:defRPr></a:lvl1pPr>`},
			Paragraphs: []paragraphXML{{Runs: []runXML{{Text: "Thank You"}}}},
		},
	}}}}}
	swaps := enforceTextContrastInSlideExcept(slide, bgHex, theme, 0, nil, false, nil, nil)
	if len(swaps) != 0 {
		t.Errorf("readable white text was wrongly recolored on dark layout background: %+v", swaps)
	}
	if got := slide.CommonSlideData.ShapeTree.Shapes[0].TextBody.ListStyle.Inner; !strings.Contains(got, `schemeClr val="bg1"`) {
		t.Errorf("white text lost its scheme color: %s", got)
	}
}

func TestInheritedTemplateBackgroundFallsBackToTintedMaster(t *testing.T) {
	theme := []types.ThemeColor{{Name: "accent6", RGB: "#60A2F5"}, {Name: "lt1", RGB: "#FFFFFF"}}
	layout := []byte(`<p:sldLayout><p:cSld><p:spTree/></p:cSld></p:sldLayout>`)
	master := []byte(`<p:sldMaster><p:cSld><p:bg><p:bgPr><a:solidFill><a:schemeClr val="accent6"><a:lumMod val="50000"/></a:schemeClr></a:solidFill></p:bgPr></p:bg></p:cSld></p:sldMaster>`)
	bg := inheritedTemplateBackgroundHex(layout, master, theme, 0, 0)
	if bg == "" || bg == "#60A2F5" {
		t.Fatalf("inherited background = %q, want darkened master accent", bg)
	}
	if ratio := svggen.MustParseColor(bg).ContrastWith(svggen.MustParseColor("#FFFFFF")); ratio < 4.5 {
		t.Errorf("white text on inherited master background %s only reaches %.2f:1", bg, ratio)
	}
	withOwnBackground := []byte(`<p:sldLayout><p:cSld><p:bg><p:bgPr><a:solidFill><a:srgbClr val="FFFFFF"/></a:solidFill></p:bgPr></p:bg></p:cSld></p:sldLayout>`)
	if got := inheritedTemplateBackgroundHex(withOwnBackground, master, theme, 0, 0); got != "#FFFFFF" {
		t.Errorf("layout background lost precedence over master: %s", got)
	}
}

func TestResolveSchemeColorToHex(t *testing.T) {
	tc := consultingThemeColors()

	tests := []struct {
		scheme string
		want   string
	}{
		{"accent1", "#FD5108"},
		{"accent2", "#FE7C39"},
		{"tx1", "#000000"},
		{"bg1", "#FFFFFF"},
		{"bg2", "#EBEBEB"},
		{"unknown_color", ""},
	}

	for _, tt := range tests {
		t.Run(tt.scheme, func(t *testing.T) {
			got := resolveSchemeColorToHex(tt.scheme, tc)
			if got != tt.want {
				t.Errorf("resolveSchemeColorToHex(%q) = %q, want %q", tt.scheme, got, tt.want)
			}
		})
	}
}

func TestFixSchemeColorsForContrast(t *testing.T) {
	tc := consultingThemeColors()
	// Section divider background: #FFE8D4 (peach/cream)
	bgColor := svggen.MustParseColor("#FFE8D4")

	tests := []struct {
		name         string
		xmlIn        string
		wantChange   bool // true if we expect the XML to be modified
		wantNoScheme bool // true if scheme color should be replaced with sRGB
	}{
		{
			name:         "accent1 on cream background - low contrast, should fix",
			xmlIn:        `<a:lvl1pPr><a:defRPr sz="2400"><a:solidFill><a:schemeClr val="accent1"/></a:solidFill></a:defRPr></a:lvl1pPr>`,
			wantChange:   true,
			wantNoScheme: true,
		},
		{
			name:         "tx1 (black) on cream background - good contrast, no change",
			xmlIn:        `<a:lvl1pPr><a:defRPr sz="2400"><a:solidFill><a:schemeClr val="tx1"/></a:solidFill></a:defRPr></a:lvl1pPr>`,
			wantChange:   false,
			wantNoScheme: false,
		},
		{
			name:         "no solidFill - no change",
			xmlIn:        `<a:lvl1pPr><a:defRPr sz="2400"/></a:lvl1pPr>`,
			wantChange:   false,
			wantNoScheme: false,
		},
		{
			name:         "sRGB color already - not touched",
			xmlIn:        `<a:lvl1pPr><a:defRPr><a:solidFill><a:srgbClr val="FF0000"/></a:solidFill></a:defRPr></a:lvl1pPr>`,
			wantChange:   false,
			wantNoScheme: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var sw []ContrastSwap
			got := fixSchemeColorsForContrast(tt.xmlIn, contrastEnv{bg: bgColor, bgHex: "#FFE8D4", theme: tc}, &sw, "TestShape", "test", false, svggen.WCAGAALarge)

			changed := got != tt.xmlIn
			if changed != tt.wantChange {
				t.Errorf("changed = %v, want %v\n  input:  %s\n  output: %s", changed, tt.wantChange, tt.xmlIn, got)
			}

			if tt.wantNoScheme && strings.Contains(got, "schemeClr") {
				t.Errorf("expected schemeClr to be replaced with srgbClr, but still found schemeClr in: %s", got)
			}

			if tt.wantNoScheme && !strings.Contains(got, "srgbClr") {
				t.Errorf("expected srgbClr in output, but not found in: %s", got)
			}

			// Verify the replacement color has good contrast
			if tt.wantChange && tt.wantNoScheme {
				// Extract the new sRGB color value
				idx := strings.Index(got, `srgbClr val="`)
				if idx < 0 {
					t.Fatal("could not find srgbClr val in output")
				}
				hexStart := idx + len(`srgbClr val="`)
				hexEnd := strings.Index(got[hexStart:], `"`)
				newHex := "#" + got[hexStart:hexStart+hexEnd]

				newColor, err := svggen.ParseColor(newHex)
				if err != nil {
					t.Fatalf("failed to parse replacement color %s: %v", newHex, err)
				}

				ratio := newColor.ContrastWith(bgColor)
				if ratio < svggen.WCAGAALarge {
					t.Errorf("replacement color %s has contrast ratio %.2f against %s, want >= %.1f",
						newHex, ratio, bgColor.Hex(), svggen.WCAGAALarge)
				}
			}
		})
	}
}

func TestEnforceTextContrastInSlide(t *testing.T) {
	tc := consultingThemeColors()
	bgHex := "#FFE8D4" // Cream background

	slide := &slideXML{
		CommonSlideData: commonSlideDataXML{
			ShapeTree: shapeTreeXML{
				Shapes: []shapeXML{
					{
						NonVisualProperties: nonVisualPropertiesXML{
							ConnectionNonVisual: connectionNonVisualXML{Name: "Text Placeholder 2"},
						},
						TextBody: &textBodyXML{
							ListStyle: &listStyleXML{
								Inner: `<a:lvl1pPr marL="0" indent="0" algn="r"><a:lnSpc><a:spcPct val="80000"/></a:lnSpc><a:spcBef><a:spcPts val="0"/></a:spcBef><a:spcAft><a:spcPts val="0"/></a:spcAft><a:buNone/><a:defRPr sz="2400" b="0" kern="100" spc="-50" baseline="0"><a:solidFill><a:schemeClr val="accent1"/></a:solidFill></a:defRPr></a:lvl1pPr>`,
							},
							Paragraphs: []paragraphXML{
								{
									Runs: []runXML{
										{
											RunProperties: &runPropertiesXML{
												Lang: "en-US",
											},
											Text: "Test content",
										},
									},
								},
							},
						},
					},
				},
			},
		},
	}

	enforceTextContrastInSlideExcept(slide, bgHex, tc, 0, nil, false, nil, nil)

	lstInner := slide.CommonSlideData.ShapeTree.Shapes[0].TextBody.ListStyle.Inner

	// Verify scheme color was replaced
	if strings.Contains(lstInner, `schemeClr val="accent1"`) {
		t.Error("expected accent1 schemeClr to be replaced, but it's still present")
	}

	if !strings.Contains(lstInner, "srgbClr") {
		t.Error("expected srgbClr replacement, but not found in lstStyle")
	}

	// Verify the defRPr and other attributes are preserved
	if !strings.Contains(lstInner, `sz="2400"`) {
		t.Error("expected sz attribute to be preserved")
	}
	if !strings.Contains(lstInner, `kern="100"`) {
		t.Error("expected kern attribute to be preserved")
	}
}

func TestEnforceTextContrastInSlide_NoBackground(t *testing.T) {
	tc := consultingThemeColors()

	slide := &slideXML{
		CommonSlideData: commonSlideDataXML{
			ShapeTree: shapeTreeXML{
				Shapes: []shapeXML{
					{
						TextBody: &textBodyXML{
							ListStyle: &listStyleXML{
								Inner: `<a:lvl1pPr><a:defRPr><a:solidFill><a:schemeClr val="accent1"/></a:solidFill></a:defRPr></a:lvl1pPr>`,
							},
							Paragraphs: []paragraphXML{},
						},
					},
				},
			},
		},
	}

	original := slide.CommonSlideData.ShapeTree.Shapes[0].TextBody.ListStyle.Inner

	// No background = should not change anything
	enforceTextContrastInSlideExcept(slide, "", tc, 0, nil, false, nil, nil)

	after := slide.CommonSlideData.ShapeTree.Shapes[0].TextBody.ListStyle.Inner
	if after != original {
		t.Errorf("expected no change when bgHex is empty, but lstStyle was modified:\n  before: %s\n  after:  %s", original, after)
	}
}

func TestEnforceTextContrastInSlide_GoodContrastUnchanged(t *testing.T) {
	tc := consultingThemeColors()

	// White background + black text (tx1 = dk1 = #000000) = great contrast
	slide := &slideXML{
		CommonSlideData: commonSlideDataXML{
			ShapeTree: shapeTreeXML{
				Shapes: []shapeXML{
					{
						TextBody: &textBodyXML{
							ListStyle: &listStyleXML{
								Inner: `<a:lvl1pPr><a:defRPr><a:solidFill><a:schemeClr val="tx1"/></a:solidFill></a:defRPr></a:lvl1pPr>`,
							},
							Paragraphs: []paragraphXML{},
						},
					},
				},
			},
		},
	}

	original := slide.CommonSlideData.ShapeTree.Shapes[0].TextBody.ListStyle.Inner
	enforceTextContrastInSlideExcept(slide, "#FFFFFF", tc, 0, nil, false, nil, nil)

	after := slide.CommonSlideData.ShapeTree.Shapes[0].TextBody.ListStyle.Inner
	if after != original {
		t.Errorf("expected no change for high-contrast text, but lstStyle was modified:\n  before: %s\n  after:  %s", original, after)
	}
}

func TestFixSchemeColorsForContrast_MultipleLevels(t *testing.T) {
	tc := consultingThemeColors()
	bgColor := svggen.MustParseColor("#FFE8D4")

	// Template layout has multiple levels: lvl1 with accent1, lvl2+ with tx1
	xmlIn := `<a:lvl1pPr><a:defRPr sz="2400"><a:solidFill><a:schemeClr val="accent1"/></a:solidFill></a:defRPr></a:lvl1pPr>` +
		`<a:lvl2pPr><a:defRPr sz="2000"><a:solidFill><a:schemeClr val="tx1"/></a:solidFill></a:defRPr></a:lvl2pPr>`

	var swaps []ContrastSwap
	got := fixSchemeColorsForContrast(xmlIn, contrastEnv{bg: bgColor, bgHex: "#FFE8D4", theme: tc}, &swaps, "TestShape", "test", false, svggen.WCAGAALarge)

	// accent1 should be replaced (low contrast)
	if strings.Contains(got, `schemeClr val="accent1"`) {
		t.Error("expected accent1 to be replaced due to low contrast")
	}

	// tx1 (black) should NOT be replaced (good contrast against cream)
	if !strings.Contains(got, `schemeClr val="tx1"`) {
		t.Error("expected tx1 to remain unchanged (good contrast)")
	}
}

// =============================================================================
// Shape Grid Contrast Tests
// =============================================================================

func TestExtractShapeFillHex(t *testing.T) {
	tc := consultingThemeColors()

	tests := []struct {
		name string
		xml  string
		want string
	}{
		{
			name: "sRGB solid fill",
			xml:  `<p:sp><p:spPr><a:solidFill><a:srgbClr val="1B2A4A"/></a:solidFill></p:spPr><p:txBody/></p:sp>`,
			want: "#1B2A4A",
		},
		{
			name: "scheme fill accent1",
			xml:  `<p:sp><p:spPr><a:solidFill><a:schemeClr val="accent1"/></a:solidFill></p:spPr><p:txBody/></p:sp>`,
			want: "#FD5108",
		},
		{
			name: "noFill returns empty",
			xml:  `<p:sp><p:spPr><a:noFill/></p:spPr><p:txBody/></p:sp>`,
			want: "",
		},
		{
			name: "noFill outline does not erase solid shape fill",
			xml:  `<p:sp><p:spPr><a:solidFill><a:srgbClr val="112233"/></a:solidFill><a:ln><a:noFill/></a:ln></p:spPr></p:sp>`,
			want: "#112233",
		},
		{
			name: "solid outline is not a shape fill",
			xml:  `<p:sp><p:spPr><a:noFill/><a:ln><a:solidFill><a:srgbClr val="112233"/></a:solidFill></a:ln></p:spPr></p:sp>`,
			want: "",
		},
		{
			name: "no spPr returns empty",
			xml:  `<p:sp><p:txBody/></p:sp>`,
			want: "",
		},
		{
			name: "does not match text color in txBody",
			xml:  `<p:sp><p:spPr><a:noFill/></p:spPr><p:txBody><a:p><a:r><a:rPr><a:solidFill><a:srgbClr val="FF0000"/></a:solidFill></a:rPr><a:t>X</a:t></a:r></a:p></p:txBody></p:sp>`,
			want: "",
		},
		{
			// 50% black over white lt1 → mid grey, not black.
			name: "alpha modifier composites over lt1",
			xml:  `<p:sp><p:spPr><a:solidFill><a:srgbClr val="000000"><a:alpha val="50000"/></a:srgbClr></a:solidFill></p:spPr><p:txBody/></p:sp>`,
			want: "#808080",
		},
		{
			// lumMod 0 + lumOff 100% forces full lightness → white.
			name: "lumMod/lumOff tint applied",
			xml:  `<p:sp><p:spPr><a:solidFill><a:schemeClr val="accent1"><a:lumMod val="1"/><a:lumOff val="100000"/></a:schemeClr></a:solidFill></p:spPr><p:txBody/></p:sp>`,
			want: "#FFFFFF",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := extractShapeFillHex([]byte(tt.xml), tc, slideCanvas{})
			if got != tt.want {
				t.Errorf("extractShapeFillHex() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestEnforceShapeGridContrast_FixesHexFill(t *testing.T) {
	tc := consultingThemeColors()

	shapes := [][]byte{
		// Good contrast: white text on dark hex fill — should be unchanged
		[]byte(`<p:sp><p:spPr><a:solidFill><a:srgbClr val="1B2A4A"/></a:solidFill></p:spPr><p:txBody><a:bodyPr/><a:lstStyle/><a:p><a:r><a:rPr><a:solidFill><a:schemeClr val="lt1"/></a:solidFill></a:rPr><a:t>OK</a:t></a:r></a:p></p:txBody></p:sp>`),
		// Low contrast: black text on dark hex fill — should be auto-fixed
		[]byte(`<p:sp><p:spPr><a:solidFill><a:srgbClr val="1B2A4A"/></a:solidFill></p:spPr><p:txBody><a:bodyPr/><a:lstStyle/><a:p><a:r><a:rPr><a:solidFill><a:schemeClr val="dk1"/></a:solidFill></a:rPr><a:t>Bad</a:t></a:r></a:p></p:txBody></p:sp>`),
	}

	original0 := string(shapes[0])
	original1 := string(shapes[1])
	result, _ := enforceShapeGridContrast(shapes, tc, nil, 0, slideCanvas{})

	if len(result) != 2 {
		t.Fatalf("expected 2 shapes, got %d", len(result))
	}

	// First shape has good contrast — should be unchanged
	if string(result[0]) != original0 {
		t.Error("first shape (good contrast) should be unchanged")
	}
	// Second shape has low contrast — should be auto-fixed (dk1=black on dark blue)
	if string(result[1]) == original1 {
		t.Error("second shape (low contrast hex fill) should be auto-fixed")
	}
}

func TestEnforceShapeGridContrast_SolidFillWithNoFillOutline(t *testing.T) {
	shape := []byte(`<p:sp><p:spPr><a:solidFill><a:srgbClr val="1B2A4A"/></a:solidFill><a:ln><a:noFill/></a:ln></p:spPr><p:txBody><a:bodyPr/><a:lstStyle/><a:p><a:r><a:rPr sz="1200"><a:solidFill><a:schemeClr val="dk1"/></a:solidFill></a:rPr><a:t>Needs contrast</a:t></a:r></a:p></p:txBody></p:sp>`)
	fixed, swaps := enforceShapeGridContrast([][]byte{shape}, consultingThemeColors(), nil, 0, slideCanvas{})
	if len(swaps) != 1 || swaps[0].BackgroundColor != "#1B2A4A" {
		t.Fatalf("no-fill outline masked the filled cell: %+v", swaps)
	}
	if string(fixed[0]) == string(shape) {
		t.Fatal("low-contrast text was not corrected")
	}
}

func TestTransparentGridPreflightMatchesRender(t *testing.T) {
	for _, tc := range []struct {
		name, background, foreground string
	}{
		// Near-canvas but not identical: identical literal colours on a
		// transparent cell are deliberately hidden text and left alone
		// (TestTransparentGridHiddenTextLeftAlone).
		{"light", "#FFFFFF", "F0F0F0"},
		{"dark", "#000000", "1A1A1A"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			shape := []byte(`<p:sp><p:spPr><a:noFill/></p:spPr><p:txBody><a:bodyPr/><a:lstStyle/><a:p><a:r><a:rPr sz="1200"><a:solidFill><a:srgbClr val="` + tc.foreground + `"/></a:solidFill></a:rPr><a:t>Caption</a:t></a:r></a:p></p:txBody></p:sp>`)
			fixed, swaps := enforceShapeGridContrast([][]byte{shape}, consultingThemeColors(), nil, 0, canvasOf(tc.background))
			findings := DetectContrastPreflight([]ContrastPreflightPair{{
				Foreground: "#" + tc.foreground, Background: tc.background,
				TextPt: 12, Source: "shape_grid",
			}}, consultingThemeColors())
			if len(swaps) != 1 || len(findings) != 1 {
				t.Fatalf("render swaps=%d preflight findings=%d, want one each", len(swaps), len(findings))
			}
			if swaps[0].BackgroundColor != tc.background || swaps[0].RatioAfter < svggen.WCAGAANormal {
				t.Errorf("swap = %+v, want effective background and >=4.5:1", swaps[0])
			}
			if string(fixed[0]) == string(shape) {
				t.Error("low-contrast transparent cell was not fixed")
			}
			if predicted := findings[0].Fix.Params["predicted_replacement"]; predicted != swaps[0].ReplacedColor {
				t.Errorf("preflight predicted %v, render used %s", predicted, swaps[0].ReplacedColor)
			}
		})
	}
}

// White "1" spacer labels on a transparent cell of a white slide are hidden
// on purpose; recolouring them exposed stray numerals (go-slide-creator-z668n).
// A scheme colour matching the canvas is template ink, not hiding, and is fixed.
func TestTransparentGridHiddenTextLeftAlone(t *testing.T) {
	hidden := []byte(`<p:sp><p:spPr><a:noFill/></p:spPr><p:txBody><a:bodyPr/><a:lstStyle/><a:p><a:r><a:rPr sz="2400" b="1"><a:solidFill><a:srgbClr val="FFFFFF"/></a:solidFill></a:rPr><a:t>1</a:t></a:r></a:p></p:txBody></p:sp>`)
	fixed, swaps := enforceShapeGridContrast([][]byte{hidden}, consultingThemeColors(), nil, 0, canvasOf("#FFFFFF"))
	if len(swaps) != 0 || string(fixed[0]) != string(hidden) {
		t.Errorf("hidden text was recoloured: swaps=%+v", swaps)
	}
	scheme := []byte(`<p:sp><p:spPr><a:noFill/></p:spPr><p:txBody><a:bodyPr/><a:lstStyle/><a:p><a:r><a:rPr sz="1200"><a:solidFill><a:schemeClr val="lt1"/></a:solidFill></a:rPr><a:t>Label</a:t></a:r></a:p></p:txBody></p:sp>`)
	if _, swaps := enforceShapeGridContrast([][]byte{scheme}, consultingThemeColors(), nil, 0, canvasOf("#FFFFFF")); len(swaps) != 1 {
		t.Errorf("scheme lt1 on white must still be fixed, swaps=%+v", swaps)
	}
}

func TestAlphaGridFillUsesSlideCanvas(t *testing.T) {
	shape := []byte(`<p:sp><p:spPr><a:solidFill><a:srgbClr val="2E5090"><a:alpha val="50000"/></a:srgbClr></a:solidFill></p:spPr><p:txBody><a:bodyPr/><a:lstStyle/><a:p><a:r><a:rPr sz="1200"><a:solidFill><a:schemeClr val="dk1"/></a:solidFill></a:rPr><a:t>Caption</a:t></a:r></a:p></p:txBody></p:sp>`)
	for _, tc := range []struct {
		name, canvas, fill string
		wantSwaps          int
	}{
		{"dark", "#000000", "#172848", 1},
		{"light", "#FFFFFF", "#97A8C8", 0},
		{"unknown photo", "", "", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := extractShapeFillHex(shape, consultingThemeColors(), canvasOf(tc.canvas)); got != tc.fill {
				t.Errorf("extracted fill = %q, want %q", got, tc.fill)
			}
			fixed, swaps := enforceShapeGridContrast([][]byte{shape}, consultingThemeColors(), nil, 0, canvasOf(tc.canvas))
			if len(swaps) != tc.wantSwaps {
				t.Fatalf("swaps = %+v, want %d", swaps, tc.wantSwaps)
			}
			if tc.wantSwaps == 0 && string(fixed[0]) != string(shape) {
				t.Error("shape changed despite readable or unknown canvas")
			}
			if tc.wantSwaps > 0 && (swaps[0].BackgroundColor != tc.fill || string(fixed[0]) == string(shape)) {
				t.Errorf("swap = %+v, want correction against %s", swaps[0], tc.fill)
			}
		})
	}
}

func TestZeroAlphaGridFillUsesCanvas(t *testing.T) {
	shape := []byte(`<p:sp><p:spPr><a:solidFill><a:schemeClr val="accent1"><a:alpha val="0"/></a:schemeClr></a:solidFill></p:spPr><p:txBody><a:bodyPr/><a:lstStyle/><a:p><a:r><a:rPr sz="1200"><a:solidFill><a:schemeClr val="dk1"/></a:solidFill></a:rPr><a:t>Caption</a:t></a:r></a:p></p:txBody></p:sp>`)
	for _, tc := range []struct {
		name, canvas, fill string
		wantSwaps          int
	}{
		{"dark", "#000000", "#000000", 1},
		{"light", "#FFFFFF", "#FFFFFF", 0},
		{"unknown photo", "", "", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := extractShapeFillHex(shape, consultingThemeColors(), canvasOf(tc.canvas)); got != tc.fill {
				t.Errorf("extracted fill = %q, want %q", got, tc.fill)
			}
			_, swaps := enforceShapeGridContrast([][]byte{shape}, consultingThemeColors(), nil, 0, canvasOf(tc.canvas))
			if len(swaps) != tc.wantSwaps {
				t.Fatalf("swaps = %+v, want %d", swaps, tc.wantSwaps)
			}
			if tc.wantSwaps > 0 && swaps[0].BackgroundColor != tc.fill {
				t.Errorf("swap background = %s, want %s", swaps[0].BackgroundColor, tc.fill)
			}
		})
	}
}

func TestEffectiveGridShapeFillHexDoesNotGuessUnsupportedFill(t *testing.T) {
	for _, tc := range []struct {
		name, shape, want string
	}{
		{"transparent", `<p:sp><p:spPr><a:noFill/></p:spPr></p:sp>`, "#FFFFFF"},
		{"solid", `<p:sp><p:spPr><a:solidFill><a:srgbClr val="112233"/></a:solidFill></p:spPr></p:sp>`, "#112233"},
		{"gradient", `<p:sp><p:spPr><a:gradFill/></p:spPr></p:sp>`, ""},
		{"picture", `<p:sp><p:spPr><a:blipFill/></p:spPr></p:sp>`, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := effectiveGridShapeFillHex([]byte(tc.shape), consultingThemeColors(), canvasOf("#FFFFFF")); got != tc.want {
				t.Errorf("effective fill = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestFixShapeXMLContrast_SemanticFill(t *testing.T) {
	// Use a theme where accent1 is light pink — white text has very low contrast
	tc := []types.ThemeColor{
		{Name: "dk1", RGB: "#000000"},
		{Name: "lt1", RGB: "#FFFFFF"},
		{Name: "accent1", RGB: "#FFB6C1"}, // light pink — contrast with white ~1.65
	}

	// accent1 (light pink) fill with lt1 (white) text — very low contrast
	// Since fill is semantic, text should be auto-fixed
	input := []byte(`<p:sp><p:spPr><a:solidFill><a:schemeClr val="accent1"/></a:solidFill></p:spPr><p:txBody><a:bodyPr/><a:lstStyle/><a:p><a:r><a:rPr><a:solidFill><a:schemeClr val="lt1"/></a:solidFill></a:rPr><a:t>Fix</a:t></a:r></a:p></p:txBody></p:sp>`)

	result, _ := fixShapeXMLContrast(input, tc, nil, slideCanvas{})

	if string(result) == string(input) {
		t.Error("expected low-contrast text to be fixed on semantic fill, but shape was unchanged")
	}

	// Verify lt1 scheme color was replaced with an sRGB color
	if strings.Contains(string(result), `schemeClr val="lt1"`) {
		t.Error("expected lt1 schemeClr to be replaced")
	}
	if !strings.Contains(string(result), "srgbClr") {
		t.Error("expected srgbClr replacement in output")
	}

	// Verify the replacement has adequate contrast against accent1
	fillHex := extractShapeFillHex(result, tc, slideCanvas{})
	bgColor, _ := svggen.ParseColor(fillHex)

	// Extract the replacement color
	resultStr := string(result)
	idx := strings.Index(resultStr, `<p:txBody>`)
	txBody := resultStr[idx:]
	srgbMatch := srgbClrInFillRegexp.FindStringSubmatch(txBody)
	if len(srgbMatch) < 3 {
		t.Fatal("could not find srgbClr in fixed txBody")
	}
	newColor, err := svggen.ParseColor("#" + srgbMatch[2])
	if err != nil {
		t.Fatalf("failed to parse replacement color: %v", err)
	}
	ratio := newColor.ContrastWith(bgColor)
	if ratio < svggen.WCAGAALarge {
		t.Errorf("replacement color %s has contrast %.2f against %s, want >= %.1f",
			newColor.Hex(), ratio, bgColor.Hex(), svggen.WCAGAALarge)
	}
}

func TestFixShapeXMLContrast_GoodContrastUnchanged(t *testing.T) {
	tc := consultingThemeColors()

	// dk1 (#000000 = black) fill with lt1 (white) text — excellent contrast
	input := []byte(`<p:sp><p:spPr><a:solidFill><a:schemeClr val="dk1"/></a:solidFill></p:spPr><p:txBody><a:bodyPr/><a:lstStyle/><a:p><a:r><a:rPr><a:solidFill><a:schemeClr val="lt1"/></a:solidFill></a:rPr><a:t>OK</a:t></a:r></a:p></p:txBody></p:sp>`)

	result, _ := fixShapeXMLContrast(input, tc, nil, slideCanvas{})

	if string(result) != string(input) {
		t.Errorf("expected no change for good-contrast text on semantic fill\n  input:  %s\n  output: %s", input, result)
	}
}

func TestEnforceShapeGridContrast_FixesBothFillTypes(t *testing.T) {
	// Use a theme where accent1 is a light color (like modern-template's light pink)
	lightTheme := []types.ThemeColor{
		{Name: "dk1", RGB: "#000000"},
		{Name: "lt1", RGB: "#FFFFFF"},
		{Name: "accent1", RGB: "#FFB6C1"}, // light pink
	}

	shapes := [][]byte{
		// Semantic fill (accent1 = light pink) with white text — low contrast, should be auto-fixed
		[]byte(`<p:sp><p:spPr><a:solidFill><a:schemeClr val="accent1"/></a:solidFill></p:spPr><p:txBody><a:bodyPr/><a:lstStyle/><a:p><a:r><a:rPr><a:solidFill><a:schemeClr val="lt1"/></a:solidFill></a:rPr><a:t>KPI</a:t></a:r></a:p></p:txBody></p:sp>`),
		// Explicit hex fill (same light pink) with white text — low contrast, should also be auto-fixed
		[]byte(`<p:sp><p:spPr><a:solidFill><a:srgbClr val="FFB6C1"/></a:solidFill></p:spPr><p:txBody><a:bodyPr/><a:lstStyle/><a:p><a:r><a:rPr><a:solidFill><a:schemeClr val="lt1"/></a:solidFill></a:rPr><a:t>KPI</a:t></a:r></a:p></p:txBody></p:sp>`),
	}

	result, _ := enforceShapeGridContrast(shapes, lightTheme, nil, 0, slideCanvas{})

	// First shape (semantic fill): should be modified
	if string(result[0]) == string([]byte(`<p:sp><p:spPr><a:solidFill><a:schemeClr val="accent1"/></a:solidFill></p:spPr><p:txBody><a:bodyPr/><a:lstStyle/><a:p><a:r><a:rPr><a:solidFill><a:schemeClr val="lt1"/></a:solidFill></a:rPr><a:t>KPI</a:t></a:r></a:p></p:txBody></p:sp>`)) {
		t.Error("expected semantic fill shape to have text contrast auto-fixed")
	}
	if !strings.Contains(string(result[0]), "srgbClr") {
		t.Error("expected srgbClr replacement in semantic fill shape")
	}

	// Second shape (hex fill): should also be modified (unified behavior)
	if string(result[1]) == string([]byte(`<p:sp><p:spPr><a:solidFill><a:srgbClr val="FFB6C1"/></a:solidFill></p:spPr><p:txBody><a:bodyPr/><a:lstStyle/><a:p><a:r><a:rPr><a:solidFill><a:schemeClr val="lt1"/></a:solidFill></a:rPr><a:t>KPI</a:t></a:r></a:p></p:txBody></p:sp>`)) {
		t.Error("expected hex fill shape to have text contrast auto-fixed")
	}
}

func TestFixSrgbColorsForContrast(t *testing.T) {
	bgColor := svggen.MustParseColor("#FFFFFF")

	tests := []struct {
		name       string
		xmlIn      string
		wantChange bool
	}{
		{
			name:       "light text on white - should fix",
			xmlIn:      `<a:solidFill><a:srgbClr val="EEEEEE"/></a:solidFill>`,
			wantChange: true,
		},
		{
			name:       "dark text on white - no change",
			xmlIn:      `<a:solidFill><a:srgbClr val="000000"/></a:solidFill>`,
			wantChange: false,
		},
		{
			name:       "no solidFill - no change",
			xmlIn:      `<a:rPr sz="1200"/>`,
			wantChange: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var srgbSwaps []ContrastSwap
			got := fixSrgbColorsForContrast(tt.xmlIn, bgColor, "#FFFFFF", nil, &srgbSwaps, false, svggen.WCAGAALarge, false)
			changed := got != tt.xmlIn
			if changed != tt.wantChange {
				t.Errorf("changed = %v, want %v\n  input:  %s\n  output: %s", changed, tt.wantChange, tt.xmlIn, got)
			}
		})
	}
}

func boolPtr(b bool) *bool { return &b }

func TestContrastCheckOptOut(t *testing.T) {
	tc := consultingThemeColors()
	bgHex := "#FFE8D4" // warm fill — accent2 (#FE7C39) has poor contrast here

	makeSlide := func() *slideXML {
		return &slideXML{
			CommonSlideData: commonSlideDataXML{
				ShapeTree: shapeTreeXML{
					Shapes: []shapeXML{
						{
							TextBody: &textBodyXML{
								ListStyle: &listStyleXML{
									Inner: `<a:lvl1pPr><a:defRPr><a:solidFill><a:schemeClr val="accent2"/></a:solidFill></a:defRPr></a:lvl1pPr>`,
								},
								Paragraphs: []paragraphXML{{Runs: []runXML{{Text: "Visible"}}}},
							},
						},
					},
				},
			},
		}
	}

	t.Run("default_nil_enforces_contrast", func(t *testing.T) {
		slide := makeSlide()
		original := slide.CommonSlideData.ShapeTree.Shapes[0].TextBody.ListStyle.Inner

		// nil ContrastCheck → enforce (default behavior)
		var cc *bool
		if cc == nil || *cc {
			enforceTextContrastInSlideExcept(slide, bgHex, tc, 0, nil, false, nil, nil)
		}

		after := slide.CommonSlideData.ShapeTree.Shapes[0].TextBody.ListStyle.Inner
		if after == original {
			t.Error("expected contrast enforcement to modify low-contrast accent2, but it was unchanged")
		}
		if strings.Contains(after, `schemeClr val="accent2"`) {
			t.Error("expected accent2 to be replaced")
		}
	})

	t.Run("true_enforces_contrast", func(t *testing.T) {
		slide := makeSlide()
		original := slide.CommonSlideData.ShapeTree.Shapes[0].TextBody.ListStyle.Inner

		cc := boolPtr(true)
		if cc == nil || *cc {
			enforceTextContrastInSlideExcept(slide, bgHex, tc, 0, nil, false, nil, nil)
		}

		after := slide.CommonSlideData.ShapeTree.Shapes[0].TextBody.ListStyle.Inner
		if after == original {
			t.Error("expected contrast enforcement to modify low-contrast accent2, but it was unchanged")
		}
	})

	t.Run("false_skips_contrast", func(t *testing.T) {
		slide := makeSlide()
		original := slide.CommonSlideData.ShapeTree.Shapes[0].TextBody.ListStyle.Inner

		cc := boolPtr(false)
		if cc == nil || *cc {
			enforceTextContrastInSlideExcept(slide, bgHex, tc, 0, nil, false, nil, nil)
		}

		after := slide.CommonSlideData.ShapeTree.Shapes[0].TextBody.ListStyle.Inner
		if after != original {
			t.Errorf("expected no change when contrast_check=false, but lstStyle was modified:\n  before: %s\n  after:  %s", original, after)
		}
	})
}

func TestContrastCheckOptOut_ShapeGrid(t *testing.T) {
	tc := consultingThemeColors()

	// Shape XML with scheme fill (accent2) and white text — low contrast.
	// enforceShapeGridContrast should auto-fix this.
	shapeXML := []byte(`<p:sp><p:spPr><a:solidFill><a:schemeClr val="accent2"/></a:solidFill></p:spPr><p:txBody><a:p><a:r><a:rPr><a:solidFill><a:srgbClr val="FFFFFF"/></a:solidFill></a:rPr><a:t>Hello</a:t></a:r></a:p></p:txBody></p:sp>`)

	t.Run("nil_enforces", func(t *testing.T) {
		shapes := [][]byte{shapeXML}
		var cc *bool
		if cc == nil || *cc {
			shapes, _ = enforceShapeGridContrast(shapes, tc, nil, 0, slideCanvas{})
		}
		if string(shapes[0]) == string(shapeXML) {
			t.Error("expected shape_grid contrast enforcement to modify low-contrast text")
		}
	})

	t.Run("false_skips", func(t *testing.T) {
		shapes := [][]byte{shapeXML}
		cc := boolPtr(false)
		if cc == nil || *cc {
			shapes, _ = enforceShapeGridContrast(shapes, tc, nil, 0, slideCanvas{})
		}
		if string(shapes[0]) != string(shapeXML) {
			t.Error("expected no change when contrast_check=false")
		}
	})
}

func TestEnforceTextContrastInSlide_ReturnsSwaps(t *testing.T) {
	tc := consultingThemeColors()
	bgHex := "#FFE8D4" // warm fill

	slide := &slideXML{
		CommonSlideData: commonSlideDataXML{
			ShapeTree: shapeTreeXML{
				Shapes: []shapeXML{
					{
						TextBody: &textBodyXML{
							ListStyle: &listStyleXML{
								// accent1 (#FD5108) on #FFE8D4 has low contrast
								Inner: `<a:lvl1pPr><a:defRPr sz="2400"><a:solidFill><a:schemeClr val="accent1"/></a:solidFill></a:defRPr></a:lvl1pPr>`,
							},
							Paragraphs: []paragraphXML{{Runs: []runXML{{Text: "Visible"}}}},
						},
					},
				},
			},
		},
	}

	swaps := enforceTextContrastInSlideExcept(slide, bgHex, tc, 0, nil, false, nil, nil)

	if len(swaps) == 0 {
		t.Fatal("expected at least 1 contrast swap, got 0")
	}
	s := swaps[0]
	if s.OriginalColor == "" || s.ReplacedColor == "" {
		t.Errorf("swap colors should not be empty: original=%q, replaced=%q", s.OriginalColor, s.ReplacedColor)
	}
	if s.BackgroundColor != bgHex {
		t.Errorf("swap background = %q, want %q", s.BackgroundColor, bgHex)
	}
	if s.RatioBefore >= svggen.WCAGAALarge {
		t.Errorf("ratio before (%.2f) should be below WCAG AA Large (%.1f)", s.RatioBefore, svggen.WCAGAALarge)
	}
	if s.RatioAfter < svggen.WCAGAALarge {
		t.Errorf("ratio after (%.2f) should meet WCAG AA Large (%.1f)", s.RatioAfter, svggen.WCAGAALarge)
	}
}

func TestEnforceShapeGridContrast_ReturnsSwaps(t *testing.T) {
	lightTheme := []types.ThemeColor{
		{Name: "dk1", RGB: "#000000"},
		{Name: "lt1", RGB: "#FFFFFF"},
		{Name: "accent1", RGB: "#FFB6C1"}, // light pink
	}

	shapes := [][]byte{
		// Good contrast: black text on light pink — no swap
		[]byte(`<p:sp><p:spPr><a:solidFill><a:schemeClr val="accent1"/></a:solidFill></p:spPr><p:txBody><a:bodyPr/><a:lstStyle/><a:p><a:r><a:rPr><a:solidFill><a:schemeClr val="dk1"/></a:solidFill></a:rPr><a:t>OK</a:t></a:r></a:p></p:txBody></p:sp>`),
		// Low contrast: white text on light pink — swap expected
		[]byte(`<p:sp><p:spPr><a:solidFill><a:schemeClr val="accent1"/></a:solidFill></p:spPr><p:txBody><a:bodyPr/><a:lstStyle/><a:p><a:r><a:rPr><a:solidFill><a:schemeClr val="lt1"/></a:solidFill></a:rPr><a:t>Bad</a:t></a:r></a:p></p:txBody></p:sp>`),
		// Low contrast: explicit white sRGB text on light pink — swap expected
		[]byte(`<p:sp><p:spPr><a:solidFill><a:schemeClr val="accent1"/></a:solidFill></p:spPr><p:txBody><a:bodyPr/><a:lstStyle/><a:p><a:r><a:rPr><a:solidFill><a:srgbClr val="FFFFFF"/></a:solidFill></a:rPr><a:t>Bad2</a:t></a:r></a:p></p:txBody></p:sp>`),
	}

	fixed, swaps := enforceShapeGridContrast(shapes, lightTheme, nil, 0, slideCanvas{})

	// Shapes 2 and 3 are the same white label on the same fill, written two ways
	// (schemeClr lt1 and srgbClr FFFFFF). They are siblings, so ONE decision
	// covers both and one finding records it (go-slide-creator-tnx3e).
	if len(swaps) != 1 {
		t.Fatalf("expected 1 group swap, got %d: %+v", len(swaps), swaps)
	}
	if swaps[0].Cells != 2 {
		t.Errorf("swap covers %d cells, want 2", swaps[0].Cells)
	}
	for _, i := range []int{1, 2} {
		if strings.Contains(string(fixed[i]), `val="FFFFFF"`) || strings.Contains(string(fixed[i]), `val="lt1"`) {
			t.Errorf("shape %d kept its white text: %s", i, fixed[i])
		}
	}
	// The cell that already read well is untouched.
	if !strings.Contains(string(fixed[0]), `val="dk1"`) {
		t.Errorf("the readable cell should be left alone: %s", fixed[0])
	}
}

func TestComputeWhiteTextSafeHex(t *testing.T) {
	tc := []types.ThemeColor{
		{Name: "accent1", RGB: "#1B2A4A"},
		{Name: "accent2", RGB: "#8F8F8F"},
		{Name: "accent3", RGB: "#CBD1D6"},
	}
	safe := computeWhiteTextSafeHex(tc)

	if !safe["#1B2A4A"] {
		t.Error("dark accent1 should be safe for white body text")
	}
	if safe["#8F8F8F"] {
		t.Error("3.23:1 accent2 is only safe for large white text")
	}
	if safe["#CBD1D6"] {
		t.Error("light accent3 should not be safe for white text")
	}
}

func TestWhiteTextSafeAllowlistDoesNotBypassSmallTextContrast(t *testing.T) {
	theme := []types.ThemeColor{
		{Name: "lt1", RGB: "#FFFFFF"},
		{Name: "dk1", RGB: "#000000"},
		{Name: "accent1", RGB: "#8F8F8F"}, // white is 3.23:1, not 4.5:1
	}
	safe := computeWhiteTextSafeHex(theme)
	if safe["#8F8F8F"] {
		t.Fatal("3.23:1 accent must not bypass contrast enforcement for body text")
	}
	for _, tc := range []struct {
		name         string
		runSize      int
		wantAdjusted bool
	}{
		{"12pt_body", 1200, true},
		{"24pt_display", 2400, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			shape := []byte(fmt.Sprintf(`<p:sp><p:spPr><a:solidFill><a:schemeClr val="accent1"/></a:solidFill></p:spPr>`+
				`<p:txBody><a:bodyPr/><a:lstStyle/><a:p><a:r><a:rPr sz="%d">`+
				`<a:solidFill><a:schemeClr val="lt1"/></a:solidFill></a:rPr><a:t>Text</a:t></a:r></a:p></p:txBody></p:sp>`, tc.runSize))
			fixed, swaps := enforceShapeGridContrast([][]byte{shape}, theme, safe, 0, slideCanvas{})
			if adjusted := len(swaps) > 0; adjusted != tc.wantAdjusted {
				t.Errorf("adjusted = %t, want %t; swaps: %+v", adjusted, tc.wantAdjusted, swaps)
			}
			colors := textColorsIn(shapeTextBody(fixed[0]), theme)
			if len(colors) != 1 {
				t.Fatalf("text colors = %v, want one", colors)
			}
			threshold := svggen.WCAGAALarge
			if tc.wantAdjusted {
				threshold = svggen.WCAGAANormal
			}
			if ratio := svggen.MustParseColor(colors[0]).ContrastWith(svggen.MustParseColor("#8F8F8F")); ratio < threshold {
				t.Errorf("text contrast %.2f below %.1f", ratio, threshold)
			}
		})
	}
}

func TestExtractShapeFillHexAppliesTintAndShade(t *testing.T) {
	theme := []types.ThemeColor{
		{Name: "lt1", RGB: "#FFFFFF"},
		{Name: "accent1", RGB: "#2E5090"},
	}
	base := svggen.MustParseColor("#2E5090")
	white := svggen.MustParseColor("#FFFFFF")
	for _, tc := range []struct {
		name string
		mod  string
		mods patterns.ColorMods
	}{
		{"tint", `<a:tint val="40000"/>`, patterns.ColorMods{Tint: 40000, Alpha: 1}},
		{"shade", `<a:shade val="70000"/>`, patterns.ColorMods{Shade: 70000, Alpha: 1}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			shape := []byte(`<p:sp><p:spPr><a:solidFill><a:schemeClr val="accent1">` + tc.mod + `</a:schemeClr></a:solidFill></p:spPr></p:sp>`)
			want := strings.ToUpper(patterns.EffectiveColorMods(base, tc.mods, white).Hex())
			if got := extractShapeFillHex(shape, theme, slideCanvas{}); got != want {
				t.Errorf("fill = %s, want %s", got, want)
			}
		})
	}
}

func TestEnforceShapeGridContrast_WhiteTextSafe(t *testing.T) {
	// Theme with a dark accent1 that's white-text-safe
	tc := []types.ThemeColor{
		{Name: "dk1", RGB: "#000000"},
		{Name: "lt1", RGB: "#FFFFFF"},
		{Name: "accent1", RGB: "#1B2A4A"}, // very dark blue — high contrast vs white
	}
	safeHex := computeWhiteTextSafeHex(tc)

	// White (lt1) text on dark accent1 fill — would fail WCAG at 3:1?
	// No, this should pass since contrast is very high. Let me use a borderline case.
	// Actually, the key scenario: agent uses lt1 text on accent1 fill, and accent1 is
	// in white_text_safe. The contrast IS adequate, but we test that even if it were
	// borderline, the allowlist would protect it.

	// Shape with accent1 fill (via scheme) and lt1 text
	shapeScheme := []byte(`<p:sp><p:spPr><a:solidFill><a:schemeClr val="accent1"/></a:solidFill></p:spPr><p:txBody><a:bodyPr/><a:lstStyle/><a:p><a:r><a:rPr><a:solidFill><a:schemeClr val="lt1"/></a:solidFill></a:rPr><a:t>Safe</a:t></a:r></a:p></p:txBody></p:sp>`)
	// Shape with accent1 fill (via hex) and white sRGB text
	shapeHex := []byte(`<p:sp><p:spPr><a:solidFill><a:srgbClr val="1B2A4A"/></a:solidFill></p:spPr><p:txBody><a:bodyPr/><a:lstStyle/><a:p><a:r><a:rPr><a:solidFill><a:srgbClr val="FFFFFF"/></a:solidFill></a:rPr><a:t>Safe</a:t></a:r></a:p></p:txBody></p:sp>`)

	t.Run("with_allowlist_preserves_white_text", func(t *testing.T) {
		shapes := [][]byte{append([]byte{}, shapeScheme...), append([]byte{}, shapeHex...)}
		result, swaps := enforceShapeGridContrast(shapes, tc, safeHex, 0, slideCanvas{})

		if len(swaps) > 0 {
			t.Errorf("expected no swaps when fill is white-text-safe and text is white, got %d", len(swaps))
		}
		if string(result[0]) != string(shapeScheme) {
			t.Error("expected scheme shape to be unchanged with allowlist")
		}
		if string(result[1]) != string(shapeHex) {
			t.Error("expected hex shape to be unchanged with allowlist")
		}
	})

	t.Run("without_allowlist_still_passes", func(t *testing.T) {
		// Without allowlist, these shapes should still pass since contrast IS adequate
		shapes := [][]byte{append([]byte{}, shapeScheme...), append([]byte{}, shapeHex...)}
		result, _ := enforceShapeGridContrast(shapes, tc, nil, 0, slideCanvas{})

		// Dark blue (#1B2A4A) vs white has high contrast — should pass WCAG check anyway
		if string(result[0]) != string(shapeScheme) {
			t.Error("expected scheme shape unchanged (high contrast passes WCAG)")
		}
	})

	t.Run("allowlist_does_not_protect_non_white_text", func(t *testing.T) {
		// Dark text (dk1) on dark accent1 — low contrast, should still be fixed
		// even though accent1 is in the allowlist
		shapeDarkText := []byte(`<p:sp><p:spPr><a:solidFill><a:schemeClr val="accent1"/></a:solidFill></p:spPr><p:txBody><a:bodyPr/><a:lstStyle/><a:p><a:r><a:rPr><a:solidFill><a:schemeClr val="dk1"/></a:solidFill></a:rPr><a:t>Bad</a:t></a:r></a:p></p:txBody></p:sp>`)

		shapes := [][]byte{append([]byte{}, shapeDarkText...)}
		result, swaps := enforceShapeGridContrast(shapes, tc, safeHex, 0, slideCanvas{})

		if len(swaps) == 0 {
			t.Error("expected dark text on dark fill to be fixed even with allowlist")
		}
		if string(result[0]) == string(shapeDarkText) {
			t.Error("expected dark text on dark fill to be modified")
		}
	})
}

// TestEnforceShapeGridContrast_FlipsWhiteOnLightFill is a regression test for
// go-slide-creator-8kwd. The before-after pattern's "After" header puts white
// text on an accent fill; when the template's accent resolves to a light
// yellow/orange (e.g. midnight-blue accent3 = #E8A838), contrast fails AA Large
// (3:1). The fix must FLIP the text to dark (dk1) rather than lerping to a
// mid-gray like #606060.
func TestEnforceShapeGridContrast_FlipsWhiteOnLightFill(t *testing.T) {
	// Mirror the midnight-blue accent3 light-yellow case.
	tc := []types.ThemeColor{
		{Name: "dk1", RGB: "#000000"},
		{Name: "lt1", RGB: "#FFFFFF"},
		{Name: "accent3", RGB: "#E8A838"}, // light yellow/orange
	}

	cases := []struct {
		name  string
		shape []byte
	}{
		{
			name:  "scheme_lt1_fg",
			shape: []byte(`<p:sp><p:spPr><a:solidFill><a:schemeClr val="accent3"/></a:solidFill></p:spPr><p:txBody><a:bodyPr/><a:lstStyle/><a:p><a:r><a:rPr><a:solidFill><a:schemeClr val="lt1"/></a:solidFill></a:rPr><a:t>Future State</a:t></a:r></a:p></p:txBody></p:sp>`),
		},
		{
			name:  "srgb_white_fg",
			shape: []byte(`<p:sp><p:spPr><a:solidFill><a:srgbClr val="E8A838"/></a:solidFill></p:spPr><p:txBody><a:bodyPr/><a:lstStyle/><a:p><a:r><a:rPr><a:solidFill><a:srgbClr val="FFFFFF"/></a:solidFill></a:rPr><a:t>Future State</a:t></a:r></a:p></p:txBody></p:sp>`),
		},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			shapes := [][]byte{append([]byte{}, tt.shape...)}
			result, swaps := enforceShapeGridContrast(shapes, tc, nil, 0, slideCanvas{})

			if len(swaps) == 0 {
				t.Fatalf("expected a contrast swap for white text on light-yellow fill")
			}
			got := string(result[0])
			// Replacement must be pure dk1 (#000000), not an intermediate gray.
			if !strings.Contains(strings.ToUpper(got), `VAL="000000"`) {
				t.Errorf("expected white text to flip to #000000 (dk1), got: %s", got)
			}
			// Defensive: the muddy mid-gray produced by the prior lerp behavior
			// (~#606060) must not appear in the output.
			if strings.Contains(strings.ToUpper(got), `VAL="606060"`) {
				t.Errorf("white text was lerped to mid-gray instead of flipping to dk1: %s", got)
			}
		})
	}
}

// TestEnforceShapeGridContrast_RecordsSwapLocation is a regression test for
// go-slide-creator-p51w: a shape_grid white-on-light-fill swap must carry the
// owning slide index, a JSON path pointing at the offending cell shape, and the
// "shape_grid" source label, in addition to the existing color/ratio evidence.
func TestEnforceShapeGridContrast_RecordsSwapLocation(t *testing.T) {
	tc := []types.ThemeColor{
		{Name: "dk1", RGB: "#000000"},
		{Name: "lt1", RGB: "#FFFFFF"},
		{Name: "accent3", RGB: "#E8A838"}, // light yellow/orange
	}

	// Shape 0: black-on-light — adequate contrast, no swap.
	// Shape 1: white-on-light — low contrast, swap expected. Its index (1) must
	// surface in the recorded path.
	okShape := []byte(`<p:sp><p:spPr><a:solidFill><a:schemeClr val="accent3"/></a:solidFill></p:spPr><p:txBody><a:bodyPr/><a:lstStyle/><a:p><a:r><a:rPr><a:solidFill><a:schemeClr val="dk1"/></a:solidFill></a:rPr><a:t>OK</a:t></a:r></a:p></p:txBody></p:sp>`)
	badShape := []byte(`<p:sp><p:spPr><a:solidFill><a:srgbClr val="E8A838"/></a:solidFill></p:spPr><p:txBody><a:bodyPr/><a:lstStyle/><a:p><a:r><a:rPr><a:solidFill><a:srgbClr val="FFFFFF"/></a:solidFill></a:rPr><a:t>Bad</a:t></a:r></a:p></p:txBody></p:sp>`)

	const slideIndex = 3
	shapes := [][]byte{append([]byte{}, okShape...), append([]byte{}, badShape...)}
	_, swaps := enforceShapeGridContrast(shapes, tc, nil, slideIndex, slideCanvas{})

	if len(swaps) != 1 {
		t.Fatalf("expected exactly 1 swap (for shape 1), got %d", len(swaps))
	}
	s := swaps[0]

	if s.SlideIndex != slideIndex {
		t.Errorf("swap SlideIndex = %d, want %d", s.SlideIndex, slideIndex)
	}
	wantPath := "/slides/3/shape_grid/shapes/1"
	if s.Path != wantPath {
		t.Errorf("swap Path = %q, want %q", s.Path, wantPath)
	}
	if s.Source != "shape_grid" {
		t.Errorf("swap Source = %q, want %q", s.Source, "shape_grid")
	}

	// Existing color/ratio evidence must be preserved.
	if s.OriginalColor == "" || s.ReplacedColor == "" || s.BackgroundColor == "" {
		t.Errorf("color evidence not preserved: %+v", s)
	}
	if s.RatioBefore <= 0 || s.RatioAfter < svggen.WCAGAALarge {
		t.Errorf("ratio evidence not preserved: before=%.2f after=%.2f", s.RatioBefore, s.RatioAfter)
	}

	// The path must resolve back to the owning slide via the canonical extractor
	// the fit-report uses for slide-index ordering.
	if got := slidepath.SlideIndex(s.Path); got != slideIndex {
		t.Errorf("slidepath.SlideIndex(%q) = %d, want %d", s.Path, got, slideIndex)
	}
}

// TestEnforceTextContrastInSlide_RecordsSwapLocation verifies that layout-text
// (lstStyle / run) swaps carry the slide index, a slide-level path, and the
// surface source label.
func TestEnforceTextContrastInSlide_RecordsSwapLocation(t *testing.T) {
	tc := []types.ThemeColor{
		{Name: "dk1", RGB: "#000000"},
		{Name: "lt1", RGB: "#FFFFFF"},
		{Name: "accent3", RGB: "#E8A838"}, // light yellow — low contrast on white
	}

	// accent3 (#E8A838) on a white layout background has poor contrast, so the
	// lstStyle-inherited color is swapped.
	slide := &slideXML{
		CommonSlideData: commonSlideDataXML{
			ShapeTree: shapeTreeXML{
				Shapes: []shapeXML{
					{
						TextBody: &textBodyXML{
							ListStyle: &listStyleXML{
								Inner: `<a:lvl1pPr><a:defRPr sz="2400"><a:solidFill><a:schemeClr val="accent3"/></a:solidFill></a:defRPr></a:lvl1pPr>`,
							},
							Paragraphs: []paragraphXML{{Runs: []runXML{{Text: "Visible"}}}},
						},
					},
				},
			},
		},
	}

	const slideIndex = 5
	swaps := enforceTextContrastInSlideExcept(slide, "#FFFFFF", tc, slideIndex, nil, false, nil, nil)

	if len(swaps) == 0 {
		t.Fatal("expected at least one swap for accent3 text on white background")
	}
	for _, s := range swaps {
		if s.SlideIndex != slideIndex {
			t.Errorf("swap SlideIndex = %d, want %d", s.SlideIndex, slideIndex)
		}
		if s.Path != "/slides/5" {
			t.Errorf("swap Path = %q, want %q", s.Path, "/slides/5")
		}
		if s.Source != "run" && s.Source != "lstStyle" {
			t.Errorf("swap Source = %q, want \"run\" or \"lstStyle\"", s.Source)
		}
	}
}

// TestPickFlippedTextColor exercises the helper that snaps neutral foreground
// colors to dk1/lt1 based on background luminance.
func TestPickFlippedTextColor(t *testing.T) {
	tc := []types.ThemeColor{
		{Name: "dk1", RGB: "#000000"},
		{Name: "lt1", RGB: "#FFFFFF"},
	}

	t.Run("light_bg_picks_dk1", func(t *testing.T) {
		bg := svggen.MustParseColor("#E8A838") // light yellow
		hex := pickThemeTextColor(bg, tc, svggen.WCAGAALarge).Hex
		if hex != "#000000" {
			t.Errorf("expected dk1 (#000000) for light bg, got %s", hex)
		}
	})

	t.Run("dark_bg_picks_lt1", func(t *testing.T) {
		bg := svggen.MustParseColor("#1B2A4A") // dark navy
		hex := pickThemeTextColor(bg, tc, svggen.WCAGAALarge).Hex
		if hex != "#FFFFFF" {
			t.Errorf("expected lt1 (#FFFFFF) for dark bg, got %s", hex)
		}
	})

	t.Run("empty_theme_falls_back_to_pure_extremes", func(t *testing.T) {
		bg := svggen.MustParseColor("#E8A838")
		hex := pickThemeTextColor(bg, nil, svggen.WCAGAALarge).Hex
		if hex != "#000000" {
			t.Errorf("expected fallback #000000 with nil theme, got %s", hex)
		}
	})
}

func TestIsWhiteOrLt1(t *testing.T) {
	tests := []struct {
		input string
		want  bool
	}{
		{"lt1", true},
		{"LT1", true},
		{"bg1", true},
		{"BG1", true},
		{"FFFFFF", true},
		{"#FFFFFF", true},
		{"dk1", false},
		{"accent1", false},
		{"000000", false},
	}
	for _, tt := range tests {
		if got := isWhiteOrLt1(tt.input); got != tt.want {
			t.Errorf("isWhiteOrLt1(%q) = %v, want %v", tt.input, got, tt.want)
		}
	}
}
