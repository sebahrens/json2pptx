package patterns

import (
	"encoding/json"
	"math"
	"strings"
	"testing"
)

func scaledStops(dates ...string) TimelineHorizontalValues {
	out := make(TimelineHorizontalValues, len(dates))
	for i, d := range dates {
		out[i] = TimelineStop{Label: "Stop " + d, Date: d}
	}
	return out
}

// dotsAndText counts the ellipse cells and the text-bearing cells of a grid.
func dotsAndText(t *testing.T, vals TimelineHorizontalValues, ovr *TimelineHorizontalOverrides) (dots, texts int, cols []float64) {
	t.Helper()
	p := &timelineHorizontal{}
	grid, err := p.Expand(ExpandContext{}, &vals, ovr, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(grid.Columns, &cols); err != nil {
		t.Fatalf("columns: %v", err)
	}
	for _, r := range grid.Rows {
		for _, c := range r.Cells {
			if c == nil || c.Shape == nil {
				continue
			}
			if c.Shape.Geometry == "ellipse" {
				dots++
			}
			if len(c.Shape.Text) > 0 {
				texts++
			}
		}
	}
	return dots, texts, cols
}

func TestTimelineUnevenDatesAreDrawnToScale(t *testing.T) {
	uneven := scaledStops("2015", "2017", "2018", "2024")
	if _, ok := timelineDrawsToScale(uneven, nil); !ok {
		t.Fatal("uneven years are not placed by date")
	}
	if _, ok := timelineDrawsToScale(uneven, &TimelineHorizontalOverrides{Spacing: "even"}); ok {
		t.Error(`spacing "even" still places by date`)
	}
	even := scaledStops("2020", "2021", "2022", "2023")
	if _, ok := timelineDrawsToScale(even, nil); ok {
		t.Error("evenly spaced years are placed by date on their own")
	}
	if _, ok := timelineDrawsToScale(even, &TimelineHorizontalOverrides{Spacing: "time"}); !ok {
		t.Error(`spacing "time" does not place evenly spaced years by date`)
	}
	if _, ok := timelineDrawsToScale(scaledStops("Kick-off", "Pilot", "Rollout"), nil); ok {
		t.Error("stops without dates are placed by date")
	}
	if _, ok := timelineDrawsToScale(scaledStops("2018", "2015", "2024"), nil); ok {
		t.Error("stops out of date order are placed by date")
	}
}

func TestTimelineScaledEveryStopGetsADotAndText(t *testing.T) {
	cases := map[string]TimelineHorizontalValues{
		"years":            scaledStops("2015", "2017", "2018", "2024"),
		"close pair":       scaledStops("Q1 2026", "Q2 2026", "Q3 2026", "Q1 2028"),
		"months":           scaledStops("2026-01", "2026-02", "2026-03", "2026-09", "2026-10", "2027-03"),
		"nine dated stops": scaledStops("2018", "2019", "2020", "2021", "2022", "2023", "2024", "2025", "2030"),
	}
	for name, vals := range cases {
		dots, texts, cols := dotsAndText(t, vals, &TimelineHorizontalOverrides{Spacing: "time"})
		if dots != len(vals) {
			t.Errorf("%s: %d dots for %d stops", name, dots, len(vals))
		}
		if texts < len(vals) {
			t.Errorf("%s: %d text boxes for %d stops", name, texts, len(vals))
		}
		sum := 0.0
		for _, c := range cols {
			sum += c
		}
		if sum < 99.9 || sum > 100.1 {
			t.Errorf("%s: columns sum to %.2f, want 100", name, sum)
		}
	}
}

// The dated layouts are drawn by expandScaled itself, not by the even-column
// fallback it leaves them to when nothing fits.
func TestTimelineScaledLayoutFitsWithoutFallback(t *testing.T) {
	p := &timelineHorizontal{}
	for name, vals := range map[string]TimelineHorizontalValues{
		"years":      scaledStops("2015", "2017", "2018", "2024"),
		"close pair": scaledStops("Q1 2026", "Q2 2026", "Q3 2026", "Q1 2028"),
		"nine":       scaledStops("2018", "2019", "2020", "2021", "2022", "2023", "2024", "2025", "2030"),
	} {
		if _, err := p.expandScaled(ExpandContext{}, vals, &TimelineHorizontalOverrides{Spacing: "time"}, nil); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// Dates too uneven for even columns that cannot be placed by date fall back to
// equal spacing and say so (go-slide-creator-6dgbv).
func TestTimelineAutoSpacingFallbackIsReported(t *testing.T) {
	p := &timelineHorizontal{}
	has := func(vals TimelineHorizontalValues, ovr *TimelineHorizontalOverrides) bool {
		for _, w := range p.PostExpandWarnings(ExpandContext{}, &vals, ovr) {
			if strings.HasPrefix(w, ErrCodeTimelineSpacingEven) {
				return true
			}
		}
		return false
	}
	stops := scaledStops("1990", "2024", "2025", "2026", "2027", "2028", "2029", "2030", "2031", "2032")
	for i := range stops {
		stops[i].Body = "Eight words of body text that wrap inside a wide box."
	}
	if _, err := p.expandScaled(ExpandContext{}, stops, nil, nil); err == nil {
		t.Fatal("these stops are expected not to fit by date; pick a set that does not")
	}
	if !has(stops, nil) {
		t.Errorf("no %s warning for 1990, 2024, 2025, 2026 drawn evenly", ErrCodeTimelineSpacingEven)
	}
	if has(stops, &TimelineHorizontalOverrides{Spacing: "even"}) {
		t.Errorf("an explicit even spacing must not warn")
	}
	if has(scaledStops("2015", "2017", "2018", "2024"), nil) {
		t.Errorf("stops placed by date must not warn")
	}
}

func TestTimelineSpacingTimeWarnsWhenDatesCannotBePlaced(t *testing.T) {
	p := &timelineHorizontal{}
	vals := scaledStops("2015", "soon", "2024")
	found := false
	for _, w := range p.PostExpandWarnings(ExpandContext{}, &vals, &TimelineHorizontalOverrides{Spacing: "time"}) {
		found = found || strings.HasPrefix(w, ErrCodeTimelineDateUnparseable)
	}
	if !found {
		t.Errorf("no %s warning for spacing time with an unreadable date", ErrCodeTimelineDateUnparseable)
	}
	for _, w := range p.PostExpandWarnings(ExpandContext{}, &vals, nil) {
		if strings.HasPrefix(w, ErrCodeTimelineDateUnparseable) {
			t.Errorf("an unset spacing warns: %v", w)
		}
	}
}

// Three dates within five months followed by a three-year jump (a decision, a
// hire, the tenders, then the next window) put the first three dots under 80pt
// apart, too close for their boxes. The stops are still drawn by date: the
// close ones are eased apart and the long jump gives up the room
// (go-slide-creator-pe5c2).
func TestTimelineScaledEasesCrowdedStopsApart(t *testing.T) {
	vals := TimelineHorizontalValues{
		{Date: "Dec 2026", Label: "ExCo decision", Body: "Investment, hub lease, GM hire."},
		{Date: "Mar 2027", Label: "Nordic GM in post", Body: "Leads tender bids and hub set-up."},
		{Date: "2027", Label: "Sweden and Denmark tenders", Body: "Municipal framework rounds renew."},
		{Date: "2028", Label: "Norway tender", Body: "Municipal framework round renews."},
		{Date: "2031", Label: "Next window if we miss", Body: "Four more years outside the market."},
	}
	p := &timelineHorizontal{}
	grid, err := p.expandScaled(ExpandContext{}, vals, nil, nil)
	if err != nil {
		t.Fatalf("crowded dated stops fall back to equal spacing: %v", err)
	}
	dots := 0
	for _, r := range grid.Rows {
		for _, c := range r.Cells {
			if c != nil && c.Shape != nil && c.Shape.Geometry == "ellipse" {
				dots++
			}
		}
	}
	if dots != len(vals) {
		t.Errorf("%d dots for %d stops", dots, len(vals))
	}
	for _, w := range p.PostExpandWarnings(ExpandContext{}, &vals, nil) {
		if strings.HasPrefix(w, ErrCodeTimelineSpacingEven) {
			t.Errorf("dated stops that were placed by date report equal spacing: %s", w)
		}
	}
}

func TestTimelineScaledRelaxKeepsOrderAndMinimumGap(t *testing.T) {
	pos := []float64{0, 0.05, 0.12, 0.34, 1}
	out, _, ok := timelineScaledRelax(pos, 700, 80)
	if !ok {
		t.Fatal("not eased")
	}
	if out[0] != 0 || math.Abs(out[len(out)-1]-1) > 1e-9 {
		t.Errorf("track ends %v..%v, want 0..1", out[0], out[len(out)-1])
	}
	for i := 1; i < len(out); i++ {
		if gap := (out[i] - out[i-1]) * 700; gap < 80-1e-6 {
			t.Errorf("gap %d is %.1fpt, under the 80pt minimum", i, gap)
		}
	}
	if _, _, ok := timelineScaledRelax(pos, 300, 80); ok {
		t.Error("five stops cannot stand 80pt apart on 300pt, yet were eased")
	}
}

// A long jump that gives up more than a tenth of its length is drawn broken.
func TestTimelineScaledBreaksTheAxisOnACompressedJump(t *testing.T) {
	pos := []float64{0, 0.01, 0.02, 0.03, 1}
	_, jumps, ok := timelineScaledRelax(pos, 700, 90)
	if !ok {
		t.Fatal("not eased")
	}
	if jumps[0] || jumps[1] || jumps[2] || !jumps[3] {
		t.Errorf("jumps = %v, want only the last marked", jumps)
	}
	_, jumps, _ = timelineScaledRelax([]float64{0, 0.2, 0.4, 0.7, 1}, 700, 90)
	for i, j := range jumps {
		if j {
			t.Errorf("gap %d of a layout that needed no easing is marked broken", i)
		}
	}
}
