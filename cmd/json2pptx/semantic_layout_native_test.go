package main

import (
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/semantic"
	"github.com/sebahrens/json2pptx/internal/testutil/bigtemplate"
)

// Kinds on the template's own chart, table and column layouts
// (go-slide-creator-fdjlj, go-slide-creator-x6csu): the layouts carry the
// layout_hints onboard-template drafts (`kind` chart / table / columns).

func nativeFixture(t *testing.T) *bigtemplate.Fixture {
	t.Helper()
	slots := func(names ...string) map[string]any {
		m := map[string]any{}
		for i, n := range names {
			m[n] = map[string]any{"idx": 10 + i}
		}
		m["title"] = map[string]any{"idx": 0}
		return m
	}
	opts := bigtemplate.DefaultOptions()
	opts.ExtraHints = map[string]map[string]any{
		"chart":          {"kind": "chart", "slots": map[string]any{"title": map[string]any{"idx": 0}, "chart": map[string]any{"idx": 10}}},
		"chart-text":     {"kind": "chart", "slots": map[string]any{"title": map[string]any{"idx": 0}, "chart": map[string]any{"idx": 10}, "body": map[string]any{"idx": 11}}},
		"table":          {"kind": "table", "slots": map[string]any{"title": map[string]any{"idx": 0}, "table": map[string]any{"idx": 10}}},
		"table-text":     {"kind": "table", "slots": map[string]any{"title": map[string]any{"idx": 0}, "table": map[string]any{"idx": 10}, "body": map[string]any{"idx": 11}}},
		"columns-3-dark": {"kind": "columns", "slots": slots("body", "body_2", "body_3"), "selection": "explicit-only"},
		"columns-3":      {"kind": "columns", "slots": slots("body", "body_2", "body_3")},
		"columns-4":      {"kind": "columns", "slots": slots("body", "body_2", "body_3", "body_4")},
	}
	return bigtemplate.MustBuild(t, opts)
}

func layoutRel(fx *bigtemplate.Fixture, key string) string {
	return "/" + fx.ByKey(key).ID + ".xml"
}

func TestChartInsightLandsOnTheChartAndTextLayout(t *testing.T) {
	fx := nativeFixture(t)
	chart := map[string]any{"type": "bar", "data": map[string]any{"categories": []any{"FY23", "FY24"}, "series": []any{map[string]any{"name": "Cost", "values": []any{0.9, 1.06}}}}}
	slide := func(insights bool) semantic.SlideSpec {
		body := map[string]any{"title": "Cost per line rose 26%", "chart": chart, "takeaway": "Productivity is falling."}
		if insights {
			body["insights"] = []any{"Volume grew 41%.", "Headcount grew 52%."}
		}
		return semantic.SlideSpec{Kind: semantic.KindChartInsight, Body: body}
	}

	pkg, _, _ := renderSpecOnBig(t, fx, slide(true))
	xml, rels := lastSlideXML(pkg), lastSlideRels(pkg)
	if !strings.Contains(rels, layoutRel(fx, "chart-text")) {
		t.Errorf("chart + insights should render on Chart + Text: %s", rels)
	}
	for _, want := range []string{"Cost per line rose 26%", "Volume grew 41%.", "Headcount grew 52%.", "Productivity is falling."} {
		if !strings.Contains(xml, want) {
			t.Errorf("slide lacks %q", want)
		}
	}
	if !strings.Contains(xml, "<p:pic>") && !strings.Contains(xml, "<p:graphicFrame>") {
		t.Error("the chart is not on the slide")
	}

	// No insights: the layout with no text placeholder is the better fit.
	pkg, _, _ = renderSpecOnBig(t, fx, slide(false))
	if rels := lastSlideRels(pkg); !strings.Contains(rels, layoutRel(fx, "chart")) {
		t.Errorf("a chart alone should render on the Chart layout: %s", rels)
	}
}

func TestTableLandsOnTheTableLayoutAndComparisonOnColumns(t *testing.T) {
	fx := nativeFixture(t)
	pkg, _, _ := renderSpecOnBig(t, fx, semantic.SlideSpec{Kind: semantic.KindTable, Body: map[string]any{
		"title": "Sites trail the network", "headers": []any{"DC", "Cost per line"},
		"rows": []any{[]any{"Lyon", "1.08"}, []any{"Milton Keynes", "1.21"}},
	}})
	xml := lastSlideXML(pkg)
	if rels := lastSlideRels(pkg); !strings.Contains(rels, layoutRel(fx, "table")) || !strings.Contains(xml, "<a:tbl>") || !strings.Contains(xml, "Milton Keynes") {
		t.Errorf("table not on the Table layout: %s\n%s", rels, xml)
	}

	// Three columns take the base 3 Columns layout, not its dark variant.
	pkg, _, cr := renderSpecOnBig(t, fx, semantic.SlideSpec{Kind: semantic.KindComparison, Body: map[string]any{
		"title": "Three options", "columns": []any{
			map[string]any{"header": "Status quo", "items": []any{"No capex", "Rising cost"}},
			map[string]any{"header": "Automate two sites", "items": []any{"EUR 38m", "Payback in 4 years"}},
			map[string]any{"header": "Automate all", "items": []any{"EUR 90m"}},
		},
	}})
	xml, rels := lastSlideXML(pkg), lastSlideRels(pkg)
	if !strings.Contains(rels, layoutRel(fx, "columns-3")) || strings.Contains(rels, layoutRel(fx, "columns-3-dark")) {
		t.Errorf("3 columns should render on 3 Columns: %s", rels)
	}
	for _, want := range []string{"Status quo", "Payback in 4 years", "EUR 90m"} {
		if !strings.Contains(xml, want) {
			t.Errorf("slide lacks %q", want)
		}
	}
	// A clean bind raises no route finding (f9a477e4); the layout used and
	// the filled columns above prove it.
	if m := routeFindingOf(cr); m != "" {
		t.Errorf("a clean bind raised a route finding: %s", m)
	}

	// The slide's layout override names the dark variant: that one is used.
	pkg, _, _ = renderSpecOnBig(t, fx, semantic.SlideSpec{Kind: semantic.KindComparison, Body: map[string]any{
		"layout": "3 Columns Dark", "title": "Three options", "columns": []any{
			map[string]any{"header": "A", "items": []any{"a"}}, map[string]any{"header": "B", "items": []any{"b"}}, map[string]any{"header": "C", "items": []any{"c"}},
		},
	}})
	if rels := lastSlideRels(pkg); !strings.Contains(rels, layoutRel(fx, "columns-3-dark")) {
		t.Errorf("layout: 3 Columns Dark should be honoured: %s", rels)
	}
}

// A table the kind binds to a native layout cites meta.source like the drawn
// table it stands in for: the bound slide replaces the one applyDefaults
// filled, so the deck default is applied again to it.
func TestNativeBoundTableCitesTheDeckSource(t *testing.T) {
	mc := newTestMC(t, withDeckHandles())
	spec := map[string]any{"meta": map[string]any{"title": "T", "source": "Billing exports 2026"}, "slides": []any{
		map[string]any{"kind": "title", "title": "T"},
		map[string]any{"kind": "table", "title": "Sites trail the network", "headers": []any{"DC", "Cost"}, "rows": []any{[]any{"Lyon", "1.08"}, []any{"MK", "1.21"}}},
	}}
	env := deckSpecEnvelope(t, mustCall(t, mc.handleValidateDeckSpec, map[string]any{"spec": spec, "template": "midnight-blue"}))
	for _, f := range env.Findings {
		if strings.HasSuffix(f.Code, "DATA_WITHOUT_SOURCE") {
			t.Errorf("meta.source did not reach the native table: %s %v", f.Code, pathsOf(f))
		}
	}
}

func routeFindingOf(cr *semantic.CompileResult) string {
	for _, d := range cr.Diagnostics {
		if d.Code == "SEMANTIC_LAYOUT_ROUTE" {
			return d.Message
		}
	}
	return ""
}
