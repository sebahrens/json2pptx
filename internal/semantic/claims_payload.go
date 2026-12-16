package semantic

import (
	"fmt"
	"strings"
)

// Claim sources and evidence beyond titles and exhibits (go-slide-creator-atrj6):
// executive-summary points and bullets state conclusions, so they are claims;
// bridge columns and option-matrix details carry figures, so they are evidence.

var summaryTextKeys = []string{"lead", "point", "statement", "headline", "title", "text", "support", "detail"}

// summaryPointFields lists the strings of an executive summary's points and
// bullets, each a string or an object with a lead and its support.
func summaryPointFields(path string, body map[string]any) []claimField {
	var out []claimField
	for _, list := range []string{"points", "bullets"} {
		items, _ := body[list].([]any)
		for i, it := range items {
			ip := fmt.Sprintf("%s.%s[%d]", path, list, i)
			switch v := it.(type) {
			case string:
				out = append(out, claimField{ip, v})
			case map[string]any:
				for _, k := range summaryTextKeys {
					if s, ok := v[k].(string); ok && strings.TrimSpace(s) != "" {
						out = append(out, claimField{ip + "." + k, s})
					}
				}
			}
		}
	}
	return out
}

type bridgeCol struct {
	label string
	typ   string
	value float64
}

// bridgeColumns reads a bridge payload's columns; nil unless every entry is a
// labelled total or delta with a numeric value.
func claimBridgeColumns(m map[string]any) []bridgeCol {
	raw, ok := m["columns"].([]any)
	if !ok || len(raw) < 2 {
		return nil
	}
	var out []bridgeCol
	for _, e := range raw {
		c, ok := e.(map[string]any)
		if !ok {
			return nil
		}
		label, _ := c["label"].(string)
		typ, _ := c["type"].(string)
		vals := chartFloats([]any{c["value"]})
		if label == "" || (typ != "total" && typ != "delta") || len(vals) != 1 {
			return nil
		}
		out = append(out, bridgeCol{label, typ, vals[0]})
	}
	return out
}

// collectBridgeFacts adds a bridge's column values, its running totals and the
// change between its total columns as evidence.
func collectBridgeFacts(path string, m map[string]any, cs *claimSlide) {
	cols := claimBridgeColumns(m)
	if cols == nil {
		return
	}
	scale := chartScale(map[string]any{"unit": m["unit"], "title": m["caption"]})
	var totals []float64
	running := 0.0
	for i, c := range cols {
		nw, _, _ := claimWords(c.label)
		fpath := fmt.Sprintf("%s.columns[%d].value", path, i)
		what := fmt.Sprintf("the %q bridge column", strings.TrimSpace(c.label))
		// A total or a one-word label ("EBITDA 2026") names too little to
		// argue a mismatch from: it can clear a claim, never raise one.
		weak := c.typ == "total" || len(nw) < 2
		add := func(f claimFigure, derived bool, desc string) {
			f.text = fmt.Sprintf("%g", c.value)
			cs.facts = append(cs.facts, claimFact{claimFigure: f, label: nw, path: fpath, derived: derived || weak, what: desc})
		}
		addSeriesValueFacts([]float64{c.value}, scale, what, add)
		if c.typ == "total" {
			totals = append(totals, c.value)
			running = c.value
		} else {
			running += c.value
		}
		addSeriesValueFacts([]float64{running}, scale, what+" running total", func(f claimFigure, _ bool, desc string) { add(f, true, desc) })
	}
	cs.facts = append(cs.facts, bridgeChangeFacts(path+".columns", totals, scale)...)
}

func bridgeChangeFacts(path string, totals []float64, scale float64) []claimFact {
	var out []claimFact
	add := func(f claimFigure, _ bool, desc string) {
		out = append(out, claimFact{claimFigure: f, path: path, derived: true, what: desc})
	}
	addSeriesChangeFacts(totals, scale, "the bridge", add)
	return out
}

// collectOptionFacts adds the figures an option's detail states (cost, weeks)
// as evidence labelled by the option's name.
func collectOptionFacts(path string, m map[string]any, cs *claimSlide) {
	opts, ok := m["options"].([]any)
	if !ok {
		return
	}
	for i, e := range opts {
		o, ok := e.(map[string]any)
		if !ok {
			continue
		}
		name, _ := o["name"].(string)
		detail, _ := o["detail"].(string)
		if name == "" || detail == "" {
			continue
		}
		lw, lg, lp := labelOf(name)
		for _, f := range extractFigures(detail) {
			cs.facts = append(cs.facts, claimFact{claimFigure: tileFigure(f, lg, lp), label: lw,
				path: fmt.Sprintf("%s.options[%d].detail", path, i),
				what: fmt.Sprintf("option %q (%s)", strings.TrimSpace(name), f.text)})
		}
	}
}
