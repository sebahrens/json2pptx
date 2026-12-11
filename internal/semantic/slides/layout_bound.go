package slides

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/sebahrens/json2pptx/internal/deckinput"
)

// Layout-native kinds (go-slide-creator-w5h5k).
//
// A template declares `layout_hints.<layout>.kind = <kind>` with `slots`
// naming the layout's placeholders. A slide of that kind then renders into the
// layout's placeholders instead of drawing the kind's pattern. The slot names
// each kind reads are the vocabulary below; indexed slots count from 1
// (member_1.name, kpi_2.value, item_3.image). A layout fits a slide when it
// declares a slot for every field the slide carries (a field with no slot
// would be dropped, so the slide keeps its pattern instead), an indexed kind
// has exactly as many entries as the layout has, and no text exceeds a slot's
// max_chars.

// KindLayout is one layout bound to a kind by the template's metadata.
type KindLayout struct {
	// LayoutID is the layout_id the compiled slide names: the layout's first
	// alias, else its hint key (slideLayoutN id or display name).
	LayoutID string
	// Slots maps each declared slot name to its max_chars (0 when unbounded).
	Slots map[string]int
}

func (l KindLayout) hasSlot(name string) bool {
	_, ok := l.Slots[name]
	return ok
}

func hasImageField(fields []slotField) bool {
	return slices.ContainsFunc(fields, func(f slotField) bool { return f.Image != nil })
}

// KindLayouts lists, per DeckSpec kind, the layouts a template binds to it in
// a stable order.
type KindLayouts map[string][]KindLayout

// slotField is one value bound to a named slot.
type slotField struct {
	Slot    string
	Sem     string // semantic path suffix, e.g. ".members[0].name"
	Text    string
	Image   *imageCaseImage
	Bullets []string
}

// kindBinder extracts a kind's slot values. indexed is the prefix of the
// slots that count entries ("member" for member_N.*), "" when none do;
// count is the number of entries.
type kindBinder struct {
	indexed string
	extract func(in Input) (fields []slotField, count int, ok bool)
	// slideType is the slide_type hint of the compiled slide ("content" when
	// empty).
	slideType string
	// coverImage makes a layout that declares an `image` slot fit only a
	// slide that carries a picture: an empty photo frame would be dropped
	// and leave a hole (title and closing slides).
	coverImage bool
}

var kindBinders = map[string]kindBinder{
	"team":          {indexed: "member", extract: teamSlots},
	"stat":          {extract: statSlots},
	"quote":         {extract: quoteSlots},
	"kpi_snapshot":  {indexed: "kpi", extract: kpiSlots},
	"image_case":    {extract: imageCaseSlots},
	"big_statement": {extract: bigStatementSlots},
	"photo_grid":    {indexed: "item", extract: photoGridSlots},
	"title":         {extract: titleSlots, slideType: "title", coverImage: true},
	"closing":       {extract: closingSlots, slideType: "title", coverImage: true},
}

// HintKind maps the `kind` a layout hint declares onto the DeckSpec kind it
// binds, or "" when the hint names none this compiler renders onto a layout.
// Case, dashes and a few natural spellings are accepted.
func HintKind(hint string) string {
	k := strings.ReplaceAll(strings.ToLower(strings.TrimSpace(hint)), "-", "_")
	switch k {
	case "kpi", "kpis", "kpi_snapshot":
		return "kpi_snapshot"
	case "statement", "big_statement":
		return "big_statement"
	case "imagecase", "image_case":
		return "image_case"
	case "people":
		return "team"
	case "cover", "title_slide":
		return "title"
	case "conclusion":
		return "closing"
	}
	if _, ok := kindBinders[k]; ok {
		return k
	}
	return ""
}

// kindSlotVocabulary spells the slot names each bindable kind reads.
var kindSlotVocabulary = map[string]string{
	"team":          "title, member_N.name|role|bio|photo (or member_N.text)",
	"stat":          "title, value, label, context",
	"quote":         "title, quote, attribution, role",
	"kpi_snapshot":  "title, kpi_N.value|label|delta|comparator (or kpi_N.text)",
	"image_case":    "title, image, eyebrow, heading, body, bullets, caption",
	"big_statement": "title, statement, context, image",
	"photo_grid":    "title, item_N.image|heading|body (or item_N.text)",
	"title":         "title, subtitle, eyebrow, image",
	"closing":       "title, subtitle, bullets, image",
}

// KindSlotVocabulary lists the slot names a layout bound to the kind declares
// ("" for a kind that cannot bind). N counts entries from 1.
func KindSlotVocabulary(kind string) string { return kindSlotVocabulary[kind] }

// BindableKind reports whether a kind can render onto a bound layout.
func BindableKind(kind string) bool {
	_, ok := kindBinders[kind]
	return ok
}

// CompileOnLayout compiles a slide of the kind onto the first layout in the
// catalog that fits it. It returns the layout id used, or, when the catalog
// holds layouts for the kind but none fits, ok false with the reason the first
// candidate was refused ("" when the kind has no layouts).
func CompileOnLayout(kind string, in Input, cat KindLayouts) (slide *deckinput.SlideInput, links []SourceLink, layoutID, reason string, ok bool) {
	binder, bindable := kindBinders[kind]
	candidates := cat[kind]
	if !bindable || len(candidates) == 0 {
		return nil, nil, "", "", false
	}
	fields, count, extracted := binder.extract(in)
	if !extracted {
		return nil, nil, "", "the slide's content cannot be mapped onto slots", false
	}
	if in.Title != "" {
		fields = append([]slotField{{Slot: "title", Sem: ".title", Text: in.Title}}, fields...)
	}
	authored := fields
	for _, l := range candidates {
		fields := mergeTextSlots(l, authored)
		why := layoutRefusal(l, fields, binder.indexed, count)
		if why == "" && binder.coverImage && l.hasSlot("image") && !hasImageField(fields) {
			why = `the layout has a picture slot ("image") the slide has no picture for`
		}
		if why != "" {
			if reason == "" {
				reason = fmt.Sprintf("layout %q: %s", l.LayoutID, why)
			}
			continue
		}
		slide = &deckinput.SlideInput{SlideType: cmp.Or(binder.slideType, "content"), LayoutID: l.LayoutID, OptionalPictureSlots: binder.coverImage}
		for _, f := range fields {
			links = append(links, appendSlotField(slide, in, f))
		}
		links = append(links, applyTakeaway(slide, in)...)
		return slide, links, l.LayoutID, "", true
	}
	return nil, nil, "", reason, false
}

// mergeTextSlots joins the text fields of an entry whose own slots the layout
// lacks into the entry's single `<entry>.text` slot (member_1.text takes name,
// role and bio, one per line), when the layout declares one.
func mergeTextSlots(l KindLayout, fields []slotField) []slotField {
	var out []slotField
	merged := map[string]int{} // entry prefix -> index in out
	for _, f := range fields {
		prefix, _, nested := strings.Cut(f.Slot, ".")
		_, hasOwn := l.Slots[f.Slot]
		_, hasText := l.Slots[prefix+".text"]
		if !nested || hasOwn || !hasText || f.Image != nil || len(f.Bullets) > 0 {
			out = append(out, f)
			continue
		}
		if at, seen := merged[prefix]; seen {
			out[at].Text += "\n" + f.Text
			continue
		}
		merged[prefix] = len(out)
		out = append(out, slotField{Slot: prefix + ".text", Sem: f.Sem, Text: f.Text})
	}
	return out
}

// layoutRefusal says why a layout cannot take the fields, or "" when it can.
func layoutRefusal(l KindLayout, fields []slotField, indexed string, count int) string {
	for _, f := range fields {
		maxChars, has := l.Slots[f.Slot]
		if !has {
			return fmt.Sprintf("no slot %q for the slide's %s", f.Slot, strings.TrimPrefix(f.Sem, "."))
		}
		if maxChars > 0 && runeLen(f.Text) > maxChars {
			return fmt.Sprintf("slot %q holds %d characters; the slide has %d", f.Slot, maxChars, runeLen(f.Text))
		}
	}
	if indexed != "" {
		prefix := indexed + "_" + strconv.Itoa(count+1) + "."
		for name := range l.Slots {
			if strings.HasPrefix(name, prefix) {
				return fmt.Sprintf("the layout holds more than the slide's %d %s entries", count, indexed)
			}
		}
	}
	return ""
}

func appendSlotField(slide *deckinput.SlideInput, in Input, f slotField) SourceLink {
	var c deckinput.ContentInput
	field := "text_value"
	switch {
	case f.Image != nil:
		c = deckinput.ContentInput{PlaceholderID: f.Slot, Type: "image", ImageValue: &deckinput.ImageInput{
			Path: f.Image.Path, URL: f.Image.URL, Alt: firstNonEmpty(f.Image.Alt, f.Text), Fit: f.Image.Fit, FocalPoint: f.Image.FocalPoint,
		}}
		field = "image_value"
	case len(f.Bullets) > 0:
		c, field = bulletsContent(f.Slot, f.Bullets), "bullets_value"
	default:
		c = textContent(f.Slot, f.Text)
	}
	idx := appendContent(slide, c)
	return SourceLink{
		RawPath:      fmt.Sprintf("%s.content[%d].%s", in.rawSlide(), idx, field),
		SemanticPath: in.semSlide() + f.Sem,
	}
}

func textSlot(slot, sem, text string) (slotField, bool) {
	if strings.TrimSpace(text) == "" {
		return slotField{}, false
	}
	return slotField{Slot: slot, Sem: sem, Text: text}, true
}

// addText appends a text slot when the value is not blank.
func addText(fs []slotField, slot, sem, text string) []slotField {
	if f, ok := textSlot(slot, sem, text); ok {
		fs = append(fs, f)
	}
	return fs
}

func titleSlots(in Input) ([]slotField, int, bool) {
	var fs []slotField
	fs = addText(fs, "subtitle", ".subtitle", strField(in.Body, "subtitle"))
	fs = addText(fs, "eyebrow", ".eyebrow", strField(in.Body, "eyebrow"))
	if img := imageCaseImageFrom(in.Body); img != nil {
		fs = append(fs, slotField{Slot: "image", Sem: ".image", Image: img, Text: in.Title})
	}
	return fs, 0, true
}

func closingSlots(in Input) ([]slotField, int, bool) {
	var fs []slotField
	fs = addText(fs, "subtitle", ".subtitle", strField(in.Body, "subtitle"))
	if bullets, field := closingBullets(in.Body); len(bullets) > 0 {
		fs = append(fs, slotField{Slot: "bullets", Sem: "." + field, Bullets: bullets})
	}
	if img := imageCaseImageFrom(in.Body); img != nil {
		fs = append(fs, slotField{Slot: "image", Sem: ".image", Image: img, Text: in.Title})
	}
	return fs, 0, true
}

func teamSlots(in Input) ([]slotField, int, bool) {
	members := TeamMembers(in.Body)
	if len(members) == 0 {
		return nil, 0, false
	}
	field := teamMembersField(in.Body)
	var fs []slotField
	for i, m := range members {
		p, sem := "member_"+strconv.Itoa(i+1), fmt.Sprintf(".%s[%d]", field, i)
		fs = addText(fs, p+".name", sem+".name", m.Name)
		fs = addText(fs, p+".role", sem+".role", m.Role)
		fs = addText(fs, p+".bio", sem+".bio", m.Bio)
		if m.Photo != nil {
			fs = append(fs, slotField{Slot: p + ".photo", Sem: sem + ".photo", Image: m.Photo, Text: m.Name})
		}
	}
	return fs, len(members), true
}

func statSlots(in Input) ([]slotField, int, bool) {
	v := statValues(in.Body)
	if v.Value == "" {
		return nil, 0, false
	}
	value := strings.TrimSpace(v.Value + " " + v.Unit)
	var fs []slotField
	fs = addText(fs, "value", "."+statValueField(in.Body), value)
	// A label that only repeats the title (the planner's default) is not a
	// second field.
	if v.Label != in.Title {
		fs = addText(fs, "label", ".label", v.Label)
	}
	fs = addText(fs, "context", ".context", v.Context)
	return fs, 0, true
}

func quoteSlots(in Input) ([]slotField, int, bool) {
	quotes := Quotes(in.Body)
	if len(quotes) != 1 {
		return nil, 0, false
	}
	q, field := quotes[0], "."+quoteFieldName(in.Body)
	var fs []slotField
	fs = addText(fs, "quote", field, q.Text)
	fs = addText(fs, "attribution", ".attribution", q.Name)
	fs = addText(fs, "role", ".role", q.Role)
	return fs, 0, true
}

func kpiSlots(in Input) ([]slotField, int, bool) {
	cells, field := kpiCells(in.Body)
	if len(cells) == 0 {
		return nil, 0, false
	}
	var fs []slotField
	for i, c := range cells {
		p, sem := "kpi_"+strconv.Itoa(i+1), fmt.Sprintf(".%s[%d]", field, i)
		fs = addText(fs, p+".value", sem+".value", c.Big)
		fs = addText(fs, p+".label", sem+".label", c.Small)
		fs = addText(fs, p+".delta", sem+".delta", c.Sub)
		fs = addText(fs, p+".comparator", sem+".comparator", c.Comparator)
	}
	return fs, len(cells), true
}

func imageCaseSlots(in Input) ([]slotField, int, bool) {
	v := imageCaseFrom(in.Body)
	// Metrics and callouts have no slot vocabulary: the pattern draws them.
	if len(v.Metrics) > 0 || len(ImageCaseCallouts(in.Body)) > 0 || v.Image == nil {
		return nil, 0, false
	}
	fs := []slotField{{Slot: "image", Sem: ".image", Image: v.Image, Text: firstNonEmpty(v.Caption, v.ImageLabel, v.Heading)}}
	fs = addText(fs, "eyebrow", ".eyebrow", v.Eyebrow)
	fs = addText(fs, "heading", ".heading", v.Heading)
	fs = addText(fs, "body", ".body", v.Body)
	fs = addText(fs, "caption", ".caption", v.Caption)
	if len(v.Bullets) > 0 {
		fs = append(fs, slotField{Slot: "bullets", Sem: ".bullets", Bullets: v.Bullets})
	}
	return fs, 0, true
}

func bigStatementSlots(in Input) ([]slotField, int, bool) {
	v := bigStatementFrom(in.Body)
	if v.Statement == "" {
		return nil, 0, false
	}
	var fs []slotField
	fs = addText(fs, "statement", ".statement", v.Statement)
	fs = addText(fs, "context", ".context", v.Context)
	if v.Image != nil {
		fs = append(fs, slotField{Slot: "image", Sem: ".image", Image: v.Image, Text: v.Statement})
	}
	return fs, 0, true
}

func photoGridSlots(in Input) ([]slotField, int, bool) {
	items := photoGridItems(in.Body)
	if len(items) == 0 {
		return nil, 0, false
	}
	var fs []slotField
	for i, it := range items {
		p, sem := "item_"+strconv.Itoa(i+1), fmt.Sprintf(".items[%d]", i)
		if it.Image != nil {
			fs = append(fs, slotField{Slot: p + ".image", Sem: sem + ".image", Image: it.Image, Text: it.Heading})
		}
		fs = addText(fs, p+".heading", sem+".heading", it.Heading)
		fs = addText(fs, p+".body", sem+".body", it.Body)
	}
	return fs, len(items), true
}

// SortedKindLayouts orders a catalog's layouts by layout id so the choice
// between two fitting layouts is stable.
func SortedKindLayouts(cat KindLayouts) {
	for _, ls := range cat {
		slices.SortFunc(ls, func(a, b KindLayout) int { return strings.Compare(a.LayoutID, b.LayoutID) })
	}
}
