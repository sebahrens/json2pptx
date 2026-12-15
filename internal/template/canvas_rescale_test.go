package template

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/testutil"
)

// doubledSlideTemplate derives from midnight-blue a template whose slide size
// is twice as large while its masters and layouts keep their own geometry:
// layouts drawn for a canvas half the size of the slide.
func doubledSlideTemplate(t *testing.T) string {
	t.Helper()
	src := filepath.Join("..", "..", "templates", "midnight-blue.pptx")
	files, _ := testutil.ReadZipOrdered(t, src)
	pres := string(files["ppt/presentation.xml"])
	const old = `<p:sldSz cx="12192000" cy="6858000"/>`
	if !strings.Contains(pres, old) {
		t.Skipf("midnight-blue slide size changed; fixture anchor %q not found", old)
	}
	files["ppt/presentation.xml"] = []byte(strings.Replace(pres, old, `<p:sldSz cx="24384000" cy="13716000"/>`, 1))
	parts := make(map[string]string, len(files))
	for name, data := range files {
		parts[name] = string(data)
	}
	out := filepath.Join(t.TempDir(), "doubled.pptx")
	if err := os.WriteFile(out, testutil.ZipBytes(t, parts), 0o600); err != nil {
		t.Fatal(err)
	}
	return out
}

// TestOpenTemplateRescalesSmallCanvasLayouts covers go-slide-creator-mo1hc:
// layouts drawn for half the slide size are read at the slide's scale, so the
// frames the engine builds content in fill the slide.
func TestOpenTemplateRescalesSmallCanvasLayouts(t *testing.T) {
	orig, err := OpenTemplate(filepath.Join("..", "..", "templates", "midnight-blue.pptx"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = orig.Close() }()
	if orig.CanvasRescale() != nil {
		t.Fatal("a template that fits its slide must not be rescaled")
	}
	want, err := ParseLayouts(orig)
	if err != nil {
		t.Fatal(err)
	}

	r, err := OpenTemplate(doubledSlideTemplate(t))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r.Close() }()
	info := r.CanvasRescale()
	if info == nil {
		t.Fatal("layouts drawn for half the slide size were not detected")
	}
	if info.ScaleX() != 2 || info.ScaleY() != 2 {
		t.Errorf("scale = %.2f x %.2f, want 2 x 2", info.ScaleX(), info.ScaleY())
	}
	got, err := ParseLayouts(r)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(want) {
		t.Fatalf("layouts = %d, want %d", len(got), len(want))
	}
	checked := 0
	for i := range want {
		for j := range want[i].Placeholders {
			w, g := want[i].Placeholders[j].Bounds, got[i].Placeholders[j].Bounds
			if w.Width == 0 {
				continue
			}
			checked++
			if abs64(g.X-2*w.X) > 2 || abs64(g.Y-2*w.Y) > 2 || abs64(g.Width-2*w.Width) > 2 || abs64(g.Height-2*w.Height) > 2 {
				t.Errorf("layout %s placeholder %s: bounds %+v, want twice %+v", want[i].ID, want[i].Placeholders[j].ID, g, w)
			}
		}
	}
	if checked == 0 {
		t.Fatal("no placeholder bounds compared")
	}
}
