package template

import (
	"archive/zip"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

// twoDesignTemplate copies atlas-multimaster with the theme of its accent
// master redrawn in other accent colours: a template of two designs.
func twoDesignTemplate(t *testing.T) string {
	t.Helper()
	src, err := zip.OpenReader("../../templates/atlas-multimaster.pptx")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = src.Close() }()
	path := filepath.Join(t.TempDir(), "two-design.pptx")
	out, err := os.Create(path) // #nosec G304 -- test temp dir
	if err != nil {
		t.Fatal(err)
	}
	w := zip.NewWriter(out)
	accent := regexp.MustCompile(`(<a:accent1>\s*<a:srgbClr val=")[0-9A-Fa-f]{6}`)
	for _, f := range src.File {
		r, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(r)
		if err != nil {
			t.Fatal(err)
		}
		_ = r.Close()
		if f.Name == "ppt/theme/theme3.xml" {
			changed := accent.ReplaceAll(data, []byte("${1}00B050"))
			if string(changed) == string(data) {
				t.Fatal("theme3 accent1 not found")
			}
			data = changed
		}
		dst, err := w.Create(f.Name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := dst.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if err := out.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

func offDesignByMaster(t *testing.T, path string) map[int]int {
	t.Helper()
	r, err := OpenTemplate(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r.Close() }()
	layouts, err := ParseLayouts(r)
	if err != nil {
		t.Fatal(err)
	}
	off := map[int]int{}
	for i := range layouts {
		if layouts[i].OffDesign {
			off[layouts[i].MasterNumber()]++
		}
	}
	return off
}

func TestOffDesignMastersShipped(t *testing.T) {
	for _, name := range []string{"atlas-multimaster", "harbor-artwork", "midnight-blue", "studio-rail", "warm-coral"} {
		if off := offDesignByMaster(t, "../../templates/"+name+".pptx"); len(off) != 0 {
			t.Errorf("%s: masters of one design marked off-design: %v", name, off)
		}
	}
}

func TestOffDesignMastersTwoDesigns(t *testing.T) {
	off := offDesignByMaster(t, twoDesignTemplate(t))
	if off[3] == 0 || len(off) != 1 {
		t.Errorf("off-design layouts per master = %v, want only the redrawn master 3", off)
	}
}
