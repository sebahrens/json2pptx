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
	// Names lists the other ways an author can name the layout: its hint
	// key, aliases and display name.
	Names []string
}

// Matches reports whether name is the layout's id or one of its names, case
// aside.
func (l KindLayout) Matches(name string) bool {
	name = strings.TrimSpace(name)
	return name != "" && (strings.EqualFold(l.LayoutID, name) ||
		slices.ContainsFunc(l.Names, func(n string) bool { return strings.EqualFold(n, name) }))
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
	// ExtraSem lists further semantic paths whose text a fold merged into
	// this field, so a fit finding on the slot still traces to each of them.
	ExtraSem []string
}

// slideEyebrow is the pseudo slot of the slide's own eyebrow line: a title
// layout with no eyebrow or subtitle placeholder still shows the text as the
// small label above the title, as the pattern route does.
const slideEyebrow = "\x00eyebrow"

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
	"image_case":    "title, image, eyebrow, heading, body, bullets, metrics, caption",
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
	// Callouts on the picture have no slot vocabulary: the pattern draws
	// them. Metrics fit a `metrics` slot, or fold into bullets / the body.
	if len(ImageCaseCallouts(in.Body)) > 0 || v.Image == nil {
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
	if len(v.Metrics) > 0 {
		lines := make([]string, len(v.Metrics))
		for i, m := range v.Metrics {
			lines[i] = m.Value + " " + m.Label
		}
		fs = append(fs, slotField{Slot: "metrics", Sem: ".metrics", Bullets: lines})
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

// BindOutcome is the result of BindOnLayout for one slide.
type BindOutcome struct {
	Slide    *deckinput.SlideInput
	Links    []SourceLink
	LayoutID string
	// Reason says why no layout took the slide ("" when one did).
	Reason string
	// Near names the layout that came closest and Drop the semantic fields
	// (slide-relative, no leading dot) it has no slot for: the slide fits it
	// without them. Both are empty when no layout misses by fields alone.
	Near string
	Drop []string
	// Folded names the fields placed in a slot other than their own (a
	// subtitle into the eyebrow line, bullets into the body slot).
	Folded []string
}

// CompileOnLayout compiles a slide of the kind onto the first layout in the
// catalog that fits it. It returns the layout id used, or, when the catalog
// holds layouts for the kind but none fits, ok false with the reason the
// nearest candidate was refused ("" when the kind has no layouts).
func CompileOnLayout(kind string, in Input, cat KindLayouts) (slide *deckinput.SlideInput, links []SourceLink, layoutID, reason string, ok bool) {
	o := BindOnLayout(kind, in, cat, "")
	return o.Slide, o.Links, o.LayoutID, o.Reason, o.Slide != nil
}

// BindOnLayout is CompileOnLayout with the detail the render step reports. A
// layout with no slot for a field the slide carries still takes the slide
// when the field folds into another slot (a title slide's subtitle into its
// eyebrow line; an image case's bullets and metrics into the body slot): the
// slide fills the slots that exist and nothing is dropped. only, when not
// empty, restricts the candidates to the layout with that id (the author
// named it).
func BindOnLayout(kind string, in Input, cat KindLayouts, only string) BindOutcome {
	var out BindOutcome
	binder, bindable := kindBinders[kind]
	candidates := cat[kind]
	if only != "" {
		candidates = slices.DeleteFunc(slices.Clone(candidates), func(l KindLayout) bool { return l.LayoutID != only })
	}
	if !bindable || len(candidates) == 0 {
		return out
	}
	fields, count, extracted := binder.extract(in)
	if !extracted {
		out.Reason = "the slide's content cannot be mapped onto slots"
		return out
	}
	if in.Title != "" {
		fields = append([]slotField{{Slot: "title", Sem: ".title", Text: in.Title}}, fields...)
	}
	authored := fields
	bestMisses := -1
	for _, l := range candidates {
		fields, folded := foldMissingSlots(l, kind, mergeTextSlots(l, authored))
		missing, other := layoutMisfit(l, fields, binder.indexed, count)
		if other == "" && len(missing) == 0 && binder.coverImage && l.hasSlot("image") && !hasImageField(fields) {
			other = `the layout has a picture slot ("image") the slide has no picture for`
		}
		if other != "" || len(missing) > 0 {
			// The nearest candidate explains the refusal: the fewest fields
			// it has no slot for, and no other obstacle.
			misses := len(missing)
			if other != "" {
				misses += 1000
			}
			if bestMisses < 0 || misses < bestMisses {
				bestMisses = misses
				why := other
				if why == "" {
					why = missingSlotReason(missing)
				}
				out.Reason = fmt.Sprintf("layout %q: %s", l.LayoutID, why)
				out.Near, out.Drop = "", nil
				if other == "" {
					out.Near = l.LayoutID
					for _, f := range missing {
						out.Drop = append(out.Drop, strings.TrimPrefix(f.Sem, "."))
					}
				}
			}
			continue
		}
		slide := &deckinput.SlideInput{SlideType: cmp.Or(binder.slideType, "content"), LayoutID: l.LayoutID, OptionalPictureSlots: binder.coverImage}
		var links []SourceLink
		for _, f := range fields {
			links = append(links, appendSlotField(slide, in, f)...)
		}
		links = append(links, applyTakeaway(slide, in)...)
		return BindOutcome{Slide: slide, Links: links, LayoutID: l.LayoutID, Folded: folded}
	}
	return out
}

func missingSlotReason(missing []slotField) string {
	f := missing[0]
	return fmt.Sprintf("no slot %q for the slide's %s", f.Slot, strings.TrimPrefix(f.Sem, "."))
}

// foldMissingSlots places a field the layout has no slot for into one it has,
// where the content survives whole: a title slide's subtitle becomes its
// eyebrow line, an image case's metrics and bullets go into the body slot and
// its caption after the body text. A field with nowhere to go stays as it is
// (layoutMisfit then refuses the layout). It names each folded field.
func foldMissingSlots(l KindLayout, kind string, fields []slotField) ([]slotField, []string) {
	fields = slices.Clone(fields)
	var folded []string
	at := func(slot string) int {
		return slices.IndexFunc(fields, func(f slotField) bool { return f.Slot == slot })
	}
	// into merges field src into field dst (both present) and removes src.
	into := func(src, dst int) {
		fields[dst].ExtraSem = append(fields[dst].ExtraSem, fields[src].Sem)
		fields = slices.Delete(fields, src, src+1)
	}
	switch kind {
	case "title":
		if i := at("eyebrow"); i >= 0 && !l.hasSlot("eyebrow") {
			fields[i].Slot = slideEyebrow
		}
		if i := at("subtitle"); i >= 0 && !l.hasSlot("subtitle") {
			switch {
			case l.hasSlot("eyebrow") && at("eyebrow") < 0:
				fields[i].Slot = "eyebrow"
				folded = append(folded, "subtitle")
			case at(slideEyebrow) < 0 && at("eyebrow") < 0:
				fields[i].Slot = slideEyebrow
				folded = append(folded, "subtitle")
			}
		}
	case "image_case":
		if m := at("metrics"); m >= 0 && !l.hasSlot("metrics") && (l.hasSlot("bullets") || l.hasSlot("body")) {
			if b := at("bullets"); b >= 0 {
				fields[b].Bullets = append(slices.Clone(fields[b].Bullets), fields[m].Bullets...)
				into(m, b)
			} else {
				fields[m].Slot = "bullets"
			}
			folded = append(folded, "metrics")
		}
		if b := at("bullets"); b >= 0 && !l.hasSlot("bullets") && l.hasSlot("body") {
			if d := at("body"); d >= 0 {
				fields[d].Bullets = fields[b].Bullets
				into(b, d)
			} else {
				fields[b].Slot = "body"
			}
			folded = append(folded, "bullets")
		}
		if c := at("caption"); c >= 0 && !l.hasSlot("caption") && l.hasSlot("body") {
			if d := at("body"); d >= 0 {
				fields[d].Text = strings.TrimSpace(fields[d].Text + "\n" + fields[c].Text)
				into(c, d)
			} else {
				fields[c].Slot = "body"
			}
			folded = append(folded, "caption")
		}
	}
	return fields, folded
}

// slotLen is the number of characters a field puts in its slot.
func slotLen(f slotField) int {
	n := runeLen(f.Text)
	for _, b := range f.Bullets {
		n += runeLen(b)
	}
	return n
}

// layoutMisfit says why a layout cannot take the fields: the fields it has no
// slot for, and the first other obstacle (a text over a slot's max_chars, more
// entries on the layout than on the slide). Both are empty when it fits.
func layoutMisfit(l KindLayout, fields []slotField, indexed string, count int) (missing []slotField, other string) {
	for _, f := range fields {
		if f.Slot == slideEyebrow {
			continue
		}
		maxChars, has := l.Slots[f.Slot]
		if !has {
			missing = append(missing, f)
			continue
		}
		if n := slotLen(f); maxChars > 0 && n > maxChars && other == "" {
			other = fmt.Sprintf("slot %q holds %d characters; the slide has %d", f.Slot, maxChars, n)
		}
	}
	if indexed != "" && other == "" {
		prefix := indexed + "_" + strconv.Itoa(count+1) + "."
		for name := range l.Slots {
			if strings.HasPrefix(name, prefix) {
				other = fmt.Sprintf("the layout holds more than the slide's %d %s entries", count, indexed)
				break
			}
		}
	}
	return missing, other
}

// appendSlotField places one field on the slide and returns the source links
// of the raw element it became: one per semantic field folded into it.
func appendSlotField(slide *deckinput.SlideInput, in Input, f slotField) []SourceLink {
	var c deckinput.ContentInput
	field := "text_value"
	rawPath := ""
	switch {
	case f.Slot == slideEyebrow:
		slide.Eyebrow = f.Text
		rawPath = in.rawSlide() + ".eyebrow"
	case f.Image != nil:
		c = deckinput.ContentInput{PlaceholderID: f.Slot, Type: "image", ImageValue: &deckinput.ImageInput{
			Path: f.Image.Path, URL: f.Image.URL, Alt: firstNonEmpty(f.Image.Alt, f.Text), Fit: f.Image.Fit, FocalPoint: f.Image.FocalPoint,
		}}
		field = "image_value"
	case len(f.Bullets) > 0 && f.Text != "":
		c, field = bodyAndBulletsContent(f.Slot, f.Text, f.Bullets), "body_and_bullets_value"
	case len(f.Bullets) > 0:
		c, field = bulletsContent(f.Slot, f.Bullets), "bullets_value"
	default:
		c = textContent(f.Slot, f.Text)
	}
	if rawPath == "" {
		rawPath = fmt.Sprintf("%s.content[%d].%s", in.rawSlide(), appendContent(slide, c), field)
	}
	links := []SourceLink{{RawPath: rawPath, SemanticPath: in.semSlide() + f.Sem}}
	for _, sem := range f.ExtraSem {
		links = append(links, SourceLink{RawPath: rawPath, SemanticPath: in.semSlide() + sem})
	}
	return links
}
