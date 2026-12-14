package patterns

import (
	"archive/zip"
	"io"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/testutil"
	"github.com/sebahrens/json2pptx/svggen"
)

// TestStatusPaletteContrast measures every status colour with the engine's own
// contrast function against the white page and against the lt1 / lt2 surfaces
// of every shipped template (p-style included when the gitignored file is
// present): the marks are dots, glyphs and discs, so they need the 3:1 graphical
// bar on the palest surface a template offers, and 4:1 on white.
func TestStatusPaletteContrast(t *testing.T) {
	colors := map[string]string{
		"green": statusPalette.Green, "red": statusPalette.Red,
		"amber": statusPalette.Amber, "neutral": statusPalette.Neutral,
	}
	white := svggen.MustParseColor("#FFFFFF")
	for name, hex := range colors {
		if c := svggen.MustParseColor(hex).ContrastWith(white); c < 4 {
			t.Errorf("status %s %s is %.2f:1 on white, want >= 4", name, hex, c)
		}
	}

	paths := testutil.AllPaths()
	if len(paths) == 0 {
		t.Skip("no shipped templates found")
	}
	themeColor := regexp.MustCompile(`(?s)<a:(lt1|lt2)>.*?(?:val|lastClr)="([0-9A-Fa-f]{6})"`)
	checked := 0
	for _, path := range paths {
		surfaces := templateSurfaces(t, path, themeColor)
		if len(surfaces) == 0 {
			continue
		}
		checked++
		for role, surface := range surfaces {
			bg := svggen.MustParseColor("#" + surface)
			for name, hex := range colors {
				if c := svggen.MustParseColor(hex).ContrastWith(bg); c < 3 {
					t.Errorf("%s %s (#%s): status %s %s is %.2f:1, want >= 3", filepath.Base(path), role, surface, name, hex, c)
				}
			}
		}
	}
	if checked < 9 {
		t.Errorf("measured %d templates, want the nine shipped ones", checked)
	}
}

func templateSurfaces(t *testing.T, path string, themeColor *regexp.Regexp) map[string]string {
	t.Helper()
	zr, err := zip.OpenReader(path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	defer func() { _ = zr.Close() }()
	for _, f := range zr.File {
		if !strings.HasPrefix(f.Name, "ppt/theme/theme") || !strings.HasSuffix(f.Name, ".xml") {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		raw, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]string{}
		for _, m := range themeColor.FindAllStringSubmatch(string(raw), -1) {
			out[m[1]] = m[2]
		}
		return out
	}
	return nil
}
