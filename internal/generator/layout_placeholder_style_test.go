package generator

import (
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/template"
)

// TestLayoutPlaceholderStyleOverridesMasterBodySize covers the layout half of
// go-slide-creator-s1f4t: a layout placeholder's own level-1 size (a 20pt box
// on a master whose body is 36pt) is the size the fit measures.
func TestLayoutPlaceholderStyleOverridesMasterBodySize(t *testing.T) {
	idx := func(n int) *placeholderXML { return &placeholderXML{Type: "body", Index: &n} }
	tag := `<p:ph type="body" sz="quarter" idx="14" hasCustomPrompt="1"/>`
	if !layoutPhMatches(tag, idx(14)) || layoutPhMatches(tag, idx(16)) {
		t.Fatal("a layout placeholder matches the slide shape of its own idx only")
	}
	if !layoutPhMatches(`<p:ph type="body"/>`, &placeholderXML{Type: "body"}) || layoutPhMatches(`<p:ph type="title"/>`, &placeholderXML{Type: "body"}) {
		t.Fatal("without an idx the placeholder type decides")
	}
	master := template.InheritedTextStyle{SizeHPt: 3600, LineSpacingPct: 150}
	lst := `<a:lvl1pPr marL="0" algn="r"><a:defRPr lang="en-US" sz="2000" b="1"/></a:lvl1pPr>`
	got := master.OverrideFromListStyle(lst)
	if got.SizeHPt != 2000 || got.LineSpacingPct != 150 {
		t.Fatalf("override = %+v, want the layout's 20pt and the master's line spacing", got)
	}
	if !strings.Contains(lst, "2000") {
		t.Fatal("fixture lost its size")
	}
}

// TestRaisedBodyHoldsOnlyWhereTheRaiseFits covers go-slide-creator-bliax: the
// density policy raises a template's 11pt label size to 18pt, which a 17pt-tall
// noAutofit box (purdue-56) cannot hold, so the template's size stays there.
func TestRaisedBodyHoldsOnlyWhereTheRaiseFits(t *testing.T) {
	label := []string{"On time"}
	if RaisedBodyHolds(1918018, 220506, "Arial", label, 1800) {
		t.Error("18pt in a 17pt-tall box must not hold")
	}
	if !RaisedBodyHolds(1918018, 2200000, "Arial", label, 1800) {
		t.Error("the raise must stay where the box has room")
	}
}
