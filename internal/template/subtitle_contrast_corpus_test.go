package template

import (
	"path/filepath"
	"testing"

	"github.com/sebahrens/json2pptx/internal/testutil"
	"github.com/sebahrens/json2pptx/svggen"
)

// Every subtitle placeholder a shipped layout styles itself must read against
// that layout's resolved background at normal-text contrast (4.5:1).
func TestShippedTemplateSubtitlesHaveNormalTextContrast(t *testing.T) {
	for _, name := range testutil.AllBuiltinTemplateNames() {
		t.Run(name, func(t *testing.T) {
			r, err := OpenTemplate(filepath.Join("..", "..", "templates", name+".pptx"))
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = r.Close() }()
			theme := ParseTheme(r)
			layouts, err := ParseLayouts(r)
			if err != nil {
				t.Fatal(err)
			}
			checked := 0
			for _, layout := range layouts {
				if layout.BackgroundHex == "" {
					continue
				}
				background, err := svggen.ParseColor(layout.BackgroundHex)
				if err != nil {
					t.Fatalf("%s: unresolved background %q: %v", layout.ID, layout.BackgroundHex, err)
				}
				for _, ph := range layout.Placeholders {
					// The layout's colour map is applied to the inherited colour
					// (a dark layout maps tx1 to lt1), not to FontColor.
					if ph.Type != "subtitle" || ph.FontColor == "" || ph.InheritedFontColor == "" {
						continue
					}
					foregroundHex := ResolveBackgroundRefHexWithMods(ph.InheritedFontColor, ph.InheritedFontColorMods, theme.Colors)
					foreground, err := svggen.ParseColor(foregroundHex)
					if err != nil {
						t.Fatalf("%s: unresolved subtitle foreground %q: %v", layout.ID, foregroundHex, err)
					}
					checked++
					ratio := foreground.ContrastWith(background)
					t.Logf("%s %q foreground=%s background=%s contrast=%.2f:1", layout.ID, layout.Name, foreground.Hex(), background.Hex(), ratio)
					if ratio < 4.5 {
						t.Errorf("%s %q subtitle contrast %.2f:1 is below 4.5:1", layout.ID, layout.Name, ratio)
					}
				}
			}
			if checked == 0 {
				t.Skip("no layout-styled subtitle in this template")
			}
		})
	}
}
