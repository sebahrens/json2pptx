package textfit

import "testing"

// go-slide-creator-98hz8: FontSubstituted, MeasureRun and fontcache agree that
// Arial (any case or spacing), Calibri and Liberation Sans are measured exactly
// and Segoe UI is a stand-in.
func TestFontSubstitutedAgreesAcrossAPIs(t *testing.T) {
	for name, want := range map[string]bool{
		"Arial": false, "arial": false, " ARIAL ": false, "Liberation Sans": false, "Calibri": false, "": false,
		// A face no machine has: Aptos is installed on some dev Macs, where it
		// measures exactly, so it cannot stand for "a stand-in" here.
		"Segoe UI": true, "Zzyzx Unknown Sans": true,
	} {
		if got := FontSubstituted(name); got != want {
			t.Errorf("FontSubstituted(%q) = %v, want %v", name, got, want)
		}
		if name == "" {
			continue
		}
		m, err := MeasureRun("Hello world", name, 12, 4_000_000, 0)
		if err != nil {
			t.Fatal(err)
		}
		if m.FontSubstituted != want {
			t.Errorf("MeasureRun(%q).FontSubstituted = %v, want %v", name, m.FontSubstituted, want)
		}
	}
}

// go-slide-creator-a5aoi: an exact face keeps its whole width for a token, a
// stand-in keeps the default 80 percent.
func TestTokenWidthPct(t *testing.T) {
	if got := TokenWidthPct("Arial"); got != 100 {
		t.Errorf("TokenWidthPct(Arial) = %d, want 100", got)
	}
	if got := TokenWidthPct("Segoe UI"); got != AtomicTokenWidthPct {
		t.Errorf("TokenWidthPct(Segoe UI) = %d, want %d", got, AtomicTokenWidthPct)
	}
	if got := AtomicTokenWidthPt("Segoe UI", 100); got != 80 {
		t.Errorf("AtomicTokenWidthPt(Segoe UI, 100) = %v, want 80", got)
	}
}
