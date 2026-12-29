package slides

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/types"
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
	// Actual maps a slot this package reads to the placeholder name the
	// layout declares for it, where they differ (a layout's `stat_1.value`
	// slot is the stat kind's `value`).
	Actual map[string]string
	// Variant marks a layout the author keeps for explicit use (a dark or
	// alternate variant of another layout); it is tried after the base ones.
	Variant bool
	// Implicit marks a layout derived from the template's placeholders, not
	// bound by a layout_hints entry.
	Implicit bool
	// TwoUp marks an implicit layout the template itself builds for two side
	// by side views (tagged two-column, or a Two Content layout) with a text
	// placeholder per view: a two-column comparison sits on it by default
	// (go-slide-creator-qslw4).
	TwoUp bool
	// Mapped marks a layout the deck's meta.layout_map steers the kind to: a
	// slide that does not fit it is a warning the author can act on.
	Mapped bool
	// Boxes maps a slot to the placeholder frame its text is measured
	// against (implicit layouts): a text that fits no size between the
	// placeholder's own and 80% of it makes the layout a miss, so small type
	// is refused by measurement, not by a halved character estimate.
	Boxes map[string]SlotBox
	// Title is the layout's visible title frame (implicit layouts): a title it
	// cannot hold makes the layout a miss. Nil where the title is hidden or its
	// frame is not known.
	Title *TitleBox
	// titleAdvisory is Title kept for a layout the author chose (named, or
	// mapped by meta.layout_map): its title never blocks the layout, but a
	// title that does not fit is reported (go-slide-creator-i2z5m).
	titleAdvisory *TitleBox
	// NativeChart marks an implicit layout that takes a chart in a body
	// placeholder: a deck that asks for chart_output "native" binds a chart
	// there, where it is an editable chart; a picture in a body frame reads
	// worse than the drawn pattern, so no other deck uses it.
	NativeChart bool
	// Required lists slots a slide must fill for the layout to take it: a
	// stat column's description body left empty leaves the designer's column
	// half empty, which the drawn figures avoid.
	Required []string
	// BandBottom is the lowest edge text may reach on a slide that carries a
	// takeaway and / or a source line: the generator cuts every content
	// frame to it. It is nil where the layout's frames are not known.
	BandBottom func(takeaway string, hasSource bool) (limit int64, ok bool)
	// SlideW and SlideH are the slide size in EMU, set for derived layouts: a
	// composed layout (an image case's text column) is placed in percent of it.
	SlideW, SlideH int64
	// RuleCrossesBand reports whether a rule the layout draws (a column
	// separator) runs through the zone a takeaway band or source line takes
	// below the content frame: the band would be drawn across it. It is nil
	// where the layout's rules are not known (go-slide-creator-zslnv).
	RuleCrossesBand func(takeaway string, hasSource bool) bool
}

// withoutFillGate is the layout with the share of its frame the text must fill
// waived, in a copy of its boxes.
func (l KindLayout) withoutFillGate() KindLayout {
	boxes := make(map[string]SlotBox, len(l.Boxes))
	for slot, b := range l.Boxes {
		b.MinFill, b.MinInk = 0, 0
		boxes[slot] = b
	}
	l.Boxes = boxes
	// The author named this layout: titles never block. The render wraps and
	// shrinks the headline to its frame (and says so), so it is no reason to
	// refuse the layout the author chose.
	l.titleAdvisory, l.Title = l.Title, nil
	return l
}

// chosen is the layout with its title gate lifted because the author picked it
// (meta.layout_map): the render wraps and shrinks the headline.
func (l KindLayout) chosen() KindLayout {
	if l.Title != nil {
		l.titleAdvisory, l.Title = l.Title, nil
	}
	return l
}

// BelowBand is the layout with its measured boxes cut to the frame left
// under a takeaway band and source line, as the generator cuts the
// placeholders (go-slide-creator-4hh6d): text is fitted, filled and raised
// against the frame it will have.
func (l KindLayout) BelowBand(takeaway string, hasSource bool) KindLayout {
	if l.BandBottom == nil || (takeaway == "" && !hasSource) || len(l.Boxes) == 0 {
		return l
	}
	limit, ok := l.BandBottom(takeaway, hasSource)
	if !ok {
		return l
	}
	boxes := make(map[string]SlotBox, len(l.Boxes))
	for slot, b := range l.Boxes {
		if bottom := b.YEMU + b.HeightEMU; b.YEMU < limit && bottom > limit {
			if b.FillEMU == 0 {
				b.FillEMU = b.HeightEMU
			}
			b.HeightEMU = limit - b.YEMU
		}
		boxes[slot] = b
	}
	l.Boxes = boxes
	return l
}

// NativeChartTypes are the chart types the generator writes as editable
// chart parts (generator.nativeChartTypes).
var NativeChartTypes = []string{"bar_chart", "grouped_bar_chart", "line_chart", "pie_chart"}

// NativeChartSlide reports whether the slide's chart is one a deck that
// asks for native chart output writes as an editable chart.
func NativeChartSlide(body map[string]any) bool {
	spec := chartSpec(body)
	return spec != nil && slices.Contains(NativeChartTypes, spec.Type)
}

// WithoutNativeChart returns the catalog's layouts of a kind less those only
// a native chart uses.
func WithoutNativeChart(layouts []KindLayout) []KindLayout {
	if !slices.ContainsFunc(layouts, func(l KindLayout) bool { return l.NativeChart }) {
		return layouts
	}
	return slices.DeleteFunc(slices.Clone(layouts), func(l KindLayout) bool { return l.NativeChart })
}

// placeholder is the placeholder id the compiled slide names for a slot.
func (l KindLayout) placeholder(slot string) string {
	if a, ok := l.Actual[slot]; ok {
		return a
	}
	return slot
}

// Matches reports whether name is the layout's id or one of its names, case
// aside.
func (l KindLayout) Matches(name string) bool {
	name = strings.TrimSpace(name)
	return name != "" && (strings.EqualFold(l.LayoutID, name) ||
		slices.ContainsFunc(l.Names, func(n string) bool { return strings.EqualFold(strings.TrimSpace(n), name) }))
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
	Diagram  *types.DiagramSpec
	Table    *deckinput.TableInput
	// Groups are headed bullet groups: a bold header over its bullets.
	Groups []deckinput.BulletGroupInput
}

// Pseudo slots: slide-level fields that need no placeholder. A title layout
// with no eyebrow or subtitle placeholder still shows the text as the small
// label above the title (as the pattern route does); the takeaway and source
// bands are drawn by the engine on any layout.
const (
	slideEyebrow  = "\x00eyebrow"
	slideTakeaway = "\x00takeaway"
	slideSource   = "\x00source"
)

func pseudoSlot(slot string) bool {
	return slot == slideEyebrow || slot == slideTakeaway || slot == slideSource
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
	// columns marks a kind whose entries fill the layout's body, body_2,
	// body_3 … placeholders in order (column text layouts).
	columns bool
	// peerColumns marks columns that are peers (a comparison's two sides):
	// they share one text size.
	peerColumns bool
	// optionalPictures drops a picture slot the slide has no picture for
	// (a team member without a photo) without a PLACEHOLDER_UNFILLED note.
	optionalPictures bool
	// drawnHolds reports a slide the kind's drawn form holds better than a
	// native layout: it binds only where the author names the layout.
	drawnHolds func(body map[string]any) bool
}

var kindBinders = map[string]kindBinder{
	"team":          {indexed: "member", extract: teamSlots, optionalPictures: true},
	"stat":          {extract: statSlots},
	"quote":         {extract: quoteSlots},
	"kpi_snapshot":  {indexed: "kpi", extract: kpiSlots, optionalPictures: true},
	"image_case":    {extract: imageCaseSlots},
	"big_statement": {extract: bigStatementSlots},
	"photo_grid":    {indexed: "item", extract: photoGridSlots},
	"pillars":       {indexed: "pillar", extract: pillarSlots, optionalPictures: true},
	"plain_list":    {indexed: "item", extract: plainListSlots},
	"process":       {indexed: "step", extract: processSlots, optionalPictures: true},
	"title":         {extract: titleSlots, slideType: "title", coverImage: true},
	"closing":       {extract: closingSlots, slideType: "title", coverImage: true},
	"chart_insight": {extract: chartSlots},
	"table":         {extract: tableSlots},
	"comparison":    {columns: true, peerColumns: true, extract: comparisonSlots},
	"prose_2col":    {columns: true, peerColumns: true, extract: proseSlots},
	"next_steps":    {extract: nextStepsSlots, drawnHolds: nextStepsDrawnHolds},
	"agenda":        {extract: agendaSlots},
	// agenda_subtitled is a subtitled agenda the drawn rows cannot hold, on
	// the template's plain content layout; the implicit catalog derives it.
	AgendaSubtitledKind: {extract: agendaSubtitledSlots},
	"checklist":         {extract: checklistSlots},
	// closing_asks is a closing slide's bullets on the template's own content
	// layout; the implicit catalog derives it, never a template hint.
	"closing_asks": {extract: closingAsksSlots},

	"executive_summary": {columns: true, extract: execSummarySlots},
}

// HintKind maps the `kind` a layout hint declares onto the DeckSpec kind it
// binds, or "" when the hint names none this compiler renders onto a layout.
// Case, dashes and a few natural spellings are accepted.
func HintKind(hint string) string {
	if kinds := HintKinds(hint); len(kinds) > 0 {
		return kinds[0]
	}
	return ""
}

// HintKinds is HintKind for a hint that serves several kinds: the layout
// families onboard-template names (`chart`, `table`, `image-text`, `columns`)
// bind the DeckSpec kinds whose content they hold, and a `columns` layout
// takes a comparison or an executive summary alike.
func HintKinds(hint string) []string {
	k := strings.ReplaceAll(strings.ToLower(strings.TrimSpace(hint)), "-", "_")
	switch k {
	case "chart", "chart_text":
		return []string{"chart_insight"}
	case "table", "table_text":
		return []string{"table"}
	case "image_text", "picture_text":
		return []string{"image_case"}
	case "columns", "text_columns":
		return []string{"comparison", "executive_summary", "prose_2col"}
	}
	if kind := hintKind(k); kind != "" {
		return []string{kind}
	}
	return nil
}

func hintKind(k string) string {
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
	"kpi_snapshot":  "title, kpi_N.value|label|delta|comparator|image (or kpi_N.text)",
	"image_case":    "title, image, eyebrow, heading, body, bullets, metrics, caption",
	"big_statement": "title, statement, context, image",
	"photo_grid":    "title, item_N.image|heading|body (or item_N.text)",
	"pillars":       "title, pillar_N.title|body|image",
	"plain_list":    "title, item_N.title|body",
	"process":       "title, step_N.label|image",
	"title":         "title, subtitle, eyebrow, image",
	"closing":       "title, subtitle, bullets, image",
	"chart_insight": "title, chart, body (the insights)",
	"table":         "title, table",
	"comparison":    "title, body, body_2, body_3 … (one per column: header, then items)",
	"prose_2col":    "title, body, body_2 (one per column: heading, then paragraphs)",
	"next_steps":    "title, body (the actions, then the decisions)",
	"agenda":        "title, body (the sections)",
	"checklist":     "title, body (the items)",

	"executive_summary": "title, body, body_2, body_3 … (one per point: lead, then support)",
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

// addImage appends an item's picture slot (alt is the picture's fallback
// description); nothing for an item with no picture.
func addImage(fs []slotField, slot, sem string, img *imageCaseImage, alt string) []slotField {
	if img == nil {
		return fs
	}
	return append(fs, slotField{Slot: slot, Sem: sem, Image: img, Text: alt})
}

// addItemIcon marks an item whose bundled icon no picture slot can take: the
// field names a slot no layout declares, so the layout does not bind and the
// drawn row keeps the icon rather than dropping it (go-slide-creator-46x5y).
func addItemIcon(fs []slotField, slot, sem, icon string, img *imageCaseImage) []slotField {
	if icon == "" || img != nil {
		return fs
	}
	return append(fs, slotField{Slot: slot, Sem: sem, Text: icon})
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
		fs = addImage(fs, p+".image", sem+".image", c.Image, c.Small)
		fs = addItemIcon(fs, p+".icon", sem+".icon", c.Icon, c.Image)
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
		// Base layouts come before the variants an author keeps for
		// explicit use (a dark or alternate copy).
		slices.SortFunc(ls, func(a, b KindLayout) int {
			return cmp.Or(boolToInt(a.Variant)-boolToInt(b.Variant), strings.Compare(a.LayoutID, b.LayoutID))
		})
	}
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// CanonicalSlot maps a slot name a template's hint declares onto the name this
// package reads for the kind, or returns it unchanged: onboard-template names
// a stat layout's slots stat_1.value and stat_1.caption.
func CanonicalSlot(kind, name string) string {
	if kind == "stat" {
		switch name {
		case "stat_1.value":
			return "value"
		case "stat_1.caption":
			return "label"
		case "stat_1.context":
			return "context"
		}
	}
	return name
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
	// DropSlots names the same fields as the layout's slots (item_3.image):
	// the naming a layout_map entry uses, where Drop gives the authored field.
	DropSlots []string
	// Refusals gives one reason per layout that was tried and refused, in
	// catalog order, so a kind mapped to several layouts reports each.
	Refusals []string
	// Folded names the fields placed in a slot other than their own (a
	// subtitle into the eyebrow line, bullets into the body slot).
	Folded []string
	// TitleNote says why the slide's title does not fit the title frame of the
	// layout the author chose, which took the slide anyway ("" when it fits).
	TitleNote string
	// TitleBreaks is true when the title has a word the chosen layout's title
	// frame is too narrow for even at the fitted size: a measured mid-word break.
	TitleBreaks bool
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
	candidates := bindCandidates(cat[kind], only)
	if !bindable || len(candidates) == 0 {
		return out
	}
	if only == "" && binder.drawnHolds != nil && binder.drawnHolds(in.Body) {
		out.Reason = "the drawn form holds the slide better than a layout's body"
		return out
	}
	if in.Title == "" && kind == "agenda" {
		in.Title = AgendaDefaultTitle
	}
	fields, count, extracted := binder.extract(in)
	if !extracted {
		out.Reason = UnmappedReason(kind, in.Body)
		return out
	}
	if in.Title != "" {
		fields = append([]slotField{{Slot: "title", Sem: ".title", Text: in.Title}}, fields...)
	}
	authored := fields
	bestMisses, bestUnused := -1, -1
	var fit BindOutcome
	hasSource := strField(in.Body, "source") != ""
	bandText := bandTextOf(in, authored)
	for _, l := range candidates {
		if l.Mapped {
			l = l.chosen()
		}
		l = l.BelowBand(in.Takeaway, hasSource)
		if only == "" && l.RuleCrossesBand != nil && (bandText != "" || hasSource) && l.RuleCrossesBand(bandText, hasSource) {
			// The slide keeps its drawn form: a band across the layout's own
			// column rules is a collision the author cannot clear.
			bestMisses = recordNearestRefusal(&out, bestMisses, l, nil, "the layout draws rules through the zone of the takeaway band and source line")
			continue
		}
		fields, folded := foldMissingSlots(l, kind, mergeTextSlots(l, authored))
		fields, folded = foldChartInsight(l, kind, in, fields, folded)
		missing, other := layoutMisfit(l, fields, binder, count)
		if other == "" && len(missing) == 0 {
			other = pictureSlotMisfit(l, binder, fields)
		}
		if other != "" || len(missing) > 0 {
			bestMisses = recordNearestRefusal(&out, bestMisses, l, missing, other)
			continue
		}
		// Among the layouts that fit, the one that leaves the fewest of its
		// own slots empty wins (a chart with no insights takes the chart-only
		// layout, not the chart-and-text one); ties keep catalog order.
		unused := unusedSlots(l, fields)
		if bestUnused >= 0 && unused >= bestUnused {
			continue
		}
		bestUnused = unused
		slide, links := bindSlide(binder, in, l, fields)
		if composed, composedLinks, ok := composeImageCase(kind, in, l); ok {
			slide, links, folded = composed, composedLinks, nil
		}
		fit = BindOutcome{Slide: slide, Links: links, LayoutID: l.LayoutID, Folded: folded, TitleNote: l.titleAdvisory.titleMisfit(in.Title), TitleBreaks: l.titleAdvisory.titleBreaksWord(in.Title)}
	}
	if fit.Slide != nil {
		return fit
	}
	return out
}

// bindCandidates are the layouts a slide may bind to: all of them, or, when
// only is set, the one with that id (the author named it), with its fill gate
// off.
func bindCandidates(layouts []KindLayout, only string) []KindLayout {
	if only == "" {
		return layouts
	}
	candidates := slices.DeleteFunc(slices.Clone(layouts), func(l KindLayout) bool { return l.LayoutID != only })
	// The author named this layout: how full the text leaves its frame
	// is their call, only a text that does not fit is a miss
	// (go-slide-creator-0asdh).
	for i := range candidates {
		candidates[i] = candidates[i].withoutFillGate()
	}
	return candidates
}

// bandTextOf is the band's text: the takeaway, or the bottom line a summary
// writes as one.
func bandTextOf(in Input, authored []slotField) string {
	bandText := in.Takeaway
	for _, f := range authored {
		if bandText == "" && f.Slot == slideTakeaway {
			bandText = f.Text
		}
	}
	return bandText
}

// pictureSlotMisfit says why a layout that otherwise fits still cannot take the
// slide: a picture slot the slide has no picture for.
func pictureSlotMisfit(l KindLayout, binder kindBinder, fields []slotField) string {
	if binder.coverImage && l.hasSlot("image") && !hasImageField(fields) {
		return `the layout has a picture slot ("image") the slide has no picture for`
	}
	// Photos are optional (optionalPictures): a frame the slide has no picture
	// for is left empty, and the generator drops it.
	return ""
}

// recordNearestRefusal notes why layout l was refused when it is the nearest
// candidate so far (the fewest fields it has no slot for, and no other
// obstacle). It returns the new best miss count.
func recordNearestRefusal(out *BindOutcome, bestMisses int, l KindLayout, missing []slotField, other string) int {
	misses := len(missing)
	if other != "" {
		misses += 1000
	}
	if other != "" {
		out.Refusals = append(out.Refusals, fmt.Sprintf("layout %q: %s", l.LayoutID, other))
	} else {
		out.Refusals = append(out.Refusals, fmt.Sprintf("layout %q: no slot for %s", l.LayoutID, strings.Join(missingSlotNames(missing), ", ")))
	}
	if bestMisses >= 0 && misses >= bestMisses {
		return bestMisses
	}
	why := other
	if why == "" {
		why = missingSlotReason(missing)
	}
	out.Reason = fmt.Sprintf("layout %q: %s", l.LayoutID, why)
	out.Near, out.Drop, out.DropSlots = "", nil, nil
	if other == "" {
		out.Near = l.LayoutID
		for _, f := range missing {
			out.Drop = append(out.Drop, strings.TrimPrefix(f.Sem, "."))
		}
		out.DropSlots = missingSlotNames(missing)
	}
	return misses
}

// unusedSlots counts the layout's own slots (the title aside) that no field
// fills.
func unusedSlots(l KindLayout, fields []slotField) int {
	unused := 0
	for name := range l.Slots {
		if name != "title" && !slices.ContainsFunc(fields, func(f slotField) bool { return l.placeholder(f.Slot) == name }) {
			unused++
		}
	}
	return unused
}

// bindSlide fills the layout's slots with the fields and the takeaway.
func bindSlide(binder kindBinder, in Input, l KindLayout, fields []slotField) (*deckinput.SlideInput, []SourceLink) {
	slide := &deckinput.SlideInput{SlideType: cmp.Or(binder.slideType, "content"), LayoutID: l.LayoutID, OptionalPictureSlots: binder.coverImage || binder.optionalPictures || l.Implicit}
	var links []SourceLink
	// Big figures (a stat value, a KPI value) share one size: the smallest any
	// of them needs to stay on one line in its frame, which the generator's own
	// fit would not shrink to (it wraps "$48M" in a narrow column).
	var figures figureSizes
	for _, f := range fields {
		before := len(slide.Content)
		links = append(links, appendSlotField(slide, in, l, f)...)
		if len(slide.Content) == before {
			continue
		}
		alignBoundField(&slide.Content[len(slide.Content)-1], binder, l, f)
		if box, ok := l.Boxes[f.Slot]; ok {
			sizeBoundField(slide, &figures, binder, f, box)
			if f.Slot == "quote" && l.Implicit {
				styleBoundQuote(&slide.Content[len(slide.Content)-1], f, box)
			}
		}
	}
	figures.apply(slide)
	figures.applyColumns(slide)
	links = append(links, applyTakeaway(slide, in)...)
	return slide, links
}

// alignBoundField top-aligns the text that would otherwise be centred in a tall
// frame and stagger across neighbouring columns or cards.
func alignBoundField(last *deckinput.ContentInput, binder kindBinder, l KindLayout, f slotField) {
	if binder.columns && (f.Slot == "body" || strings.HasPrefix(f.Slot, "body_")) {
		// Columns start on one line: the generator centres a short text in
		// its placeholder, which would stagger columns of different length.
		last.VerticalAlign = "top"
	}
	if binder.indexed == "kpi" && l.Implicit && strings.HasSuffix(f.Slot, ".delta") {
		// Descriptions under figures start on one line: a short text in a
		// tall frame would be centred and stagger across the columns.
		last.VerticalAlign = "top"
	}
	if (binder.indexed == "item" || binder.indexed == "member") && l.Implicit && f.Image == nil && (strings.HasSuffix(f.Slot, ".text") || strings.HasSuffix(f.Slot, ".body") || strings.HasSuffix(f.Slot, ".bio")) {
		// A card's text starts on the line its neighbours' do: a short text
		// in a tall frame would be centred and stagger across the row.
		last.VerticalAlign = "top"
	}
}

// sizeBoundField sizes the slide's last content item against its slot box.
func sizeBoundField(slide *deckinput.SlideInput, figures *figureSizes, binder kindBinder, f slotField, box SlotBox) {
	figures.size(slide, f, box)
	if binder.peerColumns && !box.SingleLine && (f.Slot == "body" || strings.HasPrefix(f.Slot, "body_")) {
		figures.noteColumn(slide, box)
	}
	if binder.indexed == "item" || binder.indexed == "member" {
		// A card's text keeps the layout's own size: the generator's body
		// policy would normalise it up (14pt to 20pt) past its heading's
		// (go-slide-creator-25ib7).
		textSlot := strings.HasSuffix(f.Slot, ".body") || strings.HasSuffix(f.Slot, ".bio") || strings.HasSuffix(f.Slot, ".text")
		if last := &slide.Content[len(slide.Content)-1]; textSlot && box.Pt > 0 && last.FontSize == nil {
			pt := box.Pt
			last.FontSize = &pt
		}
	}
}

// figureSizes collects the big figures of a bound slide: the content items
// that sit on one line in their frame, the smallest size any of them needs and
// the size their frames were drawn for.
type figureSizes struct {
	items      []int
	pt, fromPt float64
	// columns are the text columns of a column layout and the size each was
	// planned at: peers share one size, the smallest any of them needs.
	columns   []int
	columnPts []float64
}

// noteColumn records the slide's last content item as a column planned at the
// size it carries, else the box's own.
func (z *figureSizes) noteColumn(slide *deckinput.SlideInput, box SlotBox) {
	last := len(slide.Content) - 1
	pt := box.Pt
	if fs := slide.Content[last].FontSize; fs != nil {
		pt = *fs
	}
	if pt > 0 {
		z.columns = append(z.columns, last)
		z.columnPts = append(z.columnPts, pt)
	}
}

// applyColumns sets every column to the smallest planned size when they differ:
// two columns autofit apart read as two styles.
func (z *figureSizes) applyColumns(slide *deckinput.SlideInput) {
	if len(z.columns) < 2 {
		return
	}
	lo, hi := z.columnPts[0], z.columnPts[0]
	for _, pt := range z.columnPts {
		lo, hi = min(lo, pt), max(hi, pt)
	}
	if hi-lo < 0.01 {
		return
	}
	for _, i := range z.columns {
		pt := lo
		slide.Content[i].FontSize = &pt
	}
}

// size sizes the slide's last content item, the field f in box: a single-line
// figure is noted for the shared size, a list gets the box's list plan.
func (z *figureSizes) size(slide *deckinput.SlideInput, f slotField, box SlotBox) {
	last := len(slide.Content) - 1
	if box.SingleLine {
		if fits, pt := box.Fits(fieldParagraphs(f)); fits && pt > 0 {
			z.items = append(z.items, last)
			z.fromPt = box.Pt
			if z.pt == 0 || pt < z.pt {
				z.pt = pt
			}
		}
		return
	}
	raise, space := box.ListPlan(fieldParagraphs(f))
	if len(f.Groups) > 0 && f.Text == "" && len(f.Bullets) == 0 {
		raise, space = box.ListPlanGroups(f.Groups)
	}
	if raise > 0 {
		slide.Content[last].FontSize = &raise
	}
	if space > 0 {
		slide.Content[last].ParagraphSpace = &space
	}
}

// apply sets every noted figure to the shared size when it is below the one
// the frames were drawn for.
func (z *figureSizes) apply(slide *deckinput.SlideInput) {
	if z.pt > 0 && z.pt < z.fromPt-0.01 {
		for _, i := range z.items {
			pt := z.pt
			slide.Content[i].FontSize = &pt
		}
	}
}

// missingSlotNames are the slot names (item_3.image) of the fields a layout has
// no slot for.
func missingSlotNames(missing []slotField) []string {
	names := make([]string, 0, len(missing))
	for _, f := range missing {
		names = append(names, f.Slot)
	}
	return names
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
	f := &slotFolder{l: l, fields: slices.Clone(fields)}
	switch kind {
	case "quote":
		f.foldQuote()
	case "stat":
		f.foldIntoLead("context", "label")
	case "big_statement":
		// A context folded under the statement would be a second paragraph
		// of the same size and weight, and the drawn statement's small muted
		// context line is lost: a layout with one body keeps the slide drawn
		// (go-slide-creator-hy6ix).
	case "kpi_snapshot":
		f.foldKPI()
	case "title":
		f.foldTitle()
	case "team":
		f.foldMemberRoles()
	case "image_case":
		f.foldImageCase()
	case "executive_summary":
		f.foldColumnHeaders()
		f.foldPoints()
	case "comparison", "prose_2col":
		f.foldColumnHeaders()
	}
	return f.fields, f.folded
}

// foldChartInsight drops a chart slide's lone insight on a chart layout with
// no text placeholder when the slide's takeaway band already says it (the
// planner takes `insight` as the takeaway when none is given): the sentence
// is on the slide once, in the engine's own band, so no content is lost.
func foldChartInsight(l KindLayout, kind string, in Input, fields []slotField, folded []string) ([]slotField, []string) {
	if kind != "chart_insight" || !l.Implicit || l.hasSlot("body") || in.Takeaway == "" {
		return fields, folded
	}
	i := slices.IndexFunc(fields, func(f slotField) bool { return f.Slot == "body" })
	if i < 0 || fields[i].Text != "" || len(fields[i].Bullets) != 1 ||
		strings.TrimSpace(fields[i].Bullets[0]) != strings.TrimSpace(in.Takeaway) {
		return fields, folded
	}
	return slices.Delete(slices.Clone(fields), i, i+1), append(folded, "insight")
}

// slotFolder is foldMissingSlots' working state: the fields as folded so far
// and the names of those folded.
type slotFolder struct {
	l      KindLayout
	fields []slotField
	folded []string
}

func (f *slotFolder) at(slot string) int {
	return slices.IndexFunc(f.fields, func(x slotField) bool { return x.Slot == slot })
}

// into merges field src into field dst (both present) and removes src.
func (f *slotFolder) into(src, dst int) {
	f.fields[dst].ExtraSem = append(f.fields[dst].ExtraSem, f.fields[src].Sem)
	f.fields = slices.Delete(f.fields, src, src+1)
}

// appendTo adds field src's text as a new line of field dst (both present)
// and removes src: the content survives in the slot the layout has.
func (f *slotFolder) appendTo(src, dst int) {
	f.fields[dst].Text = strings.TrimSpace(f.fields[dst].Text + "\n" + f.fields[src].Text)
	f.into(src, dst)
}

// foldIntoLead folds an implicit layout's missing src slot under dst's text.
func (f *slotFolder) foldIntoLead(src, dst string) {
	if !f.l.Implicit {
		return // an author's hinted layout keeps the near-miss warning
	}
	if c := f.at(src); c >= 0 && !f.l.hasSlot(src) && f.at(dst) >= 0 {
		f.appendTo(c, f.at(dst))
		f.folded = append(f.folded, src)
	}
}

// foldMemberRoles puts a member's role on the first line of the member's bio
// on an implicit layout that has a name box and a text box per person but none
// for the role (a name bar over a bio, the shape of most designer team pages):
// the role is kept, set over the text it describes, not dropped or refused.
func (f *slotFolder) foldMemberRoles() {
	if !f.l.Implicit {
		return // an author's hinted layout keeps the near-miss warning
	}
	for n := 1; n <= len(f.fields); n++ {
		p := "member_" + strconv.Itoa(n)
		role := f.at(p + ".role")
		if role < 0 || f.l.hasSlot(p+".role") {
			continue
		}
		bio := f.at(p + ".bio")
		if bio < 0 || !f.l.hasSlot(p+".bio") {
			continue
		}
		f.fields[bio].Text = strings.TrimSpace(f.fields[role].Text + "\n" + f.fields[bio].Text)
		f.into(role, f.at(p+".bio"))
		f.folded = append(f.folded, "role")
	}
}

func (f *slotFolder) foldQuote() {
	if !f.l.Implicit {
		return // an author's hinted layout keeps the near-miss warning
	}
	if q := f.at("quote"); q >= 0 {
		f.fields[q].Text = typographicQuotes(f.fields[q].Text)
	}
	// A layout with no attribution line carries it under the quote.
	if r := f.at("role"); r >= 0 && !f.l.hasSlot("role") && f.at("attribution") >= 0 {
		a := f.at("attribution")
		f.fields[a].Text += ", " + f.fields[r].Text
		f.into(r, a)
		f.folded = append(f.folded, "role")
	}
	if a := f.at("attribution"); a >= 0 && !f.l.hasSlot("attribution") && f.at("quote") >= 0 {
		f.fields[a].Text = attributionLead + f.fields[a].Text
		f.appendTo(a, f.at("quote"))
		f.folded = append(f.folded, "attribution")
	}
	if r := f.at("role"); r >= 0 && !f.l.hasSlot("role") && f.at("quote") >= 0 {
		f.appendTo(r, f.at("quote"))
		f.folded = append(f.folded, "role")
	}
}

// foldColumnHeaders moves a column's lead into its own heading placeholder
// ("head", "head_2" ...) on a layout that has one over each text placeholder: the
// header of a comparison column, the heading of a prose column, the lead of a
// summary point. The rest of the column stays in the text placeholder.
func (f *slotFolder) foldColumnHeaders() {
	var out []slotField
	for _, x := range f.fields {
		head := strings.Replace(x.Slot, "body", "head", 1)
		if !(x.Slot == "body" || strings.HasPrefix(x.Slot, "body_")) || !f.l.hasSlot(head) {
			out = append(out, x)
			continue
		}
		switch {
		case x.Text != "" && len(x.Groups) == 0:
			out = append(out, slotField{Slot: head, Sem: x.Sem, Text: x.Text}, slotField{Slot: x.Slot, Sem: x.Sem, Bullets: x.Bullets, ExtraSem: x.ExtraSem})
		case len(x.Groups) == 1 && x.Groups[0].Header != "" && x.Text == "":
			g := x.Groups[0]
			out = append(out, slotField{Slot: head, Sem: x.Sem, Text: g.Header}, slotField{Slot: x.Slot, Sem: x.Sem, ExtraSem: x.ExtraSem,
				Groups: []deckinput.BulletGroupInput{{Body: g.Body, Bullets: g.Bullets}}})
		default:
			out = append(out, x)
			continue
		}
		f.folded = append(f.folded, "headings")
	}
	f.fields = out
	f.folded = slices.Compact(f.folded)
}

// bodyWordBudget is the words a body placeholder may carry before the fit
// report calls the slide a text wall (BODY_TOO_LONG, an error).
const bodyWordBudget = 80

func groupWords(gs []deckinput.BulletGroupInput) int {
	n := 0
	for _, g := range gs {
		n += scriptWords(g.Header) + scriptWords(g.Body)
		for _, b := range g.Bullets {
			n += scriptWords(b)
		}
	}
	return n
}

// fieldWords counts the words a text field puts in its slot.
func fieldWords(f slotField) int {
	n := scriptWords(f.Text) + groupWords(f.Groups)
	for _, b := range f.Bullets {
		n += scriptWords(b)
	}
	return n
}

// overWordBudget reports a list that would be a text wall in the body
// placeholder: it trips BODY_TOO_LONG there, where the drawn rows do not
// (go-slide-creator-vy4az).
func overWordBudget(fs []slotField) bool {
	n := 0
	for _, f := range fs {
		n += fieldWords(f)
	}
	return n > bodyWordBudget
}

// foldPoints sets an executive summary's points as one list in a layout with a
// single body placeholder (go-slide-creator-x6csu): each point's lead is a
// paragraph, so the page is the template's own Title + Content slide and
// nothing is dropped. Points with a support line become bullet groups: the
// lead as the bold header, its support under it.
func (f *slotFolder) foldPoints() {
	if !f.l.Implicit || !f.l.hasSlot("body") || f.l.hasSlot("body_2") {
		return
	}
	var points, rest []slotField
	for _, x := range f.fields {
		if x.Slot == "body" || strings.HasPrefix(x.Slot, "body_") {
			points = append(points, x)
		} else {
			rest = append(rest, x)
		}
	}
	if len(points) < 2 {
		return
	}
	// A point with a support line is a lead over evidence: it keeps that
	// hierarchy as a bold lead with its support under it (a bullet group);
	// a plain list would flatten it into a wall of text.
	if slices.ContainsFunc(points, func(p slotField) bool { return len(p.Bullets) > 0 }) {
		list := slotField{Slot: "body", Sem: points[0].Sem}
		for i, p := range points {
			if i > 0 {
				list.ExtraSem = append(list.ExtraSem, p.Sem)
			}
			list.ExtraSem = append(list.ExtraSem, p.ExtraSem...)
			list.Groups = append(list.Groups, deckinput.BulletGroupInput{Header: p.Text, Bullets: p.Bullets})
		}
		if groupWords(list.Groups) > bodyWordBudget {
			return // a text wall in the body placeholder trips BODY_TOO_LONG; the drawn summary does not
		}
		f.fields = append(rest, list)
		f.folded = append(f.folded, "points")
		return
	}
	list := slotField{Slot: "body", Sem: points[0].Sem}
	for i, p := range points {
		if i > 0 {
			list.ExtraSem = append(list.ExtraSem, p.Sem)
		}
		list.ExtraSem = append(list.ExtraSem, p.ExtraSem...)
		list.Bullets = append(list.Bullets, p.Text)
	}
	f.fields = append(rest, list)
	f.folded = append(f.folded, "points")
}

func (f *slotFolder) foldKPI() {
	if !f.l.Implicit {
		return // an author's hinted layout keeps the near-miss warning
	}
	// A change line or comparator with no slot of its own rides under the label.
	// On a layout with a change-line slot the comparator shares it with the
	// delta (a stat column's description body).
	for i := 1; i <= 12; i++ {
		p := "kpi_" + strconv.Itoa(i)
		for _, part := range []string{".delta", ".comparator"} {
			c := f.at(p + part)
			if c < 0 || f.l.hasSlot(p+part) || f.at(p+".label") < 0 {
				continue
			}
			switch d := f.at(p + ".delta"); {
			case part == ".comparator" && f.l.hasSlot(p+".delta") && d >= 0:
				f.appendTo(c, d)
			case part == ".comparator" && f.l.hasSlot(p+".delta"):
				f.fields[c].Slot = p + ".delta"
			default:
				f.appendTo(c, f.at(p+".label"))
			}
			f.folded = append(f.folded, p+part)
		}
	}
}

func (f *slotFolder) foldTitle() {
	if i := f.at("eyebrow"); i >= 0 && !f.l.hasSlot("eyebrow") {
		f.fields[i].Slot = slideEyebrow
	}
	if i := f.at("subtitle"); i >= 0 && !f.l.hasSlot("subtitle") {
		switch {
		case f.l.hasSlot("eyebrow") && f.at("eyebrow") < 0:
			f.fields[i].Slot = "eyebrow"
			f.folded = append(f.folded, "subtitle")
		case f.at(slideEyebrow) < 0 && f.at("eyebrow") < 0:
			f.fields[i].Slot = slideEyebrow
			f.folded = append(f.folded, "subtitle")
		}
	}
}

func (f *slotFolder) foldImageCase() {
	l := f.l
	if m := f.at("metrics"); m >= 0 && !l.hasSlot("metrics") && (l.hasSlot("bullets") || l.hasSlot("body")) {
		if b := f.at("bullets"); b >= 0 {
			f.fields[b].Bullets = append(slices.Clone(f.fields[b].Bullets), f.fields[m].Bullets...)
			f.into(m, b)
		} else {
			f.fields[m].Slot = "bullets"
		}
		f.folded = append(f.folded, "metrics")
	}
	if b := f.at("bullets"); b >= 0 && !l.hasSlot("bullets") && l.hasSlot("body") {
		if d := f.at("body"); d >= 0 {
			f.fields[d].Bullets = f.fields[b].Bullets
			f.into(b, d)
		} else {
			f.fields[b].Slot = "body"
		}
		f.folded = append(f.folded, "bullets")
	}
	if c := f.at("caption"); c >= 0 && !l.hasSlot("caption") && l.hasSlot("body") {
		if d := f.at("body"); d >= 0 {
			f.fields[d].Text = strings.TrimSpace(f.fields[d].Text + "\n" + f.fields[c].Text)
			f.into(c, d)
		} else {
			f.fields[c].Slot = "body"
		}
		f.folded = append(f.folded, "caption")
	}
	// A picture page has no kicker box: a layout derived from its
	// placeholders takes the eyebrow as part of the heading line
	// (go-slide-creator-4z16h).
	if e := f.at("eyebrow"); e >= 0 && l.Implicit && !l.hasSlot("eyebrow") && !l.hasSlot("heading") && l.hasSlot("body") {
		if h := f.at("heading"); h >= 0 {
			f.fields[h].Text = f.fields[e].Text + " · " + f.fields[h].Text
			f.into(e, h)
		} else {
			f.fields[e].Slot = "heading"
		}
		f.folded = append(f.folded, "eyebrow")
	}
	// A picture layout with one text placeholder (a title, a picture and a
	// body) takes the heading as the bold lead of that text.
	if h := f.at("heading"); h >= 0 && !l.hasSlot("heading") && l.hasSlot("body") {
		group := deckinput.BulletGroupInput{Header: f.fields[h].Text}
		if d := f.at("body"); d >= 0 {
			group.Body, group.Bullets = f.fields[d].Text, f.fields[d].Bullets
			f.fields[d].Text, f.fields[d].Bullets, f.fields[d].Groups = "", nil, []deckinput.BulletGroupInput{group}
			f.into(h, f.at("body"))
		} else {
			f.fields[h].Slot, f.fields[h].Text, f.fields[h].Groups = "body", "", []deckinput.BulletGroupInput{group}
		}
		f.folded = append(f.folded, "heading")
	}
}

// slotLen is the number of characters a field puts in its slot.
func slotLen(f slotField) int {
	n := runeLen(f.Text)
	for _, b := range f.Bullets {
		n += runeLen(b)
	}
	for _, g := range f.Groups {
		n += runeLen(g.Header) + runeLen(g.Body)
		for _, b := range g.Bullets {
			n += runeLen(b)
		}
	}
	return n
}

// layoutMisfit says why a layout cannot take the fields: the fields it has no
// slot for, and the first other obstacle (a text over a slot's max_chars, more
// entries on the layout than on the slide). Both are empty when it fits.
func layoutMisfit(l KindLayout, fields []slotField, binder kindBinder, count int) (missing []slotField, other string) {
	for _, f := range fields {
		if pseudoSlot(f.Slot) {
			continue
		}
		maxChars, has := l.Slots[f.Slot]
		if !has {
			missing = append(missing, f)
			continue
		}
		if other == "" {
			other = slotOverflow(l, f, maxChars)
		}
	}
	if other == "" {
		other = entryCountMisfit(l, binder, count)
	}
	if other == "" && len(missing) == 0 {
		for _, slot := range l.Required {
			if !slices.ContainsFunc(fields, func(f slotField) bool { return f.Slot == slot }) {
				other = fmt.Sprintf("slot %q would stay empty", slot)
				break
			}
		}
	}
	return missing, other
}

// slotOverflow says why field f does not fit its slot: more characters than
// the slot's max_chars, or text or a table too big for its frame at a readable
// size. It is empty when f fits.
func slotOverflow(l KindLayout, f slotField, maxChars int) string {
	// A title is fitted at render (it wraps and shrinks to its frame); a
	// layout's character estimate for it refuses every action title, so it is
	// measured against the frame instead (go-slide-creator-sj7r7).
	if f.Slot == "title" {
		if why := l.Title.titleMisfit(f.Text); why != "" {
			return why
		}
	} else if n := slotLen(f); maxChars > 0 && n > maxChars {
		return fmt.Sprintf("slot %q holds %d characters; the slide has %d", f.Slot, maxChars, n)
	}
	box, ok := l.Boxes[f.Slot]
	if !ok {
		return ""
	}
	if f.Table != nil {
		if why := box.tableMisfit(f.Table.ToTableSpec()); why != "" {
			return fmt.Sprintf("slot %q: %s", f.Slot, why)
		}
		return ""
	}
	fits := false
	if len(f.Groups) > 0 && f.Text == "" && len(f.Bullets) == 0 {
		fits, _ = box.FitsGroups(f.Groups)
	} else {
		fits, _ = box.Fits(fieldParagraphs(f))
	}
	if !fits {
		if box.MinFill > 0 || box.MinInk > 0 {
			// Say which: text that would fit a frame it leaves mostly empty
			// is not "too small" (go-slide-creator-0asdh).
			open := box
			open.MinFill, open.MinInk = 0, 0
			var holds bool
			if len(f.Groups) > 0 && f.Text == "" && len(f.Bullets) == 0 {
				holds, _ = open.FitsGroups(f.Groups)
			} else {
				holds, _ = open.Fits(fieldParagraphs(f))
			}
			if holds {
				return fmt.Sprintf("slot %q is much larger than the slide's text, which would leave it mostly empty; the drawn form reads fuller", f.Slot)
			}
		}
		return fmt.Sprintf("slot %q is too small for the slide's text at a readable size", f.Slot)
	}
	return ""
}

// fieldParagraphs are the paragraphs a text field puts in its slot.
func fieldParagraphs(f slotField) []string {
	paras := append([]string{f.Text}, f.Bullets...)
	for _, g := range f.Groups {
		paras = append(paras, g.Header)
		if g.Body != "" {
			paras = append(paras, strings.Split(g.Body, "\n")...)
		}
		paras = append(paras, g.Bullets...)
	}
	return paras
}

// entryCountMisfit says why the layout holds more entries or columns than the
// slide has; empty when it does not.
func entryCountMisfit(l KindLayout, binder kindBinder, count int) string {
	if indexed := binder.indexed; indexed != "" {
		prefix := indexed + "_" + strconv.Itoa(count+1) + "."
		for name := range l.Slots {
			if strings.HasPrefix(name, prefix) {
				return fmt.Sprintf("the layout holds more than the slide's %d %s entries", count, indexed)
			}
		}
	}
	// A column layout holds its columns in body, body_2 … : one more
	// column slot than the slide has entries would stay empty.
	if binder.columns && l.hasSlot(columnSlot(count)) {
		return fmt.Sprintf("the layout holds more than the slide's %d columns", count)
	}
	return ""
}

// columnSlot names the placeholder of column i (0-based): body, body_2, …
func columnSlot(i int) string {
	if i == 0 {
		return "body"
	}
	return "body_" + strconv.Itoa(i+1)
}

// appendSlotField places one field on the slide and returns the source links
// of the raw element it became: one per semantic field folded into it.
func appendSlotField(slide *deckinput.SlideInput, in Input, l KindLayout, f slotField) []SourceLink {
	var c deckinput.ContentInput
	field := "text_value"
	rawPath := ""
	id := l.placeholder(f.Slot)
	switch {
	case f.Slot == slideEyebrow:
		slide.Eyebrow = f.Text
		rawPath = in.rawSlide() + ".eyebrow"
	case f.Slot == slideTakeaway:
		slide.Takeaway = f.Text
		rawPath = in.rawSlide() + ".takeaway"
	case f.Slot == slideSource:
		slide.Source = f.Text
		rawPath = in.rawSlide() + ".source"
	case f.Diagram != nil:
		c, field = diagramContent(id, f.Diagram), "diagram_value"
	case f.Table != nil:
		c, field = deckinput.ContentInput{PlaceholderID: id, Type: "table", TableValue: f.Table}, "table_value"
	case f.Image != nil:
		c = deckinput.ContentInput{PlaceholderID: id, Type: "image", ImageValue: &deckinput.ImageInput{
			Path: f.Image.Path, URL: f.Image.URL, Alt: firstNonEmpty(f.Image.Alt, f.Text), Fit: f.Image.Fit, FocalPoint: f.Image.FocalPoint,
		}}
		field = "image_value"
	case len(f.Groups) > 0:
		c, field = deckinput.ContentInput{PlaceholderID: id, Type: "bullet_groups", BulletGroupsValue: &deckinput.BulletGroupsInput{Groups: f.Groups}}, "bullet_groups_value"
	case len(f.Bullets) > 0 && f.Text != "":
		c, field = bodyAndBulletsContent(id, f.Text, f.Bullets), "body_and_bullets_value"
		// A designer's placeholder keeps its own type for the lead: the layout
		// decides its weight, as it does for a plain string slot.
		c.BodyAndBulletsValue.InheritLead = true
	case len(f.Bullets) > 0:
		c, field = bulletsContent(id, f.Bullets), "bullets_value"
	default:
		c = textContent(id, f.Text)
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

// columnField is one column (or point) of a column layout: the header as the
// lead paragraph, the items as bullets under it.
func columnField(i int, sem, lead string, items []string) slotField {
	return slotField{Slot: columnSlot(i), Sem: sem, Text: lead, Bullets: items}
}

// comparisonSlots maps a comparison's columns onto a column layout's body
// placeholders. What only the pattern draws (connectors, a highlighted column
// or row) has no placeholder: it rides along as a field no layout has a slot
// for, so a slide that asks for one keeps its pattern.
func comparisonSlots(in Input) ([]slotField, int, bool) {
	cols := mapList(in.Body, "columns")
	if len(cols) < 2 {
		return nil, 0, false
	}
	var fs []slotField
	for i, col := range cols {
		header, items := columnHeader(col), columnItems(col)
		if header == "" && len(items) == 0 {
			return nil, 0, false
		}
		fs = append(fs, columnField(i, fmt.Sprintf(".columns[%d]", i), header, items))
	}
	// A takeaway set beside the columns narrows only the column under it on a
	// two-placeholder layout, so the two columns come out unequal: the drawn
	// comparison shares the narrowed width instead (go-slide-creator-vb65n).
	if takeawaySetBeside("comparison", in.Body) {
		return nil, 0, false
	}
	if ComparisonConnectors(in.Body) {
		fs = append(fs, slotField{Slot: "connectors", Sem: ".connectors", Text: "true"})
	}
	if strField(in.Body, "highlight_column") != "" {
		fs = append(fs, slotField{Slot: "highlight_column", Sem: ".highlight_column", Text: "set"})
	}
	if raw, present := in.Body["highlight_row"]; present && raw != nil {
		fs = append(fs, slotField{Slot: "highlight_row", Sem: ".highlight_row", Text: "set"})
	}
	return fs, len(cols), true
}

// execSummarySlots maps an executive summary's points onto a column layout:
// each point's lead as the paragraph, its support under it. The bottom line
// becomes the slide's takeaway band.
func execSummarySlots(in Input) ([]slotField, int, bool) {
	points, field := execSummaryPoints(in.Body)
	if len(points) < 2 {
		return nil, 0, false
	}
	var fs []slotField
	for i, p := range points {
		var items []string
		if p.Support != "" {
			items = []string{p.Support}
		}
		fs = append(fs, columnField(i, fmt.Sprintf(".%s[%d]", field, i), p.Lead, items))
	}
	if bottom := firstNonEmpty(strField(in.Body, "bottom_line"), strField(in.Body, "recommendation")); bottom != "" && bottom != in.Takeaway {
		if in.Takeaway == "" {
			fs = append(fs, slotField{Slot: slideTakeaway, Sem: ".bottom_line", Text: bottom})
		} else {
			fs = append(fs, slotField{Slot: "bottom_line", Sem: ".bottom_line", Text: bottom})
		}
	}
	return fs, len(points), true
}

// chartSlots maps a chart_insight onto a chart layout: the chart into the
// chart placeholder, the insights into the text placeholder beside it. The
// source line and the takeaway are the engine's own bands.
func chartSlots(in Input) ([]slotField, int, bool) {
	placement, _ := ChartTakeawayPlacement(in.Body)
	if placement == PlacementAnnotation {
		// Keep the chart annotation in the drawn composition.
		return nil, 0, false
	}
	chart := chartSpec(in.Body)
	if chart == nil {
		return nil, 0, false
	}
	fs := []slotField{{Slot: "chart", Sem: ".chart", Diagram: chart}}
	if insights, field := chartInsights(in.Body); len(insights) > 0 {
		fs = append(fs, slotField{Slot: "body", Sem: "." + field, Bullets: insights})
	}
	return fs, 0, true
}

// tableSlots maps a table slide onto a table layout's table placeholder.
func tableSlots(in Input) ([]slotField, int, bool) {
	headers := tableHeaders(in.Body)
	rows := tableRows(in.Body, len(headers))
	if len(headers) == 0 || len(rows) == 0 {
		return nil, 0, false
	}
	// A takeaway set beside the table is part of the drawn composition: on a
	// placeholder layout it would sit outside the template frame
	// (grid_violation), so the slide keeps its drawn table.
	// The default placement counts too: an exhibit that narrows well draws
	// its takeaway beside unless the author chose the band.
	if takeawaySetBeside("table", in.Body) {
		return nil, 0, false
	}
	table := &deckinput.TableInput{Headers: headers, Rows: rows, ColumnWidths: TableColumnWidths(in.Body), Alt: visualAltText(in)}
	if alignments := tableColumnAlignments(in.Body, len(headers)); len(alignments) > 0 {
		table.ColumnAlignments = alignments
	}
	if style := tableStyle(in.Body, headers); style != nil {
		table.Style = style
	}
	table.HeaderGroups = tableHeaderGroups(in.Body)
	fs := []slotField{{Slot: "table", Sem: ".rows", Table: table, ExtraSem: []string{"." + tableHeadersField(in.Body)}}}
	return fs, 0, true
}

// takeawaySetBeside reports whether a slide of this kind draws its takeaway
// beside the exhibit, asked for or by default.
func takeawaySetBeside(kind string, body map[string]any) bool {
	if strField(body, "takeaway") == "" {
		return false
	}
	switch RequestedTakeawayPlacement(body) {
	case PlacementBeside:
		return true
	case "":
		return DefaultBesideProblem(kind, body) == "" && BesideProblem(kind, body) == ""
	}
	return false
}

// proseSlots maps a two-column prose slide onto a layout's two body
// placeholders: each column's heading in bold over its running paragraphs,
// which carry no bullet glyph.
func proseSlots(in Input) ([]slotField, int, bool) {
	cols := mapList(in.Body, "columns")
	if len(cols) != 2 {
		return nil, 0, false
	}
	var fs []slotField
	for i, col := range cols {
		paras, _ := stringList(col, "paragraphs")
		heading := firstNonEmpty(strField(col, "heading"), columnHeader(col))
		if len(paras) == 0 {
			return nil, 0, false
		}
		fs = append(fs, slotField{Slot: columnSlot(i), Sem: fmt.Sprintf(".columns[%d]", i), Groups: []deckinput.BulletGroupInput{{Header: heading, Body: strings.Join(paras, "\n")}}})
	}
	return fs, len(cols), true
}

// UnmappedReason says why a kind's content cannot go into a layout's boxes,
// naming the field that lifts it where there is one (go-slide-creator-esqnl).
func UnmappedReason(kind string, body map[string]any) string {
	switch kind {
	case "table":
		if strField(body, "takeaway") != "" && RequestedTakeawayPlacement(body) != PlacementBand {
			return "a takeaway beside the table keeps it drawn (takeaway_placement: band hosts it natively)"
		}
	case "checklist":
		return "state marks (done/open) are drawn (items without state host natively)"
	case "agenda":
		return "the marked current section is drawn (no `current` hosts natively)"
	}
	return "its content cannot be mapped onto the layout's boxes"
}
