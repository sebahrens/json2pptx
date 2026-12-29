package template

import (
	"bytes"
	"encoding/xml"
	"regexp"
	"slices"
	"strconv"

	"github.com/sebahrens/json2pptx/internal/types"
	"github.com/sebahrens/json2pptx/internal/utils"
)

// Corner radius bounds (EMU) of a rounded template's generated boxes: 3pt to
// 9pt, 0.08in when the template names no sized rounded shape.
const (
	minCornerRadiusEMU     = int64(38100)
	maxCornerRadiusEMU     = int64(114300)
	defaultCornerRadiusEMU = int64(73152)
	// cornerEvidenceMinEMU (0.3in) is the shortest side of a rect that counts
	// as a box: rules and accent bars say nothing about corners.
	cornerEvidenceMinEMU = int64(274320)
	// defaultRoundRectAdj is the preset's own adj when avLst names none.
	defaultRoundRectAdj = int64(16667)
	pillAdj             = int64(40000)
)

// cornerEvidence tallies the box shapes of a template's masters and layouts.
type cornerEvidence struct {
	rounded, sharp int
	radii          []int64
	slideArea      int64
}

// cornerStyleOf reads the template's box corner style from its own geometry
// (go-slide-creator-rvb5m). A theme whose default shape (objectDefaults/spDef)
// is rounded is rounded; otherwise the visible boxes, picture frames and
// shaped placeholders of the masters and layouts vote, and the template is
// rounded when rounded rectangles are at least as many as square ones.
func cornerStyleOf(themeData []byte, parts [][]byte, slideArea int64) types.CornerStyle {
	ev := &cornerEvidence{slideArea: slideArea}
	for _, p := range parts {
		ev.scan(utils.DecodeXMLPart(p))
	}
	rounded := ev.rounded > 0 && ev.rounded >= ev.sharp
	if !rounded && !roundedDefaultShape(themeData) {
		return types.CornerStyle{}
	}
	radius := defaultCornerRadiusEMU
	if len(ev.radii) > 0 {
		slices.Sort(ev.radii)
		radius = min(max(ev.radii[len(ev.radii)/2], minCornerRadiusEMU), maxCornerRadiusEMU)
	}
	return types.CornerStyle{Rounded: true, RadiusEMU: radius}
}

// roundedDefaultShape reports whether the theme's objectDefaults/spDef draws
// new shapes as rounded rectangles.
func roundedDefaultShape(themeData []byte) bool {
	def := defaultShapeRe.Find(utils.DecodeXMLPart(themeData))
	return def != nil && bytes.Contains(def, []byte(`prst="roundRect"`))
}

var defaultShapeRe = regexp.MustCompile(`(?s)<a:spDef>.*?</a:spDef>`)

var slideSizeRe = regexp.MustCompile(`<p:sldSz[^>]*\bcx="(\d+)"[^>]*\bcy="(\d+)"`)

// packageCornerStyle reads the parts cornerStyleOf needs: the theme, the slide
// size and every master and layout in names.
func packageCornerStyle(themePath string, names []string, read func(string) ([]byte, error)) types.CornerStyle {
	var parts [][]byte
	for _, name := range names {
		if !cornerPartRe.MatchString(name) {
			continue
		}
		if data, err := read(name); err == nil {
			parts = append(parts, data)
		}
	}
	var area int64
	if data, err := read("ppt/presentation.xml"); err == nil {
		if m := slideSizeRe.FindSubmatch(data); m != nil {
			cx, _ := strconv.ParseInt(string(m[1]), 10, 64)
			cy, _ := strconv.ParseInt(string(m[2]), 10, 64)
			area = cx * cy
		}
	}
	themeData, _ := read(themePath)
	return cornerStyleOf(themeData, parts, area)
}

var cornerPartRe = regexp.MustCompile(`^ppt/(slideMasters/slideMaster|slideLayouts/slideLayout)\d+\.xml$`)

// cornerShape is what one p:sp / p:pic says about corners.
type cornerShape struct {
	picture, placeholder, painted bool
	prst                          string
	adj, cx, cy                   int64
}

func (ev *cornerEvidence) scan(data []byte) {
	dec := xml.NewDecoder(bytes.NewReader(data))
	var shape *cornerShape
	var stack []string
	for {
		tok, err := dec.Token()
		if err != nil {
			return
		}
		switch el := tok.(type) {
		case xml.StartElement:
			name := el.Name.Local
			switch {
			case name == "sp" || name == "pic":
				shape = &cornerShape{picture: name == "pic", adj: -1}
			case shape != nil:
				shape.read(el, stack)
			}
			stack = append(stack, name)
		case xml.EndElement:
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
			if shape != nil && (el.Name.Local == "sp" || el.Name.Local == "pic") {
				ev.add(shape)
				shape = nil
			}
		}
	}
}

func (s *cornerShape) read(el xml.StartElement, stack []string) {
	attr := func(name string) string {
		for _, a := range el.Attr {
			if a.Name.Local == name {
				return a.Value
			}
		}
		return ""
	}
	num := func(v string) int64 { n, _ := strconv.ParseInt(v, 10, 64); return n }
	switch el.Name.Local {
	case "ph":
		s.placeholder = true
	case "prstGeom":
		s.prst = attr("prst")
	case "gd":
		if name := attr("name"); (name == "adj" || name == "adj1") && len(attr("fmla")) > 4 {
			s.adj = num(attr("fmla")[4:])
		}
	case "ext":
		if slices.Contains(stack, "xfrm") {
			s.cx, s.cy = num(attr("cx")), num(attr("cy"))
		}
	case "solidFill", "gradFill", "blipFill", "pattFill":
		// The shape's own fill or outline, not its text's colour.
		if slices.Contains(stack, "spPr") {
			s.painted = true
		}
	case "fillRef":
		if num(attr("idx")) > 0 {
			s.painted = true
		}
	}
}

func (ev *cornerEvidence) add(s *cornerShape) {
	short := min(s.cx, s.cy)
	switch s.prst {
	case "roundRect", "round1Rect", "round2SameRect", "round2DiagRect", "snipRoundRect":
		adj := s.adj
		if adj < 0 {
			adj = defaultRoundRectAdj
		}
		// A pill (ends near a half circle) is a shape of its own, not the
		// radius the template draws its boxes with.
		if adj == 0 || adj >= pillAdj || !(s.painted || s.picture || s.placeholder) {
			return
		}
		ev.rounded++
		if short > 0 {
			ev.radii = append(ev.radii, adj*short/100000)
		}
	case "rect":
		// A square picture or an unpainted text box is the default, not a
		// choice; a full-page panel or a rule is not a box.
		if s.picture || !s.painted || short > 0 && short < cornerEvidenceMinEMU {
			return
		}
		if ev.slideArea > 0 && s.cx*s.cy > ev.slideArea*8/10 {
			return
		}
		ev.sharp++
	}
}
