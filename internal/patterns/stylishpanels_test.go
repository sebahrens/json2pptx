package patterns

import (
	"testing"
)

func TestStylishPanels_Validate_Valid(t *testing.T) {
	p, _ := Default().Get("stylish-panels")
	vals := &StylishPanelsValues{
		{Title: "Strategy", Body: []string{"Market analysis", "Competitive positioning"}},
		{Title: "Execution", Body: []string{"Sprint planning", "Resource allocation"}},
		{Title: "Measurement", Body: []string{"KPI tracking", "Quarterly reviews"}},
	}
	if err := p.Validate(vals, nil, nil); err != nil {
		t.Errorf("unexpected validation error: %v", err)
	}
}

func TestStylishPanels_Validate_TooFew(t *testing.T) {
	p, _ := Default().Get("stylish-panels")
	// Two panels are the shape of an unbalanced two-column comparison
	// (go-slide-creator-9qd5b); one is not a set of columns.
	vals := &StylishPanelsValues{{Title: "One", Body: []string{"a"}}}
	err := p.Validate(vals, nil, nil)
	if err == nil {
		t.Fatal("expected validation error for fewer than 2 panels")
	}
	two := &StylishPanelsValues{{Title: "One", Body: []string{"a"}}, {Title: "Two", Body: []string{"b"}}}
	if err := p.Validate(two, nil, nil); err != nil {
		t.Errorf("two panels must validate: %v", err)
	}
}

func TestStylishPanels_Validate_TooMany(t *testing.T) {
	p, _ := Default().Get("stylish-panels")
	vals := &StylishPanelsValues{
		{Title: "A", Body: []string{"a"}},
		{Title: "B", Body: []string{"b"}},
		{Title: "C", Body: []string{"c"}},
		{Title: "D", Body: []string{"d"}},
		{Title: "E", Body: []string{"e"}},
		{Title: "F", Body: []string{"f"}},
	}
	err := p.Validate(vals, nil, nil)
	if err == nil {
		t.Fatal("expected validation error for more than 5 panels")
	}
}

func TestStylishPanels_Validate_EmptyTitle(t *testing.T) {
	p, _ := Default().Get("stylish-panels")
	vals := &StylishPanelsValues{
		{Title: "", Body: []string{"bullet"}},
		{Title: "B", Body: []string{"bullet"}},
		{Title: "C", Body: []string{"bullet"}},
	}
	err := p.Validate(vals, nil, nil)
	if err == nil {
		t.Fatal("expected validation error for empty title")
	}
}

func TestStylishPanels_Validate_EmptyBody(t *testing.T) {
	p, _ := Default().Get("stylish-panels")
	vals := &StylishPanelsValues{
		{Title: "A", Body: nil},
		{Title: "B", Body: []string{"bullet"}},
		{Title: "C", Body: []string{"bullet"}},
	}
	err := p.Validate(vals, nil, nil)
	if err == nil {
		t.Fatal("expected validation error for empty body")
	}
}

func TestStylishPanels_Expand(t *testing.T) {
	p, _ := Default().Get("stylish-panels")
	vals := &StylishPanelsValues{
		{Title: "Strategy", Body: []string{"Market analysis", "Positioning"}},
		{Title: "Execution", Body: []string{"Sprint planning"}},
		{Title: "Measurement", Body: []string{"KPI tracking", "Reviews", "Adjustments"}},
	}
	ctx := ExpandContext{
		SlideWidth:  12192000,
		SlideHeight: 6858000,
	}
	grid := mustExpand(t, p, ctx, vals, &StylishPanelsOverrides{Style: "ribbon"})
	if grid == nil {
		t.Fatal("expected non-nil grid")
	}
	if len(grid.Rows) != 2 {
		t.Errorf("expected 2 rows (header + body), got %d", len(grid.Rows))
	}
	if len(grid.Rows[0].Cells) != 3 {
		t.Errorf("expected 3 header cells, got %d", len(grid.Rows[0].Cells))
	}
	if len(grid.Rows[1].Cells) != 3 {
		t.Errorf("expected 3 body cells, got %d", len(grid.Rows[1].Cells))
	}
}

func TestStylishPanels_Taxonomy(t *testing.T) {
	p, _ := Default().Get("stylish-panels")
	tax := p.Taxonomy()
	if tax.Category != "structural" {
		t.Errorf("Category = %q, want %q", tax.Category, "structural")
	}
	if tax.DensityClass != "medium" {
		t.Errorf("DensityClass = %q, want %q", tax.DensityClass, "medium")
	}
}

func TestStylishPanels_Recommend(t *testing.T) {
	assertRecommended(t, "stylish-panels", []recommendCase{
		{"pillars", "3 strategic pillars with bullet details", &ContentHints{ItemCount: 3}},
	})
}
