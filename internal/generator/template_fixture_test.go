package generator

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/testutil"
)

// Fixtures that give a shipped template a property no shipped template has: a
// template whose layouts carry literal footer text, or whose chrome lacks the
// date placeholder. They copy a shipped template and rewrite its layout parts.

var (
	layoutPartRe = regexp.MustCompile(`^ppt/slide(Layouts|Masters)/slide(Layout|Master)\d+\.xml$`)
	shapeRe      = regexp.MustCompile(`(?s)<p:sp>.*?</p:sp>`)
)

// chromeShapes returns the <p:sp> elements of an XML part, split by the shape
// text so each can be matched on its placeholder type.
func chromeShapes(xmlText string) []string {
	return shapeRe.FindAllString(xmlText, -1)
}

// rewriteChrome copies the shipped template into a temp dir with fn applied to
// every layout and master part; fn returns the new XML for the part.
func rewriteChrome(t *testing.T, name string, fn func(part, xmlText string) string) string {
	t.Helper()
	src := filepath.Join(testutil.TemplatesDir(), name+".pptx")
	replace := map[string][]byte{}
	for _, part := range testutil.ZipEntryNames(t, src) {
		if !layoutPartRe.MatchString(part) {
			continue
		}
		in := testutil.ReadZipEntryString(t, src, part)
		if out := fn(part, in); out != in {
			replace[part] = []byte(out)
		}
	}
	if len(replace) == 0 {
		t.Fatalf("fixture: rewriting %s changed no layout or master part", name)
	}
	dst := filepath.Join(t.TempDir(), name+"-fixture.pptx")
	testutil.RewriteZip(t, src, dst, replace, nil)
	return dst
}

// withFooterText returns a copy of the template whose layouts carry literal
// text in their footer placeholder (and, when dateText is set, in the date
// placeholder) the way a template authored with prompt text does.
func withFooterText(t *testing.T, name, footerText, dateText string) string {
	t.Helper()
	paragraph := regexp.MustCompile(`(?s)<a:p>.*?</a:p>`)
	return rewriteChrome(t, name, func(part, in string) string {
		if !strings.Contains(part, "slideLayouts") {
			return in
		}
		out := in
		for _, shape := range chromeShapes(in) {
			text := ""
			switch {
			case strings.Contains(shape, `type="ftr"`):
				text = footerText
			case strings.Contains(shape, `type="dt"`) && dateText != "":
				text = dateText
			default:
				continue
			}
			rewritten := paragraph.ReplaceAllString(shape, fmt.Sprintf(`<a:p><a:r><a:rPr lang="en-US"/><a:t>%s</a:t></a:r></a:p>`, text))
			out = strings.Replace(out, shape, rewritten, 1)
		}
		return out
	})
}

// withoutDatePlaceholder returns a copy of the template whose layouts and
// master declare a footer and a slide number but no date placeholder, the
// partial chrome some designer templates ship.
func withoutDatePlaceholder(t *testing.T, name string) string {
	t.Helper()
	return rewriteChrome(t, name, func(_, in string) string {
		out := in
		for _, shape := range chromeShapes(in) {
			if strings.Contains(shape, `type="dt"`) {
				out = strings.Replace(out, shape, "", 1)
			}
		}
		return out
	})
}
