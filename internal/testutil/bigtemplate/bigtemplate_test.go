package bigtemplate

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"io"
	"regexp"
	"strings"
	"testing"
)

func readParts(t *testing.T, data []byte) (map[string]string, []string) {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	parts := map[string]string{}
	var order []string
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil {
			t.Fatal(err)
		}
		parts[f.Name] = string(b)
		order = append(order, f.Name)
	}
	return parts, order
}

func TestBuildIsDeterministicAndSmall(t *testing.T) {
	a := MustBuild(t, DefaultOptions())
	b := MustBuild(t, DefaultOptions())
	if a.Hash() != b.Hash() {
		t.Fatal("two builds differ")
	}
	if len(a.Layouts) != 66 {
		t.Fatalf("layouts = %d, want 66", len(a.Layouts))
	}
	if len(a.Bytes) > 150<<10 {
		t.Errorf("fixture is %d bytes; it must stay small", len(a.Bytes))
	}
	t.Logf("%d layouts, %d bytes, sha256 %s", len(a.Layouts), len(a.Bytes), a.Hash())
}

func TestBuildCountsAndPins(t *testing.T) {
	for _, n := range []int{60, 66, 90} {
		o := DefaultOptions()
		o.Layouts = n
		f := MustBuild(t, o)
		parts, _ := readParts(t, f.Bytes)
		got := 0
		for name := range parts {
			if regexp.MustCompile(`^ppt/slideLayouts/slideLayout\d+\.xml$`).MatchString(name) {
				got++
			}
		}
		if got != n || len(f.Layouts) != n {
			t.Errorf("Layouts=%d built %d layout parts and %d specs", n, got, len(f.Layouts))
		}
	}
	f := MustBuild(t, DefaultOptions())
	if f.ByKey("comparison").ID != "slideLayout50" || f.ByKey("title-only-space").ID != "slideLayout10" {
		t.Errorf("pins not applied: comparison=%s title-only-space=%s", f.ByKey("comparison").ID, f.ByKey("title-only-space").ID)
	}
	o := DefaultOptions()
	o.ShuffleNumbers, o.Pin = false, nil
	if got := MustBuild(t, o).ByKey("title-slide").ID; got != "slideLayout1" {
		t.Errorf("unshuffled first layout = %s", got)
	}
}

func TestZipOrderAndNumberingAreIndependentToggles(t *testing.T) {
	sorted := DefaultOptions()
	sorted.ShuffleZip = false
	a, b := MustBuild(t, DefaultOptions()), MustBuild(t, sorted)
	pa, oa := readParts(t, a.Bytes)
	pb, ob := readParts(t, b.Bytes)
	if strings.Join(oa, ",") == strings.Join(ob, ",") {
		t.Error("ShuffleZip changed nothing about the archive order")
	}
	if len(pa) != len(pb) {
		t.Fatalf("part counts differ: %d vs %d", len(pa), len(pb))
	}
	for name, data := range pa {
		if pb[name] != data {
			t.Errorf("part %s differs between archive orders", name)
		}
	}
	if a.ByKey("one-content").ID != b.ByKey("one-content").ID {
		t.Error("ShuffleZip must not renumber layouts")
	}
}

var (
	reName = regexp.MustCompile(`<p:cNvPr id="\d+" name="([^"]*)"/><p:cNvSpPr><a:spLocks noGrp="1"/>`)
	reLay  = regexp.MustCompile(`slideLayout\d+\.xml$`)
)

// The fixture carries the traits it exists for.
func TestFixtureTraits(t *testing.T) {
	f := MustBuild(t, DefaultOptions())
	parts, _ := readParts(t, f.Bytes)
	for name, data := range parts {
		if strings.HasSuffix(name, ".xml") || strings.HasSuffix(name, ".rels") {
			dec := xml.NewDecoder(strings.NewReader(data))
			for {
				if _, err := dec.Token(); err == io.EOF {
					break
				} else if err != nil {
					t.Errorf("%s is not well-formed: %v", name, err)
					break
				}
			}
		}
	}
	var all strings.Builder
	dupName, emptyName, trailing, rotated := false, false, false, false
	for name, data := range parts {
		if !reLay.MatchString(name) || strings.Contains(name, "_rels") {
			continue
		}
		all.WriteString(data)
		seen := map[string]bool{}
		for _, m := range reName.FindAllStringSubmatch(data, -1) {
			if m[1] == "" {
				emptyName = true
			}
			if seen[m[1]] && m[1] != "" {
				dupName = true
			}
			seen[m[1]] = true
		}
		if strings.Contains(data, `<p:cSld name="Title Only Quiet ">`) {
			trailing = true
		}
		if strings.Contains(data, `rot="300000"`) {
			rotated = true
		}
	}
	for label, ok := range map[string]bool{"duplicated placeholder names": dupName, "empty placeholder names": emptyName, "trailing-space layout name": trailing, "rotated placeholder": rotated} {
		if !ok {
			t.Errorf("fixture lacks %s", label)
		}
	}
	for _, want := range []string{`<p:bgRef idx="1001">`, `<a:gradFill>`, `<a:blipFill dpi="0"`, `<a:overrideClrMapping`, `type="pic"`, `type="tbl"`, `type="chart"`, `type="sldNum"`, `type="ctrTitle"`, `CONFIDENTIAL`} {
		if !strings.Contains(all.String(), want) {
			t.Errorf("no layout contains %s", want)
		}
	}
	for _, name := range []string{"ppt/slideMasters/slideMaster2.xml", "ppt/theme/theme2.xml", "ppt/media/orphan-art.png", "ppt/media/layout-photo.png", "ppt/go-slide-creator-metadata.json"} {
		if _, ok := parts[name]; !ok {
			t.Errorf("fixture lacks %s", name)
		}
	}
	pres := parts["ppt/presentation.xml"]
	if !strings.Contains(pres, "p14:sectionLst") || !strings.Contains(pres, "<p:custShow ") {
		t.Error("presentation.xml lacks the sections or the custom show")
	}
	if !strings.Contains(parts["ppt/go-slide-creator-metadata.json"], `"layout_hints"`) {
		t.Error("metadata lacks layout_hints")
	}

	off := DefaultOptions()
	off.SampleSlides, off.Sections, off.CustomShow, off.OrphanMedia, off.SecondMaster, off.Hints = false, false, false, false, false, false
	bare, _ := readParts(t, MustBuild(t, off).Bytes)
	if strings.Contains(bare["ppt/presentation.xml"], "sectionLst") || strings.Contains(bare["ppt/presentation.xml"], "custShow") ||
		strings.Contains(bare["ppt/go-slide-creator-metadata.json"], "layout_hints") {
		t.Error("traits did not switch off")
	}
	if _, ok := bare["ppt/slideMasters/slideMaster2.xml"]; ok {
		t.Error("SecondMaster=false still wrote a second master")
	}
}
