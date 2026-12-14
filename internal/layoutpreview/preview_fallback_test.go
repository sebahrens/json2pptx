//go:build unix

package layoutpreview

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Fakes for go-slide-creator-420xj: ImageMagick that cannot read the PDF (no
// Ghostscript, a security policy, a folder it cannot write) and a pdftoppm that
// can. Each answers --version for the cache-identity probe.
const (
	fakeMagickFails = `#!/bin/sh
if [ "$1" = "--version" ]; then echo "fake 1.0"; exit 0; fi
echo "magick: unable to open image '$FAKE_PNG_OUT': No such file or directory" >&2
exit 1
`
	// pdftoppm -f N -l N -r DPI -png -singlefile <pdf> <prefix> writes <prefix>.png.
	fakePdftoppmWritesPNG = `#!/bin/sh
if [ "$1" = "--version" ] || [ "$1" = "-v" ]; then echo "fake 1.0"; exit 0; fi
for last; do :; done
cp "$FAKE_PNG" "$last.png"
`
)

func installRasterizers(t *testing.T, magick string, pdftoppm string) {
	t.Helper()
	bin := t.TempDir()
	png1 := filepath.Join(t.TempDir(), "one.png")
	f, err := os.Create(png1)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()
	for name, body := range map[string]string{"soffice": fakeOfficeWritesPDF, "magick": magick, "pdftoppm": pdftoppm} {
		if body == "" {
			continue
		}
		path := filepath.Join(bin, name)
		if err := os.WriteFile(path, []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
		t.Setenv(map[string]string{"soffice": "JSON2PPTX_SOFFICE", "magick": "JSON2PPTX_MAGICK", "pdftoppm": "JSON2PPTX_PDFTOPPM"}[name], path)
	}
	if magick == "" {
		t.Setenv("JSON2PPTX_MAGICK", filepath.Join(bin, "no-such-magick"))
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+"/bin"+string(os.PathListSeparator)+"/usr/bin")
	t.Setenv("FAKE_PNG", png1)
}

// When ImageMagick fails on the PDF, the layout previews are drawn by pdftoppm
// rather than lost: a kent-sized template (126 layouts) used to end with "no
// sheet: rasterize layout slideLayout7 (page 1): exit status 1: magick: unable
// to open image".
func TestGenerateContextFallsBackToPdftoppmWhenImageMagickFails(t *testing.T) {
	templatePath, analysis := hungPreviewFixture(t)
	installRasterizers(t, fakeMagickFails, fakePdftoppmWritesPNG)
	cache := t.TempDir()
	res, err := GenerateContext(t.Context(), templatePath, analysis, &Options{CacheDir: cache})
	if err != nil || res == nil {
		t.Fatalf("GenerateContext = %v, %v; want previews from pdftoppm", res, err)
	}
	if len(res.Paths) == 0 {
		t.Fatal("no previews")
	}
	for id, p := range res.Paths {
		if st, err := os.Stat(p); err != nil || st.Size() == 0 || !strings.HasPrefix(p, cache) {
			t.Errorf("preview of %s = %q: %v", id, p, err)
		}
	}
}

// With no ImageMagick installed at all, pdftoppm alone is enough.
func TestGenerateContextNeedsOnlyPdftoppmWhenImageMagickIsMissing(t *testing.T) {
	templatePath, analysis := hungPreviewFixture(t)
	installRasterizers(t, "", fakePdftoppmWritesPNG)
	res, err := GenerateContext(t.Context(), templatePath, analysis, &Options{CacheDir: t.TempDir()})
	if err != nil || res == nil || len(res.Paths) == 0 {
		t.Fatalf("GenerateContext = %v, %v; want previews from pdftoppm alone", res, err)
	}
}

// Both rasterizers failing still reports an error naming both.
func TestGenerateContextReportsBothRasterizersWhenBothFail(t *testing.T) {
	templatePath, analysis := hungPreviewFixture(t)
	failing := "#!/bin/sh\nif [ \"$1\" = \"--version\" ]; then echo fake; exit 0; fi\necho 'poppler: cannot read' >&2\nexit 1\n"
	installRasterizers(t, fakeMagickFails, failing)
	_, err := GenerateContext(t.Context(), templatePath, analysis, &Options{CacheDir: t.TempDir()})
	if err == nil || !strings.Contains(err.Error(), "poppler: cannot read") || !strings.Contains(err.Error(), "ImageMagick failed first") {
		t.Fatalf("error = %v; want both rasterizers named", err)
	}
}
