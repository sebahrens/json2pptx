package pptx

import (
	"testing"
)

func TestRectFromInches(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name                 string
		x, y, width, height  float64
		wantX, wantY, wantCX int64
		wantCY               int64
	}{
		{
			name: "one inch square at origin",
			x:    0, y: 0, width: 1, height: 1,
			wantX: 0, wantY: 0, wantCX: 914400, wantCY: 914400,
		},
		{
			name: "standard chart size",
			x:    1, y: 2, width: 5, height: 3,
			wantX: 914400, wantY: 1828800, wantCX: 4572000, wantCY: 2743200,
		},
		{
			name: "half inch precision",
			x:    0.5, y: 0.5, width: 2.5, height: 1.5,
			wantX: 457200, wantY: 457200, wantCX: 2286000, wantCY: 1371600,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := RectFromInches(tt.x, tt.y, tt.width, tt.height)
			if r.X != tt.wantX {
				t.Errorf("X = %d, want %d", r.X, tt.wantX)
			}
			if r.Y != tt.wantY {
				t.Errorf("Y = %d, want %d", r.Y, tt.wantY)
			}
			if r.CX != tt.wantCX {
				t.Errorf("CX = %d, want %d", r.CX, tt.wantCX)
			}
			if r.CY != tt.wantCY {
				t.Errorf("CY = %d, want %d", r.CY, tt.wantCY)
			}
		})
	}
}

func TestRectToInches(t *testing.T) {
	t.Parallel()

	r := RectEmu{X: 914400, Y: 1828800, CX: 4572000, CY: 2743200}
	x, y, w, h := r.ToInches()

	if x != 1.0 {
		t.Errorf("x = %f, want 1.0", x)
	}
	if y != 2.0 {
		t.Errorf("y = %f, want 2.0", y)
	}
	if w != 5.0 {
		t.Errorf("width = %f, want 5.0", w)
	}
	if h != 3.0 {
		t.Errorf("height = %f, want 3.0", h)
	}
}

func TestRectToCM(t *testing.T) {
	t.Parallel()

	r := RectEmu{X: 360000, Y: 720000, CX: 1800000, CY: 1080000}
	x, y, w, h := r.ToCM()

	if x != 1.0 {
		t.Errorf("x = %f, want 1.0", x)
	}
	if y != 2.0 {
		t.Errorf("y = %f, want 2.0", y)
	}
	if w != 5.0 {
		t.Errorf("width = %f, want 5.0", w)
	}
	if h != 3.0 {
		t.Errorf("height = %f, want 3.0", h)
	}
}

func TestRectToPixels(t *testing.T) {
	t.Parallel()

	r := RectEmu{X: 9525, Y: 19050, CX: 47625, CY: 28575}
	x, y, w, h := r.ToPixels()

	if x != 1 {
		t.Errorf("x = %d, want 1", x)
	}
	if y != 2 {
		t.Errorf("y = %d, want 2", y)
	}
	if w != 5 {
		t.Errorf("width = %d, want 5", w)
	}
	if h != 3 {
		t.Errorf("height = %d, want 3", h)
	}
}

func TestRectIsZero(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		rect RectEmu
		want bool
	}{
		{"zero rect", RectEmu{}, true},
		{"zero width", RectEmu{X: 100, Y: 100, CX: 0, CY: 100}, true},
		{"zero height", RectEmu{X: 100, Y: 100, CX: 100, CY: 0}, true},
		{"non-zero", RectEmu{X: 0, Y: 0, CX: 100, CY: 100}, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.rect.IsZero(); got != tt.want {
				t.Errorf("IsZero() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestRectContains(t *testing.T) {
	t.Parallel()

	r := RectEmu{X: 100, Y: 100, CX: 200, CY: 200}

	tests := []struct {
		name   string
		px, py int64
		want   bool
	}{
		{"top-left corner", 100, 100, true},
		{"inside", 150, 150, true},
		{"bottom-right edge (exclusive)", 300, 300, false},
		{"outside left", 50, 150, false},
		{"outside right", 350, 150, false},
		{"outside top", 150, 50, false},
		{"outside bottom", 150, 350, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := r.Contains(tt.px, tt.py); got != tt.want {
				t.Errorf("Contains(%d, %d) = %v, want %v", tt.px, tt.py, got, tt.want)
			}
		})
	}
}

func TestRectIntersects(t *testing.T) {
	t.Parallel()

	r := RectEmu{X: 100, Y: 100, CX: 200, CY: 200}

	tests := []struct {
		name  string
		other RectEmu
		want  bool
	}{
		{"same rect", RectEmu{X: 100, Y: 100, CX: 200, CY: 200}, true},
		{"overlapping", RectEmu{X: 150, Y: 150, CX: 200, CY: 200}, true},
		{"touching right (no overlap)", RectEmu{X: 300, Y: 100, CX: 100, CY: 100}, false},
		{"touching bottom (no overlap)", RectEmu{X: 100, Y: 300, CX: 100, CY: 100}, false},
		{"inside", RectEmu{X: 150, Y: 150, CX: 50, CY: 50}, true},
		{"containing", RectEmu{X: 0, Y: 0, CX: 500, CY: 500}, true},
		{"left of", RectEmu{X: 0, Y: 100, CX: 50, CY: 100}, false},
		{"above", RectEmu{X: 100, Y: 0, CX: 100, CY: 50}, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := r.Intersects(tt.other); got != tt.want {
				t.Errorf("Intersects(%+v) = %v, want %v", tt.other, got, tt.want)
			}
		})
	}
}

func TestEMUConstants(t *testing.T) {
	t.Parallel()

	// Verify EMU constants match the OOXML specification
	if EMUPerInch != 914400 {
		t.Errorf("EMUPerInch = %d, want 914400", EMUPerInch)
	}
	if EMUPerPoint != 12700 {
		t.Errorf("EMUPerPoint = %d, want 12700", EMUPerPoint)
	}
	if EMUPerCM != 360000 {
		t.Errorf("EMUPerCM = %d, want 360000", EMUPerCM)
	}
	if EMUPerPixel != 9525 {
		t.Errorf("EMUPerPixel = %d, want 9525", EMUPerPixel)
	}

	// Verify mathematical relationships
	// 72 points = 1 inch
	pointsPerInch := EMUPerInch / EMUPerPoint
	if pointsPerInch != 72 {
		t.Errorf("points per inch = %d, want 72", pointsPerInch)
	}

	// 96 pixels = 1 inch at 96 DPI
	pixelsPerInch := EMUPerInch / EMUPerPixel
	if pixelsPerInch != 96 {
		t.Errorf("pixels per inch = %d, want 96", pixelsPerInch)
	}
}

func TestRectRoundTrip(t *testing.T) {
	t.Parallel()

	// Test that conversion round-trips correctly
	original := RectFromInches(1.5, 2.5, 5.0, 3.0)
	x, y, w, h := original.ToInches()

	if x != 1.5 {
		t.Errorf("round-trip x = %f, want 1.5", x)
	}
	if y != 2.5 {
		t.Errorf("round-trip y = %f, want 2.5", y)
	}
	if w != 5.0 {
		t.Errorf("round-trip width = %f, want 5.0", w)
	}
	if h != 3.0 {
		t.Errorf("round-trip height = %f, want 3.0", h)
	}
}
