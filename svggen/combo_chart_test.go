package svggen

import (
	"math"
	"strings"
	"testing"
)

// comboReq is revenue columns and an EBIT line that dips below zero: the
// pair that had no chart (go-slide-creator-pe5c2).
func comboReq(typ string, data map[string]any) *RequestEnvelope {
	return &RequestEnvelope{Type: typ, Data: data, Output: OutputSpec{Width: 640, Height: 360}}
}

func comboSeriesData(lineType string) map[string]any {
	return map[string]any{
		"categories": []any{"2027", "2028", "2029", "2030"},
		"series": []any{
			map[string]any{"name": "Revenue", "values": []any{4.2, 11.8, 19.5, 26.0}},
			map[string]any{"name": "EBIT", "values": []any{-2.3, 0.1, 2.7, 4.9}, "type": lineType},
		},
	}
}

// A bar chart whose series says type "line" is drawn as columns and a line:
// negative values included, which the combo used to reject.
func TestComboBarChartWithLineSeriesDrawsColumnsAndLine(t *testing.T) {
	req := comboReq("bar_chart", comboSeriesData("line"))
	if err := (&BarChartDiagram{NewBaseDiagram("bar_chart")}).Validate(req); err != nil {
		t.Fatalf("a typed line series is rejected: %v", err)
	}
	svg := string(mustRender(t, req).Content)
	for _, want := range []string{">Revenue<", ">EBIT<", "−2.3"} {
		if !strings.Contains(svg, want) {
			t.Errorf("combo SVG lacks %q", want)
		}
	}
	// Four columns, one polyline path of the EBIT line.
	if got := strings.Count(svg, `fill="#`); got < 5 {
		t.Errorf("only %d filled marks: want the columns, the legend swatch and the markers", got)
	}
}

func TestComboSeriesTypeBarIsAnOrdinaryBarChart(t *testing.T) {
	data := comboSeriesData("bar")
	req := comboReq("bar_chart", data)
	if comboHasLineSeries(req.Data) {
		t.Error("type bar made the chart a combo")
	}
	if err := (&BarChartDiagram{NewBaseDiagram("bar_chart")}).Validate(req); err != nil {
		t.Errorf("type bar is rejected on a bar chart: %v", err)
	}
}

func TestComboChartAcceptsNegativeValuesInBothShapes(t *testing.T) {
	old := map[string]any{
		"categories": []any{"2027", "2028", "2029", "2030"},
		"bars":       []any{map[string]any{"name": "Revenue", "values": []any{4.2, 11.8, 19.5, 26.0}}},
		"lines":      []any{map[string]any{"name": "EBIT", "values": []any{-2.3, 0.1, 2.7, 4.9}}},
	}
	for name, data := range map[string]map[string]any{"bars and lines": old, "typed series": comboSeriesData("line")} {
		req := comboReq("combo_chart", data)
		if err := (&ConsultingChartDiagram{NewBaseDiagram("combo_chart")}).Validate(req); err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		mustRender(t, req)
	}
	both := comboSeriesData("line")
	both["bars"], both["lines"] = old["bars"], old["lines"]
	if _, err := parseComboSpec(both); err == nil {
		t.Error("series together with bars and lines must be refused")
	}
}

// With no units named, a line called a margin is a rate and gets the
// right-hand scale; "EBIT" is read in the unit of the columns. Named units
// decide first.
func TestComboSecondaryAxisIsDecidedByUnitsAndByTheLineName(t *testing.T) {
	spec := func(extra map[string]any, lineName string) *comboSpec {
		data := map[string]any{
			"categories": []any{"A", "B", "C"},
			"series": []any{
				map[string]any{"name": "Revenue", "values": []any{10.0, 20.0, 30.0}},
				map[string]any{"name": lineName, "values": []any{1.0, 2.0, 3.0}, "type": "line"},
			},
		}
		for k, v := range extra {
			data[k] = v
		}
		s, err := parseComboSpec(data)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	if spec(nil, "EBIT").secondary {
		t.Error("EBIT, named in no other unit, got its own scale")
	}
	if !spec(nil, "EBIT margin").secondary {
		t.Error("a margin line did not get the right-hand scale")
	}
	if !spec(map[string]any{"bar_unit": "EUR m", "line_unit": "%"}, "EBIT").secondary {
		t.Error("differing units did not give the right-hand scale")
	}
	if spec(map[string]any{"secondary_axis": false}, "EBIT margin").secondary {
		t.Error("secondary_axis:false was not honoured")
	}
	if _, err := parseComboSpec(map[string]any{
		"categories": []any{"A", "B"}, "bar_unit": "EUR m", "line_unit": "%", "secondary_axis": false,
		"bars":  []any{map[string]any{"name": "R", "values": []any{1.0, 2.0}}},
		"lines": []any{map[string]any{"name": "M", "values": []any{1.0, 2.0}}},
	}); err == nil {
		t.Error("different units on one scale must be refused")
	}
}

// Both scales put zero at one height, so a margin line crossing zero reads
// against the columns; when that would squeeze the columns the scales stay
// their own.
func TestComboScalesShareOneZeroWhenItIsCheap(t *testing.T) {
	spec := &comboSpec{
		bars:      []comboSeries{{name: "Revenue", values: []float64{-4, 10, 20, 30}}},
		lines:     []comboSeries{{name: "Margin", values: []float64{-10, 2, 8, 12}}},
		secondary: true,
	}
	l, r := comboAxes(spec)
	if r == nil {
		t.Fatal("no right-hand scale")
	}
	if math.Abs(l.zeroFraction()-r.zeroFraction()) > 1e-9 {
		t.Errorf("zero at %.3f of the left scale, %.3f of the right", l.zeroFraction(), r.zeroFraction())
	}
	steep := &comboSpec{
		bars:      []comboSeries{{name: "Revenue", values: []float64{4, 10, 20, 30}}},
		lines:     []comboSeries{{name: "Margin", values: []float64{-55, 1, 14, 19}}},
		secondary: true,
	}
	l, _ = comboAxes(steep)
	if l.lo < 0 {
		t.Errorf("columns with no negative side were given %v..%v to meet a line diving to -55", l.lo, l.hi)
	}
}

func TestComboTickLabelsKeepNoNegativeZeroAndNoNeedlessDecimals(t *testing.T) {
	a := comboAxis{lo: -10, hi: 30, step: 10}
	vf := comboFormatter([]comboSeries{{name: "x", values: []float64{4.2, -2.3}}})
	if got := a.label(vf, -1e-12); got != "0" {
		t.Errorf("zero tick printed %q", got)
	}
	if got := a.label(vf, 10); got != "10" {
		t.Errorf("a whole-number step printed %q, want 10", got)
	}
	if got := (comboAxis{step: 0.5}).label(vf, 1.5); got != "1.5" {
		t.Errorf("a half step printed %q, want 1.5", got)
	}
}
