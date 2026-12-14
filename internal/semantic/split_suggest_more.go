package semantic

import "fmt"

// splitChartWithProse: a chart slide whose explanation is a paragraph (a
// long takeaway). The prose belongs beside the chart it
// reads off, not under it (go-slide-creator-rzdmr).
func splitChartWithProse(slide SlideSpec) *splitUpgrade {
	if slide.Kind != KindChartInsight {
		return nil
	}
	region, _ := visualRegion(slide)
	if region == nil {
		return nil
	}
	text := map[string]any{"kind": "text", "size_pct": 38, "heading": "What it shows"}
	takeaway := slide.String("takeaway")
	if runeLen(takeaway) < splitLongTakeawayRunes {
		return nil
	}
	text["body"] = takeaway
	body := regionsBody(slide, "columns", []any{region, text})
	delete(body, "takeaway")
	return &splitUpgrade{body: body, reason: fmt.Sprintf("is a chart under a %d-character takeaway", runeLen(takeaway))}
}

// splitTitleFigureWithBullets: a plain list whose title carries the figure and
// whose lines explain it. The figure becomes the stat beside the lines.
func splitTitleFigureWithBullets(slide SlideSpec) *splitUpgrade {
	if slide.Kind != KindPlainList {
		return nil
	}
	figs := figuresIn(slide.String("title"))
	lines := explanationLines(slide)
	if len(figs) == 0 || len(lines) < 2 {
		return nil
	}
	bullets := narrowBullets(lines, "")
	if len(bullets) < 2 {
		return nil
	}
	stat := statFromLine(figs[0], slide.String("title"))
	stat["size_pct"] = 40
	regions := []any{stat, map[string]any{"kind": "text", "size_pct": 60, "heading": "Why it matters", "bullets": bullets}}
	return &splitUpgrade{body: regionsBody(slide, "columns", regions),
		reason: fmt.Sprintf("has the figure %s in its title over %d lines of explanation: the number reads best as a stat beside them", figs[0].text, len(lines))}
}
