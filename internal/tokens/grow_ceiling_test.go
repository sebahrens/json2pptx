package tokens

import "testing"

func TestGrowBodyCeilingPt(t *testing.T) {
	for _, tc := range []struct {
		mode   string
		wide   bool
		bodyPt float64
		want   float64
	}{
		{"compact", true, 20, 12},
		{"comfortable", false, 0, 14},
		{"comfortable", true, 0, 18},
		{"comfortable", false, 20, 18}, // 20pt body: the step at or below it
		{"comfortable", false, 24, 18}, // 24pt snaps to the 18pt step: no body ceiling passes it
		{"comfortable", false, 15, 14},
		{"presentation", false, 0, 18},
	} {
		if got := GrowBodyCeilingPt(tc.mode, tc.wide, tc.bodyPt); got != tc.want {
			t.Errorf("GrowBodyCeilingPt(%q, wide=%v, body=%g) = %g, want %g", tc.mode, tc.wide, tc.bodyPt, got, tc.want)
		}
	}
}

func TestGrowCaptionCeilingPt(t *testing.T) {
	for body, want := range map[float64]float64{18: 14, 14: 12, 12: 10} {
		if got := GrowCaptionCeilingPt(body); got != want {
			t.Errorf("GrowCaptionCeilingPt(%g) = %g, want %g", body, got, want)
		}
	}
}

func TestTableGrowCeilingHPt(t *testing.T) {
	for _, tc := range []struct {
		mode   string
		bodyPt float64
		want   int
	}{
		{"", 20, 0},
		{"compact", 20, 0},
		{"comfortable", 0, 1400},
		{"presentation", 0, 1600},
		{"comfortable", 20, 2000},
		{"comfortable", 15, 1400},
		{"comfortable", 18, 1800},
		{"comfortable", 36, 2000},
		{"presentation", 15, 1600},
	} {
		if got := TableGrowCeilingHPt(tc.mode, tc.bodyPt); got != tc.want {
			t.Errorf("TableGrowCeilingHPt(%q, %g) = %d, want %d", tc.mode, tc.bodyPt, got, tc.want)
		}
	}
}
