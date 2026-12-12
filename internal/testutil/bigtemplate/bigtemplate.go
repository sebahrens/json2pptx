// Package bigtemplate builds a deterministic "large designer template" test
// fixture: 60+ slide layouts on two masters with the traits that real designer
// templates have and the shipped templates lack (duplicated and empty
// placeholder names, picture/content mixed layouts, dark / photo / bgRef
// backgrounds, rotated placeholders, layout-level footers, sections, a custom
// show, sample slides with media, orphan media and layout_hints metadata).
//
// The template is assembled in memory from a shipped template's theme, master
// and package parts, so nothing large is committed. Build is byte-for-byte
// reproducible: layout numbering and zip order come from a fixed permutation.
// Options toggle each trait so a test can isolate one.
package bigtemplate

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math/rand"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/sebahrens/json2pptx/internal/testutil"
)

// Options toggles the traits of the fixture. DefaultOptions turns all on.
type Options struct {
	// Layouts is the total layout count over both masters. The built-in
	// catalogue is 55 layouts (47 on the first master); a higher count pads the
	// first master with plain "Content Variant NN" layouts.
	Layouts int
	// SecondMaster adds a second slide master (own theme) whose layouts repeat
	// the first master's display names.
	SecondMaster bool
	// ShuffleNumbers numbers layouts by a fixed permutation, so slideLayoutN
	// differs from the logical (master list) order; without it layouts are
	// numbered in logical order.
	ShuffleNumbers bool
	// ShuffleZip writes the archive entries in a fixed shuffled order instead
	// of sorted by name.
	ShuffleZip bool
	// Pin forces a logical layout (master 1, by key) onto a slideLayoutN number
	// by swapping it with whichever layout holds that number, so a test can put
	// a layout where a stem-matching bug would find it (slideLayout10, 50).
	Pin map[string]int
	// SampleSlides adds sample slides referencing media, with Sections and a
	// CustomShow naming them, plus an OrphanMedia part nothing references.
	SampleSlides bool
	Sections     bool
	CustomShow   bool
	OrphanMedia  bool
	// Hints writes layout_hints metadata (aliases, families, selection, slots).
	Hints bool
	// ExtraHints adds layout_hints keys to the layouts it names by logical
	// key (kind, slots, ...), over the built-in ones; nil adds nothing.
	ExtraHints map[string]map[string]any
}

// DefaultOptions returns every trait on with 66 layouts.
func DefaultOptions() Options {
	return Options{Layouts: 66, Pin: map[string]int{"comparison": 50, "title-only-space": 10}, SecondMaster: true, ShuffleNumbers: true, ShuffleZip: true, SampleSlides: true, Sections: true, CustomShow: true, OrphanMedia: true, Hints: true}
}

// LayoutSpec describes one generated layout for assertions.
type LayoutSpec struct {
	Key    string // stable logical key, e.g. "columns-3"
	ID     string // "slideLayoutN"
	Name   string // display name exactly as written (may carry trailing space)
	Master int    // 1 or 2
	// Placeholders lists the layout's placeholders in document order.
	Placeholders []PHSpec
	// Alias is the layout_hints alias, when Hints is on and one is declared.
	Alias string
}

// PHSpec describes one placeholder of a layout.
type PHSpec struct {
	Name string
	Type string // OOXML type attribute; "" for the implicit obj type
	Idx  int
	Rot  int // 60000ths of a degree
	// X, Y, W, H are the layout's own frame in EMU; W is 0 when the
	// placeholder inherits its geometry from the master.
	X, Y, W, H int
}

// Fixture is a built template plus what a test needs to interrogate it.
type Fixture struct {
	Bytes   []byte
	Options Options
	Layouts []LayoutSpec // logical order
	// SampleMediaHashes are SHA-256 hex digests of the media that only sample
	// slides (or nothing) reference; none may survive into a generated deck.
	SampleMediaHashes []string
	// KeptMediaHashes are digests of media referenced by layouts; generation
	// must keep them.
	KeptMediaHashes []string
	// SampleSlideTexts are unique strings written on the sample slides.
	SampleSlideTexts []string
}

// ByKey returns the layout with the logical key.
func (f *Fixture) ByKey(key string) LayoutSpec {
	for _, l := range f.Layouts {
		if l.Key == key {
			return l
		}
	}
	panic("bigtemplate: no layout key " + key)
}

// Hash returns the SHA-256 hex digest of the package bytes.
func (f *Fixture) Hash() string {
	sum := sha256.Sum256(f.Bytes)
	return hex.EncodeToString(sum[:])
}

// WriteFile writes the template into a test temp dir and returns its path.
func (f *Fixture) WriteFile(t testing.TB, name string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, f.Bytes, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// MustBuild builds the fixture or fails the test.
func MustBuild(t testing.TB, opts Options) *Fixture {
	t.Helper()
	f, err := Build(opts)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

const (
	slideW = 12192000
	slideH = 6858000

	nsDecl = `xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships" xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main"`
	relNS  = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/"
	xmlHdr = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n"
)

// ph is a placeholder to write into a layout.
type ph struct {
	name       string
	typ        string // "" = implicit obj
	idx        int
	hasIdx     bool
	sz         string
	x, y, w, h int // EMU; w == 0 inherits from the master
	rot        int
	geom       string // prstGeom override, default rect
	text       string // static text (footers)
}

// shape is a non-placeholder decoration.
type shape struct {
	name       string
	x, y, w, h int
	fill       string // scheme colour
	text       string
}

// layoutDef is one logical layout.
type layoutDef struct {
	key, name, typ string
	master         int
	bg             string // "", "bgref", "gradient", "solid", "photo"
	clrOvr         bool   // swap bg/tx colour map in the layout
	fullBleed      bool   // full-slide dark rectangle behind the placeholders
	phs            []ph
	shapes         []shape
	alias          string
	hint           map[string]any
}

func title(name string) ph { return ph{name: name, typ: "title"} }
func body(name string, idx int, x, y, w, h int) ph {
	return ph{name: name, typ: "body", idx: idx, hasIdx: true, sz: "half", x: x, y: y, w: w, h: h}
}
func pic(name string, idx int, x, y, w, h int) ph {
	return ph{name: name, typ: "pic", idx: idx, hasIdx: true, x: x, y: y, w: w, h: h}
}

const (
	left   = 838200
	top    = 1825625
	contW  = 10515600
	contH  = 4351338
	gutter = 228600
)

func titleSlidePhs() []ph {
	return []ph{
		{name: "Title 1", typ: "ctrTitle", x: 1524000, y: 1122363, w: 9144000, h: 2387600},
		{name: "Subtitle 2", typ: "subTitle", idx: 1, hasIdx: true, x: 1524000, y: 3602038, w: 9144000, h: 1655762},
	}
}

// columns returns n side-by-side body placeholders sharing one name.
func columns(n int, name string, firstIdx int) []ph {
	w := (contW - (n-1)*gutter) / n
	out := make([]ph, n)
	for i := range out {
		out[i] = body(name, firstIdx+i, left+i*(w+gutter), top, w, contH)
	}
	return out
}

// catalogue returns the logical layouts of both masters, in order.
func catalogue(o Options) []layoutDef {
	var defs []layoutDef
	add := func(d layoutDef) {
		if d.master == 0 {
			d.master = 1
		}
		defs = append(defs, d)
	}
	footers := []ph{
		// Own geometry, different from the master's footer row, so a deck
		// that draws footers at the master's positions is visible.
		{name: "Date Placeholder 3", typ: "dt", idx: 10, hasIdx: true, sz: "half", x: 838200, y: 6450000, w: 2000000, h: 300000},
		{name: "Footer Placeholder 4", typ: "ftr", idx: 11, hasIdx: true, sz: "quarter", x: 3200000, y: 6450000, w: 5000000, h: 300000},
		{name: "Slide Number Placeholder 5", typ: "sldNum", idx: 12, hasIdx: true, sz: "quarter", x: 9400000, y: 6450000, w: 1900000, h: 300000},
	}

	// Mandatory roles.
	add(layoutDef{key: "title-slide", name: "Title Slide", typ: "title", phs: titleSlidePhs()})
	add(layoutDef{key: "one-content", name: "One Content", typ: "obj", phs: []ph{title("title"), body("body", 1, 0, 0, 0, 0)}, hint: map[string]any{"preferred_for": []string{"content"}}})
	add(layoutDef{key: "two-content", name: "Two Content", typ: "twoObj", phs: append([]ph{title("title")}, columns(2, "Content Placeholder", 1)...), hint: map[string]any{"preferred_for": []string{"two-column"}}})
	add(layoutDef{key: "section", name: "Section Divider", typ: "secHead", phs: []ph{title("title"), {name: "Text Placeholder 2", typ: "body", idx: 1, hasIdx: true, sz: "quarter"}}})
	add(layoutDef{key: "blank", name: "Blank", typ: "blank"})
	add(layoutDef{key: "blank-title", name: "Blank + Title", typ: "titleOnly", phs: []ph{title("title")}, hint: map[string]any{"preferred_for": []string{"blank-title"}}})
	add(layoutDef{key: "closing", name: "Closing", typ: "title", phs: titleSlidePhs(), hint: map[string]any{"kind": "closing", "slots": map[string]any{"title": map[string]any{"idx": 0}, "subtitle": map[string]any{"idx": 1}}}})
	add(layoutDef{key: "comparison", name: "Comparison", typ: "twoTxTwoObj", phs: append([]ph{title("title")}, columns(2, "Content Placeholder", 1)...)})

	// Title Only family: dark via bgRef, clrMapOvr, gradient, full-bleed shape;
	// a trailing-space name and a name equal to the placeholder name.
	add(layoutDef{key: "title-only", name: "Title Only", typ: "titleOnly", phs: []ph{title("Title 1")}, alias: "plain-title", hint: map[string]any{"family": "title-only"}})
	add(layoutDef{key: "title-only-bgref", name: "Title Only Dark", typ: "titleOnly", bg: "bgref", phs: []ph{title("Title 1")}, alias: "title-dark", hint: map[string]any{"family": "title-only", "variant_of": "plain-title", "variant": map[string]any{"tone": "dark"}}})
	add(layoutDef{key: "title-only-clrmap", name: "Title Only Inverted", typ: "titleOnly", bg: "bg1", clrOvr: true, phs: []ph{title("Title 1")}})
	add(layoutDef{key: "title-only-gradient", name: "Title Only Gradient", typ: "titleOnly", bg: "gradient", phs: []ph{title("Title 1")}})
	add(layoutDef{key: "title-only-bleed", name: "Title Only Full Bleed", typ: "titleOnly", fullBleed: true, phs: []ph{title("Title 1")}})
	add(layoutDef{key: "title-only-space", name: "Title Only Quiet ", typ: "titleOnly", phs: []ph{title("")}})
	add(layoutDef{key: "name-is-title", name: "title", typ: "titleOnly", phs: []ph{title("title")}})
	add(layoutDef{key: "name-is-body", name: "body", typ: "obj", phs: []ph{title(""), body("body", 1, 0, 0, 0, 0)}})

	// N-column layouts with one duplicated placeholder name.
	for _, n := range []int{3, 4, 5, 6} {
		add(layoutDef{key: fmt.Sprintf("columns-%d", n), name: fmt.Sprintf("%d Columns", n), typ: "cust", phs: append([]ph{title("Title 1")}, columns(n, "Content Placeholder 2", 10)...)})
	}
	add(layoutDef{key: "columns-3-dark", name: "3 Columns Dark", typ: "cust", bg: "bgref", phs: append([]ph{title("Title 1")}, columns(3, "Content Placeholder 2", 10)...)})
	add(layoutDef{key: "columns-4-empty-names", name: "4 Columns Unnamed", typ: "cust", phs: append([]ph{title("")}, columns(4, "", 10)...)})

	// Picture / content mixed layouts: the pic placeholder has a LOWER idx than the bodies.
	half := (contW - gutter) / 2
	add(layoutDef{key: "picture-left", name: "Picture Left", typ: "cust", phs: []ph{title("Title 1"), pic("Picture Placeholder 2", 10, left, top, half, contH), body("Text Placeholder 3", 11, left+half+gutter, top, half, contH)}, alias: "photo-left", hint: map[string]any{"family": "picture-text", "variant": map[string]any{"image": "left"}, "kind": "image_case", "slots": map[string]any{"title": map[string]any{"idx": 0}, "image": map[string]any{"idx": 10}, "body": map[string]any{"idx": 11}}}})
	add(layoutDef{key: "picture-right", name: "Picture Right", typ: "cust", phs: []ph{title("Title 1"), body("Text Placeholder 3", 11, left, top, half, contH), pic("Picture Placeholder 2", 10, left+half+gutter, top, half, contH)}, hint: map[string]any{"family": "picture-text", "variant_of": "photo-left", "variant": map[string]any{"image": "right"}}})
	add(layoutDef{key: "picture-full", name: "Picture Full Bleed", typ: "cust", phs: []ph{pic("Picture Placeholder 1", 10, 0, 0, slideW, slideH), title("Title 2")}, hint: map[string]any{"kind": "title", "slots": map[string]any{"title": map[string]any{"idx": 0}, "image": map[string]any{"idx": 10}}}})
	add(layoutDef{key: "picture-top", name: "Picture Top", typ: "cust", phs: []ph{pic("Picture Placeholder 1", 10, left, 365125, contW, 2400000), title("Title 2"), body("Text Placeholder 3", 11, left, 3600000, contW, 2500000)}, hint: map[string]any{"kind": "closing", "slots": map[string]any{"title": map[string]any{"idx": 0}, "image": map[string]any{"idx": 10}, "subtitle": map[string]any{"idx": 11}}}})
	add(layoutDef{key: "picture-circle", name: "Circle Photo", typ: "cust", phs: []ph{title("Title 1"), {name: "Picture Placeholder 2", typ: "pic", idx: 10, hasIdx: true, x: left, y: top, w: 3200000, h: 3200000, geom: "ellipse"}, body("Text Placeholder 3", 11, 4600000, top, 6700000, contH)}})
	add(layoutDef{key: "picture-rotated", name: "Tilted Photo", typ: "cust", phs: []ph{title("Title 1"), {name: "Picture Placeholder 2", typ: "pic", idx: 10, hasIdx: true, x: 6400000, y: top, w: 4600000, h: 3400000, rot: 300000}, body("Text Placeholder 3", 11, left, top, 5200000, contH)}})
	add(layoutDef{key: "picture-grid-4", name: "Picture Grid 4", typ: "cust", phs: func() []ph {
		out := []ph{title("Title 1")}
		for i := 0; i < 4; i++ {
			x, y := left+(i%2)*(half+gutter), top+(i/2)*2250000
			out = append(out, pic(fmt.Sprintf("Picture Placeholder %d", i+2), 10+i, x, y, half, 1500000), body(fmt.Sprintf("Caption Placeholder %d", i+1), 20+i, x, y+1550000, half, 600000))
		}
		return out
	}(), hint: map[string]any{"kind": "photo_grid", "slots": map[string]any{
		"title":        map[string]any{"idx": 0},
		"item_1.image": map[string]any{"idx": 10}, "item_1.text": map[string]any{"idx": 20},
		"item_2.image": map[string]any{"idx": 11}, "item_2.text": map[string]any{"idx": 21},
		"item_3.image": map[string]any{"idx": 12}, "item_3.text": map[string]any{"idx": 22},
		"item_4.image": map[string]any{"idx": 13}, "item_4.text": map[string]any{"idx": 23},
	}}})
	add(layoutDef{key: "picture-grid-6", name: "Picture Grid 6", typ: "cust", phs: func() []ph {
		out := []ph{title("Title 1")}
		w := (contW - 2*gutter) / 3
		for i := 0; i < 6; i++ {
			out = append(out, pic(fmt.Sprintf("Picture Placeholder %d", i+2), 10+i, left+(i%3)*(w+gutter), top+(i/3)*2250000, w, 2100000))
		}
		return out
	}()})

	// Team, stat, statement, quote, agenda.
	for _, n := range []int{3, 4} {
		w := (contW - (n-1)*gutter) / n
		phs := []ph{title("Title 1")}
		for i := 0; i < n; i++ {
			x := left + i*(w+gutter)
			phs = append(phs, pic("", 10+i, x, top, w, 2400000), body("", 20+i, x, top+2500000, w, 1700000))
		}
		slots := map[string]any{"title": map[string]any{"idx": 0}}
		for i := 0; i < n; i++ {
			slots[fmt.Sprintf("member_%d.photo", i+1)] = map[string]any{"idx": 10 + i}
			slots[fmt.Sprintf("member_%d.text", i+1)] = map[string]any{"idx": 20 + i}
		}
		add(layoutDef{key: fmt.Sprintf("team-%d", n), name: fmt.Sprintf("Team %d", n), typ: "cust", phs: phs, hint: map[string]any{"kind": "team", "slots": slots}})
	}
	statPhs := []ph{title("Title 1")}
	for i := 0; i < 3; i++ {
		w := (contW - 2*gutter) / 3
		x := left + i*(w+gutter)
		statPhs = append(statPhs, body("Text Placeholder", 10+2*i, x, top, w, 1500000), body("Text Placeholder", 11+2*i, x, top+1600000, w, 900000))
	}
	add(layoutDef{key: "stat-3", name: "Stat 3-up", typ: "cust", phs: statPhs, alias: "stat-3up", hint: map[string]any{"kind": "stat", "intended_use": "Three headline numbers with captions", "slots": map[string]any{"stat_1.value": map[string]any{"idx": 10, "role": "value", "max_chars": 8}, "stat_1.caption": map[string]any{"idx": 11}}}})
	add(layoutDef{key: "stat-hero", name: "Stat Hero", typ: "cust", phs: []ph{title("Title 1"), body("Text Placeholder", 10, left, top, contW, 2000000), body("Text Placeholder", 11, left, top+2100000, contW, 900000)}})
	add(layoutDef{key: "statement", name: "Statement", typ: "cust", bg: "bgref", phs: []ph{body("Text Placeholder 1", 10, left, 1600000, contW, 3400000)}, hint: map[string]any{"kind": "statement", "slots": map[string]any{"statement": map[string]any{"idx": 10}}}})
	add(layoutDef{key: "quote", name: "Quote", typ: "cust", phs: []ph{body("Quote Placeholder", 10, left, 1600000, contW, 2600000), body("Attribution Placeholder", 11, left, 4400000, contW, 600000)}, hint: map[string]any{"kind": "quote", "slots": map[string]any{"quote": map[string]any{"idx": 10}, "attribution": map[string]any{"idx": 11}}}})
	add(layoutDef{key: "agenda", name: "Agenda", typ: "cust", phs: []ph{title("Title 1"), body("Text Placeholder 2", 10, left, top, contW, contH)}})

	// Table / chart / object layouts.
	add(layoutDef{key: "table", name: "Table", typ: "tbl", phs: []ph{title("Title 1"), {name: "Table Placeholder 2", typ: "tbl", idx: 10, hasIdx: true, x: left, y: top, w: contW, h: contH}}})
	add(layoutDef{key: "chart", name: "Chart", typ: "cust", phs: []ph{title("Title 1"), {name: "Chart Placeholder 2", typ: "chart", idx: 10, hasIdx: true, x: left, y: top, w: contW, h: contH}}})
	add(layoutDef{key: "chart-text", name: "Chart + Text", typ: "cust", phs: []ph{title("Title 1"), {name: "Chart Placeholder 2", typ: "chart", idx: 10, hasIdx: true, x: left, y: top, w: 6600000, h: contH}, body("Text Placeholder 3", 11, left+6800000, top, 3700000, contH)}})
	add(layoutDef{key: "table-text", name: "Table + Text", typ: "cust", phs: []ph{title("Title 1"), {name: "Table Placeholder 2", typ: "tbl", idx: 10, hasIdx: true, x: left, y: top, w: 6600000, h: contH}, body("Text Placeholder 3", 11, left+6800000, top, 3700000, contH)}})
	add(layoutDef{key: "object", name: "Object", typ: "obj", phs: []ph{title("Title 1"), {name: "Content Placeholder 2", idx: 10, hasIdx: true, x: left, y: top, w: contW, h: contH}}})

	// Bottom-title and side-title.
	add(layoutDef{key: "bottom-title", name: "Bottom Title", typ: "cust", phs: []ph{{name: "Title 1", typ: "title", x: left, y: 5200000, w: contW, h: 900000}, body("Text Placeholder 2", 10, left, 600000, contW, 4400000)}})
	add(layoutDef{key: "side-title", name: "Side Title", typ: "cust", phs: []ph{{name: "Title 1", typ: "title", x: left, y: top, w: 3000000, h: contH}, body("Text Placeholder 2", 10, 4100000, top, 7250000, contH)}})

	// Layout-level footers and decoration shapes carrying text.
	add(layoutDef{key: "content-footers", name: "Content With Footer", typ: "obj", phs: append([]ph{title("Title 1"), body("Content Placeholder 2", 1, 0, 0, 0, 0)}, footers...)})
	add(layoutDef{key: "content-chrome", name: "Content With Chrome", typ: "obj", phs: []ph{title("Title 1"), body("Content Placeholder 2", 1, 0, 0, 0, 0)}, shapes: []shape{{name: "Confidential Tag", x: 9900000, y: 120000, w: 1900000, h: 300000, fill: "accent3", text: "CONFIDENTIAL"}}})
	add(layoutDef{key: "photo-background", name: "Photo Background", typ: "cust", bg: "photo", phs: []ph{title("Title 1"), body("Text Placeholder 2", 10, left, top, contW, 2000000)}})

	// Variants of the plain content layout fill the first master up to its share.
	second := 0
	if o.SecondMaster {
		second = 8
	}
	for n := 1; len(defs) < o.Layouts-second; n++ {
		off := (n % 5) * 91440
		add(layoutDef{key: fmt.Sprintf("variant-%02d", n), name: fmt.Sprintf("Content Variant %02d", n), typ: "obj", phs: []ph{
			{name: "", typ: "title", x: left + off, y: 365125, w: contW - off, h: 1200000},
			{name: "Content Placeholder 2", idx: 1, hasIdx: true, x: left + off, y: top + n*3000, w: contW - off, h: contH - n*3000},
		}})
	}

	if o.SecondMaster {
		m2 := func(d layoutDef) { d.master = 2; d.key += "-m2"; defs = append(defs, d) }
		m2(layoutDef{key: "title-slide", name: "Title Slide", typ: "title", phs: titleSlidePhs()})
		m2(layoutDef{key: "one-content", name: "One Content", typ: "obj", phs: []ph{title("title"), body("body", 1, 0, 0, 0, 0)}})
		m2(layoutDef{key: "two-content", name: "Two Content", typ: "twoObj", phs: append([]ph{title("title")}, columns(2, "Content Placeholder", 1)...)})
		m2(layoutDef{key: "section", name: "Section Divider", typ: "secHead", phs: []ph{title("title"), {name: "Text Placeholder 2", typ: "body", idx: 1, hasIdx: true, sz: "quarter"}}})
		m2(layoutDef{key: "blank", name: "Blank", typ: "blank"})
		m2(layoutDef{key: "title-only", name: "Title Only", typ: "titleOnly", phs: []ph{title("Title 1")}})
		m2(layoutDef{key: "columns-3", name: "3 Columns", typ: "cust", phs: append([]ph{title("Title 1")}, columns(3, "Content Placeholder 2", 10)...)})
		m2(layoutDef{key: "stat-hero", name: "Stat Hero", typ: "cust", phs: []ph{title("Title 1"), body("Text Placeholder", 10, left, top, contW, 2000000), body("Text Placeholder", 11, left, top+2100000, contW, 900000)}})
	}
	return defs
}

func esc(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;").Replace(s)
}

func (p ph) xml(id int) string {
	var b strings.Builder
	attrs := ""
	if p.typ != "" {
		attrs += ` type="` + p.typ + `"`
	}
	if p.sz != "" {
		attrs += ` sz="` + p.sz + `"`
	}
	if p.hasIdx {
		attrs += fmt.Sprintf(` idx="%d"`, p.idx)
	}
	fmt.Fprintf(&b, `<p:sp><p:nvSpPr><p:cNvPr id="%d" name="%s"/><p:cNvSpPr><a:spLocks noGrp="1"/></p:cNvSpPr><p:nvPr><p:ph%s/></p:nvPr></p:nvSpPr>`, id, esc(p.name), attrs)
	switch {
	case p.w == 0 && p.geom == "":
		b.WriteString(`<p:spPr/>`)
	default:
		geom := p.geom
		if geom == "" {
			geom = "rect"
		}
		rot := ""
		if p.rot != 0 {
			rot = fmt.Sprintf(` rot="%d"`, p.rot)
		}
		fmt.Fprintf(&b, `<p:spPr><a:xfrm%s><a:off x="%d" y="%d"/><a:ext cx="%d" cy="%d"/></a:xfrm><a:prstGeom prst="%s"><a:avLst/></a:prstGeom></p:spPr>`, rot, p.x, p.y, p.w, p.h, geom)
	}
	switch p.typ {
	case "pic", "tbl", "chart", "dt", "ftr":
		b.WriteString(`<p:txBody><a:bodyPr/><a:lstStyle/><a:p><a:endParaRPr lang="en-US"/></a:p></p:txBody>`)
	default:
		text := p.text
		if text == "" {
			text = "Click to edit"
		}
		if p.typ == "sldNum" {
			b.WriteString(`<p:txBody><a:bodyPr/><a:lstStyle/><a:p><a:fld id="{B2C3D4E5-F6A7-8901-BCDE-F12345678901}" type="slidenum"><a:rPr lang="en-US"/><a:t>‹#›</a:t></a:fld></a:p></p:txBody>`)
		} else {
			fmt.Fprintf(&b, `<p:txBody><a:bodyPr/><a:lstStyle/><a:p><a:r><a:rPr lang="en-US"/><a:t>%s</a:t></a:r></a:p></p:txBody>`, esc(text))
		}
	}
	b.WriteString(`</p:sp>`)
	return b.String()
}

func (s shape) xml(id int) string {
	return fmt.Sprintf(`<p:sp><p:nvSpPr><p:cNvPr id="%d" name="%s"/><p:cNvSpPr/><p:nvPr userDrawn="1"/></p:nvSpPr><p:spPr><a:xfrm><a:off x="%d" y="%d"/><a:ext cx="%d" cy="%d"/></a:xfrm><a:prstGeom prst="rect"><a:avLst/></a:prstGeom><a:solidFill><a:schemeClr val="%s"/></a:solidFill></p:spPr><p:txBody><a:bodyPr/><a:lstStyle/><a:p><a:r><a:rPr lang="en-US" sz="1000"/><a:t>%s</a:t></a:r></a:p></p:txBody></p:sp>`,
		id, esc(s.name), s.x, s.y, s.w, s.h, s.fill, esc(s.text))
}

const grpHdr = `<p:nvGrpSpPr><p:cNvPr id="1" name=""/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr><p:grpSpPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="0" cy="0"/><a:chOff x="0" y="0"/><a:chExt cx="0" cy="0"/></a:xfrm></p:grpSpPr>`

func (d layoutDef) xml() string {
	var b strings.Builder
	b.WriteString(xmlHdr)
	fmt.Fprintf(&b, `<p:sldLayout %s type="%s" preserve="1"><p:cSld name="%s">`, nsDecl, d.typ, esc(d.name))
	switch d.bg {
	case "bgref":
		b.WriteString(`<p:bg><p:bgRef idx="1001"><a:schemeClr val="dk2"/></p:bgRef></p:bg>`)
	case "gradient":
		b.WriteString(`<p:bg><p:bgPr><a:gradFill><a:gsLst><a:gs pos="0"><a:schemeClr val="dk2"/></a:gs><a:gs pos="100000"><a:schemeClr val="accent1"/></a:gs></a:gsLst><a:lin ang="5400000" scaled="0"/></a:gradFill><a:effectLst/></p:bgPr></p:bg>`)
	case "solid":
		b.WriteString(`<p:bg><p:bgPr><a:solidFill><a:schemeClr val="dk2"/></a:solidFill><a:effectLst/></p:bgPr></p:bg>`)
	case "bg1":
		b.WriteString(`<p:bg><p:bgPr><a:solidFill><a:schemeClr val="bg1"/></a:solidFill><a:effectLst/></p:bgPr></p:bg>`)
	case "photo":
		b.WriteString(`<p:bg><p:bgPr><a:blipFill dpi="0" rotWithShape="1"><a:blip r:embed="rId2"/><a:stretch><a:fillRect/></a:stretch></a:blipFill><a:effectLst/></p:bgPr></p:bg>`)
	}
	b.WriteString(`<p:spTree>` + grpHdr)
	id := 2
	if d.fullBleed {
		fmt.Fprintf(&b, `<p:sp><p:nvSpPr><p:cNvPr id="%d" name="Dark Panel"/><p:cNvSpPr/><p:nvPr userDrawn="1"/></p:nvSpPr><p:spPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="%d" cy="%d"/></a:xfrm><a:prstGeom prst="rect"><a:avLst/></a:prstGeom><a:solidFill><a:schemeClr val="dk2"/></a:solidFill></p:spPr><p:txBody><a:bodyPr/><a:lstStyle/><a:p><a:endParaRPr lang="en-US"/></a:p></p:txBody></p:sp>`, id, slideW, slideH)
		id++
	}
	for _, p := range d.phs {
		b.WriteString(p.xml(id))
		id++
	}
	for _, s := range d.shapes {
		b.WriteString(s.xml(id))
		id++
	}
	b.WriteString(`</p:spTree></p:cSld>`)
	if d.clrOvr {
		b.WriteString(`<p:clrMapOvr><a:overrideClrMapping bg1="dk1" tx1="lt1" bg2="dk2" tx2="lt2" accent1="accent1" accent2="accent2" accent3="accent3" accent4="accent4" accent5="accent5" accent6="accent6" hlink="hlink" folHlink="folHlink"/></p:clrMapOvr>`)
	} else {
		b.WriteString(`<p:clrMapOvr><a:masterClrMapping/></p:clrMapOvr>`)
	}
	b.WriteString(`</p:sldLayout>`)
	return b.String()
}

func relsXML(rels ...[3]string) string { // {id, type suffix, target}
	var b strings.Builder
	b.WriteString(xmlHdr + `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`)
	for _, r := range rels {
		fmt.Fprintf(&b, `<Relationship Id="%s" Type="%s%s" Target="%s"/>`, r[0], relNS, r[1], r[2])
	}
	b.WriteString(`</Relationships>`)
	return b.String()
}

func tinyPNG(c color.RGBA) []byte {
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	for y := 0; y < 4; y++ {
		for x := 0; x < 4; x++ {
			img.Set(x, y, c)
		}
	}
	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.NoCompression}
	_ = enc.Encode(&buf, img)
	return buf.Bytes()
}

func sha(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

var layoutIDListRE = regexp.MustCompile(`<p:sldLayoutIdLst>.*?</p:sldLayoutIdLst>`)

// Build assembles the template.
func Build(opts Options) (*Fixture, error) {
	if opts.Layouts < 40 {
		opts.Layouts = 40
	}
	base, err := readBase()
	if err != nil {
		return nil, err
	}
	defs := catalogue(opts)

	// Number layouts: a fixed permutation when shuffled, else logical order.
	order := make([]int, len(defs))
	for i := range order {
		order[i] = i
	}
	if opts.ShuffleNumbers {
		rand.New(rand.NewSource(20261211)).Shuffle(len(order), func(i, j int) { order[i], order[j] = order[j], order[i] }) //nolint:gosec // deterministic fixture shuffle, not security
	}
	num := make([]int, len(defs)) // logical index -> layout file number
	for pos, logical := range order {
		num[logical] = pos + 1
	}

	keys := make([]string, 0, len(opts.Pin))
	for k := range opts.Pin {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		want := opts.Pin[k]
		at, holder := -1, -1
		for i, d := range defs {
			if d.key == k && d.master == 1 {
				at = i
			}
			if num[i] == want {
				holder = i
			}
		}
		if at < 0 || holder < 0 {
			return nil, fmt.Errorf("bigtemplate: cannot pin %q to slideLayout%d", k, want)
		}
		num[at], num[holder] = num[holder], num[at]
	}

	b := &fixtureBuild{opts: opts, base: base, defs: defs, num: num, files: map[string][]byte{}}
	b.fx = &Fixture{Options: opts}

	// Media.
	photoBG := tinyPNG(color.RGBA{R: 20, G: 40, B: 90, A: 255})
	b.files["ppt/media/layout-photo.png"] = photoBG
	b.fx.KeptMediaHashes = append(b.fx.KeptMediaHashes, sha(photoBG))

	masterLayouts := b.putLayouts()
	masters, masterIDs := b.putMasters(masterLayouts)
	samples := b.putSamples()
	b.putPresentation(masters, masterIDs, samples)

	// Metadata.
	meta, err := buildMetadata(base.metadata, opts, defs, b.fx.Layouts)
	if err != nil {
		return nil, err
	}
	b.files["ppt/go-slide-creator-metadata.json"] = meta

	b.put("[Content_Types].xml", contentTypesXML(b.files))

	zipped, err := zipPackage(b.files, opts)
	if err != nil {
		return nil, err
	}
	b.fx.Bytes = zipped
	return b.fx, nil
}

// fixtureBuild carries the state Build's stages share.
type fixtureBuild struct {
	opts  Options
	base  *baseParts
	defs  []layoutDef
	num   []int // logical index -> layout file number
	files map[string][]byte
	fx    *Fixture
}

func (b *fixtureBuild) put(name, data string) { b.files[name] = []byte(data) }

// slideSample is one sample slide of the fixture.
type slideSample struct {
	layout int // logical index
	text   string
	media  string
}

// putLayouts writes every layout part and returns each master's layout indexes.
func (b *fixtureBuild) putLayouts() map[int][]int {
	defs, num, fx, put := b.defs, b.num, b.fx, b.put
	masterLayouts := map[int][]int{}
	for i, d := range defs {
		n := num[i]
		put(fmt.Sprintf("ppt/slideLayouts/slideLayout%d.xml", n), d.xml())
		rels := [][3]string{{"rId1", "slideMaster", fmt.Sprintf("../slideMasters/slideMaster%d.xml", d.master)}}
		if d.bg == "photo" {
			rels = append(rels, [3]string{"rId2", "image", "../media/layout-photo.png"})
		}
		put(fmt.Sprintf("ppt/slideLayouts/_rels/slideLayout%d.xml.rels", n), relsXML(rels...))
		masterLayouts[d.master] = append(masterLayouts[d.master], i)
		spec := LayoutSpec{Key: d.key, ID: fmt.Sprintf("slideLayout%d", n), Name: d.name, Master: d.master, Alias: d.alias}
		for _, p := range d.phs {
			spec.Placeholders = append(spec.Placeholders, PHSpec{Name: p.name, Type: p.typ, Idx: p.idx, Rot: p.rot, X: p.x, Y: p.y, W: p.w, H: p.h})
		}
		fx.Layouts = append(fx.Layouts, spec)
	}

	return masterLayouts
}

// putMasters writes the masters and themes with their layout id lists.
func (b *fixtureBuild) putMasters(masterLayouts map[int][]int) ([]int, map[int]int) {
	opts, num, base, put := b.opts, b.num, b.base, b.put
	nextID := 2147483648
	masterIDs := map[int]int{}
	masters := []int{1}
	if opts.SecondMaster {
		masters = append(masters, 2)
	}
	for _, m := range masters {
		masterIDs[m] = nextID
		nextID++
		var list strings.Builder
		list.WriteString(`<p:sldLayoutIdLst>`)
		rels := [][3]string{}
		for k, i := range masterLayouts[m] {
			fmt.Fprintf(&list, `<p:sldLayoutId id="%d" r:id="rId%d"/>`, nextID, k+1)
			nextID++
			rels = append(rels, [3]string{fmt.Sprintf("rId%d", k+1), "slideLayout", fmt.Sprintf("../slideLayouts/slideLayout%d.xml", num[i])})
		}
		list.WriteString(`</p:sldLayoutIdLst>`)
		rels = append(rels, [3]string{fmt.Sprintf("rId%d", len(rels)+1), "theme", fmt.Sprintf("../theme/theme%d.xml", m)})
		master := layoutIDListRE.ReplaceAllString(base.master, list.String())
		theme := base.theme
		if m == 2 {
			master = strings.Replace(master, `name="Accent Stripe"`, `name="Accent Stripe M2"`, 1)
			theme = strings.ReplaceAll(theme, "Midnight Blue", "Second Master")
			theme = strings.Replace(theme, `<a:accent1><a:srgbClr val="2E5090"/>`, `<a:accent1><a:srgbClr val="8E2E50"/>`, 1)
			// A second theme that differs in every slot a test reads: accent,
			// a dark scheme colour, and both fonts (go-slide-creator-m6wue).
			theme = strings.Replace(theme, `<a:dk2><a:srgbClr val="1B2A4A"/>`, `<a:dk2><a:srgbClr val="4A1B2A"/>`, 1)
			theme = strings.Replace(theme, `<a:majorFont><a:latin typeface="Calibri"`, `<a:majorFont><a:latin typeface="Georgia"`, 1)
			theme = strings.Replace(theme, `<a:minorFont><a:latin typeface="Calibri"`, `<a:minorFont><a:latin typeface="Verdana"`, 1)
		}
		put(fmt.Sprintf("ppt/slideMasters/slideMaster%d.xml", m), master)
		put(fmt.Sprintf("ppt/slideMasters/_rels/slideMaster%d.xml.rels", m), relsXML(rels...))
		put(fmt.Sprintf("ppt/theme/theme%d.xml", m), theme)
	}

	return masters, masterIDs
}

// putSamples writes the sample slides and their media.
func (b *fixtureBuild) putSamples() []slideSample {
	opts, defs, num, files, fx, put := b.opts, b.defs, b.num, b.files, b.fx, b.put
	var samples []slideSample
	if opts.SampleSlides {
		pick := func(key string) int {
			for i, d := range defs {
				if d.key == key && d.master == 1 {
					return i
				}
			}
			panic(key)
		}
		samples = []slideSample{
			{pick("title-slide"), "SAMPLE-TITLE-7731", "ppt/media/image1.png"},
			{pick("one-content"), "SAMPLE-BODY-7732", "ppt/media/image2.png"},
			{pick("two-content"), "SAMPLE-TWO-7733", "ppt/media/image3.png"},
			{pick("closing"), "SAMPLE-END-7734", ""},
		}
		colours := []color.RGBA{{200, 30, 30, 255}, {30, 200, 30, 255}, {30, 30, 200, 255}}
		for i, s := range samples {
			if s.media != "" {
				data := tinyPNG(colours[i])
				files[s.media] = data
				fx.SampleMediaHashes = append(fx.SampleMediaHashes, sha(data))
			}
			fx.SampleSlideTexts = append(fx.SampleSlideTexts, s.text)
		}
		if opts.OrphanMedia {
			data := tinyPNG(color.RGBA{R: 250, G: 250, B: 10, A: 255})
			files["ppt/media/orphan-art.png"] = data
			fx.SampleMediaHashes = append(fx.SampleMediaHashes, sha(data))
		}
	}
	for i, s := range samples {
		n := i + 1
		var shapes strings.Builder
		shapes.WriteString(`<p:sp><p:nvSpPr><p:cNvPr id="2" name="title"/><p:cNvSpPr><a:spLocks noGrp="1"/></p:cNvSpPr><p:nvPr><p:ph type="title"/></p:nvPr></p:nvSpPr><p:spPr/><p:txBody><a:bodyPr/><a:lstStyle/><a:p><a:r><a:rPr lang="en-US"/><a:t>` + s.text + `</a:t></a:r></a:p></p:txBody></p:sp>`)
		rels := [][3]string{{"rId1", "slideLayout", fmt.Sprintf("../slideLayouts/slideLayout%d.xml", num[s.layout])}}
		if s.media != "" {
			rels = append(rels, [3]string{"rId2", "image", "../media/" + filepath.Base(s.media)})
			shapes.WriteString(`<p:pic><p:nvPicPr><p:cNvPr id="3" name="Sample Picture"/><p:cNvPicPr/><p:nvPr/></p:nvPicPr><p:blipFill><a:blip r:embed="rId2"/><a:stretch><a:fillRect/></a:stretch></p:blipFill><p:spPr><a:xfrm><a:off x="1000000" y="3000000"/><a:ext cx="1000000" cy="1000000"/></a:xfrm><a:prstGeom prst="rect"><a:avLst/></a:prstGeom></p:spPr></p:pic>`)
		}
		put(fmt.Sprintf("ppt/slides/slide%d.xml", n), xmlHdr+`<p:sld `+nsDecl+`><p:cSld><p:spTree>`+grpHdr+shapes.String()+`</p:spTree></p:cSld><p:clrMapOvr><a:masterClrMapping/></p:clrMapOvr></p:sld>`)
		put(fmt.Sprintf("ppt/slides/_rels/slide%d.xml.rels", n), relsXML(rels...))
	}

	return samples
}

// putPresentation writes presentation.xml, its rels and the package parts.
func (b *fixtureBuild) putPresentation(masters []int, masterIDs map[int]int, samples []slideSample) {
	opts, base, put := b.opts, b.base, b.put
	var presRels [][3]string
	var pres strings.Builder
	pres.WriteString(xmlHdr + `<p:presentation ` + nsDecl + ` xmlns:p14="http://schemas.microsoft.com/office/powerpoint/2010/main" autoCompressPictures="0"><p:sldMasterIdLst>`)
	rid := 1
	for _, m := range masters {
		fmt.Fprintf(&pres, `<p:sldMasterId id="%d" r:id="rId%d"/>`, masterIDs[m], rid)
		presRels = append(presRels, [3]string{fmt.Sprintf("rId%d", rid), "slideMaster", fmt.Sprintf("slideMasters/slideMaster%d.xml", m)})
		rid++
	}
	pres.WriteString(`</p:sldMasterIdLst>`)
	var slideRIDs []string
	if len(samples) > 0 {
		pres.WriteString(`<p:sldIdLst>`)
		for i := range samples {
			fmt.Fprintf(&pres, `<p:sldId id="%d" r:id="rId%d"/>`, 256+i, rid)
			slideRIDs = append(slideRIDs, fmt.Sprintf("rId%d", rid))
			presRels = append(presRels, [3]string{fmt.Sprintf("rId%d", rid), "slide", fmt.Sprintf("slides/slide%d.xml", i+1)})
			rid++
		}
		pres.WriteString(`</p:sldIdLst>`)
	}
	pres.WriteString(`<p:sldSz cx="12192000" cy="6858000"/><p:notesSz cx="6858000" cy="9144000"/>`)
	if opts.CustomShow && len(samples) >= 3 {
		fmt.Fprintf(&pres, `<p:custShowLst><p:custShow name="Walkthrough" id="0"><p:sldLst><p:sld r:id="%s"/><p:sld r:id="%s"/></p:sldLst></p:custShow></p:custShowLst>`, slideRIDs[1], slideRIDs[2])
	}
	pres.WriteString(base.defaultTextStyle)
	if opts.Sections && len(samples) >= 3 {
		sid := func(i int) int { return 256 + i }
		fmt.Fprintf(&pres, `<p:extLst><p:ext uri="{521415D9-36F7-43E2-AB2F-B90AF26B5E84}"><p14:sectionLst><p14:section name="Intro" id="{11111111-2222-3333-4444-555555555501}"><p14:sldIdLst><p14:sldId id="%d"/><p14:sldId id="%d"/></p14:sldIdLst></p14:section><p14:section name="Body" id="{11111111-2222-3333-4444-555555555502}"><p14:sldIdLst><p14:sldId id="%d"/><p14:sldId id="%d"/></p14:sldIdLst></p14:section></p14:sectionLst></p:ext></p:extLst>`, sid(0), sid(1), sid(2), sid(3))
	}
	pres.WriteString(`</p:presentation>`)
	put("ppt/presentation.xml", pres.String())
	for _, extra := range [][3]string{{"presProps", "presProps", "presProps.xml"}, {"viewProps", "viewProps", "viewProps.xml"}, {"tableStyles", "tableStyles", "tableStyles.xml"}} {
		presRels = append(presRels, [3]string{fmt.Sprintf("rId%d", rid), extra[1], extra[2]})
		rid++
	}
	// The package-level theme relationship targets the first master's theme.
	presRels = append(presRels, [3]string{fmt.Sprintf("rId%d", rid), "theme", "theme/theme1.xml"})
	put("ppt/_rels/presentation.xml.rels", relsXML(presRels...))
	put("ppt/presProps.xml", base.presProps)
	put("ppt/viewProps.xml", base.viewProps)
	put("ppt/tableStyles.xml", base.tableStyles)
	put("_rels/.rels", base.rootRels)
	put("docProps/core.xml", base.core)
	put("docProps/app.xml", strings.ReplaceAll(base.app, "Midnight Blue", "Big Designer Fixture"))
}

// contentTypesXML derives [Content_Types].xml from the package's parts.
func contentTypesXML(files map[string][]byte) string {
	var ct strings.Builder
	ct.WriteString(xmlHdr + `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Default Extension="json" ContentType="application/json"/><Default Extension="png" ContentType="image/png"/>`)
	var names []string
	for n := range files {
		names = append(names, n)
	}
	sort.Strings(names)
	ovr := func(part, typ string) {
		fmt.Fprintf(&ct, `<Override PartName="/%s" ContentType="application/vnd.openxmlformats-officedocument.%s"/>`, part, typ)
	}
	for _, n := range names {
		switch {
		case n == "ppt/presentation.xml":
			ovr(n, "presentationml.presentation.main+xml")
		case strings.HasPrefix(n, "ppt/slideMasters/slideMaster"):
			if !strings.Contains(n, "_rels") {
				ovr(n, "presentationml.slideMaster+xml")
			}
		case strings.HasPrefix(n, "ppt/slideLayouts/slideLayout"):
			if !strings.Contains(n, "_rels") {
				ovr(n, "presentationml.slideLayout+xml")
			}
		case strings.HasPrefix(n, "ppt/slides/slide"):
			if !strings.Contains(n, "_rels") {
				ovr(n, "presentationml.slide+xml")
			}
		case n == "ppt/presProps.xml":
			ovr(n, "presentationml.presProps+xml")
		case n == "ppt/viewProps.xml":
			ovr(n, "presentationml.viewProps+xml")
		case n == "ppt/tableStyles.xml":
			ovr(n, "presentationml.tableStyles+xml")
		case strings.HasPrefix(n, "ppt/theme/theme"):
			ovr(n, "theme+xml")
		case n == "docProps/core.xml":
			fmt.Fprintf(&ct, `<Override PartName="/%s" ContentType="application/vnd.openxmlformats-package.core-properties+xml"/>`, n)
		case n == "docProps/app.xml":
			ovr(n, "extended-properties+xml")
		}
	}
	ct.WriteString(`</Types>`)
	return ct.String()
}

// zipPackage writes the parts: [Content_Types].xml first, the rest sorted or
// in a fixed shuffled order.
func zipPackage(files map[string][]byte, opts Options) ([]byte, error) {
	var names []string
	for n := range files {
		if n != "[Content_Types].xml" {
			names = append(names, n)
		}
	}
	sort.Strings(names)
	if opts.ShuffleZip {
		rand.New(rand.NewSource(42)).Shuffle(len(names), func(i, j int) { names[i], names[j] = names[j], names[i] }) //nolint:gosec // deterministic fixture shuffle, not security
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, n := range append([]string{"[Content_Types].xml"}, names...) {
		w, err := zw.CreateHeader(&zip.FileHeader{Name: n, Method: zip.Deflate, Modified: time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)})
		if err != nil {
			return nil, err
		}
		if _, err := w.Write(files[n]); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

type baseParts struct {
	master, theme, defaultTextStyle, presProps, viewProps, tableStyles string
	rootRels, core, app                                                string
	metadata                                                           []byte
}

var defaultTextStyleRE = regexp.MustCompile(`(?s)<p:defaultTextStyle>.*</p:defaultTextStyle>`)

// readBase takes the theme, master and package boilerplate from the shipped
// midnight-blue template, so the fixture inherits a valid, small base.
func readBase() (*baseParts, error) {
	zr, err := zip.OpenReader(filepath.Join(testutil.TemplatesDir(), "midnight-blue.pptx"))
	if err != nil {
		return nil, err
	}
	defer func() { _ = zr.Close() }()
	read := func(name string) ([]byte, error) {
		for _, f := range zr.File {
			if f.Name != name {
				continue
			}
			rc, err := f.Open()
			if err != nil {
				return nil, err
			}
			defer func() { _ = rc.Close() }()
			var b bytes.Buffer
			_, err = b.ReadFrom(rc)
			return b.Bytes(), err
		}
		return nil, fmt.Errorf("midnight-blue.pptx has no %s", name)
	}
	out := &baseParts{}
	for name, dst := range map[string]*string{
		"ppt/slideMasters/slideMaster1.xml": &out.master, "ppt/theme/theme1.xml": &out.theme,
		"ppt/presProps.xml": &out.presProps, "ppt/viewProps.xml": &out.viewProps, "ppt/tableStyles.xml": &out.tableStyles,
		"_rels/.rels": &out.rootRels, "docProps/core.xml": &out.core, "docProps/app.xml": &out.app,
	} {
		data, err := read(name)
		if err != nil {
			return nil, err
		}
		*dst = string(data)
	}
	pres, err := read("ppt/presentation.xml")
	if err != nil {
		return nil, err
	}
	out.defaultTextStyle = defaultTextStyleRE.FindString(string(pres))
	out.metadata, err = read("ppt/go-slide-creator-metadata.json")
	return out, err
}

// buildMetadata extends the base template's metadata with layout_hints.
func buildMetadata(baseJSON []byte, opts Options, defs []layoutDef, specs []LayoutSpec) ([]byte, error) {
	var meta map[string]any
	if err := json.Unmarshal(baseJSON, &meta); err != nil {
		return nil, err
	}
	meta["name"] = "Big Designer Fixture"
	meta["description"] = "Deterministic large-template test fixture (internal/testutil/bigtemplate)."
	if opts.Hints {
		hints := map[string]any{}
		for i, d := range defs {
			if d.master != 1 || (d.alias == "" && d.hint == nil) {
				continue
			}
			h := map[string]any{}
			for k, v := range d.hint {
				h[k] = v
			}
			if d.alias != "" {
				h["aliases"] = []string{d.alias}
			}
			hints[specs[i].ID] = h
		}
		// A deprecated layout and a never-selected one, keyed by display name.
		for _, s := range specs {
			switch s.Key {
			case "variant-01":
				hints[s.Name] = map[string]any{"deprecated": true}
			case "variant-02":
				hints[s.Name] = map[string]any{"selection": "never"}
			}
		}
		for _, s := range specs {
			if extra := opts.ExtraHints[s.Key]; extra != nil && s.Master == 1 {
				h, _ := hints[s.ID].(map[string]any)
				if h == nil {
					h = map[string]any{}
				}
				for k, v := range extra {
					h[k] = v
				}
				hints[s.ID] = h
			}
		}
		meta["layout_hints"] = hints
	}
	return json.MarshalIndent(meta, "", "  ")
}

// KnownDefect marks one assertion as an expected failure tied to an open bead:
// when ok is false the (sub)test is skipped with the bead id so the gap stays
// visible; when ok is true the assertion has started passing, so the bead's fix
// has landed and the call should be replaced by a plain assertion.
func KnownDefect(t testing.TB, bead string, ok bool, format string, args ...any) {
	t.Helper()
	if ok {
		return
	}
	t.Skipf("go-slide-creator-%s: %s", bead, fmt.Sprintf(format, args...))
}
