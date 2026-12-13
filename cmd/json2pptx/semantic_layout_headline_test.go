package main

import (
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/semantic"
	"github.com/sebahrens/json2pptx/internal/testutil/bigtemplate"
)

// A quote and a statement on the template's own layouts, with no layout_hints
// (go-slide-creator-fdjlj). No shipped or e2e template carries such a layout,
// so the generated fixture's Quote (a large body and an attribution body) and
// Statement (one large body) layouts stand in: they are found by name and by
// the placeholders they hold. Neither has a title placeholder, so a slide that
// carries a title keeps its drawn pattern rather than lose the title.
func hintlessFixture(t *testing.T) *bigtemplate.Fixture {
	t.Helper()
	opts := bigtemplate.DefaultOptions()
	opts.Hints = false
	return bigtemplate.MustBuild(t, opts)
}

func quoteBody(title string) map[string]any {
	body := map[string]any{"quote": "We stopped arguing about the numbers and started arguing about what to do.", "attribution": "Maria Keller", "role": "COO, Northwind"}
	if title != "" {
		body["title"] = title
	}
	return body
}

func statementBody(title string) map[string]any {
	body := map[string]any{"statement": "Great delivery is a habit, not a heroic effort.", "context": "Our operating principle since day one"}
	if title != "" {
		body["title"] = title
	}
	return body
}

func TestQuoteLandsOnAHintlessQuoteLayout(t *testing.T) {
	fx := hintlessFixture(t)
	pkg, _, cr := renderSpecOnBig(t, fx, semantic.SlideSpec{Kind: semantic.KindQuote, Body: quoteBody("")})
	xml, rels := lastSlideXML(pkg), lastSlideRels(pkg)
	if !strings.Contains(rels, layoutRel(fx, "quote")) {
		t.Fatalf("a quote should render on the Quote layout: %s (route: %s)", rels, routeFindingOf(cr))
	}
	for _, want := range []string{"We stopped arguing", "Maria Keller", "COO, Northwind"} {
		if !strings.Contains(xml, want) {
			t.Errorf("slide lacks %q", want)
		}
	}

	// A titled quote keeps its drawn slide: the layout has no title placeholder.
	pkg, _, _ = renderSpecOnBig(t, fx, semantic.SlideSpec{Kind: semantic.KindQuote, Body: quoteBody("Customers say the rollout changed how they work")})
	if rels, xml := lastSlideRels(pkg), lastSlideXML(pkg); strings.Contains(rels, layoutRel(fx, "quote")) || !strings.Contains(xml, "Customers say the rollout") {
		t.Errorf("a titled quote must keep its title: %s", rels)
	}
}

func TestBigStatementLandsOnAHintlessStatementLayout(t *testing.T) {
	fx := hintlessFixture(t)
	// A statement with a context line stays drawn on a one-body layout: the
	// context would fold into a second paragraph of the same size and weight
	// (go-slide-creator-hy6ix). The bare statement is what the layout takes.
	bare := statementBody("")
	delete(bare, "context")
	pkg, _, cr := renderSpecOnBig(t, fx, semantic.SlideSpec{Kind: semantic.KindBigStatement, Body: bare})
	xml, rels := lastSlideXML(pkg), lastSlideRels(pkg)
	if !strings.Contains(rels, layoutRel(fx, "statement")) {
		t.Fatalf("a statement should render on the Statement layout: %s (route: %s)", rels, routeFindingOf(cr))
	}
	for _, want := range []string{"Great delivery is a habit"} {
		if !strings.Contains(xml, want) {
			t.Errorf("slide lacks %q", want)
		}
	}

	pkg, _, _ = renderSpecOnBig(t, fx, semantic.SlideSpec{Kind: semantic.KindBigStatement, Body: statementBody("")})
	if rels, xml := lastSlideRels(pkg), lastSlideXML(pkg); strings.Contains(rels, layoutRel(fx, "statement")) || !strings.Contains(xml, "Our operating principle") {
		t.Errorf("a statement with a context stays drawn with its context line: %s", rels)
	}

	pkg, _, _ = renderSpecOnBig(t, fx, semantic.SlideSpec{Kind: semantic.KindBigStatement, Body: statementBody("Delivery is a habit")})
	if rels, xml := lastSlideRels(pkg), lastSlideXML(pkg); strings.Contains(rels, layoutRel(fx, "statement")) || !strings.Contains(xml, "Delivery is a habit") {
		t.Errorf("a titled statement must keep its title: %s", rels)
	}
}
