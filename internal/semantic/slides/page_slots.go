package slides

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/jsonschema"
)

// Slot-filled layout pages (go-slide-creator-jeehr).
//
// A layout_page slide names one of the template's layouts and fills its
// boxes by name: the slot is the placeholder id examine_template lists. The
// value's shape says what goes in the box, with the shapes the other kinds
// use: a string is text, a list of strings is bullets, {path|url, alt} is a
// picture, {type, data} a chart and {headers, rows} a table. The compiler
// cannot see the template, so it emits the slide a raw slide with layout_id
// and content[] gives today; the render step, which has the template, checks
// the slots against the layout (BindLayoutPages).

// Slot value kinds, as SlotValueKind names them.
const (
	SlotText    = "text"
	SlotBullets = "bullets"
	// SlotLeadBullets is {lead, bullets}: a lead paragraph over a list, in one box.
	// Either object form takes plain: true (no glyphs, no hanging indent).
	SlotLeadBullets = "lead_bullets"
	SlotImage       = "image"
	SlotChart       = "chart"
	SlotTable       = "table"
)

// SlotValueKind classifies one slot value by its shape; "" when the value is
// none of the five.
func SlotValueKind(v any) string {
	switch t := v.(type) {
	case string, float64, int, int64:
		return SlotText
	case []any:
		if !slotListShaped(t) {
			return ""
		}
		return SlotBullets
	case map[string]any:
		return slotObjectKind(t)
	}
	return ""
}

// slotListShaped reports whether a list holds only strings and numbers, or
// lists of them: a list inside a list is the sub-bullets of the item before it
// (one level; deeper lists flatten into it).
func slotListShaped(list []any) bool {
	for _, e := range list {
		if sub, ok := e.([]any); ok {
			if !slotListShaped(sub) {
				return false
			}
			continue
		}
		if _, ok := scalarText(e); !ok {
			return false
		}
	}
	return true
}

// slotBulletLines flattens a slot's list into the bullet strings the renderer
// reads: a nested list becomes sub-bullets, marked by the two leading spaces
// that mean one level in a bullet string (pptx.BulletIndentDepth). Blank items
// are dropped. A value that is no list yields nil.
func slotBulletLines(v any) []string {
	list, ok := v.([]any)
	if !ok {
		return nil
	}
	var out []string
	var walk func(items []any, nested bool)
	walk = func(items []any, nested bool) {
		for _, e := range items {
			if sub, ok := e.([]any); ok {
				walk(sub, true)
				continue
			}
			text, _ := scalarText(e)
			if m, isObj := e.(map[string]any); isObj {
				text = objectText(m)
			}
			if text == "" {
				continue
			}
			if nested && len(out) > 0 {
				text = "  " + text
			}
			out = append(out, text)
		}
	}
	walk(list, false)
	return out
}

func isList(v any) bool {
	_, ok := v.([]any)
	return ok
}

// slotPlain reports whether a list slot says plain: true: the lines are
// written with no glyph and no hanging indent (go-slide-creator-woreu).
func slotPlain(m map[string]any) bool {
	b, _ := m["plain"].(bool)
	return b
}

func slotObjectKind(m map[string]any) string {
	_, headers := m["headers"]
	_, rows := m["rows"]
	_, data := m["data"]
	_, lead := m["lead"]
	_, bullets := m["bullets"]
	switch {
	case lead && bullets:
		return SlotLeadBullets
	case bullets && !lead && isList(m["bullets"]):
		// {bullets, plain}: a list that can say plain: true.
		return SlotBullets
	case headers || rows:
		return SlotTable
	case data && strField(m, "type") != "":
		return SlotChart
	case strField(m, "path") != "" || strField(m, "url") != "":
		return SlotImage
	}
	return ""
}

// SlotNames lists a slide's slots in the order a layout reads them: the title
// first, then body, body_2 … by number, then the rest by name.
func SlotNames(slots map[string]any) []string {
	names := make([]string, 0, len(slots))
	for name := range slots {
		names = append(names, name)
	}
	sort.Slice(names, func(i, j int) bool {
		a, an := slotOrder(names[i])
		b, bn := slotOrder(names[j])
		if a != b {
			return a < b
		}
		if an != bn {
			return an < bn
		}
		return names[i] < names[j]
	})
	return names
}

// slotOrder is the sort key of a slot name: its group and its number.
func slotOrder(name string) (group, n int) {
	base, num := name, 1
	if i := strings.LastIndexByte(name, '_'); i > 0 {
		if v, err := strconv.Atoi(name[i+1:]); err == nil {
			base, num = name[:i], v
		}
	}
	switch base {
	case "title":
		return 0, num
	case "subtitle":
		return 1, num
	case "body":
		return 2, num
	}
	return 3, num
}

// SlotTitleUsable reports whether the slots name a title that fills the box:
// one given as text. A title slot of another shape (a list, a picture) cannot
// fill a title box, and the slide's own title is used instead.
func SlotTitleUsable(slots map[string]any) bool {
	v, own := slots["title"]
	if !own || SlotValueKind(v) != SlotText {
		return false
	}
	text, _ := scalarText(v)
	return text != ""
}

// CompileLayoutPage compiles a layout_page payload ({layout, slots}) onto a
// slide that names the layout and carries one content item per slot. The
// slide title fills the layout's title box unless slots names one.
func CompileLayoutPage(in Input) (*deckinput.SlideInput, []SourceLink, error) {
	layout := strField(in.Body, "layout")
	if layout == "" {
		return nil, nil, fmt.Errorf("layout_page slide is missing its %q name", "layout")
	}
	slide := &deckinput.SlideInput{SlideType: "content", LayoutID: layout}
	slots, _ := in.Body["slots"].(map[string]any)
	var links []SourceLink
	ownTitle := SlotTitleUsable(slots)
	if !ownTitle {
		links = titleLink(slide, in)
	}
	for _, name := range SlotNames(slots) {
		if name == "title" && !ownTitle {
			// A title slot that is no text is reported where it is written; the
			// slide's own title still fills the box.
			continue
		}
		c, field, ok := slotContent(name, slots[name])
		if !ok {
			continue
		}
		idx := appendContent(slide, c)
		links = append(links, SourceLink{
			RawPath:      fmt.Sprintf("%s.content[%d].%s", in.rawSlide(), idx, field),
			SemanticPath: in.semSlide() + ".slots." + name,
		})
	}
	// The page's own subtitle line (go-slide-creator-woreu) fills the layout's
	// subtitle box unless slots names one.
	if _, own := slots["subtitle"]; !own {
		if sub := strField(in.Body, "subtitle"); sub != "" {
			idx := appendContent(slide, textContent("subtitle", sub))
			links = append(links, SourceLink{
				RawPath:      fmt.Sprintf("%s.content[%d].text_value", in.rawSlide(), idx),
				SemanticPath: in.semSlide() + ".subtitle",
			})
		}
	}
	links = append(links, applyTakeaway(slide, in)...)
	return slide, links, nil
}

// slotContent is the content item one slot becomes, and the name of the raw
// field that carries its value; ok is false for a value of no usable shape.
func slotContent(id string, v any) (c deckinput.ContentInput, field string, ok bool) {
	switch SlotValueKind(v) {
	case SlotText:
		text, _ := scalarText(v)
		return textContent(id, text), "text_value", text != ""
	case SlotBullets:
		m, isObj := v.(map[string]any)
		if isObj {
			list := slotBulletLines(m["bullets"])
			c := bulletsContent(id, list)
			c.PlainList = slotPlain(m)
			return c, "bullets_value", len(list) > 0
		}
		list := slotBulletLines(v)
		return bulletsContent(id, list), "bullets_value", len(list) > 0
	case SlotLeadBullets:
		m, _ := v.(map[string]any)
		list := slotBulletLines(m["bullets"])
		lead := strField(m, "lead")
		c := bodyAndBulletsContent(id, lead, list)
		c.BodyAndBulletsValue.InheritLead = true
		c.BodyAndBulletsValue.Plain = slotPlain(m)
		return c, "body_and_bullets_value", lead != "" || len(list) > 0
	case SlotImage:
		m, _ := v.(map[string]any)
		return slotImage(id, m)
	case SlotChart:
		spec := chartSpec(map[string]any{"chart": v})
		if spec == nil {
			return c, "", false
		}
		// The description a screen reader announces: {type, data, alt}.
		m, _ := v.(map[string]any)
		spec.Alt = strField(m, "alt")
		return diagramContent(id, spec), "diagram_value", true
	case SlotTable:
		m, _ := v.(map[string]any)
		return slotTable(id, m)
	}
	return c, "", false
}

func slotImage(id string, m map[string]any) (deckinput.ContentInput, string, bool) {
	img := imageCaseImageFrom(map[string]any{"image": m})
	if img == nil {
		return deckinput.ContentInput{}, "", false
	}
	return deckinput.ContentInput{PlaceholderID: id, Type: "image", ImageValue: &deckinput.ImageInput{
		Path: img.Path, URL: img.URL, Alt: img.Alt, Fit: img.Fit, FocalPoint: img.FocalPoint,
	}}, "image_value", true
}

func slotTable(id string, m map[string]any) (deckinput.ContentInput, string, bool) {
	headers := tableHeaders(m)
	rows := tableRows(m, len(headers))
	if len(headers) == 0 || len(rows) == 0 {
		return deckinput.ContentInput{}, "", false
	}
	table := &jsonschema.TableInput{Headers: headers, Rows: rows, ColumnWidths: TableColumnWidths(m), Alt: strField(m, "alt")}
	if a := tableColumnAlignments(m, len(headers)); len(a) > 0 {
		table.ColumnAlignments = a
	}
	if style := tableStyle(m, headers); style != nil {
		table.Style = style
	}
	return deckinput.ContentInput{PlaceholderID: id, Type: "table", TableValue: table}, "table_value", true
}
