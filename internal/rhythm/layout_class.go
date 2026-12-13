package rhythm

import (
	"sort"

	"github.com/sebahrens/json2pptx/internal/types"
)

// layoutClassTolerance is how far (EMU, about 0.15 in) two layouts' matching
// placeholder boxes may differ on any edge and still be the same design.
const layoutClassTolerance = 137160

// LayoutClasses groups a template's layouts into designs: two layouts whose
// content placeholders have the same count, types and boxes (within
// layoutClassTolerance) are one design, whatever their ids, names or
// background colour. The result maps every layout ID to the ID of the first
// layout of its design, so the same output always gets the same key
// (go-slide-creator-u2xzy).
func LayoutClasses(layouts []types.LayoutMetadata) map[string]string {
	out := make(map[string]string, len(layouts))
	type rep struct {
		id    string
		boxes []layoutBox
	}
	var reps []rep
	for i := range layouts {
		boxes := layoutBoxes(&layouts[i])
		class := ""
		for _, r := range reps {
			if sameLayoutBoxes(r.boxes, boxes) {
				class = r.id
				break
			}
		}
		if class == "" {
			class = layouts[i].ID
			reps = append(reps, rep{id: class, boxes: boxes})
		}
		out[layouts[i].ID] = class
	}
	return out
}

type layoutBox struct {
	kind types.PlaceholderType
	b    types.BoundingBox
}

// layoutBoxes lists a layout's content placeholders in reading order; the
// date, footer and slide-number utility placeholders do not make a design.
func layoutBoxes(l *types.LayoutMetadata) []layoutBox {
	var out []layoutBox
	for _, p := range l.Placeholders {
		if p.Type == types.PlaceholderOther {
			continue
		}
		out = append(out, layoutBox{kind: p.Type, b: p.Bounds})
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.b.Y/layoutClassTolerance != b.b.Y/layoutClassTolerance {
			return a.b.Y < b.b.Y
		}
		if a.b.X != b.b.X {
			return a.b.X < b.b.X
		}
		return a.kind < b.kind
	})
	return out
}

func sameLayoutBoxes(a, b []layoutBox) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].kind != b[i].kind || !boxesClose(a[i].b, b[i].b) {
			return false
		}
	}
	return true
}

func boxesClose(a, b types.BoundingBox) bool {
	near := func(x, y int64) bool {
		d := x - y
		return d >= -layoutClassTolerance && d <= layoutClassTolerance
	}
	return near(a.X, b.X) && near(a.Y, b.Y) && near(a.Width, b.Width) && near(a.Height, b.Height)
}
