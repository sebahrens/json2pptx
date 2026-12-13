package template

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// A template whose p:sldSz is zero, negative or out of the OOXML range is
// refused on open (generate would copy the size into every deck), while
// template-check still opens it to report the FAIL check
// (go-slide-creator-0fqtf).
func TestOpenTemplateRefusesOutOfRangeSlideSize(t *testing.T) {
	source, err := os.ReadFile(filepath.Join("..", "..", "templates", "midnight-blue.pptx"))
	if err != nil {
		t.Fatal(err)
	}
	re := regexp.MustCompile(`<p:sldSz cx="\d+" cy="\d+"`)
	for _, size := range []string{`cx="-12192000" cy="-6858000"`, `cx="0" cy="0"`, `cx="12192000" cy="0"`, `cx="99999999999" cy="6858000"`} {
		data := rewriteZipEntry(t, source, "ppt/presentation.xml", func(x string) string {
			if !re.MatchString(x) {
				t.Fatal("sldSz missing")
			}
			return re.ReplaceAllString(x, `<p:sldSz `+size)
		})
		path := filepath.Join(t.TempDir(), "size.pptx")
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
		if r, err := OpenTemplate(path); err == nil {
			_ = r.Close()
			t.Errorf("%s: OpenTemplate accepted the template", size)
		} else if !strings.Contains(err.Error(), "Slide size") {
			t.Errorf("%s: error %q does not name the slide size", size, err)
		}
		rep, err := CheckConformance(path)
		if err != nil {
			t.Fatalf("%s: template-check must still report: %v", size, err)
		}
		if rep.Pass {
			t.Errorf("%s: conformance passed", size)
		}
	}
}
