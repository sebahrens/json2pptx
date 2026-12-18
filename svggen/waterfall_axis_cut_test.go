package svggen

import (
	"strings"
	"testing"
)

// go-slide-creator-zluod: totals and steps set their value labels in one
// weight (the decrease label used to be bold beside regular totals), and small
// steps against the totals cut the axis.
func TestWaterfallChart_OneLabelWeightAndCutAxis(t *testing.T) {
	doc := mustRender(t, &RequestEnvelope{Type: "waterfall", Data: ebitdaBridgeData(nil)})
	if strings.Contains(string(doc.Content), "font-weight:700") {
		t.Error("no value label should be bold: one weight for totals and steps")
	}
	wc := &WaterfallChart{config: DefaultWaterfallChartConfig(800, 600)}
	if _, _ = wc.calculateDomain(ebitdaBridgePoints(), AxisBounds{}); !wc.axisBroken {
		t.Fatal("small steps against the totals should cut the axis")
	}
}
