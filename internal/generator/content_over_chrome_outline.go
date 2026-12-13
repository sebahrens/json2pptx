package generator

import (
	"encoding/xml"
	"math"
	"strconv"
	"strings"
)

// footerPoint is a vertex of an artwork outline in slide coordinates (EMU).
type footerPoint struct{ x, y float64 }

// footerArtGeometry is the geometry an artwork shape declares: a preset name
// or a custom path. Only what outlineFor can turn into a polygon is read.
type footerArtGeometry struct {
	Preset struct {
		Name string `xml:"prst,attr"`
		Adj  []struct {
			Name    string `xml:"name,attr"`
			Formula string `xml:"fmla,attr"`
		} `xml:"avLst>gd"`
	} `xml:"prstGeom"`
	Custom *struct {
		Paths []footerCustomPath `xml:"pathLst>path"`
	} `xml:"custGeom"`
}

type footerCustomPath struct {
	W     int64  `xml:"w,attr"`
	H     int64  `xml:"h,attr"`
	Fill  string `xml:"fill,attr"`
	Steps []struct {
		XMLName xml.Name
		Points  []struct {
			X int64 `xml:"x,attr"`
			Y int64 `xml:"y,attr"`
		} `xml:"pt"`
	} `xml:",any"`
}

// unitOutline returns the shape's ink as a polygon in unit coordinates (0..1
// of its box), or nil when the geometry is a full rectangle or unknown: then
// the bounding box stands for the ink (go-slide-creator-mjyw4).
func (g footerArtGeometry) unitOutline() []footerPoint {
	if g.Custom != nil {
		return customUnitOutline(g.Custom.Paths)
	}
	switch g.Preset.Name {
	case "rtTriangle":
		return []footerPoint{{0, 1}, {0, 0}, {1, 1}}
	case "triangle":
		apex := 0.5
		for _, adj := range g.Preset.Adj {
			if adj.Name == "adj" {
				if v, ok := adjValue(adj.Formula); ok {
					apex = v / 100000
				}
			}
		}
		return []footerPoint{{0, 1}, {apex, 0}, {1, 1}}
	case "diagStripe":
		a := 0.5
		for _, adj := range g.Preset.Adj {
			if adj.Name == "adj" {
				if v, ok := adjValue(adj.Formula); ok {
					a = v / 100000
				}
			}
		}
		return []footerPoint{{0, a}, {a, 0}, {1, 0}, {0, 1}}
	}
	return nil
}

// adjValue reads a "val N" guide formula.
func adjValue(formula string) (float64, bool) {
	rest, found := strings.CutPrefix(strings.TrimSpace(formula), "val ")
	if !found {
		return 0, false
	}
	n, err := strconv.ParseInt(strings.TrimSpace(rest), 10, 64)
	return float64(n), err == nil && n >= 0 && n <= 100000
}

// customUnitOutline turns one path of straight segments into a unit polygon.
// A curve, an arc, several sub-paths or several paths leave the outline
// unknown.
func customUnitOutline(paths []footerCustomPath) []footerPoint {
	if len(paths) != 1 || paths[0].W <= 0 || paths[0].H <= 0 || paths[0].Fill == "none" {
		return nil
	}
	path := paths[0]
	var out []footerPoint
	moves := 0
	for _, step := range path.Steps {
		switch step.XMLName.Local {
		case "moveTo":
			moves++
			fallthrough
		case "lnTo":
			if len(step.Points) != 1 {
				return nil
			}
			out = append(out, footerPoint{float64(step.Points[0].X) / float64(path.W), float64(step.Points[0].Y) / float64(path.H)})
		case "close":
		default:
			return nil
		}
	}
	if moves != 1 || len(out) < 3 {
		return nil
	}
	return out
}

// outlinePolygon places a unit outline in a shape's box on the slide, applying
// the box's flips and rotation.
func outlinePolygon(unit []footerPoint, box transformXML) []footerPoint {
	if len(unit) == 0 {
		return nil
	}
	cx := float64(box.Offset.X) + float64(box.Extent.CX)/2
	cy := float64(box.Offset.Y) + float64(box.Extent.CY)/2
	sin, cos := math.Sincos(float64(box.Rot) / 60000 * math.Pi / 180)
	out := make([]footerPoint, len(unit))
	for i, p := range unit {
		if box.FlipH {
			p.x = 1 - p.x
		}
		if box.FlipV {
			p.y = 1 - p.y
		}
		dx := (p.x - 0.5) * float64(box.Extent.CX)
		dy := (p.y - 0.5) * float64(box.Extent.CY)
		out[i] = footerPoint{cx + dx*cos - dy*sin, cy + dx*sin + dy*cos}
	}
	return out
}

// clipToRect clips polygon to the rectangle (Sutherland-Hodgman) and returns
// the clipped polygon's bounding box, ok false when nothing of the ink lies
// inside the rectangle.
func clipToRect(poly []footerPoint, x0, y0, x1, y1 float64) (minX, minY, maxX, maxY float64, ok bool) {
	edges := []struct {
		inside func(footerPoint) bool
		cut    func(a, b footerPoint) footerPoint
	}{
		{func(p footerPoint) bool { return p.x >= x0 }, func(a, b footerPoint) footerPoint { return cutAtX(a, b, x0) }},
		{func(p footerPoint) bool { return p.x <= x1 }, func(a, b footerPoint) footerPoint { return cutAtX(a, b, x1) }},
		{func(p footerPoint) bool { return p.y >= y0 }, func(a, b footerPoint) footerPoint { return cutAtY(a, b, y0) }},
		{func(p footerPoint) bool { return p.y <= y1 }, func(a, b footerPoint) footerPoint { return cutAtY(a, b, y1) }},
	}
	for _, edge := range edges {
		var next []footerPoint
		for i, cur := range poly {
			prev := poly[(i+len(poly)-1)%len(poly)]
			switch {
			case edge.inside(cur) && !edge.inside(prev):
				next = append(next, edge.cut(prev, cur), cur)
			case edge.inside(cur):
				next = append(next, cur)
			case edge.inside(prev):
				next = append(next, edge.cut(prev, cur))
			}
		}
		if len(next) == 0 {
			return 0, 0, 0, 0, false
		}
		poly = next
	}
	minX, minY, maxX, maxY = poly[0].x, poly[0].y, poly[0].x, poly[0].y
	for _, p := range poly[1:] {
		minX, maxX = math.Min(minX, p.x), math.Max(maxX, p.x)
		minY, maxY = math.Min(minY, p.y), math.Max(maxY, p.y)
	}
	return minX, minY, maxX, maxY, true
}

func cutAtX(a, b footerPoint, x float64) footerPoint {
	if b.x == a.x {
		return footerPoint{x, a.y}
	}
	return footerPoint{x, a.y + (b.y-a.y)*(x-a.x)/(b.x-a.x)}
}

func cutAtY(a, b footerPoint, y float64) footerPoint {
	if b.y == a.y {
		return footerPoint{a.x, y}
	}
	return footerPoint{a.x + (b.x-a.x)*(y-a.y)/(b.y-a.y), y}
}

// polygonContains reports whether p lies inside poly (even-odd rule).
func polygonContains(poly []footerPoint, p footerPoint) bool {
	inside := false
	for i, a := range poly {
		b := poly[(i+len(poly)-1)%len(poly)]
		if (a.y > p.y) != (b.y > p.y) && p.x < (b.x-a.x)*(p.y-a.y)/(b.y-a.y)+a.x {
			inside = !inside
		}
	}
	return inside
}

// polygonCoversBox reports a box lying wholly inside the outline.
func polygonCoversBox(poly []footerPoint, box transformXML) bool {
	x0, y0 := float64(box.Offset.X), float64(box.Offset.Y)
	x1, y1 := x0+float64(box.Extent.CX), y0+float64(box.Extent.CY)
	for _, c := range []footerPoint{{x0, y0}, {x1, y0}, {x0, y1}, {x1, y1}} {
		if !polygonContains(poly, c) {
			return false
		}
	}
	return true
}
