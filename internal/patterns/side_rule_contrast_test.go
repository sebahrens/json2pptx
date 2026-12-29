package patterns

import (
	"encoding/json"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/sebahrens/json2pptx/internal/shapegrid"
	"github.com/sebahrens/json2pptx/internal/testutil"
	"github.com/sebahrens/json2pptx/internal/types"
	"github.com/sebahrens/json2pptx/svggen"
)

// The borders beside the panels of a chevron row are at least 1pt and reach
// 3:1 against both the panel fill and the ground on every shipped template
// (go-slide-creator-kcqsd).
func TestSideRuleContrastOnShippedTemplates(t *testing.T) {
	if shapegrid.SideRulePt < 1 {
		t.Fatalf("side rule is %vpt, want at least 1pt", shapegrid.SideRulePt)
	}
	themeColor := regexp.MustCompile(`(?s)<a:(dk1|lt1|dk2|lt2|accent[1-6])>.*?(?:val|lastClr)="([0-9A-Fa-f]{6})"`)
	paths := testutil.AllPaths()
	if len(paths) < 5 {
		t.Fatalf("found %d templates, want the five shipped ones", len(paths))
	}
	for _, path := range paths {
		var theme types.ThemeInfo
		hex := map[string]string{}
		for name, v := range templateSurfaces(t, path, themeColor) {
			theme.Colors = append(theme.Colors, types.ThemeColor{Name: name, RGB: "#" + v})
			hex[name] = "#" + v
		}
		hex["tx1"], hex["tx2"] = hex["dk1"], hex["dk2"]
		ground := svggen.MustParseColor(hex["lt1"])
		rule := svggen.MustParseColor(hex[SideRuleInk(theme.Colors)])
		if c := rule.ContrastWith(ground); c < 3 {
			t.Errorf("%s: side rule on the ground is %.2f:1, want >= 3", filepath.Base(path), c)
		}
		panels := 0
		for _, name := range []string{"value-chain", "phase-roadmap", "numbered-step-strip", "timeline-horizontal"} {
			p, ok := Default().Get(name)
			if !ok {
				t.Fatalf("pattern %q not registered", name)
			}
			values := p.(interface{ ExemplarValues() any }).ExemplarValues()
			overrides := p.NewOverrides()
			if v, ok := values.(*NumberedStepStripValues); ok {
				v.Style = numberedStepStripChevron
			}
			if o, ok := overrides.(*TimelineHorizontalOverrides); ok {
				o.Style = "chevron"
			}
			grid, err := p.Expand(ExpandContext{Theme: theme}, values, overrides, nil)
			if err != nil {
				t.Fatal(err)
			}
			for _, row := range grid.Rows {
				if row.Rule != shapegrid.RowRuleSides {
					continue
				}
				for _, c := range row.Cells {
					if c == nil || c.Shape == nil {
						continue
					}
					var fill struct {
						Color  string  `json:"color"`
						Alpha  float64 `json:"alpha"`
						LumMod int     `json:"lumMod"`
						LumOff int     `json:"lumOff"`
					}
					if err := json.Unmarshal(c.Shape.Fill, &fill.Color); err != nil {
						if err := json.Unmarshal(c.Shape.Fill, &fill); err != nil {
							t.Fatalf("%s: fill %s: %v", name, c.Shape.Fill, err)
						}
					}
					if fill.Color == "" || fill.Color == "none" {
						continue
					}
					base := fill.Color
					if h := hex[base]; h != "" {
						base = h
					}
					panel := svggen.MustParseColor(base)
					if fill.LumMod > 0 || fill.LumOff > 0 {
						panel = applyLumModOff(panel, fill.LumMod, fill.LumOff)
					}
					if a := fill.Alpha / 100; a > 0 && a < 1 {
						mix := func(f, g uint8) uint8 { return uint8(a*float64(f) + (1-a)*float64(g)) }
						panel.R, panel.G, panel.B = mix(panel.R, ground.R), mix(panel.G, ground.G), mix(panel.B, ground.B)
					}
					panels++
					if got := rule.ContrastWith(panel); got < 3 {
						t.Errorf("%s %s: side rule on panel fill %s is %.2f:1, want >= 3", filepath.Base(path), name, c.Shape.Fill, got)
					}
				}
			}
		}
		if panels == 0 {
			t.Errorf("%s: no filled panel was measured", filepath.Base(path))
		}
	}
}
