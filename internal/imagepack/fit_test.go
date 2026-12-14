package imagepack

import (
	"image"
	"image/jpeg"
	"os"
	"path/filepath"
	"testing"
)

func writeSizedJPEG(t *testing.T, path string, w, h int) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	if err := jpeg.Encode(f, image.NewGray(image.Rect(0, 0, w, h)), nil); err != nil {
		t.Fatal(err)
	}
}

func TestParseAspect(t *testing.T) {
	for in, want := range map[string]float64{"16:9": 16.0 / 9, " 3 : 2 ": 1.5, "1.78": 1.78, "1": 1} {
		got, ok := ParseAspect(in)
		if !ok || got < want-1e-9 || got > want+1e-9 {
			t.Errorf("ParseAspect(%q) = %v, %v; want %v", in, got, ok, want)
		}
	}
	for _, bad := range []string{"", "x", "0:5", "5:0", "-1", "1:2:3", "a:b"} {
		if _, ok := ParseAspect(bad); ok {
			t.Errorf("ParseAspect(%q) should fail", bad)
		}
	}
}

// installFitPack writes a pack of two real JPEGs (3:1 and square) and two
// SVG stand-ins: one with a manifest aspect, one without.
func installFitPack(t *testing.T) []string {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "demo")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	writeSizedJPEG(t, filepath.Join(dir, "wide.jpg"), 300, 100)
	writeSizedJPEG(t, filepath.Join(dir, "square.jpg"), 100, 100)
	if err := os.WriteFile(filepath.Join(dir, "logo.svg"), []byte("<svg/>"), 0o644); err != nil {
		t.Fatal(err)
	}
	manifest := `{"images":[
 {"name":"wide","file":"wide.jpg"},
 {"name":"square","file":"square.jpg","aspect":"9:16"},
 {"name":"logo","file":"logo.svg","aspect":"2:1"},
 {"name":"mystery","file":"logo.svg"}]}`
	if err := os.WriteFile(filepath.Join(dir, ManifestName), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	return []string{root}
}

func TestRankForOrdersByCoverDiscard(t *testing.T) {
	roots := installFitPack(t)
	// A 3:1 strip slot: wide.jpg fits exactly; the file wins over the manifest
	// aspect for square.jpg; logo.svg uses its manifest aspect.
	fits, _, err := RankFor("demo", nil, 3, roots)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]int{}
	var order []string
	for _, f := range fits {
		got[f.Entry.Name] = f.DiscardPct
		order = append(order, f.Entry.Name)
	}
	if got["wide"] != 0 {
		t.Errorf("wide in a 3:1 slot discards %d%%, want 0", got["wide"])
	}
	if got["square"] != 67 { // 1:1 into 3:1 keeps a third of the height
		t.Errorf("square discards %d%%, want 67 (file aspect, not the manifest's 9:16)", got["square"])
	}
	if got["logo"] != 33 { // 2:1 into 3:1
		t.Errorf("logo discards %d%%, want 33 (manifest aspect)", got["logo"])
	}
	if got["mystery"] != -1 {
		t.Errorf("unknown aspect discards %d, want -1", got["mystery"])
	}
	want := []string{"wide", "logo", "square", "mystery"}
	for i := range want {
		if order[i] != want[i] {
			t.Fatalf("order = %v, want %v", order, want)
		}
	}
}

func TestBestForAcrossPacksSkipsUnknownAndLimits(t *testing.T) {
	roots := installFitPack(t)
	best := BestFor(1, 2, roots)
	if len(best) != 2 || best[0].Ref() != "demo:square" {
		t.Fatalf("BestFor(1,2) = %+v", best)
	}
	for _, f := range BestFor(1, 10, roots) {
		if f.Entry.Name == "mystery" {
			t.Error("an image of unknown aspect must never be suggested")
		}
	}
	if got := BestFor(1, 3, nil); len(got) != 0 {
		t.Errorf("no roots: %v", got)
	}
}
