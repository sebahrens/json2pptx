package main

import (
	"context"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/testutil"
)

// regionsTextRows is a rows slide of three text regions under headings, the
// shape of an executive summary: one long, one short, one medium
// (go-slide-creator-6u6ht, journey r7 slide 2).
func regionsTextRows(template string) map[string]any {
	long := []any{
		"The maturity of AI brought us to an exciting moment, where Generative AI is complementing Predictive AI, and going **well beyond the hype** in delivering superior value for organizations",
		"**AI mature companies (~10%)** are also the first to scale GenAI, further **widening the gap** versus peers in every sector we surveyed",
		"**AI technology** is evolving rapidly, from mature value sources ready to scale at the present time to exciting innovations on the horizon",
		"Companies are embarking on AI transformation journeys, setting **ambitious targets** both in top line and bottom line",
	}
	medium := []any{
		"To deploy AI at scale and convert it into **business impact**, organizations need **strong foundational capabilities** and a **10-20-70** approach to emphasis",
		"Long-term competitive advantage will come from **data, talent, and culture**; the time to act is now",
	}
	return map[string]any{
		"meta": map[string]any{"template": template, "title": "Summary", "source": "Firm analysis", "viewing_mode": "read"},
		"slides": []any{map[string]any{
			"kind": "regions", "title": "The time to act on AI is now", "arrangement": "rows",
			"regions": []any{
				map[string]any{"kind": "text", "heading": "The time to act", "bullets": long},
				map[string]any{"kind": "text", "heading": "Three plays", "bullets": []any{"Deploy off-the-shelf tools for **productivity**"}},
				map[string]any{"kind": "text", "heading": "Executing successfully", "bullets": medium},
			},
		}},
	}
}

type regionBox struct {
	text          string
	x, y, cx, cy  float64 // points
	sizePt, scale float64 // written size and stored autofit scale (1 = none)
	vAnchor       string
}

// effectivePt is the size the box is drawn at: the written size under its
// stored autofit shrink.
func (b regionBox) effectivePt() float64 { return b.sizePt * b.scale }

var (
	regionSpRe        = regexp.MustCompile(`(?s)<p:sp>.*?</p:sp>`)
	regionXfrmRe      = regexp.MustCompile(`<a:off x="(-?\d+)" y="(-?\d+)"/>\s*<a:ext cx="(\d+)" cy="(\d+)"`)
	regionSzRe        = regexp.MustCompile(` sz="(\d+)"`)
	regionFontScaleRe = regexp.MustCompile(`fontScale="(\d+)"`)
	regionAnchorRe    = regexp.MustCompile(`<a:bodyPr[^>]* anchor="(\w+)"`)
	regionTextRe      = regexp.MustCompile(`<a:t>(.*?)</a:t>`)
)

// regionBoxes lists the text shapes of a slide that carry a run size, with
// their frame in points.
func regionBoxes(xml string) []regionBox {
	var out []regionBox
	for _, sp := range regionSpRe.FindAllString(xml, -1) {
		m := regionXfrmRe.FindStringSubmatch(sp)
		szs := regionSzRe.FindAllStringSubmatch(sp, -1)
		if m == nil || len(szs) == 0 {
			continue
		}
		num := func(s string) float64 { v, _ := strconv.ParseFloat(s, 64); return v / 12700 }
		sz, _ := strconv.ParseFloat(szs[0][1], 64)
		b := regionBox{x: num(m[1]), y: num(m[2]), cx: num(m[3]), cy: num(m[4]), sizePt: sz / 100, scale: 1}
		if fs := regionFontScaleRe.FindStringSubmatch(sp); fs != nil {
			v, _ := strconv.ParseFloat(fs[1], 64)
			b.scale = v / 100000
		}
		if a := regionAnchorRe.FindStringSubmatch(sp); a != nil {
			b.vAnchor = a[1]
		}
		for _, t := range regionTextRe.FindAllStringSubmatch(sp, -1) {
			b.text += t[1]
		}
		out = append(out, b)
	}
	return out
}

func renderRegionsSlideXML(t *testing.T, spec map[string]any) string {
	t.Helper()
	mc := newTestMC(t, withDeckHandles())
	res, err := mc.handleRenderDeckSpec(context.Background(), makeRequest(map[string]any{"spec": spec}))
	if err != nil {
		t.Fatal(err)
	}
	var render renderDeckSpecResponse
	structuredInto(t, res.StructuredContent, &render)
	if !render.OK {
		t.Fatalf("render refused: %s", render.Error)
	}
	return testutil.ReadZipEntryString(t, render.PptxPath, "ppt/slides/slide1.xml")
}

// splitRegionBoxes separates the one-line heading boxes of a regions slide
// (their text is one of the headings) from the body boxes, top to bottom.
func splitRegionBoxes(t *testing.T, boxes []regionBox, headings ...string) (heads, bodies []regionBox) {
	t.Helper()
	for _, b := range boxes {
		isHeading := false
		for _, h := range headings {
			if b.text == h {
				isHeading = true
			}
		}
		switch {
		case isHeading:
			heads = append(heads, b)
		case strings.Contains(b.text, "Deploy off-the-shelf") || strings.Contains(b.text, "maturity of AI") || strings.Contains(b.text, "deploy AI at scale"):
			bodies = append(bodies, b)
		}
	}
	sort.Slice(heads, func(i, j int) bool { return heads[i].y < heads[j].y })
	sort.Slice(bodies, func(i, j int) bool { return bodies[i].y < bodies[j].y })
	return heads, bodies
}

// Peer regions of one slide read at one body size and one heading size, a
// text grows into free height before another shrinks, and each heading sits
// tight to the text it names (go-slide-creator-6u6ht).
func TestRegionsTextRowsShareOneSizeAndSplitByNeed(t *testing.T) {
	for _, template := range []string{"modern-template", "midnight-blue"} {
		t.Run(template, func(t *testing.T) {
			xml := renderRegionsSlideXML(t, regionsTextRows(template))
			heads, bodies := splitRegionBoxes(t, regionBoxes(xml), "The time to act", "Three plays", "Executing successfully")
			if len(heads) != 3 || len(bodies) != 3 {
				t.Fatalf("found %d heading and %d body boxes, want 3 and 3", len(heads), len(bodies))
			}
			// One body size per slide: the drawn size agrees within the
			// writer's 2% shrink step.
			for _, b := range bodies[1:] {
				if math.Abs(b.effectivePt()-bodies[0].effectivePt()) > 0.03*bodies[0].effectivePt() {
					t.Errorf("body sizes differ: %.1fpt (x%.2f) vs %.1fpt (x%.2f)", bodies[0].effectivePt(), bodies[0].scale, b.effectivePt(), b.scale)
				}
			}
			// Grow before shrink: the long region is shrunk only as far as the
			// slide's height forces, not to the 9pt its equal third gave it.
			if got := bodies[0].effectivePt(); got < 10.5 {
				t.Errorf("the long region is drawn at %.1fpt, want a shrink no deeper than the slide needs", got)
			}
			for _, h := range heads[1:] {
				if math.Abs(h.effectivePt()-heads[0].effectivePt()) > 0.01 {
					t.Errorf("heading sizes differ: %.1fpt vs %.1fpt", heads[0].effectivePt(), h.effectivePt())
				}
			}
			// The share of the height follows what each text needs: the one-line
			// region does not keep a third of the slide that the long one is
			// shrunk for.
			if !(bodies[0].cy > bodies[1].cy*1.5) {
				t.Errorf("rows were not split by need: heights %.0f / %.0f / %.0f", bodies[0].cy, bodies[1].cy, bodies[2].cy)
			}
			// The heading hangs tight over its text.
			for i := range heads {
				if gap := bodies[i].y - (heads[i].y + heads[i].cy); gap > 8 {
					t.Errorf("heading %d sits %.0fpt above its text", i, gap)
				}
			}
		})
	}
}
