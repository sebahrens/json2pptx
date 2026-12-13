package generator

import (
	"encoding/xml"
	"strings"
	"testing"
)

// TestFormattedRunsLineBreaks covers go-slide-creator-do0hu (a line feed inside
// one bullet is an <a:br>, not a raw LF in a:t) and aqweg (U+000B is a break,
// other control characters vanish without joining words, nothing is U+FFFD).
func TestFormattedRunsLineBreaks(t *testing.T) {
	para := paragraphXML{Runs: createFormattedRuns("First line\nsecond\u000bthird\u0001 fourth <b>bold\nbreak</b>", nil)}
	out, err := xml.Marshal(para)
	if err != nil {
		t.Fatal(err)
	}
	s := string(fixOOXMLNamespaces(out))
	if strings.ContainsAny(s, "\n\u000b�\u0001") {
		t.Errorf("raw control or line characters reach the slide XML: %q", s)
	}
	if got := strings.Count(s, "<a:br>"); got != 3 {
		t.Errorf("want 3 <a:br> line breaks, got %d: %s", got, s)
	}
	for _, want := range []string{"<a:t>First line</a:t>", "<a:t>second</a:t>", "<a:t>third fourth </a:t>", "<a:t>bold</a:t>"} {
		if want == "<a:t>third fourth </a:t>" {
			want = "<a:t>third fourth "
		}
		if !strings.Contains(s, want) {
			t.Errorf("missing %q in %s", want, s)
		}
	}
}
