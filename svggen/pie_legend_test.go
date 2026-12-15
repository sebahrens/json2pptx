package svggen

import (
	"regexp"
	"strconv"
	"testing"
)

// pieLegendReq is a pie of three long-named slices in a short, wide pane: the
// shape of a half-slide chart region (go-slide-creator-pe5c2).
func pieLegendReq(width, height int) *RequestEnvelope {
	return &RequestEnvelope{
		Type: "pie",
		Data: map[string]any{
			"categories": []any{"Largest competitor", "Second-largest competitor", "40+ local distributors"},
			"values":     []any{34.0, 22.0, 44.0},
			"sort":       "desc",
		},
		Output: OutputSpec{Width: width, Height: height},
	}
}

var (
	pieSliceFillRe  = regexp.MustCompile(`<path d="M[^"]*A[^"]*" style="fill:(#[0-9a-f]+);stroke`)
	pieLegendFillRe = regexp.MustCompile(`<path d="M([0-9.]+) [0-9.]+H[0-9.]+V[0-9.]+H[0-9.]+z" fill="(#[0-9a-f]+)"/><text[^>]*><tspan[^>]*>([^<]+)</tspan>`)
)

// The legend lists the slices in the order and colours they are drawn in,
// which is the descending sort of the values, not the order the data was
// written in.
func TestPieLegendMatchesSlicesInOrderAndColour(t *testing.T) {
	svg := string(mustRender(t, pieLegendReq(400, 220)).Content)
	slices := pieSliceFillRe.FindAllStringSubmatch(svg, -1)
	legend := pieLegendFillRe.FindAllStringSubmatch(svg, -1)
	if len(slices) != 3 || len(legend) != 3 {
		t.Fatalf("found %d slices and %d legend rows in %s", len(slices), len(legend), svg)
	}
	wantNames := []string{"40+ local distributors", "Largest competitor", "Second-largest competitor"}
	for i := range slices {
		if slices[i][1] != legend[i][2] {
			t.Errorf("slice %d is %s, its legend row %q is %s", i, slices[i][1], legend[i][3], legend[i][2])
		}
		if legend[i][3] != wantNames[i] {
			t.Errorf("legend row %d is %q, want %q (largest slice first)", i, legend[i][3], wantNames[i])
		}
	}
}

// In a short wide pane the legend stands beside the pie, not under it: the
// pie keeps the pane's height instead of a third of it.
func TestPieLegendStandsBesideThePieInAShortWidePane(t *testing.T) {
	svg := string(mustRender(t, pieLegendReq(440, 200)).Content)
	legend := pieLegendFillRe.FindAllStringSubmatch(svg, -1)
	if len(legend) != 3 {
		t.Fatalf("found %d legend rows", len(legend))
	}
	x0, _ := strconv.ParseFloat(legend[0][1], 64)
	x2, _ := strconv.ParseFloat(legend[2][1], 64)
	if x0 != x2 || x0 < 440*0.4 {
		t.Errorf("legend rows at x=%v and %v: want one column right of the pie", x0, x2)
	}
}
