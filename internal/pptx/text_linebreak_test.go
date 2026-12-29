package pptx

import (
	"bytes"
	"strings"
	"testing"
)

// A newline in a run is written as a line break, not as a line feed inside the
// text element (go-slide-creator-llg26).
func TestRunNewlineIsALineBreak(t *testing.T) {
	var buf bytes.Buffer
	Run{Text: "Partner with a battery\nmanufacturer", FontSize: 2000}.marshalXML(&buf)
	got := buf.String()
	want := `<a:r><a:rPr sz="2000"/><a:t>Partner with a battery</a:t></a:r>` +
		`<a:br><a:rPr sz="2000"/></a:br>` +
		`<a:r><a:rPr sz="2000"/><a:t>manufacturer</a:t></a:r>`
	if strings.ReplaceAll(got, ` dirty="0"`, "") != want {
		t.Errorf("got %s", got)
	}
}
