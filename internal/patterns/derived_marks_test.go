package patterns

import "testing"

func TestDeadlineMarkLabel(t *testing.T) {
	cases := []struct {
		in, want string
		ok       bool
	}{
		{"Build and go-live before the 1 October freeze", "1 October freeze", true},
		{"Decision needed on 14 January to hold the start", "Decision: 14 January", true},
		{"Sign-off at the Q3 FY27 gate", "Q3 FY27 gate", true},
		{"Submit by the Mar 2027 deadline", "Mar 2027 deadline", true},
		{"Build and go-live", "", false},
		{"Decide on scaling to Leipzig", "", false},
		{"A freeze applies", "", false},
		{"", "", false},
	}
	for _, c := range cases {
		got, ok := deadlineMarkLabel(c.in)
		if ok != c.ok || got != c.want {
			t.Errorf("deadlineMarkLabel(%q) = %q, %v; want %q, %v", c.in, got, ok, c.want, c.ok)
		}
	}
}

func TestPhaseRoadmapDerivesDeadlineMilestone(t *testing.T) {
	vals := &PhaseRoadmapValues{Phases: []PhaseRoadmapPhase{
		{Name: "Design", DateLabel: "Q1", Description: "Detailed design"},
		{Name: "Build", DateLabel: "Q2", Description: "Go-live before the 1 October freeze"},
		{Name: "Run", DateLabel: "Q3", Description: "Full run-rate"},
	}}
	got, ends := withDerivedDeadlineMilestones(vals)
	if got == vals || got.Phases[1].Milestone != "1 October freeze" {
		t.Fatalf("milestone not derived on the naming phase: %+v", got.Phases)
	}
	if !ends[1] {
		t.Error("a date the phase works toward is not anchored at its end")
	}
	vals.Phases[1].Description = "Run after the 1 October freeze"
	if _, ends := withDerivedDeadlineMilestones(vals); ends[1] {
		t.Error("a date the phase follows is anchored at its end")
	}
	vals.Phases[1].Description = "Go-live before the 1 October freeze"
	if vals.Phases[1].Milestone != "" {
		t.Error("the caller's values were edited in place")
	}
	if got.Phases[0].Milestone != "" || got.Phases[2].Milestone != "" {
		t.Error("a phase that names no date got a mark")
	}
	vals.Phases[0].Milestone = "Kick-off"
	if again, _ := withDerivedDeadlineMilestones(vals); again != vals {
		t.Error("an authored milestone did not win")
	}
}

func TestPhaseRoadmapDerivedMilestoneSwitchesMarkerRowOn(t *testing.T) {
	vals := &PhaseRoadmapValues{Phases: []PhaseRoadmapPhase{
		{Name: "Design", DateLabel: "Q1", Description: "Detailed design"},
		{Name: "Build", DateLabel: "Q2", Description: "Go-live before the 1 October freeze"},
	}}
	b := newPhaseRoadmapBuild(ExpandContext{}, vals, nil, nil)
	if !b.hasMilestones {
		t.Fatal("the derived milestone did not switch the marker row on")
	}
}

// Stops that share a coarse date are spread inside it, so two "2027" stops
// after "Mar 2027" do not stack on one dot (go-slide-creator-7lu1h).
func TestTimelineScaledSpreadsStopsOfOnePeriod(t *testing.T) {
	stops := scaledStops("Mar 2027", "2027", "2027", "2028", "2031")
	pos, ok := timelineScaledPositions(stops)
	if !ok {
		t.Fatal("dates not placed")
	}
	for i := 1; i < len(pos); i++ {
		if pos[i] <= pos[i-1] {
			t.Errorf("stop %d (%.3f) does not stand after stop %d (%.3f)", i, pos[i], i-1, pos[i-1])
		}
	}
	if pos[4]-pos[3] < 0.5 {
		t.Errorf("the 2028 to 2031 gap is %.2f of the axis: the long jump is not drawn long", pos[4]-pos[3])
	}
}
