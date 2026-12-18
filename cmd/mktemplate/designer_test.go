package main

import (
	"bytes"
	"encoding/xml"
	"math"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestDesignerTemplatesDeterministic(t *testing.T) {
	for _, d := range designerTemplates() {
		t.Run(d.Base.Name, func(t *testing.T) {
			dir := t.TempDir()
			a, b := filepath.Join(dir, "a.pptx"), filepath.Join(dir, "b.pptx")
			if err := generateDesigner(d, a); err != nil {
				t.Fatal(err)
			}
			if err := generateDesigner(d, b); err != nil {
				t.Fatal(err)
			}
			pa, oa, err := readZipParts(a)
			if err != nil {
				t.Fatal(err)
			}
			pb, ob, err := readZipParts(b)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Join(oa, ",") != strings.Join(ob, ",") {
				t.Fatal("part order differs between runs")
			}
			for _, n := range oa {
				if !bytes.Equal(pa[n], pb[n]) {
					t.Errorf("part %s differs between two generations", n)
				}
			}
		})
	}
}

// The committed files are the generator's output: editing designer_defs.go
// without regenerating (go run ./cmd/mktemplate -designer -outdir templates) fails.
func TestDesignerTemplatesMatchShippedFiles(t *testing.T) {
	for _, d := range designerTemplates() {
		t.Run(d.Base.Name, func(t *testing.T) {
			fresh := filepath.Join(t.TempDir(), "fresh.pptx")
			if err := generateDesigner(d, fresh); err != nil {
				t.Fatal(err)
			}
			want, _, err := readZipParts(fresh)
			if err != nil {
				t.Fatal(err)
			}
			got, _, err := readZipParts(filepath.Join("..", "..", "templates", d.Base.Name+".pptx"))
			if err != nil {
				t.Fatal(err)
			}
			for n, w := range want {
				if !bytes.Equal(got[n], w) {
					t.Errorf("shipped %s differs from the generator in part %s; regenerate with mktemplate -designer", d.Base.Name, n)
				}
			}
			if len(got) != len(want) {
				t.Errorf("shipped part count %d, generator %d", len(got), len(want))
			}
		})
	}
}

var (
	layoutPartRe = regexp.MustCompile(`^ppt/slideLayouts/slideLayout\d+\.xml$`)
	masterPartRe = regexp.MustCompile(`^ppt/slideMasters/slideMaster\d+\.xml$`)
)

// Every part is well-formed XML and the package carries the mechanisms the
// templates exist for.
func TestDesignerTemplatesMechanisms(t *testing.T) {
	maxLayouts := 0
	for _, d := range designerTemplates() {
		t.Run(d.Base.Name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "t.pptx")
			if err := generateDesigner(d, path); err != nil {
				t.Fatal(err)
			}
			parts, _, err := readZipParts(path)
			if err != nil {
				t.Fatal(err)
			}
			var layouts, masters, pics, darkMasters int
			for name, data := range parts {
				if strings.HasSuffix(name, ".xml") || strings.HasSuffix(name, ".rels") {
					if err := xml.Unmarshal(data, new(struct{ XMLName xml.Name })); err != nil {
						t.Errorf("%s is not well-formed XML: %v", name, err)
					}
				}
				switch {
				case layoutPartRe.MatchString(name):
					layouts++
					pics += strings.Count(string(data), `type="pic"`)
				case masterPartRe.MatchString(name):
					masters++
					if strings.Contains(string(data), `tx1="lt1"`) {
						darkMasters++
					}
				}
			}
			if masters < 2 || darkMasters < 1 {
				t.Errorf("masters = %d (dark %d): want at least 2 masters with a dark one", masters, darkMasters)
			}
			if pics == 0 {
				t.Error("no picture placeholders")
			}
			if d.Base.MinorFont == "Calibri" || d.Base.MajorFont == "Calibri" {
				t.Errorf("theme font %q/%q must not be Calibri", d.Base.MajorFont, d.Base.MinorFont)
			}
			if len(d.Base.DataPalette) == 0 {
				t.Error("no data palette metadata")
			}
			if layouts > maxLayouts {
				maxLayouts = layouts
			}
		})
	}
	if maxLayouts < 40 {
		t.Errorf("largest designer template has %d layouts, want at least 40", maxLayouts)
	}
}

// artCovers reports whether the visible ink of a (not just its bounding box)
// covers the point (x, y) in EMU. Arcs and triangles are mostly empty inside
// their box, so a bounding-box test would flag a frame that is clear of them.
func artCovers(a art, x, y float64) bool {
	if x < float64(a.R.X) || x > float64(a.R.X+a.R.W) || y < float64(a.R.Y) || y > float64(a.R.Y+a.R.H) {
		return false
	}
	u := (x - float64(a.R.X)) / float64(a.R.W)
	v := (y - float64(a.R.Y)) / float64(a.R.H)
	switch a.Prst {
	case "ellipse":
		return (2*u-1)*(2*u-1)+(2*v-1)*(2*v-1) <= 1
	case "rtTriangle":
		if a.FlipH {
			u = 1 - u
		}
		if a.FlipV {
			v = 1 - v
		}
		return u <= v
	case "blockArc":
		adj := func(name string, def float64) float64 {
			m := regexp.MustCompile(`name="` + name + `" fmla="val (\d+)"`).FindStringSubmatch(a.Adj)
			if m == nil {
				return def
			}
			return float64(atoiSafe(m[1]))
		}
		start, end, thick := adj("adj1", 10800000)/60000, adj("adj2", 0)/60000, adj("adj3", 25000)
		nx, ny := 2*u-1, 2*v-1
		r := math.Hypot(nx, ny)
		minSide := math.Min(float64(a.R.W), float64(a.R.H))
		inner := 1 - (thick/100000*minSide)/(minSide/2)
		ang := math.Mod(math.Atan2(ny, nx)*180/math.Pi+360, 360)
		sweep := math.Mod(end-start+360, 360)
		return r <= 1 && r >= inner && math.Mod(ang-start+360, 360) <= sweep
	}
	return true
}

// backdrop reports whether a is a flat panel the frame sits entirely on: a
// title set on a rail band or a scrim is designed, not a collision.
func backdrop(a art, r rect) bool {
	return a.Prst == "rect" && r.X >= a.R.X && r.Y >= a.R.Y && r.X+r.W <= a.R.X+a.R.W && r.Y+r.H <= a.R.Y+a.R.H
}

// designerArtOverlaps lists every title or body placeholder whose frame is
// touched by artwork drawn on the same slide: layout artwork always, master
// artwork unless the layout hides master shapes. An inheriting placeholder
// (empty rect) takes the master's frame.
func designerArtOverlaps(d dtDef) (titles, bodies []string) {
	for _, m := range d.Masters {
		for _, l := range m.Layouts {
			arts := append([]art{}, l.Art...)
			if !l.Hide {
				arts = append(arts, m.Art...)
			}
			frame := func(r rect, master rect) rect {
				if r.inherit() {
					return master
				}
				return r
			}
			check := func(kind, name string, r rect, out *[]string) {
				for _, a := range arts {
					if backdrop(a, r) {
						continue
					}
					hit := false
					const n = 24
					for i := 0; i <= n && !hit; i++ {
						for j := 0; j <= n && !hit; j++ {
							hit = artCovers(a, float64(r.X)+float64(r.W)*float64(i)/n, float64(r.Y)+float64(r.H)*float64(j)/n)
						}
					}
					if hit {
						*out = append(*out, kind+" "+name+" of "+m.Name+"/"+l.Name+" overlaps "+a.Name)
					}
				}
			}
			if l.Title != nil {
				check("title", "title", frame(*l.Title, m.Title), &titles)
			}
			if l.Sub != nil {
				check("subtitle", "subtitle", frame(*l.Sub, m.Body), &bodies)
			}
			for i, b := range l.Bodies {
				check("body", nameN("body", i), frame(b, m.Body), &bodies)
			}
		}
	}
	return titles, bodies
}

// A designer places the title and the body clear of the logo and the corner
// art: no title or body placeholder of any master or layout may overlap
// artwork on the slide (go-slide-creator-7gndv).
func TestDesignerPlaceholdersClearOfArtwork(t *testing.T) {
	for _, d := range designerTemplates() {
		t.Run(d.Base.Name, func(t *testing.T) {
			titles, bodies := designerArtOverlaps(d)
			for _, s := range append(titles, bodies...) {
				t.Error(s)
			}
		})
	}
}

// harbor-artwork's artwork sits in corners and edges, so a layout whose own
// artwork or picture does not claim the right-hand side lets its body reach the
// master body's right edge: no dead strip beside the template tag
// (go-slide-creator-pcgmx).
func TestHarborBodiesUseFreeWidth(t *testing.T) {
	var harbor *dtDef
	for _, d := range designerTemplates() {
		if d.Base.Name == "harbor-artwork" {
			d := d
			harbor = &d
		}
	}
	if harbor == nil {
		t.Fatal("harbor-artwork not defined")
	}
	for _, m := range harbor.Masters {
		masterRight := m.Body.X + m.Body.W
		for _, l := range m.Layouts {
			if len(l.Bodies) == 0 || len(l.Pics) > 0 {
				continue
			}
			var bodiesRight int
			top, bottom := 1<<60, 0
			for _, b := range l.Bodies {
				if b.inherit() {
					b = m.Body
				}
				bodiesRight = max(bodiesRight, b.X+b.W)
				top, bottom = min(top, b.Y), max(bottom, b.Y+b.H)
			}
			claimed := false
			for _, a := range l.Art {
				if a.R.X >= 9*914400 && a.R.Y < bottom && a.R.Y+a.R.H > top && a.R.X < masterRight {
					claimed = true
				}
			}
			if claimed {
				continue
			}
			if float64(masterRight-bodiesRight) > 0.35*914400 {
				t.Errorf("%s/%s: body ends at %.2fin, %.2fin short of the master body edge", m.Name, l.Name, float64(bodiesRight)/914400, float64(masterRight-bodiesRight)/914400)
			}
		}
	}
}
