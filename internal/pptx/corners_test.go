package pptx

import (
	"strings"
	"testing"
)

func cornerFragment(t *testing.T, geom PresetGeometry, r RectEmu, fill Fill) []byte {
	t.Helper()
	xml, err := GenerateShape(ShapeOptions{ID: 2, Geometry: geom, Bounds: r, Fill: fill})
	if err != nil {
		t.Fatal(err)
	}
	return xml
}

func TestApplyCornerStyle(t *testing.T) {
	const in = int64(914400)
	fill := SchemeFill("accent1")
	for name, tc := range map[string]struct {
		rounded bool
		geoms   []PresetGeometry
		rects   []RectEmu
		fills   []Fill
		want    []string
	}{
		"sharp squares a rounded box": {
			geoms: []PresetGeometry{GeomRoundRect, GeomChevron}, rects: []RectEmu{{CX: in, CY: in}, {X: 2 * in, CX: in, CY: in}},
			want: []string{`prst="rect"`, `prst="chevron"`},
		},
		"rounded rounds a card and leaves a rule and a text box": {
			rounded: true,
			geoms:   []PresetGeometry{GeomRect, GeomRect, GeomRect},
			rects:   []RectEmu{{CX: in, CY: in}, {Y: 2 * in, CX: in, CY: in / 20}, {Y: 3 * in, CX: in, CY: in}},
			fills:   []Fill{fill, fill, NoFill()},
			want:    []string{`prst="roundRect"`, `prst="rect"`, `prst="rect"`},
		},
		"header over body shares one outline": {
			rounded: true,
			geoms:   []PresetGeometry{GeomRect, GeomRect},
			rects:   []RectEmu{{CX: 2 * in, CY: in / 2}, {Y: in / 2, CX: 2 * in, CY: in}},
			want:    []string{`name="adj2" fmla="val 0"`, `name="adj1" fmla="val 0"`},
		},
		"header inside its card rounds the shared top": {
			rounded: true,
			geoms:   []PresetGeometry{GeomRect, GeomRect},
			rects:   []RectEmu{{CX: 2 * in, CY: 2 * in}, {CX: 2 * in, CY: in / 2}},
			want:    []string{`prst="roundRect"`, `name="adj2" fmla="val 0"`},
		},
		"a box inset in a panel is its own box": {
			rounded: true,
			geoms:   []PresetGeometry{GeomRect, GeomRect},
			rects:   []RectEmu{{CX: 4 * in, CY: 4 * in}, {X: in, Y: in, CX: in, CY: in}},
			want:    []string{`prst="roundRect"`, `prst="roundRect"`},
		},
	} {
		t.Run(name, func(t *testing.T) {
			var parts [][]byte
			for i, g := range tc.geoms {
				f := fill
				if tc.fills != nil {
					f = tc.fills[i]
				}
				parts = append(parts, cornerFragment(t, g, tc.rects[i], f))
			}
			ApplyCornerStyle(parts, tc.rounded, 73152)
			for i, want := range tc.want {
				if !strings.Contains(string(parts[i]), want) {
					t.Errorf("shape %d: want %s in\n%s", i, want, parts[i])
				}
			}
		})
	}
}
