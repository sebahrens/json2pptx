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
	slide := &deckinput.SlideInput{SlideType: "content", LayoutID: "content"}
	links := titleLink(slide, in)
	groups := make([]deckinput.BulletGroupInput, len(items))
	for i, it := range items {
		groups[i] = deckinput.BulletGroupInput{Header: it.Lead, Body: it.Support, Bullets: []string{}}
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
