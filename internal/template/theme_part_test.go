package template

import (
	"archive/zip"
	"bytes"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

type themeFixtureEntry struct {
	name string
	data []byte
}

// themeFixture copies midnight-blue, lets mutate rewrite its ordered part list,
// and opens the result.
func themeFixture(t *testing.T, mutate func([]themeFixtureEntry) []themeFixtureEntry) (*Reader, []byte) {
	t.Helper()
	base, err := os.ReadFile(filepath.Join("..", "..", "templates", "midnight-blue.pptx"))
	if err != nil {
		t.Fatal(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(base), int64(len(base)))
	if err != nil {
		t.Fatal(err)
	}
	var entries []themeFixtureEntry
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil {
			t.Fatal(err)
		}
		entries = append(entries, themeFixtureEntry{f.Name, data})
	}
	entries = mutate(entries)
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, e := range entries {
		w, err := zw.Create(e.name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(e.data); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "fixture.pptx")
	if err := os.WriteFile(path, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	r, err := OpenTemplate(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Close() })
	return r, buf.Bytes()
}

func entryData(entries []themeFixtureEntry, name string) []byte {
	for _, e := range entries {
		if e.name == name {
			return e.data
		}
	}
	return nil
}

// A decoy theme stored before the master's own theme in the zip (a notes-master
// theme, say) must not be read as the deck theme, by validate or by render
// (go-slide-creator-m6wue).
func TestThemeFollowsMasterRelationshipNotZipOrder(t *testing.T) {
	orig, _ := themeFixture(t, func(e []themeFixtureEntry) []themeFixtureEntry { return e })
	want := ParseTheme(orig)

	r, raw := themeFixture(t, func(entries []themeFixtureEntry) []themeFixtureEntry {
		real := entryData(entries, "ppt/theme/theme1.xml")
		decoy := bytes.ReplaceAll(real, []byte(`<a:dk1><a:srgbClr val="000000"/>`), []byte(`<a:dk1><a:srgbClr val="FF0000"/>`))
		decoy = bytes.Replace(decoy, []byte(`name="Midnight Blue"`), []byte(`name="Notes Theme"`), 1)
		var out []themeFixtureEntry
		for _, e := range entries {
			switch e.name {
			case "ppt/theme/theme1.xml":
				out = append(out, themeFixtureEntry{e.name, decoy}, themeFixtureEntry{"ppt/theme/theme2.xml", real})
			case "ppt/slideMasters/_rels/slideMaster1.xml.rels":
				e.data = bytes.ReplaceAll(e.data, []byte("../theme/theme1.xml"), []byte("../theme/theme2.xml"))
				out = append(out, e)
			default:
				out = append(out, e)
			}
		}
		return out
	})

	got := ParseTheme(r)
	if got.Name != want.Name || !sameThemeValues(got, want) {
		t.Fatalf("ParseTheme read the decoy: got %q %v, want %q %v", got.Name, got.Colors, want.Name, want.Colors)
	}
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	if z := ParseThemeFromZip(zr); z.Name != want.Name || !sameThemeValues(z, want) {
		t.Fatalf("ParseThemeFromZip read the decoy: got %q, want %q", z.Name, want.Name)
	}
	if checks, ok := checkThemeSource(r); !ok {
		t.Fatalf("checkThemeSource failed: %+v", checks)
	}
}

// Two masters on different themes: the engine reads the primary master's theme
// for every layout, so conformance must say so.
func TestConformanceWarnsWhenMastersReferenceDifferentThemes(t *testing.T) {
	r, _ := themeFixture(t, func(entries []themeFixtureEntry) []themeFixtureEntry {
		real := entryData(entries, "ppt/theme/theme1.xml")
		other := bytes.ReplaceAll(real, []byte(`<a:dk1><a:srgbClr val="000000"/>`), []byte(`<a:dk1><a:srgbClr val="FF0000"/>`))
		master := entryData(entries, "ppt/slideMasters/slideMaster1.xml")
		rels := bytes.ReplaceAll(entryData(entries, "ppt/slideMasters/_rels/slideMaster1.xml.rels"), []byte("../theme/theme1.xml"), []byte("../theme/theme2.xml"))
		return append(entries,
			themeFixtureEntry{"ppt/theme/theme2.xml", other},
			themeFixtureEntry{"ppt/slideMasters/slideMaster2.xml", master},
			themeFixtureEntry{"ppt/slideMasters/_rels/slideMaster2.xml.rels", rels},
		)
	})
	checks, _ := checkThemeSource(r)
	for _, c := range checks {
		if c.Check == "Theme: all slide masters share one theme" {
			if c.Status != ConformanceStatusWarn || !strings.Contains(c.Detail, "slideMaster2.xml -> ppt/theme/theme2.xml") {
				t.Fatalf("unexpected check: %+v", c)
			}
			return
		}
	}
	t.Fatalf("no shared-theme WARN in %+v", checks)
}

// A dark master (bg1=dk1, tx1=lt1) is resolved with inverted colours; conformance
// must say so, and the shipped light masters must stay clean (go-slide-creator-xuqbu).
func TestConformanceWarnsOnNonIdentityMasterClrMap(t *testing.T) {
	clean, _ := themeFixture(t, func(e []themeFixtureEntry) []themeFixtureEntry { return e })
	if c := checkMasterColorMap(clean); len(c) != 1 || c[0].Status != ConformanceStatusPass {
		t.Fatalf("identity master flagged: %+v", c)
	}
	dark, _ := themeFixture(t, func(entries []themeFixtureEntry) []themeFixtureEntry {
		for i := range entries {
			if entries[i].name == "ppt/slideMasters/slideMaster1.xml" {
				entries[i].data = regexp.MustCompile(`<p:clrMap [^>]*/>`).ReplaceAll(entries[i].data,
					[]byte(`<p:clrMap bg1="dk1" tx1="lt1" bg2="dk2" tx2="lt2" accent1="accent1" accent2="accent2" accent3="accent3" accent4="accent4" accent5="accent5" accent6="accent6" hlink="hlink" folHlink="folHlink"/>`))
			}
		}
		return entries
	})
	c := checkMasterColorMap(dark)
	if len(c) != 1 || c[0].Status != ConformanceStatusWarn || !strings.Contains(c[0].Detail, "tx1=lt1") || !strings.Contains(c[0].Detail, "bg1=dk1") {
		t.Fatalf("dark master not flagged: %+v", c)
	}
}
