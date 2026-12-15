package generator

import (
	"archive/zip"
	"bytes"
	"io"
	"io/fs"
	"path"
	"regexp"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/types"
	"github.com/sebahrens/json2pptx/templates"
)

func darkTheme() []types.ThemeColor {
	return []types.ThemeColor{
		{Name: "dk1", RGB: "#000000"}, {Name: "lt1", RGB: "#FFFFFF"},
		{Name: "dk2", RGB: "#134770"}, {Name: "lt2", RGB: "#E8F0F8"},
		{Name: "accent1", RGB: "#C8472B"}, {Name: "accent2", RGB: "#92D050"},
	}
}

var darkMap = map[string]string{"bg1": "dk1", "tx1": "lt1", "bg2": "dk2", "tx2": "lt2"}

const paleCard = `<p:sp><p:spPr><a:prstGeom prst="rect"><a:avLst/></a:prstGeom><a:solidFill><a:schemeClr val="dk1"><a:lumMod val="4000"/><a:lumOff val="96000"/></a:schemeClr></a:solidFill></p:spPr><p:txBody><a:p><a:r><a:rPr sz="1400"><a:solidFill><a:schemeClr val="dk2"/></a:solidFill></a:rPr><a:t>Label</a:t></a:r></a:p></p:txBody></p:sp>`

// A pale neutral card on a dark page becomes a step of the page, and the ink
// that was dark on paper turns light; a light page is left byte for byte.
func TestDarkenNativeXMLOnADarkClrMap(t *testing.T) {
	d, ok := patterns.NewDarkCanvas(darkTheme(), darkMap, "")
	if !ok {
		t.Fatal("a master mapping bg1 to dk1 is a dark page")
	}
	got := darkenNativeXML(paleCard, d)
	if strings.Contains(got, `lumMod val="4000"`) {
		t.Errorf("the pale card is still pale:\n%s", got)
	}
	if !strings.Contains(got, `<a:schemeClr val="lt1"/>`) {
		t.Errorf("the dark ink was not re-resolved against the dark card:\n%s", got)
	}
	if _, ok := patterns.NewDarkCanvas(darkTheme(), nil, ""); ok {
		t.Error("an identity colour map is a light page")
	}
}

// A gradient or picture canvas has no measured colour; the colour map decides.
// A measured solid dark canvas decides on its own, a measured light one never
// turns dark whatever the map says.
func TestDarkCanvasMeasuredAndUnmeasured(t *testing.T) {
	if _, ok := patterns.NewDarkCanvas(darkTheme(), darkMap, ""); !ok {
		t.Error("unmeasured (gradient / picture) canvas on a dark map should be dark")
	}
	if _, ok := patterns.NewDarkCanvas(darkTheme(), nil, "#0B0C12"); !ok {
		t.Error("a measured near-black canvas is dark even on an identity map")
	}
	if _, ok := patterns.NewDarkCanvas(darkTheme(), darkMap, "#FFFFFF"); ok {
		t.Error("a measured white canvas is never dark")
	}
}

func TestDarkDiagramThemeSwapsInkOnADarkMapOnly(t *testing.T) {
	colors := darkTheme()
	if got := DarkDiagramTheme(colors, nil); &got[0] != &colors[0] {
		t.Error("a light map must return the theme itself")
	}
	got := DarkDiagramTheme(colors, darkMap)
	rgb := map[string]string{}
	for _, c := range got {
		rgb[c.Name] = c.RGB
	}
	if rgb["dk1"] != "#FFFFFF" || rgb["lt1"] != "#000000" || rgb["dk2"] != "#E8F0F8" {
		t.Errorf("ink not swapped: %v", rgb)
	}
	if !themeIsDarkInk(got) || themeIsDarkInk(colors) {
		t.Error("themeIsDarkInk should flag only the swapped theme")
	}
}

// No shipped template draws an exhibit layout on a dark page, so the dark-page
// rules never reach one of its slides and its output is unchanged. The layouts
// that are dark (title / section art) are named, so a new one is a decision.
func TestShippedTemplatesAreNeverDarkOnContentLayouts(t *testing.T) {
	entries, err := fs.Glob(templates.Embedded, "*.pptx")
	if err != nil || len(entries) != 12 {
		t.Fatalf("want the twelve embedded templates, got %v (%v)", entries, err)
	}
	layoutRE := regexp.MustCompile(`^ppt/slideLayouts/slideLayout\d+\.xml$`)
	for _, name := range entries {
		raw, err := fs.ReadFile(templates.Embedded, name)
		if err != nil {
			t.Fatal(err)
		}
		zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
		if err != nil {
			t.Fatal(err)
		}
		read := func(p string) []byte {
			for _, f := range zr.File {
				if f.Name == p {
					rc, _ := f.Open()
					defer rc.Close()
					b, _ := io.ReadAll(rc)
					return b
				}
			}
			return nil
		}
		colors := template.ParseThemeFromZip(zr).Colors
		master := read("ppt/slideMasters/slideMaster1.xml")
		for _, f := range zr.File {
			if !layoutRE.MatchString(f.Name) {
				continue
			}
			layout := read(f.Name)
			hex, unknown := inheritedTemplateBackground(layout, master, colors, 12192000, 6858000)
			if unknown {
				hex = ""
			}
			if _, dark := patterns.NewDarkCanvas(colors, template.EffectiveColorMap(layout, master), hex); dark {
				name := path.Base(f.Name)
				kind := ""
				if m := regexp.MustCompile(`<p:cSld name="([^"]*)"`).FindSubmatch(layout); m != nil {
					kind = string(m[1])
				}
				lower := strings.ToLower(kind)
				if !strings.Contains(lower, "title") && !strings.Contains(lower, "section") && !strings.Contains(lower, "closing") && !strings.Contains(lower, "divider") && !strings.Contains(lower, "dark") {
					t.Errorf("%s %s (%q) is a dark layout that is not a title / section layout", entries, name, kind)
				}
			}
		}
	}
}

const paleTableCell = `<a:tc><a:txBody><a:bodyPr/><a:p><a:r><a:rPr lang="en-US" sz="1200" b="0"/><a:t>Cell</a:t></a:r></a:p></a:txBody><a:tcPr anchor="ctr"><a:solidFill><a:schemeClr val="accent1"><a:lumMod val="15000"/><a:lumOff val="85000"/></a:schemeClr></a:solidFill></a:tcPr></a:tc>`

// A striped band (a 15% accent tint) on a dark page becomes a deep tint and its
// ink, which inherits the table style's dark text, is made light; a light page
// is untouched.
func TestDarkenTableXML(t *testing.T) {
	d, ok := patterns.NewDarkCanvas(darkTheme(), darkMap, "")
	if !ok {
		t.Fatal("dark map is a dark page")
	}
	got := darkenTableXML(paleTableCell, d)
	if strings.Contains(got, `lumOff val="85000"`) {
		t.Errorf("band is still pale:\n%s", got)
	}
	if !strings.Contains(got, `<a:rPr lang="en-US" sz="1200" b="0"><a:solidFill><a:schemeClr val="lt1"/>`) {
		t.Errorf("run was not re-inked light:\n%s", got)
	}
	if darkenTableXML(paleTableCell, nil) != paleTableCell {
		t.Error("a light page must not change the table")
	}
}
