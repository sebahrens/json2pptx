package slides

import (
	"fmt"

	"github.com/sebahrens/json2pptx/internal/deckinput"
)

// The plain_list kind (go-slide-creator-4r14g): 3–8 items set at body size on
// the template's body placeholder, each a lead with an optional support line,
// with no numbers, status markers or tags. It is the list an author reaches for
// when the content is references, principles, exclusions or definitions, and
// agenda (numbered contents), checklist (status) and sources (10pt appendix)
// would each add something the content does not have.
const (
	// PlainListMinItems and PlainListMaxItems are the item count the kind sets
	// at body size.
	PlainListMinItems = 3
	PlainListMaxItems = 8
)

// PlainListItem is one resolved list entry.
type PlainListItem struct {
	Lead    string
	Support string
}

// PlainListItems reads the items: strings, or {lead, support?} objects.
func PlainListItems(body map[string]any) []PlainListItem {
	raw, _ := body["items"].([]any)
	var out []PlainListItem
	for _, e := range raw {
		switch t := e.(type) {
		case string:
			if s := firstNonEmpty(t); s != "" {
				out = append(out, PlainListItem{Lead: s})
			}
		case map[string]any:
			lead := firstNonEmpty(strField(t, "lead"), strField(t, "title"), strField(t, "label"), strField(t, "name"), strField(t, "text"))
			if lead == "" {
				continue
			}
			out = append(out, PlainListItem{Lead: lead, Support: firstNonEmpty(strField(t, "support"), strField(t, "description"), strField(t, "detail"), strField(t, "body"))})
		}
	}
	return out
}

// CompilePlainList compiles a plain_list onto the content layout's body
// placeholder: a bold lead over its support line per item, or plain bullets
// when no item has support.
func CompilePlainList(in Input) (*deckinput.SlideInput, []SourceLink, error) {
	items := PlainListItems(in.Body)
	if len(items) == 0 {
		return contentFallback(in, "items", nil)
	}
	supported := false
	for _, it := range items {
		supported = supported || it.Support != ""
	}
	if !supported {
		bullets := make([]string, len(items))
		for i, it := range items {
			bullets[i] = it.Lead
		}
		return bulletFallback(in, "items", bullets)
	}
	if !in.wantsContent() {
		if slide, links, ok := compilePlainListDesigned(in, items); ok {
			return slide, links, nil
		}
	}
	slide := &deckinput.SlideInput{SlideType: "content", LayoutID: "content"}
	links := titleLink(slide, in)
	groups := make([]deckinput.BulletGroupInput, len(items))
	for i, it := range items {
		groups[i] = deckinput.BulletGroupInput{Header: emphasisMarkup(it.Lead), Body: emphasisMarkup(it.Support), Bullets: []string{}}
	}
	idx := appendContent(slide, deckinput.ContentInput{
		PlaceholderID: "body", Type: "bullet_groups",
		BulletGroupsValue: &deckinput.BulletGroupsInput{Groups: groups},
	})
	links = append(links, SourceLink{
		RawPath:      fmt.Sprintf("%s.content[%d].bullet_groups_value", in.rawSlide(), idx),
		SemanticPath: in.semSlide() + ".items",
	})
	links = append(links, applyTakeaway(slide, in)...)
	return slide, links, nil
}

// PlainListDesigned reports whether a plain_list payload draws as a designed
// list rather than native bullet groups: three to six items, at least one with
// support, inside a treatment's budgets.
func PlainListDesigned(body map[string]any) bool {
	return PlainListPattern(body) != ""
}

// PlainListPattern names the pattern a plain_list payload draws as: the
// metric-list for figure-led items, the exec-summary rows or cards otherwise,
// "" when it stays native bullet groups.
func PlainListPattern(body map[string]any) string {
	items := PlainListItems(body)
	supported := false
	for _, it := range items {
		supported = supported || it.Support != ""
	}
	if !supported {
		return ""
	}
	choice, ok := chooseList(plainListPoints(items), "", true, "")
	if !ok {
		return ""
	}
	return choice.Pattern
}

func plainListPoints(items []PlainListItem) []execSummaryPoint {
	points := make([]execSummaryPoint, len(items))
	for i, it := range items {
		points[i] = execSummaryPoint(it)
	}
	return points
}

// compilePlainListDesigned draws three to six lead-and-support items as one of
// the list treatments (list_treatment.go): a stat-led list for figure-led
// items, a card grid for four to six short ones, the exec-summary rows
// otherwise (go-slide-creator-7aa56, go-slide-creator-hlzxw). The unstyled
// run-in list this kind used to draw read as a raw dump on round 2's s2. It
// reports false past a treatment's bounds (seven or eight items, an over-long
// lead or support), where the bullet-group list stays.
func compilePlainListDesigned(in Input, items []PlainListItem) (*deckinput.SlideInput, []SourceLink, bool) {
	choice, ok := chooseList(plainListPoints(items), "", true, in.PrevList)
	if !ok {
		return nil, nil, false
	}
	slide, links := patternSlide(in, choice.Pattern, choice.Values)
	slide.Pattern.Overrides = choice.Overrides
	links = append(links, SourceLink{RawPath: in.rawSlide() + ".pattern.values." + choice.Field, SemanticPath: in.semSlide() + ".items"})
	links = append(links, applyTakeaway(slide, in)...)
	return slide, links, true
}
