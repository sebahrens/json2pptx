package pagination

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

func TestEffectiveMaxBullets(t *testing.T) {
	tests := []struct {
		name    string
		layouts []types.LayoutMetadata
		want    int
	}{
		{
			name:    "no layouts returns default",
			layouts: nil,
			want:    DefaultMaxBullets,
		},
		{
			name: "visual-only layouts returns default",
			layouts: []types.LayoutMetadata{
				{Name: "Image", Placeholders: []types.PlaceholderInfo{
					{Type: types.PlaceholderImage},
				}, Capacity: types.CapacityEstimate{MaxBullets: 0}},
			},
			want: DefaultMaxBullets,
		},
		{
			name: "layout capacity lower than default",
			layouts: []types.LayoutMetadata{
				{Name: "Content", Placeholders: []types.PlaceholderInfo{
					{Type: types.PlaceholderBody},
				}, Capacity: types.CapacityEstimate{MaxBullets: 4}},
			},
			want: 4,
		},
		{
			name: "layout capacity equal to default",
			layouts: []types.LayoutMetadata{
				{Name: "Default Content", Placeholders: []types.PlaceholderInfo{
					{Type: types.PlaceholderBody},
				}, Capacity: types.CapacityEstimate{MaxBullets: DefaultMaxBullets}},
			},
			want: DefaultMaxBullets,
		},
		{
			name: "layout capacity higher than default is honored",
			layouts: []types.LayoutMetadata{
				{Name: "Big Content", Placeholders: []types.PlaceholderInfo{
					{Type: types.PlaceholderBody},
				}, Capacity: types.CapacityEstimate{MaxBullets: 12}},
			},
			want: 12,
		},
		{
			name: "uses highest text-capable layout",
			layouts: []types.LayoutMetadata{
				{Name: "Small", Placeholders: []types.PlaceholderInfo{
					{Type: types.PlaceholderBody},
				}, Capacity: types.CapacityEstimate{MaxBullets: 3}},
				{Name: "Large", Placeholders: []types.PlaceholderInfo{
					{Type: types.PlaceholderContent},
				}, Capacity: types.CapacityEstimate{MaxBullets: 6}},
				{Name: "Image Only", Placeholders: []types.PlaceholderInfo{
					{Type: types.PlaceholderImage},
				}, Capacity: types.CapacityEstimate{MaxBullets: 0}},
			},
			want: 6,
		},
		{
			name: "zero capacity treated as no info",
			layouts: []types.LayoutMetadata{
				{Name: "Content", Placeholders: []types.PlaceholderInfo{
					{Type: types.PlaceholderBody},
				}, Capacity: types.CapacityEstimate{MaxBullets: 0}},
			},
			want: DefaultMaxBullets,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := effectiveMaxBullets(tt.layouts)
			if got != tt.want {
				t.Errorf("effectiveMaxBullets() = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestPaginateWithLayouts_SplitsAtLayoutCapacity(t *testing.T) {
	// 6 bullets should be split when layout only supports 4
	bullets := []string{"a", "b", "c", "d", "e", "f"}

	layouts := []types.LayoutMetadata{
		{Name: "Content", Placeholders: []types.PlaceholderInfo{
			{Type: types.PlaceholderBody},
		}, Capacity: types.CapacityEstimate{MaxBullets: 4}},
	}

	pres := &types.PresentationDefinition{
		Metadata: types.Metadata{Title: "Test"},
		Slides: []types.SlideDefinition{
			{Title: "Key Points", Content: types.SlideContent{Bullets: bullets}},
		},
	}

	warnings := PaginateWithLayouts(pres, layouts)

	// 6 bullets / 4 per page = 2 pages
	if len(pres.Slides) != 2 {
		t.Fatalf("expected 2 slides, got %d", len(pres.Slides))
	}
	if len(warnings) != 1 {
		t.Errorf("expected 1 warning, got %d", len(warnings))
	}
	if len(pres.Slides[0].Content.Bullets) != 4 {
		t.Errorf("page 1 bullets = %d, want 4", len(pres.Slides[0].Content.Bullets))
	}
	if len(pres.Slides[1].Content.Bullets) != 2 {
		t.Errorf("page 2 bullets = %d, want 2", len(pres.Slides[1].Content.Bullets))
	}
}

func TestPaginateWithLayouts_NoSplitUnderCapacity(t *testing.T) {
	// 4 bullets should NOT be split when layout supports 4
	bullets := []string{"a", "b", "c", "d"}

	layouts := []types.LayoutMetadata{
		{Name: "Content", Placeholders: []types.PlaceholderInfo{
			{Type: types.PlaceholderBody},
		}, Capacity: types.CapacityEstimate{MaxBullets: 4}},
	}

	pres := &types.PresentationDefinition{
		Metadata: types.Metadata{Title: "Test"},
		Slides: []types.SlideDefinition{
			{Title: "Key Points", Content: types.SlideContent{Bullets: bullets}},
		},
	}

	warnings := PaginateWithLayouts(pres, layouts)

	if len(pres.Slides) != 1 {
		t.Fatalf("expected 1 slide (under capacity), got %d", len(pres.Slides))
	}
	if len(warnings) != 0 {
		t.Errorf("expected no warnings, got %v", warnings)
	}
}

func TestPaginateWithLayouts_13BulletsIn3BulletLayout(t *testing.T) {
	// Worst case from bug report: 13 bullets in 3-bullet layout
	bullets := make([]string, 13)
	for i := range bullets {
		bullets[i] = "bullet"
	}

	layouts := []types.LayoutMetadata{
		{Name: "Compact", Placeholders: []types.PlaceholderInfo{
			{Type: types.PlaceholderBody},
		}, Capacity: types.CapacityEstimate{MaxBullets: 3}},
	}

	pres := &types.PresentationDefinition{
		Metadata: types.Metadata{Title: "Test"},
		Slides: []types.SlideDefinition{
			{Title: "Dense", Content: types.SlideContent{Bullets: bullets}},
		},
	}

	warnings := PaginateWithLayouts(pres, layouts)

	// 13 / 3 = 5 pages (3, 3, 3, 3, 1)
	if len(pres.Slides) != 5 {
		t.Fatalf("expected 5 slides for 13 bullets / 3 capacity, got %d", len(pres.Slides))
	}
	if len(warnings) != 1 {
		t.Errorf("expected 1 warning, got %d", len(warnings))
	}

	// Verify no content lost
	total := 0
	for _, s := range pres.Slides {
		total += len(s.Content.Bullets)
	}
	if total != 13 {
		t.Errorf("total bullets = %d, want 13", total)
	}
}

func TestPaginateWithLayouts_FallsBackToDefault(t *testing.T) {
	// When no layout capacity info, should use DefaultMaxBullets
	bullets := make([]string, 10)
	for i := range bullets {
		bullets[i] = "bullet"
	}

	// Layouts exist but have no body placeholders (image-only template)
	layouts := []types.LayoutMetadata{
		{Name: "Image", Placeholders: []types.PlaceholderInfo{
			{Type: types.PlaceholderImage},
		}},
	}

	pres := &types.PresentationDefinition{
		Metadata: types.Metadata{Title: "Test"},
		Slides: []types.SlideDefinition{
			{Title: "Points", Content: types.SlideContent{Bullets: bullets}},
		},
	}

	warnings := PaginateWithLayouts(pres, layouts)

	// 10 bullets / 8 (default) = 2 pages
	if len(pres.Slides) != 2 {
		t.Fatalf("expected 2 slides with default threshold, got %d", len(pres.Slides))
	}
	if len(warnings) != 1 {
		t.Errorf("expected 1 warning, got %d", len(warnings))
	}
}

func TestPaginateWithLayouts_GroupsRespectCapacity(t *testing.T) {
	// BulletGroups with low layout capacity
	layouts := []types.LayoutMetadata{
		{Name: "Content", Placeholders: []types.PlaceholderInfo{
			{Type: types.PlaceholderBody},
		}, Capacity: types.CapacityEstimate{MaxBullets: 4}},
	}

	pres := &types.PresentationDefinition{
		Metadata: types.Metadata{Title: "Test"},
		Slides: []types.SlideDefinition{
			{
				Title: "Roadmap",
				Content: types.SlideContent{
					BulletGroups: []types.BulletGroup{
						{Header: "**Q1**", Bullets: []string{"a", "b", "c"}},
						{Header: "**Q2**", Bullets: []string{"d", "e", "f"}},
						{Header: "**Q3**", Bullets: []string{"g", "h"}},
					},
					Bullets: []string{"a", "b", "c", "d", "e", "f", "g", "h"},
				},
			},
		},
	}

	_ = PaginateWithLayouts(pres, layouts)

	// Q1 (3 bullets) fits in page 1
	// Q2 (3 bullets) would overflow page 1 (3+3=6 > 4), goes to page 2
	// Q3 (2 bullets) fits in page 2 (3+2=5 > 4), goes to page 3
	if len(pres.Slides) != 3 {
		t.Fatalf("expected 3 slides, got %d", len(pres.Slides))
	}

	if len(pres.Slides[0].Content.BulletGroups) != 1 {
		t.Errorf("page 1 groups = %d, want 1", len(pres.Slides[0].Content.BulletGroups))
	}
	if len(pres.Slides[1].Content.BulletGroups) != 1 {
		t.Errorf("page 2 groups = %d, want 1", len(pres.Slides[1].Content.BulletGroups))
	}
	if len(pres.Slides[2].Content.BulletGroups) != 1 {
		t.Errorf("page 3 groups = %d, want 1", len(pres.Slides[2].Content.BulletGroups))
	}
}

func TestPaginatedTitle(t *testing.T) {
	tests := []struct {
		title string
		page  int
		total int
		want  string
	}{
		{"Market Analysis", 1, 3, "Market Analysis (1/3)"},
		{"Roadmap", 2, 2, "Roadmap (2/2)"},
		{"Simple", 1, 1, "Simple"},
	}

	for _, tt := range tests {
		got := paginatedTitle(tt.title, tt.page, tt.total)
		if got != tt.want {
			t.Errorf("paginatedTitle(%q, %d, %d) = %q, want %q",
				tt.title, tt.page, tt.total, got, tt.want)
		}
	}
}
