package textdist

import "testing"

func TestDistance(t *testing.T) {
	for _, tt := range []struct {
		a, b string
		want int
	}{
		{"", "", 0}, {"abc", "", 3}, {"", "abc", 3}, {"kitten", "sitting", 3},
		{"cafe", "café", 1}, {"日本語", "日本", 1}, {"same", "same", 0},
	} {
		if got := Distance(tt.a, tt.b); got != tt.want {
			t.Errorf("Distance(%q,%q) = %d, want %d", tt.a, tt.b, got, tt.want)
		}
		if got := Distance(tt.b, tt.a); got != tt.want {
			t.Errorf("Distance(%q,%q) = %d, want %d (symmetry)", tt.b, tt.a, got, tt.want)
		}
	}
}

func TestClosestAndWithin(t *testing.T) {
	c := []string{"alpha", "alpine", "beta"}
	if m, d := Closest("alphb", c); m != "alpha" || d != 1 {
		t.Errorf("Closest = (%q,%d)", m, d)
	}
	if m, d := Closest("x", nil); m != "" || d != -1 {
		t.Errorf("Closest(nil) = (%q,%d)", m, d)
	}
	// Ties go to the earliest candidate.
	if m, _ := Closest("alpinx", []string{"alpina", "alpinb"}); m != "alpina" {
		t.Errorf("tie = %q, want first", m)
	}
	if m, d := Within("zzzzz", c, 2); m != "" || d != -1 {
		t.Errorf("Within too far = (%q,%d)", m, d)
	}
	if m, d := Within("betx", c, 1); m != "beta" || d != 1 {
		t.Errorf("Within = (%q,%d)", m, d)
	}
}
