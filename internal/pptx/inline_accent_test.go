package pptx

import (
	"bytes"
	"strings"
	"testing"
)

// ==phrase== is the accent run (go-slide-creator-f2bzu): it converts to
// <accent>, follows the **bold** delimiter rules, and nests with bold.
func TestConvertAccentMarkup(t *testing.T) {
	cases := map[string]string{
		"a ==b c== d":          "a <accent>b c</accent> d",
		"==x== and ==y==":      "<accent>x</accent> and <accent>y</accent>",
		"a == b":               "a == b",
		"====":                 "====",
		"==unclosed":           "==unclosed",
		`literal \==x\==`:      "literal ==x==",
		"==**bold**==":         "<accent><b>bold</b></accent>",
		"x == y and ==z== end": "x == y and <accent>z</accent> end",
		"== open space ==":     "== open space ==",
	}
	for in, want := range cases {
		if got := ConvertMarkdownEmphasis(in); got != want {
			t.Errorf("ConvertMarkdownEmphasis(%q) = %q, want %q", in, got, want)
		}
	}
	if plain, markup := SplitEmphasis("see ==this=="); plain != "see this" || markup != "see <accent>this</accent>" {
		t.Errorf("SplitEmphasis = %q, %q", plain, markup)
	}
}

func TestSplitInlineTagsAccentRun(t *testing.T) {
	base := Run{Text: "Up <accent>31%</accent> on <b><accent>plan</accent></b>.", Color: SchemeFill("dk1")}
	runs := SplitInlineTags(base)
	if len(runs) != 5 {
		t.Fatalf("got %d runs: %+v", len(runs), runs)
	}
	var buf bytes.Buffer
	for i, wantAccent := range []bool{false, true, false, true, false} {
		buf.Reset()
		runs[i].Color.WriteColorTo(&buf)
		if has := strings.Contains(buf.String(), AccentScheme); has != wantAccent {
			t.Errorf("run %d %q: accent colour = %v, want %v (%s)", i, runs[i].Text, has, wantAccent, buf.String())
		}
	}
	if !runs[3].Bold {
		t.Errorf("the nested bold accent run lost its bold: %+v", runs[3])
	}
}
