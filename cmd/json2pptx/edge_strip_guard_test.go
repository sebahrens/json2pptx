package main

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"os"
	"sort"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/testutil"
)

// An edge strip is a filled sliver set along only the left or only the top
// edge of a card: the decoration that reads as machine-made
// (go-slide-creator-cpqzp). Cards are marked with a tonal fill, a header band
// of real height, a whole outline, a numeral or an icon instead.
const (
	edgeStripMaxEMU  = int64(6*12700) + 1 // 6pt rules are strips too
	edgeStripSlopEMU = int64(5 * 12700)
)

type stripShape struct {
	name       string
	x, y, w, h int64
	fill       string // fill signature; "" when not filled
	text       bool
}

func parseStripShapes(t *testing.T, slideXML string) []stripShape {
	t.Helper()
	dec := xml.NewDecoder(strings.NewReader(slideXML))
	var out []stripShape
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		se, ok := tok.(xml.StartElement)
		if !ok || se.Name.Local != "sp" {
			continue
		}
		var sp struct {
			NV struct {
				C struct {
					Name string `xml:"name,attr"`
				} `xml:"cNvPr"`
			} `xml:"nvSpPr"`
			Pr struct {
				Xfrm struct {
					Rot int `xml:"rot,attr"`
					Off struct {
						X int64 `xml:"x,attr"`
						Y int64 `xml:"y,attr"`
					} `xml:"off"`
					Ext struct {
						CX int64 `xml:"cx,attr"`
						CY int64 `xml:"cy,attr"`
					} `xml:"ext"`
				} `xml:"xfrm"`
				Geom struct {
					Prst string `xml:"prst,attr"`
				} `xml:"prstGeom"`
				Solid *struct {
					Inner string `xml:",innerxml"`
				} `xml:"solidFill"`
				Grad *struct {
					Inner string `xml:",innerxml"`
				} `xml:"gradFill"`
			} `xml:"spPr"`
			Body *struct {
				Inner string `xml:",innerxml"`
			} `xml:"txBody"`
		}
		if err := dec.DecodeElement(&sp, &se); err != nil {
			t.Fatalf("decode shape: %v", err)
		}
		s := stripShape{
			name: sp.NV.C.Name,
			x:    sp.Pr.Xfrm.Off.X, y: sp.Pr.Xfrm.Off.Y,
			w: sp.Pr.Xfrm.Ext.CX, h: sp.Pr.Xfrm.Ext.CY,
		}
		if sp.Pr.Solid != nil {
			s.fill = sp.Pr.Solid.Inner
		} else if sp.Pr.Grad != nil {
			s.fill = sp.Pr.Grad.Inner
		}
		s.text = sp.Body != nil && strings.Contains(sp.Body.Inner, "<a:t>")
		out = append(out, s)
	}
	return out
}

// hairlineEMU is the weight of a separator: a row or column rule, not a card
// decoration.
const hairlineEMU = int64(1.25 * 12700)

// headingUnderline reports a rule between a heading (open, or its header band)
// and the unpainted body under it: a column's divider, not a card's edge.
func headingUnderline(shapes []stripShape, rule, body stripShape) bool {
	if body.fill != "" {
		return false
	}
	for _, o := range shapes {
		gap := rule.y - (o.y + o.h)
		if o.text && gap >= -edgeStripSlopEMU && gap <= edgeStripSlopEMU &&
			o.x < rule.x+rule.w && rule.x < o.x+o.w {
			return true
		}
	}
	return false
}

// edgeStrips lists the strips of a slide that lie along only the left or only
// the top edge of a filled or text-bearing shape.
func edgeStrips(shapes []stripShape) []string {
	isStrip := func(s stripShape) bool {
		return s.fill != "" && !s.text && min(s.w, s.h) < edgeStripMaxEMU &&
			min(s.w, s.h) > hairlineEMU &&
			max(s.w, s.h) >= 3*min(s.w, s.h)
	}
	near := func(a, b int64) bool { return a-b <= edgeStripSlopEMU && b-a <= edgeStripSlopEMU }
	// along reports strip s flush with the given edge of card c.
	along := func(s, c stripShape, edge string) bool {
		switch edge {
		case "left", "right":
			if s.w >= s.h || s.w >= c.w || s.h*2 < c.h || s.h*4 > c.h*5 {
				return false
			}
			if s.y < c.y-edgeStripSlopEMU || s.y+s.h > c.y+c.h+edgeStripSlopEMU {
				return false
			}
			if edge == "left" {
				return near(s.x, c.x) || near(s.x+s.w, c.x)
			}
			return near(s.x+s.w, c.x+c.w) || near(s.x, c.x+c.w)
		default:
			if s.h >= s.w || s.h >= c.h || s.w*2 < c.w || s.w*4 > c.w*5 {
				return false
			}
			if s.x < c.x-edgeStripSlopEMU || s.x+s.w > c.x+c.w+edgeStripSlopEMU {
				return false
			}
			if edge == "top" {
				return near(s.y, c.y) || near(s.y+s.h, c.y)
			}
			return near(s.y+s.h, c.y+c.h) || near(s.y, c.y+c.h)
		}
	}
	paired := func(c stripShape, edge string) bool {
		for _, o := range shapes {
			if isStrip(o) && along(o, c, edge) {
				return true
			}
		}
		return false
	}
	var out []string
	for _, s := range shapes {
		if !isStrip(s) {
			continue
		}
		for _, c := range shapes {
			if isStrip(c) || min(c.w, c.h) < edgeStripMaxEMU || (c.fill == "" && !c.text) {
				continue
			}
			for edge, opposite := range map[string]string{"left": "right", "top": "bottom"} {
				if along(s, c, edge) && !paired(c, opposite) && !(edge == "top" && headingUnderline(shapes, s, c)) {
					out = append(out, fmt.Sprintf("%s strip %q (%.1fx%.1fpt) on %q (%.0fx%.0fpt)", edge, s.name,
						float64(s.w)/12700, float64(s.h)/12700, c.name, float64(c.w)/12700, float64(c.h)/12700))
				}
			}
		}
	}
	return out
}

var stripTemplates = []string{"midnight-blue", "warm-coral", "studio-rail", "harbor-artwork", "atlas-multimaster"}

// stripPayload is one pattern input of the guard: the exemplar, or the
// exemplar with one of the decoration options switched on.
type stripPayload struct {
	variant string
	input   PatternInput
}

func stripPayloads(t *testing.T, p patterns.Pattern) []stripPayload {
	t.Helper()
	raw, err := json.Marshal(p.(patterns.Exemplar).ExemplarValues())
	if err != nil {
		t.Fatal(err)
	}
	base := PatternInput{Name: p.Name(), Values: raw}
	out := []stripPayload{{"exemplar", base}}

	bars := base
	bars.CellOverrides = map[string]json.RawMessage{}
	for i := range 6 {
		bars.CellOverrides[fmt.Sprint(i)] = json.RawMessage(`{"accent_bar":true}`)
	}
	out = append(out, stripPayload{"accent_bar", bars})

	schemaRaw, err := json.Marshal(p.Schema())
	if err != nil {
		t.Fatal(err)
	}
	var schema struct {
		Properties map[string]struct {
			Properties map[string]struct {
				Type any   `json:"type"`
				Enum []any `json:"enum"`
			} `json:"properties"`
		} `json:"properties"`
	}
	if err := json.Unmarshal(schemaRaw, &schema); err != nil {
		t.Fatal(err)
	}
	overrides := schema.Properties["overrides"].Properties
	keys := make([]string, 0, len(overrides))
	for key := range overrides {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		options := overrides[key].Enum
		if overrides[key].Type == "boolean" {
			options = []any{true, false}
		}
		for _, v := range options {
			in := base
			in.Overrides, _ = json.Marshal(map[string]any{key: v})
			out = append(out, stripPayload{fmt.Sprintf("%s=%v", key, v), in})
		}
	}
	return out
}

func stripGenerate(t *testing.T, tpl string, slide SlideInput) ([]stripShape, error) {
	t.Helper()
	input := PresentationInput{Template: tpl, OutputFilename: "deck.pptx", Slides: []SlideInput{slide}}
	applyDefaults(&input)
	result, cleanup, err := RunPresentation(context.Background(), &input, RenderOptions{
		OutputDir: t.TempDir(), TemplatesDir: testutil.TemplatesDir(), StrictFit: "off", OutputValidation: "off",
	})
	if cleanup != nil {
		defer cleanup()
	}
	if err != nil {
		return nil, err
	}
	return parseStripShapes(t, string(testutil.SlideXML(t, result.OutputPath, 1))), nil
}

// TestNoEdgeStripsOnCards generates every pattern exemplar, its decoration
// variants and the takeaway band on every shipped template and fails on a thin
// coloured strip along only the left or top edge of a card.
func TestNoEdgeStripsOnCards(t *testing.T) {
	t.Parallel()
	var pats []patterns.Pattern
	for _, p := range patterns.Default().List() {
		if _, ok := p.(patterns.Exemplar); ok {
			pats = append(pats, p)
		}
	}
	sort.Slice(pats, func(i, j int) bool { return pats[i].Name() < pats[j].Name() })
	title := "Edge strips"
	for _, tpl := range stripTemplates {
		if _, err := os.Stat(testutil.TemplatesDir() + "/" + tpl + ".pptx"); err != nil {
			t.Fatal(err)
		}
		for _, p := range pats {
			t.Run(tpl+"/"+p.Name(), func(t *testing.T) {
				t.Parallel()
				for _, payload := range stripPayloads(t, p) {
					in := payload.input
					in.Values = bindTestExemplarImage(t, p.Name(), in.Values)
					shapes, err := stripGenerate(t, tpl, SlideInput{
						LayoutID: "content",
						Content:  []ContentInput{{PlaceholderID: "title", Type: "text", TextValue: &title}},
						Pattern:  &in,
					})
					if err != nil {
						if payload.variant == "exemplar" {
							t.Errorf("%s: generate: %v", payload.variant, err)
						}
						continue
					}
					for _, s := range edgeStrips(shapes) {
						t.Errorf("%s: %s", payload.variant, s)
					}
				}
			})
		}
	}
}

// TestNoEdgeStripsOnTakeaways generates the slide takeaway under the content
// and beside an exhibit on every shipped template.
func TestNoEdgeStripsOnTakeaways(t *testing.T) {
	t.Parallel()
	title := "Edge strips"
	bullets := []string{"Revenue grew in every region", "Margins held"}
	for _, tpl := range stripTemplates {
		for _, placement := range []string{"band", "beside"} {
			t.Run(tpl+"/"+placement, func(t *testing.T) {
				t.Parallel()
				shapes, err := stripGenerate(t, tpl, SlideInput{
					LayoutID:          "content",
					Takeaway:          "Fund the two regions that carry growth",
					TakeawayPlacement: placement,
					Content: []ContentInput{
						{PlaceholderID: "title", Type: "text", TextValue: &title},
						{PlaceholderID: "body", Type: "bullets", BulletsValue: &bullets},
					},
				})
				if err != nil {
					t.Fatal(err)
				}
				for _, s := range edgeStrips(shapes) {
					t.Error(s)
				}
				for _, s := range shapes {
					if s.name == "Takeaway Bar" {
						t.Error("takeaway still draws an accent bar")
					}
				}
			})
		}
	}
}
