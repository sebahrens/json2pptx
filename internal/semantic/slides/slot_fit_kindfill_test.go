package slides

import "testing"

// A list's raise names the layout's own size or more: a size between the
// density range and the layout's size is the render's to choose (it keeps the
// designer's size where the text fits and shrinks it where it does not), as it
// does for a slot filled by name (go-slide-creator-unhiz).
func TestListPlanNeverNamesASizeBelowTheLayoutsOwn(t *testing.T) {
	b := SlotBox{WidthEMU: 5583407, HeightEMU: 4200979, Font: "Arial", Pt: 24, DensityPt: true, ParaGap: 0.3}
	paras := []string{
		"The University of Glasgow is committed to building an inclusive and welcoming community for all.",
		"We encourage, prepare and support students who are under-represented in higher education to achieve entry to university.",
		"Our University of Sanctuary status recognises the safe and welcoming environment we provide for refugees and asylum seekers.",
	}
	raise, _ := b.ListPlan(paras)
	if raise != 0 && raise < b.Pt {
		t.Errorf("ListPlan names %.0fpt, below the layout's %.0fpt", raise, b.Pt)
	}
	// Control: with the guard removed the planner finds a size under 24pt for this text,
	// which is what the bound slide used to carry.
	if ok, pt := b.Fits(paras); !ok || pt <= 0 {
		t.Fatalf("fixture does not measure: ok=%v pt=%v", ok, pt)
	}
}
