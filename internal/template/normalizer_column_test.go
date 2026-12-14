package template

import "testing"

// TestNormalizePlaceholderNames_ColumnSnap: columns a few thousand EMU out of
// line are one column, so reading order follows y inside it
// (go-slide-creator-ifxre).
func TestNormalizePlaceholderNames_ColumnSnap(t *testing.T) {
	mk := func(name string, idx int, x, y int64) shapeXML {
		return shapeXML{
			NonVisualProperties: nonVisualPropertiesXML{
				ConnectionNonVisual: connectionNonVisualXML{Name: name},
				Placeholder:         &placeholderXML{Type: "body", Index: intPtr(idx)},
			},
			ShapeProperties: shapePropertiesXML{Transform: &transformXML{
				Offset: &offsetXML{X: x, Y: y}, Extents: &extentsXML{CX: 2000000, CY: 900000},
			}},
		}
	}
	// "strip" sits 1,065 EMU right of "main" but above it; the right column's
	// two boxes are 15,558 EMU out of line, the lower one further left.
	shapes := []shapeXML{
		mk("main", 11, 368299, 1924050),
		mk("strip", 10, 369364, 885381),
		mk("stat", 1, 6165533, 880660),
		mk("text", 12, 6149975, 3482975),
	}
	NormalizePlaceholderNames(shapes)
	want := []string{"body_2", "body", "body_3", "body_4"}
	for i, w := range want {
		if got := shapes[i].NonVisualProperties.ConnectionNonVisual.Name; got != w {
			t.Errorf("shape %d named %q, want %q", i, got, w)
		}
	}
}
