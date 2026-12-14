package template

import (
	"archive/zip"
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const brandTestPrefixShape = `<p:sp><p:nvSpPr><p:cNvPr id="990" name="Footer text"/><p:cNvSpPr/><p:nvPr/></p:nvSpPr><p:spPr/><p:txBody><a:bodyPr/><a:p><a:r><a:t>`

// brandTemplate copies a shipped template, drawing static text on its master
// and a logo picture and other static text on one layout.
func brandTemplate(t *testing.T) string {
	t.Helper()
	src, err := zip.OpenReader("../../templates/midnight-blue.pptx")
	if err != nil {
		t.Fatal(err)
	}
	defer src.Close()
	var buf bytes.Buffer
	out := zip.NewWriter(&buf)
	for _, f := range src.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil {
			t.Fatal(err)
		}
		switch f.Name {
		case "ppt/slideMasters/slideMaster1.xml":
			data = bytes.Replace(data, []byte("</p:spTree>"), []byte(brandTestPrefixShape+`(c) Acme Corp 2014</a:t></a:r></a:p></p:txBody></p:sp></p:spTree>`), 1)
		case "ppt/slideLayouts/slideLayout2.xml":
			logo := `<p:pic><p:nvPicPr><p:cNvPr id="991" name="Acme Logo"/><p:cNvPicPr/><p:nvPr/></p:nvPicPr><p:blipFill/><p:spPr/></p:pic>`
			data = bytes.Replace(data, []byte("</p:spTree>"), []byte(brandTestPrefixShape+`Confidential</a:t></a:r></a:p></p:txBody></p:sp>`+logo+`</p:spTree>`), 1)
		}
		w, err := out.Create(f.Name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if err := out.Close(); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "brand.pptx")
	if err := os.WriteFile(path, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// go-slide-creator-5fap4: static text and logo pictures a template draws on
// every slide are reported, with how many layouts of the deck's family show
// them.
func TestBrandRisksReportsStaticTextAndLogos(t *testing.T) {
	path := brandTemplate(t)
	analysis, err := Analyze(path, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	reader, err := OpenTemplate(path)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	risks, more, err := BrandRisks(reader, analysis.Layouts)
	if err != nil {
		t.Fatal(err)
	}
	if more != 0 {
		t.Errorf("more = %d, want 0", more)
	}
	var master, confidential, logo *BrandRisk
	for i := range risks {
		switch {
		case risks[i].Where == "master" && strings.Contains(risks[i].Text, "Acme Corp"):
			master = &risks[i]
		case risks[i].Kind == "static_text" && risks[i].Text == "Confidential":
			confidential = &risks[i]
		case risks[i].Kind == "logo" && risks[i].Text == "Acme Logo":
			logo = &risks[i]
		}
	}
	if master == nil || master.Layouts != master.Of || master.Of < 2 {
		t.Errorf("master text not reported on every layout: %+v", risks)
	}
	if confidential == nil || confidential.Layouts != 1 || confidential.Where != "layouts" {
		t.Errorf("layout text not reported on one layout: %+v", risks)
	}
	if logo == nil || logo.Layouts != 1 {
		t.Errorf("logo picture not reported: %+v", risks)
	}
	if master != nil && !strings.Contains(master.String(), "every layout") {
		t.Errorf("String() = %q", master.String())
	}
}

// A template with no static text or logo has no risk to report.
func TestBrandRisksQuietOnACleanTemplate(t *testing.T) {
	analysis, err := Analyze("../../templates/midnight-blue.pptx", nil, false)
	if err != nil {
		t.Fatal(err)
	}
	reader, err := OpenTemplate("../../templates/midnight-blue.pptx")
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	risks, _, err := BrandRisks(reader, analysis.Layouts)
	if err != nil {
		t.Fatal(err)
	}
	if len(risks) != 0 {
		t.Errorf("clean shipped template reports brand risks: %+v", risks)
	}
}
