package generator

import (
	"strings"
	"testing"
)

func TestParseInlineTagsAccent(t *testing.T) {
	runs := ParseInlineTags("Up <accent>31%</accent> on plan")
	if len(runs) != 3 || runs[0].Accent || !runs[1].Accent || runs[2].Accent || runs[1].Text != "31%" {
		t.Fatalf("runs = %+v", runs)
	}
}

// An accent run carries the theme's accent1 fill, replacing the fill the
// template's prompt run held, ahead of the font children (schema order).
func TestCreateFormattedRunsAccentFill(t *testing.T) {
	tmpl := &runPropertiesXML{Lang: "en-US", Inner: `<a:solidFill><a:schemeClr val="tx1"/></a:solidFill><a:latin typeface="X"/>`}
	runs := createFormattedRuns("a <accent>b</accent>", tmpl)
	if len(runs) != 2 {
		t.Fatalf("runs = %+v", runs)
	}
	want := `<a:solidFill><a:schemeClr val="accent1"/></a:solidFill><a:latin typeface="X"/>`
	if got := runs[1].RunProperties.Inner; got != want {
		t.Errorf("accent run Inner = %q, want %q", got, want)
	}
	if got := runs[0].RunProperties.Inner; strings.Contains(got, "accent1") {
		t.Errorf("plain run took the accent: %q", got)
	}
}
