package generator

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/testutil"
	"github.com/sebahrens/json2pptx/internal/types"
)

// Chrome and takeaway ink per layout (go-slide-creator-6td35).
//
// The footer / page-number ink and the takeaway band ink are chosen against the
// canvas a layout shows, resolved by template.ResolveCanvas like the contrast
// pass: a full-bleed rectangle, the layout's <p:bg>, then the master's. The
// golden pins the choice for every layout of the shipped templates;
// UPDATE_INHERITED_STYLE_GOLDEN=1 rewrites it and CHROME_INK_DUMP_DIR=<dir> dumps
// every template under templates/ (including a local p-style) without touching
// it.

func TestChromeInkGolden(t *testing.T) {
	var out strings.Builder
	for _, name := range shippedStyleTemplates {
		out.WriteString(dumpChromeInk(t, filepath.Join("..", "..", "templates", name+".pptx"), name))
	}
	checkStyleGolden(t, "chrome_ink.golden", out.String())
}

func TestChromeInkDumpAll(t *testing.T) {
	dir := os.Getenv("CHROME_INK_DUMP_DIR")
	if dir == "" {
		t.Skip("CHROME_INK_DUMP_DIR not set")
	}
	paths := testutil.AllPaths()
	for _, p := range paths {
		name := strings.TrimSuffix(filepath.Base(p), ".pptx")
		if err := os.WriteFile(filepath.Join(dir, name+".chrome.txt"), []byte(dumpChromeInk(t, p, name)), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func dumpChromeInk(t *testing.T, path, name string) string {
	t.Helper()
	reader, err := template.OpenTemplate(path)
	if err != nil {
		t.Skipf("template %s unavailable: %v", path, err)
	}
	defer reader.Close()
	theme := template.ParseTheme(reader)
	slideW, slideH := template.ParseSlideDimensions(reader)
	files, err := reader.ListFiles("ppt/slideLayouts/slideLayout*.xml")
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(files)
	var sb strings.Builder
	for _, file := range files {
		layoutXML, err := reader.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		layoutID := strings.TrimSuffix(filepath.Base(file), ".xml")
		masterXML := readStyleMaster(t, reader, layoutID)
		bg, chrome, unfixable, takeaway := chromeInkFor(layoutXML, masterXML, theme.Colors, slideW, slideH)
		fmt.Fprintf(&sb, "%s %s bg=%s chrome=%s unfixable=%v takeaway=%s\n", name, layoutID, orDash(bg), orDash(chrome), unfixable, orDash(takeaway))
	}
	return sb.String()
}

// chromeInkFor returns the canvas, the chrome ink verdict and the takeaway ink
// the renderer picks for one layout.
func chromeInkFor(layoutXML, masterXML []byte, themeColors []types.ThemeColor, slideW, slideH int64) (bg, chrome string, unfixable bool, takeaway string) {
	v := chromeTextColor(layoutXML, masterXML, themeColors, slideW, slideH, 0)
	bg = inheritedTemplateBackgroundHex(layoutXML, masterXML, themeColors, slideW, slideH)
	inkHex := resolveSchemeColorToHex(patterns.TakeawayInk, themeColors)
	takeaway = chromeColorVerdict(bg, inkHex, themeColors, 0).hex
	return bg, v.hex, v.unfixable, takeaway
}
