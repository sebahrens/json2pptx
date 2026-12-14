package tools

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
)

// fakeHost builds a Finder whose filesystem is the given set of executable
// paths; PATH names resolve through pathHits.
func fakeHost(goos string, env map[string]string, pathHits map[string]string, files ...string) *Finder {
	have := map[string]bool{}
	for _, p := range files {
		have[p] = true
	}
	return &Finder{
		GOOS:   goos,
		Getenv: func(k string) string { return env[k] },
		LookPath: func(name string) (string, error) {
			if p, ok := pathHits[name]; ok {
				return p, nil
			}
			if have[name] {
				return name, nil
			}
			return "", errors.New("not found")
		},
		Glob: func(pattern string) ([]string, error) {
			var out []string
			for p := range have {
				if ok, _ := filepath.Match(strings.ReplaceAll(pattern, `\`, "/"), strings.ReplaceAll(p, `\`, "/")); ok {
					out = append(out, p)
				}
			}
			return out, nil
		},
		Exists: func(p string) bool { return have[p] },
	}
}

func TestEnvOverrideWinsOverPath(t *testing.T) {
	f := fakeHost("linux", map[string]string{"JSON2PPTX_SOFFICE": "/opt/custom/soffice"},
		map[string]string{"soffice": "/usr/bin/soffice"}, "/opt/custom/soffice")
	got, err := f.Find(Soffice)
	if err != nil || got != "/opt/custom/soffice" {
		t.Fatalf("Find = %q, %v; want the override", got, err)
	}
}

func TestBrokenEnvOverrideIsAnError(t *testing.T) {
	f := fakeHost("linux", map[string]string{"JSON2PPTX_MAGICK": "/nope/magick"},
		map[string]string{"magick": "/usr/bin/magick"})
	_, err := f.Find(Magick)
	var nf *NotFoundError
	if !errors.As(err, &nf) || nf.Override != "/nope/magick" {
		t.Fatalf("want NotFoundError naming the override, got %v", err)
	}
	if !strings.Contains(err.Error(), "JSON2PPTX_MAGICK") {
		t.Errorf("error must name the variable: %v", err)
	}
}

func TestSofficePathOrderPrefersLibreofficeThenSoffice(t *testing.T) {
	f := fakeHost("linux", nil, map[string]string{"libreoffice": "/usr/bin/libreoffice", "soffice": "/usr/bin/soffice"})
	if got, _ := f.Find(Soffice); got != "/usr/bin/libreoffice" {
		t.Errorf("got %q", got)
	}
	f = fakeHost("linux", nil, map[string]string{"soffice": "/usr/bin/soffice"})
	if got, _ := f.Find(Soffice); got != "/usr/bin/soffice" {
		t.Errorf("got %q", got)
	}
}

func TestWindowsLibreOfficeUnderProgramFiles(t *testing.T) {
	soffice := `C:\Program Files\LibreOffice\program\soffice.exe`
	f := fakeHost("windows", map[string]string{"ProgramFiles": `C:\Program Files`}, nil, soffice)
	got, err := f.Find(Soffice)
	if err != nil || got != soffice {
		t.Fatalf("Find = %q, %v; want %q", got, err, soffice)
	}
}

func TestWindowsPicksNewestVersionedImageMagick(t *testing.T) {
	old := `C:\Program Files\ImageMagick-7.1.1-Q16\magick.exe`
	newer := `C:\Program Files\ImageMagick-7.1.2-Q16\magick.exe`
	f := fakeHost("windows", map[string]string{"ProgramFiles": `C:\Program Files`}, nil, old, newer)
	if got, err := f.Find(Magick); err != nil || got != newer {
		t.Fatalf("Find = %q, %v; want %q", got, err, newer)
	}
}

func TestWindowsNeverAcceptsSystem32Convert(t *testing.T) {
	sys := `C:\Windows\System32\convert.exe`
	f := fakeHost("windows", nil, map[string]string{"convert": sys}, sys)
	_, err := f.Find(Magick)
	if err == nil {
		t.Fatal("System32 convert.exe was accepted as ImageMagick")
	}
}

func TestWindowsConvertBesideMagickIsAccepted(t *testing.T) {
	dir := `C:\tools\im`
	f := fakeHost("windows", nil, map[string]string{"convert": dir + `\convert.exe`}, dir+`\identify.exe`)
	got, err := f.Find(Magick)
	if err != nil || got != dir+`\convert.exe` {
		t.Fatalf("Find = %q, %v", got, err)
	}
}

func TestWindowsScoopShim(t *testing.T) {
	shim := `C:\Users\me\scoop\shims\pdftoppm.exe`
	f := fakeHost("windows", map[string]string{"USERPROFILE": `C:\Users\me`}, nil, shim)
	if got, err := f.Find(Pdftoppm); err != nil || got != shim {
		t.Fatalf("Find = %q, %v", got, err)
	}
}

func TestWindowsPopplerAndSvgTools(t *testing.T) {
	env := map[string]string{"LOCALAPPDATA": `C:\Users\me\AppData\Local`}
	base := `C:\Users\me\AppData\Local\Programs`
	want := map[Tool]string{
		Pdftoppm: base + `\poppler-24.08.0\Library\bin\pdftoppm.exe`,
		Rsvg:     base + `\librsvg-2.58\bin\rsvg-convert.exe`,
		Resvg:    base + `\resvg\resvg.exe`,
		Inkscape: base + `\Inkscape\bin\inkscape.exe`,
	}
	var files []string
	for _, p := range want {
		files = append(files, p)
	}
	f := fakeHost("windows", env, nil, files...)
	for tool, p := range want {
		if got, err := f.Find(tool); err != nil || got != p {
			t.Errorf("%s: Find = %q, %v; want %q", tool, got, err, p)
		}
	}
}

func TestMacHomebrewAndAppBundle(t *testing.T) {
	f := fakeHost("darwin", nil, nil, "/opt/homebrew/bin/pdftoppm", "/Applications/LibreOffice.app/Contents/MacOS/soffice")
	if got, err := f.Find(Pdftoppm); err != nil || got != "/opt/homebrew/bin/pdftoppm" {
		t.Errorf("pdftoppm: %q, %v", got, err)
	}
	if got, err := f.Find(Soffice); err != nil || !strings.HasSuffix(got, "LibreOffice.app/Contents/MacOS/soffice") {
		t.Errorf("soffice: %q, %v", got, err)
	}
}

func TestLinuxLibreOfficeProgramDirAndSnap(t *testing.T) {
	f := fakeHost("linux", map[string]string{"HOME": "/home/u"}, nil, "/opt/libreoffice7.6/program/soffice", "/snap/bin/magick")
	if got, err := f.Find(Soffice); err != nil || got != "/opt/libreoffice7.6/program/soffice" {
		t.Errorf("soffice: %q, %v", got, err)
	}
	if got, err := f.Find(Magick); err != nil || got != "/snap/bin/magick" {
		t.Errorf("magick: %q, %v", got, err)
	}
}

func TestNotFoundListsWhatWasSearched(t *testing.T) {
	f := fakeHost("windows", map[string]string{"ProgramFiles": `C:\Program Files`}, nil)
	_, err := f.Find(Soffice)
	var nf *NotFoundError
	if !errors.As(err, &nf) {
		t.Fatalf("want NotFoundError, got %v", err)
	}
	msg := err.Error()
	for _, want := range []string{"PATH:soffice", `C:\Program Files\LibreOffice*\program\soffice.exe`, "JSON2PPTX_SOFFICE"} {
		if !strings.Contains(msg, want) {
			t.Errorf("error %q lacks %q", msg, want)
		}
	}
}

func TestNoWellKnownSkipsLocations(t *testing.T) {
	f := fakeHost("darwin", nil, nil, "/opt/homebrew/bin/magick")
	f.NoWellKnown = true
	if _, err := f.Find(Magick); err == nil {
		t.Error("well-known location used despite NoWellKnown")
	}
}

func TestPDFRasterizerOrder(t *testing.T) {
	all := map[string]string{"pdftoppm": "/b/pdftoppm", "magick": "/b/magick", "convert": "/b/convert"}
	p, kind, err := fakeHost("linux", nil, all).PDFRasterizer()
	if err != nil || kind != RasterPdftoppm || p != "/b/pdftoppm" {
		t.Errorf("all present: %q %v %v", p, kind, err)
	}
	delete(all, "pdftoppm")
	if _, kind, _ = fakeHost("linux", nil, all).PDFRasterizer(); kind != RasterMagick {
		t.Errorf("kind = %v, want magick before convert", kind)
	}
	delete(all, "magick")
	if _, kind, _ = fakeHost("linux", nil, all).PDFRasterizer(); kind != RasterConvert {
		t.Errorf("kind = %v, want convert", kind)
	}
	delete(all, "convert")
	if _, _, err = fakeHost("linux", nil, all).PDFRasterizer(); !errors.Is(err, ErrNoRasterizer) {
		t.Errorf("err = %v, want ErrNoRasterizer", err)
	}
}

func TestPDFRasterizerHonoursBrokenOverride(t *testing.T) {
	f := fakeHost("linux", map[string]string{"JSON2PPTX_PDFTOPPM": "/nope"}, map[string]string{"magick": "/b/magick"})
	if _, _, err := f.PDFRasterizer(); err == nil {
		t.Error("a broken JSON2PPTX_PDFTOPPM must not fall through to ImageMagick silently")
	}
}

func TestIsConvert(t *testing.T) {
	for in, want := range map[string]bool{"/usr/bin/convert": true, `C:\x\CONVERT.EXE`: true, "/usr/bin/magick": false} {
		if IsConvert(in) != want {
			t.Errorf("IsConvert(%q) = %v", in, !want)
		}
	}
}
