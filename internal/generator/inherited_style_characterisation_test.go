package generator

import (
	"encoding/xml"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/types"
)

// Characterisation of inherited placeholder text style (go-slide-creator-kd29a).
//
// The render pass and the validate-time preflight must agree on the colour,
// size and weight a placeholder level inherits. These goldens pin what each
// side reports for every layout of every shipped template, so a refactor that
// moves both onto one resolved structure can prove neither side moved:
//
//	testdata/inherited_style_render.golden  what the render pass resolves
//	testdata/inherited_style_struct.golden  what PlaceholderInfo reports
//
// UPDATE_INHERITED_STYLE_GOLDEN=1 rewrites them; INHERITED_STYLE_DUMP_DIR=<dir>
// additionally dumps every .pptx under templates/ (including a local p-style)
// without touching the goldens.

var shippedStyleTemplates = []string{
	"abstract", "blue-corporate", "business-template", "forest-green",
	"midnight-blue", "modern", "modern-template", "modern-yellow", "warm-coral",
}

func TestInheritedTextStyleGoldens(t *testing.T) {
	var render, structured strings.Builder
	for _, name := range shippedStyleTemplates {
		r, s := dumpInheritedStyle(t, filepath.Join("..", "..", "templates", name+".pptx"), name)
		render.WriteString(r)
		structured.WriteString(s)
	}
	checkStyleGolden(t, "inherited_style_render.golden", render.String())
	checkStyleGolden(t, "inherited_style_struct.golden", structured.String())
}

func TestInheritedTextStyleDumpAll(t *testing.T) {
	dir := os.Getenv("INHERITED_STYLE_DUMP_DIR")
	if dir == "" {
		t.Skip("INHERITED_STYLE_DUMP_DIR not set")
	}
	paths, _ := filepath.Glob(filepath.Join("..", "..", "templates", "*.pptx"))
	for _, p := range paths {
		name := strings.TrimSuffix(filepath.Base(p), ".pptx")
		r, s := dumpInheritedStyle(t, p, name)
		if err := os.WriteFile(filepath.Join(dir, name+".render.txt"), []byte(r), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name+".struct.txt"), []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func checkStyleGolden(t *testing.T, file, got string) {
	t.Helper()
	path := filepath.Join("testdata", file)
	if os.Getenv("UPDATE_INHERITED_STYLE_GOLDEN") != "" {
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read golden %s: %v", path, err)
	}
	if string(want) != got {
		gl, wl := strings.Split(got, "\n"), strings.Split(string(want), "\n")
		for i := 0; i < len(gl) && i < len(wl); i++ {
			if gl[i] != wl[i] {
				t.Fatalf("%s differs at line %d:\n got: %s\nwant: %s", file, i+1, gl[i], wl[i])
			}
		}
		t.Fatalf("%s differs in length: got %d lines, want %d", file, len(gl), len(wl))
	}
}

// dumpInheritedStyle returns the render-pass dump and the PlaceholderInfo dump
// of one template.
func dumpInheritedStyle(t *testing.T, path, name string) (render, structured string) {
	t.Helper()
	reader, err := template.OpenTemplate(path)
	if err != nil {
		t.Skipf("template %s unavailable: %v", path, err)
	}
	defer reader.Close()
	theme := template.ParseTheme(reader)
	layouts, err := template.ParseLayouts(reader)
	if err != nil {
		t.Fatalf("parse layouts %s: %v", path, err)
	}

	var rb, sb strings.Builder
	files, err := reader.ListFiles("ppt/slideLayouts/slideLayout*.xml")
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(files)
	for _, file := range files {
		layoutXML, err := reader.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		layoutID := strings.TrimSuffix(filepath.Base(file), ".xml")
		masterXML := readStyleMaster(t, reader, layoutID)
		override := template.EffectiveColorMap(layoutXML, masterXML)
		fmt.Fprintf(&rb, "== %s %s\n", name, layoutID)
		for _, ph := range styleDumpPlaceholders(layoutXML) {
			for level := 1; level <= 9; level++ {
				fmt.Fprintf(&rb, "%s L%d %s\n", describeStylePH(ph), level,
					renderLevelDump(layoutXML, masterXML, ph, level, override, theme.Colors))
			}
		}
	}
	for _, l := range layouts {
		fmt.Fprintf(&sb, "== %s %s %q\n", name, l.ID, l.Name)
		for _, p := range l.Placeholders {
			fmt.Fprintf(&sb, "%s #%d type=%s font=%q mods=%+v inh=%q inhMods=%+v fromMaster=%v\n",
				p.ID, p.Index, p.Type, p.FontColor, p.FontColorMods,
				p.InheritedFontColor, p.InheritedFontColorMods, p.InheritedFontColorFromMaster)
			for _, lt := range p.LevelText {
				fmt.Fprintf(&sb, "  level=%d color=%q mods=%+v size=%d bold=%v fromMaster=%v\n",
					lt.Level, lt.Color, lt.ColorMods, lt.FontSize, lt.Bold, lt.FromMaster)
			}
		}
	}
	return rb.String(), sb.String()
}

func readStyleMaster(t *testing.T, reader *template.Reader, layoutID string) []byte {
	t.Helper()
	relsData, err := reader.ReadFile("ppt/slideLayouts/_rels/" + layoutID + ".xml.rels")
	if err != nil {
		return nil
	}
	var rels pptx.RelationshipsXML
	if err := xml.Unmarshal(relsData, &rels); err != nil {
		return nil
	}
	for _, rel := range rels.Relationships {
		if rel.Type == pptx.RelTypeSlideMaster {
			data, _ := reader.ReadFile(template.ResolveRelativePath("ppt/slideLayouts", rel.Target))
			return data
		}
	}
	return nil
}

// styleDumpPlaceholders lists the slide placeholders a layout can be matched
// by: each layout placeholder as written, plus its idx-only and type-only
// spellings, which exercise the matching rules.
func styleDumpPlaceholders(layoutXML []byte) []*placeholderXML {
	var out []*placeholderXML
	seen := map[string]bool{}
	add := func(p *placeholderXML) {
		key := describeStylePH(p)
		if !seen[key] {
			seen[key] = true
			out = append(out, p)
		}
	}
	for _, sp := range layoutShapeRegexp.FindAllString(string(layoutXML), -1) {
		m := phAttrsRegexp.FindStringSubmatch(sp)
		if m == nil {
			continue
		}
		typ, idxText := attrValue(m[1], "type"), attrValue(m[1], "idx")
		var idx *int
		if idxText != "" {
			if v, err := strconv.Atoi(idxText); err == nil {
				idx = &v
			}
		}
		add(&placeholderXML{Type: typ, Index: idx})
		if idx != nil {
			add(&placeholderXML{Index: idx})
		}
		if typ != "" {
			add(&placeholderXML{Type: typ})
		}
	}
	return out
}

func describeStylePH(p *placeholderXML) string {
	idx := "-"
	if p.Index != nil {
		idx = strconv.Itoa(*p.Index)
	}
	return fmt.Sprintf("ph(type=%q idx=%s)", p.Type, idx)
}

// renderLevelDump resolves one level exactly as inheritedLevelSwap does before
// it looks at the background: the colour, where it came from, and the WCAG
// threshold the size and weight select.
func renderLevelDump(layoutXML, masterXML []byte, ph *placeholderXML, level int, override map[string]string, theme []types.ThemeColor) string {
	st := resolveInheritedLevel(layoutXML, masterXML, ph, level, override, theme)
	if !st.found {
		return "none"
	}
	return fmt.Sprintf("src=%s color=%s scheme=%s sz=%s b=%s threshold=%.1f", st.source, orDash(st.hex), orDash(st.scheme), orDash(st.size), orDash(st.bold), st.threshold)
}

type dumpedLevel struct {
	found     bool
	source    string
	hex       string
	scheme    string
	threshold float64
	size      string
	bold      string
}

// resolveInheritedLevel replicates the resolution half of inheritedLevelSwap.
func resolveInheritedLevel(layoutXML, masterXML []byte, ph *placeholderXML, level int, override map[string]string, theme []types.ThemeColor) dumpedLevel {
	fragment, source := inheritedTextStyleFragment(layoutXML, masterXML, ph, level, nil)
	if fragment == "" {
		return dumpedLevel{}
	}
	hex, scheme := inheritedColorFromFragment(fragment, override, theme)
	if hex == "" && source == inheritedSourceLayout {
		masterFragment := masterTextStyleLevel(masterXML, masterStyleForPlaceholder(ph.Type), level, nil)
		hex, scheme = inheritedColorFromFragment(masterFragment, override, theme)
		if hex != "" {
			source = inheritedSourceMaster
		}
	}
	if hex == "" {
		return dumpedLevel{}
	}
	d := dumpedLevel{found: true, source: source, hex: hex, scheme: scheme, threshold: inheritedTextThreshold(fragment)}
	if m := inheritedSizeRegexp.FindStringSubmatch(fragment); m != nil {
		if v, err := strconv.Atoi(m[1]); err == nil && v > 0 {
			d.size = m[1]
		}
	}
	if m := inheritedBoldRegexp.FindStringSubmatch(fragment); m != nil && m[1] == "1" {
		d.bold = "1"
	}
	return d
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}
