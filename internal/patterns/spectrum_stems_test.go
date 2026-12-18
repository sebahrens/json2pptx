package patterns

import (
	"testing"
)

// Every spectrum label hangs from a stem the eye can see, whichever lane its
// label sits in: with four markers of uneven label length the lane-0 labels sat
// on their dots with a stem too short to read while the upper lanes had long
// ones (go-slide-creator-jy4s9).
func TestSpectrumEveryMarkerHasAVisibleStem(t *testing.T) {
	raw := `{"left_label":"Less risk accepted","right_label":"More risk accepted","markers":[
	 {"label":"Zero tolerance: law breaches, harm to people, loss of customer data"},
	 {"label":"Low: disruption of critical services, financial misstatement"},
	 {"label":"Moderate: change-programme delivery risk, supplier concentration"},
	 {"label":"Open: product and market innovation, within approved limits"}]}`
	const frameH = 4000000.0 // EMU
	layers, err := spectrumLayers(t, raw, int64(frameH))
	if err != nil {
		t.Fatal(err)
	}
	stems := 0
	for _, l := range layers {
		if l.Shape == nil || l.Shape.Text != nil || l.Frame.W > 0.01 || l.Frame.H < 0.01 {
			continue
		}
		stems++
		if h := l.Frame.H * frameH / 12700; h < 30 {
			t.Errorf("stem %d is %.1fpt long: too short to read as a stem under its label", stems, h)
		}
	}
	if stems != 4 {
		t.Fatalf("want 4 stems, found %d", stems)
	}
}
