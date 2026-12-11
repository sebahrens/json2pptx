package onboard

import (
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPlanPagesCoversEveryLayoutOnceAndPages(t *testing.T) {
	path, names := largeTemplate(t, nil)
	d, ls := draftFile(t, path, nil)
	s := Sheet{Draft: d, Layouts: ls}
	pages := s.planPages(3, 340, 1000)
	if len(pages) < 2 {
		t.Fatalf("%d layouts fit one page of 1000 px: %d pages", len(names), len(pages))
	}
	seen := map[string]int{}
	for pi, p := range pages {
		h := pageTitleH
		for i, r := range p {
			h += r.height(340)
			if r.heading != "" && i == len(p)-1 {
				t.Errorf("page %d ends with a heading %q", pi+1, r.heading)
			}
			for _, id := range r.ids {
				seen[id]++
			}
		}
		if h > 1000 {
			t.Errorf("page %d is %d px, over the 1000 px bound", pi+1, h)
		}
	}
	for _, l := range ls {
		if seen[l.ID] != 1 {
			t.Errorf("layout %s appears %d times in the pages", l.ID, seen[l.ID])
		}
	}
}

func TestSlotLabelsNeverOverlapAndStayInsideTheThumbnail(t *testing.T) {
	fc, err := loadFaces()
	if err != nil {
		t.Fatal(err)
	}
	path, _ := largeTemplate(t, nil)
	d, ls := draftFile(t, path, nil)
	s := Sheet{Draft: d, Layouts: ls}
	thumb := image.Rect(0, 0, 520, 292)
	for i := range ls {
		sl := s.placeSlots(fc, &ls[i], thumb)
		for a := range sl {
			if !sl[a].label.In(thumb) {
				t.Errorf("%s: label %q leaves the thumbnail: %v", ls[i].ID, sl[a].text, sl[a].label)
			}
			for b := a + 1; b < len(sl); b++ {
				if sl[a].label.Overlaps(sl[b].label) {
					t.Errorf("%s: labels %q and %q overlap", ls[i].ID, sl[a].text, sl[b].text)
				}
			}
		}
	}
}

func TestRenderPagesWritesLabelledPNGsWithPreviews(t *testing.T) {
	ls := synth()
	d := Build(Input{Layouts: ls})
	dir := t.TempDir()
	// A solid red preview: it must show through inside the thumbnail.
	red := image.NewRGBA(image.Rect(0, 0, 160, 90))
	draw.Draw(red, red.Bounds(), image.NewUniform(color.RGBA{255, 0, 0, 255}), image.Point{}, draw.Src)
	f, err := os.Create(filepath.Join(dir, "p.png"))
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, red); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()
	s := Sheet{Draft: d, Layouts: ls, Previews: map[string]string{"slideLayout1": "p.png"}, PreviewFailed: map[string]string{"slideLayout7": "boom"}}
	pages, err := s.RenderPages(dir, PageOptions{BaseDir: dir, MaxH: 700})
	if err != nil {
		t.Fatal(err)
	}
	if len(pages) < 2 {
		t.Fatalf("pages = %v, want the 7 layouts split over several pages", pages)
	}
	reds := 0
	for _, p := range pages {
		fh, err := os.Open(filepath.Join(dir, p))
		if err != nil {
			t.Fatal(err)
		}
		img, err := png.Decode(fh)
		_ = fh.Close()
		if err != nil {
			t.Fatalf("%s: %v", p, err)
		}
		b := img.Bounds()
		for y := b.Min.Y; y < b.Max.Y; y += 4 {
			for x := b.Min.X; x < b.Max.X; x += 4 {
				if r, g, bl, _ := img.At(x, y).RGBA(); r > 0xe000 && g < 0x2000 && bl < 0x2000 {
					reds++
				}
			}
		}
	}
	if reds == 0 {
		t.Error("the rendered preview is not part of any page")
	}
	s.Pages = pages
	if !strings.Contains(s.HTML(), "sheet-01.png") || !strings.Contains(s.Markdown(), "(sheet-01.png)") {
		t.Error("the HTML and Markdown index do not link the PNG pages")
	}
}
