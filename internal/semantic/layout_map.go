package semantic

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
	"github.com/sebahrens/json2pptx/internal/layoutlabel"
	"github.com/sebahrens/json2pptx/internal/semantic/slides"
	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/types"
)

// Agent-steered layout mapping (go-slide-creator-bmuwc).
//
// meta.layout_map says, once for the deck, which template layout a kind lands
// on and which box each of the kind's fields fills. Validation here sees no
// template: it checks the kind and the slot names. ApplyLayoutMap runs where
// the template is known, resolves each entry against the layout's boxes and
// puts the mapped layouts in the catalog in place of what the template's hints
// and boxes would have bound to the kind.

// validateMetaLayoutMap checks meta.layout_map without the template: the kind
// binds to a layout, the slots are the kind's own, no box is used twice and no
// kind and layout are mapped twice.
func validateMetaLayoutMap(spec *DeckSpec, s *semDiags) {
	seen := map[string]bool{}
	for i, e := range spec.Meta.LayoutMap {
		path := fmt.Sprintf("meta.layout_map[%d]", i)
		if strings.TrimSpace(e.Layout) == "" {
			s.hard(path+".layout", diagnostics.CodeSemanticRequired, "a layout_map entry names the template layout (examine_template lists them)")
		}
		if !slides.BindableKind(e.Kind) {
			kinds := slides.BindableKinds()
			s.mapUnknown(path+".kind", "kind", e.Kind, kinds, suggestKey(e.Kind, kinds))
			continue
		}
		key := e.Kind + "\x00" + strings.ToLower(strings.TrimSpace(e.Layout))
		if seen[key] {
			s.hard(path, diagnostics.CodeSemanticRequired, fmt.Sprintf("kind %q is mapped to layout %q twice; merge the two entries", e.Kind, e.Layout))
		}
		seen[key] = true
		validateLayoutMapSlots(path, e, s)
	}
}

func validateLayoutMapSlots(path string, e LayoutMapEntry, s *semDiags) {
	names := make([]string, 0, len(e.Slots))
	for slot := range e.Slots {
		names = append(names, slot)
	}
	sort.Strings(names)
	used := map[string]string{}
	for _, slot := range names {
		box := e.Slots[slot]
		if !slides.KindSlotKnown(e.Kind, slot) {
			known := concreteSlotNames(e.Kind, slot)
			s.mapUnknown(mapSlotPath(path, slot), "slot of a "+e.Kind+" slide", slot, known, suggestSlotName(slot, known))
			continue
		}
		if strings.TrimSpace(box) == "" {
			s.hard(mapSlotPath(path, slot), diagnostics.CodeSemanticRequired, fmt.Sprintf("slot %q names no box; give the id of a layout box", slot))
			continue
		}
		if prev := used[box]; prev != "" {
			s.hard(mapSlotPath(path, slot), diagnostics.CodeSemanticFieldType, fmt.Sprintf("slots %q and %q both fill box %q; a box holds one slot", prev, slot, box))
		}
		used[box] = slot
	}
}

// concreteSlotNames are the slot names a kind reads, with the entry number the
// given slot used (item_2.imag -> item_2.image, item_2.text ...).
func concreteSlotNames(kind, slot string) []string {
	num := "1"
	if m := slotNumber.FindString(canonicalSlotName(slot)); m != "" {
		num = strings.TrimPrefix(m, "_")
	}
	var out []string
	for _, pat := range slides.KindSlotPatterns(kind) {
		out = append(out, strings.ReplaceAll(pat, "_N", "_"+num))
	}
	return out
}

var (
	slotNumber = regexp.MustCompile(`_\d+`)
	// slotIndexed matches a slot written as a spec path: items[1].heading.
	slotIndexed = regexp.MustCompile(`^([a-z]+?)s?\[(\d+)\]`)
)

// canonicalSlotName spells a slot as the layout_map vocabulary does. A slot
// written as the field's path in the slide (items[1].heading, 0-based as every
// path is) becomes the slot name (item_2.heading, 1-based as the slot names
// are), so a message, its suggestion and the route warning use one naming.
func canonicalSlotName(slot string) string {
	m := slotIndexed.FindStringSubmatch(slot)
	if m == nil {
		return slot
	}
	n, _ := strconv.Atoi(m[2])
	return m[1] + "_" + strconv.Itoa(n+1) + slot[len(m[0]):]
}

// suggestSlotName is the known slot an unknown one most likely means.
func suggestSlotName(slot string, known []string) string {
	if canon := canonicalSlotName(slot); canon != slot && slices.Contains(known, canon) {
		return canon
	}
	return suggestKey(slot, known)
}

// mapSlotPath is where a slot of a layout_map entry sits. A slot name with a
// dot or a bracket (item_2.image) is one dotted-path segment only with a
// backslash before each such character: meta.layout_map[1].slots.item_2\.image
// is the member item_2.image of slots.
func mapSlotPath(entryPath, slot string) string {
	return entryPath + ".slots." + strings.NewReplacer(`\`, `\\`, ".", `\.`, "[", `\[`, "]", `\]`).Replace(slot)
}

// mapUnknown reports a name a layout_map entry uses that is none of the known
// ones, with the given suggestion as its fix.
func (s *semDiags) mapUnknown(path, what, name string, known []string, sug string) {
	d := diagnostics.Diagnostic{
		Code: string(diagnostics.CodeSemanticUnknownField), Path: path, Severity: diagnostics.SeverityError,
		Message: fmt.Sprintf("%s %q cannot be mapped; expected one of %s", what, name, strings.Join(known, ", ")),
	}
	if sug != "" {
		d.Message = fmt.Sprintf("%s %q cannot be mapped; did you mean %q?", what, name, sug)
		d.Fix = &diagnostics.Fix{Kind: "rename_field", Params: map[string]any{"from": name, "to": sug, "did_you_mean": sug}}
	}
	s.out = append(s.out, d)
}

// ApplyLayoutMap resolves the deck's layout_map against the template and
// returns the catalog with each mapped kind's layouts replaced by the mapped
// ones. An entry that cannot be applied (a layout the template lacks, a box it
// has none of, a box that cannot hold the slot, a layout that cannot carry the
// kind) is reported at its path and left out; the kind then keeps the
// template's own layouts when none of its entries applies.
func ApplyLayoutMap(result *CompileResult, cat slides.KindLayouts, analysis *types.TemplateAnalysis) slides.KindLayouts {
	if result == nil || result.IR == nil || analysis == nil || len(result.IR.LayoutMap) == 0 {
		return cat
	}
	mapped := map[string][]slides.KindLayout{}
	for i, e := range result.IR.LayoutMap {
		path := fmt.Sprintf("meta.layout_map[%d]", i)
		if !slides.BindableKind(e.Kind) {
			continue // the spec check reported it
		}
		l, diags := mapEntryLayout(path, e, analysis)
		result.Diagnostics = append(result.Diagnostics, diags...)
		if l != nil {
			mapped[e.Kind] = append(mapped[e.Kind], *l)
		}
	}
	if len(mapped) == 0 {
		return cat
	}
	out := make(slides.KindLayouts, len(cat)+len(mapped))
	for k, v := range cat {
		out[k] = v
	}
	for kind, ls := range mapped {
		out[kind] = ls
	}
	return out
}

// mapEntryLayout is the KindLayout one entry describes, or nil with the
// findings that say why not.
func mapEntryLayout(path string, e LayoutMapEntry, analysis *types.TemplateAnalysis) (*slides.KindLayout, []diagnostics.Diagnostic) {
	lm := templateLayoutNamed(analysis, e.Layout)
	if lm == nil {
		return nil, []diagnostics.Diagnostic{unknownMapLayout(path+".layout", e.Layout, analysis)}
	}
	if lm.IsVerticalText() {
		// A slide mapped onto it would render its title or body rotated, which
		// no kind's content is written for (go-slide-creator-vm07b).
		return nil, []diagnostics.Diagnostic{{
			Code: string(diagnostics.CodeSemanticPatternNotAvailable), Path: path + ".layout", Severity: diagnostics.SeverityError,
			Message: fmt.Sprintf("layout %q (%s) sets vertical text, so a slide of kind %s renders rotated on it; map a horizontal layout (list_slide_kinds layout_pages marks vertical_text layouts)", LayoutDisplayName(lm), lm.ID, e.Kind),
		}}
	}
	boxes := mapBoxesOf(lm)
	l := derivedMapLayout(e, analysis, lm)
	var diags []diagnostics.Diagnostic
	slotNames := make([]string, 0, len(e.Slots))
	for slot := range e.Slots {
		slotNames = append(slotNames, slot)
	}
	sort.Strings(slotNames)
	for _, slot := range slotNames {
		boxID := strings.TrimSpace(e.Slots[slot])
		if !slides.KindSlotKnown(e.Kind, slot) || boxID == "" {
			continue // the spec check reported it
		}
		ph, ok := boxes.byID[boxID]
		if !ok {
			diags = append(diags, unknownMapBox(mapSlotPath(path, slot), slot, boxID, boxes.ids))
			continue
		}
		if why := boxCannotHold(slot, ph); why != "" {
			diags = append(diags, diagnostics.Diagnostic{
				Code: string(diagnostics.CodeSemanticFieldType), Path: mapSlotPath(path, slot), Severity: diagnostics.SeverityError,
				Message: fmt.Sprintf("box %q is %s and slot %q takes %s: %s", boxID, boxKind(ph.Type), slot, slides.SlotTakes(slot), why),
			})
			continue
		}
		putMapSlot(&l, slot, ph)
	}
	if len(diags) > 0 {
		return nil, diags
	}
	if missing := missingNeeds(e.Kind, l); len(missing) > 0 {
		return nil, []diagnostics.Diagnostic{{
			Code: string(diagnostics.CodeSemanticPatternNotAvailable), Path: path + ".slots", Severity: diagnostics.SeverityError,
			Message: fmt.Sprintf("layout %q has no box mapped to %s, so a %s slide cannot land on it; map them in slots (its boxes: %s)",
				e.Layout, strings.Join(missing, ", "), e.Kind, strings.Join(boxes.ids, ", ")),
			Fix: &diagnostics.Fix{Kind: "use_one_of", Params: map[string]any{"path": path + ".slots", "allowed": boxes.ids}},
		}}
	}
	return &l, nil
}

// derivedMapLayout starts an entry's layout. An entry that gives slots is
// complete as written, except that the layout's title box takes the title
// unless the entry says otherwise. An entry without slots takes what the
// template's boxes say for the kind: the binding the layout earns by itself,
// else the geometric draft.
func derivedMapLayout(e LayoutMapEntry, analysis *types.TemplateAnalysis, lm *types.LayoutMetadata) slides.KindLayout {
	l := slides.KindLayout{
		LayoutID: lm.ID, Slots: map[string]int{}, Names: layoutNames(lm),
		Actual: map[string]string{}, Boxes: map[string]slides.SlotBox{}, Mapped: true,
	}
	boxes := mapBoxesOf(lm)
	switch {
	case len(e.Slots) > 0:
		if _, own := e.Slots["title"]; !own && boxes.title != nil {
			putMapSlot(&l, "title", *boxes.title)
		}
	default:
		if ls := NamedLayoutCatalog(analysis, lm)[e.Kind]; len(ls) > 0 {
			d := ls[0]
			l.Slots, l.Boxes, l.Actual = d.Slots, d.Boxes, d.Actual
			if l.Boxes == nil {
				l.Boxes = map[string]slides.SlotBox{}
			}
			if l.Actual == nil {
				l.Actual = map[string]string{}
			}
			l.NativeChart, l.Required = d.NativeChart, d.Required
			break
		}
		for slot, id := range draftSlots(e.Kind, draftBoxesOf(lm)) {
			putMapSlot(&l, slot, boxes.byID[id])
		}
	}
	withMapBand(&l, analysis, lm)
	return l
}

// withMapBand tells a mapped layout where the generator cuts its content
// frames under a takeaway band or source line, as it does a derived one.
func withMapBand(l *slides.KindLayout, analysis *types.TemplateAnalysis, lm *types.LayoutMetadata) {
	l.BandBottom = func(takeaway string, hasSource bool) (int64, bool) {
		frame := template.ResolveChromeFrameForTakeaway(lm, nil, analysis.SlideWidth, analysis.SlideHeight, takeaway, hasSource)
		return frame.Content.Bottom(), frame.Fits
	}
	if len(lm.RuleRegions) > 0 {
		l.RuleCrossesBand = func(takeaway string, hasSource bool) bool {
			frame := template.ResolveChromeFrameForTakeaway(lm, nil, analysis.SlideWidth, analysis.SlideHeight, takeaway, hasSource)
			return frame.Fits && ruleCrosses(lm.RuleRegions, frame.Content.Bottom())
		}
	}
}

// putMapSlot binds a slot to a box: a text box is measured at its own size, a
// box whose size is unknown gets half the estimate.
func putMapSlot(l *slides.KindLayout, slot string, ph types.PlaceholderInfo) {
	// Another slot already in this box gives it up: a box holds one.
	for other, id := range l.Actual {
		if id == ph.ID && other != slot {
			delete(l.Actual, other)
			delete(l.Slots, other)
			delete(l.Boxes, other)
		}
	}
	l.Slots[slot] = 0
	if slides.SlotTakes(slot) == slides.SlotText {
		if box, ok := slides.NewSlotBox(ph, strings.HasSuffix(slot, "value")); ok {
			l.Boxes[slot] = box
		} else {
			l.Slots[slot] = ph.MaxChars / 2
		}
	}
	if slot == "chart" && (ph.Type == types.PlaceholderBody || ph.Type == types.PlaceholderContent) {
		l.NativeChart = true
	}
	if ph.ID != slot {
		l.Actual[slot] = ph.ID
	}
}

// missingNeeds lists the slots the kind needs that the layout has no box for.
func missingNeeds(kind string, l slides.KindLayout) []string {
	var out []string
	for _, need := range slides.KindSlotNeeds(kind) {
		met := false
		for _, alt := range strings.Split(need, "|") {
			_, ok := l.Slots[alt]
			met = met || ok
		}
		if !met {
			out = append(out, strings.ReplaceAll(need, "|", " or "))
		}
	}
	return out
}

// boxCannotHold says why a box cannot take a slot ("" when it can): a picture
// goes in a picture or content box, a chart or table in its own box or a
// content or body one, text in any text box.
func boxCannotHold(slot string, ph types.PlaceholderInfo) string {
	switch slides.SlotTakes(slot) {
	case slides.SlotImage:
		if ph.Type != types.PlaceholderImage && ph.Type != types.PlaceholderContent {
			return "map the picture to one of the layout's picture boxes"
		}
	case slides.SlotChart:
		if ph.Type != types.PlaceholderChart && ph.Type != types.PlaceholderContent && ph.Type != types.PlaceholderBody {
			return "map the chart to a chart or content box"
		}
	case slides.SlotTable:
		if ph.Type != types.PlaceholderTable && ph.Type != types.PlaceholderContent && ph.Type != types.PlaceholderBody {
			return "map the table to a table or content box"
		}
	default:
		switch ph.Type {
		case types.PlaceholderImage, types.PlaceholderChart, types.PlaceholderTable:
			return "map the text to one of the layout's text boxes"
		}
	}
	return ""
}

func unknownMapLayout(path, name string, analysis *types.TemplateAnalysis) diagnostics.Diagnostic {
	msg, fix := unknownLayoutNameAdvice(path, name, analysis)
	return diagnostics.Diagnostic{
		Code: string(diagnostics.CodeSemanticPatternNotAvailable), Path: path, Severity: diagnostics.SeverityError,
		Message: msg, Fix: fix,
	}
}

func unknownMapBox(path, slot, box string, ids []string) diagnostics.Diagnostic {
	d := diagnostics.Diagnostic{
		Code: string(diagnostics.CodeSemanticUnknownField), Path: path, Severity: diagnostics.SeverityError,
		Message: fmt.Sprintf("this layout has no box %q for slot %q; its boxes are %s", box, slot, joinQuoted(ids)),
		Fix:     &diagnostics.Fix{Kind: "use_one_of", Params: map[string]any{"path": path, "allowed": ids}},
	}
	if sug := suggestKey(box, ids); sug != "" {
		d.Message = fmt.Sprintf("this layout has no box %q for slot %q; did you mean %q?", box, slot, sug)
		// The wrong text is the slot's value (the box id), not the slot's name.
		d.Fix = &diagnostics.Fix{Kind: "rename_field", Params: map[string]any{"from": box, "to": sug, "did_you_mean": sug, "path": path, "replace_value": true}}
	}
	return d
}

// mapBoxes are the boxes of a layout a slide can fill, by id and by role.
type mapBoxes struct {
	byID                         map[string]types.PlaceholderInfo
	ids                          []string
	title                        *types.PlaceholderInfo
	images, bodies, charts, tabs []types.PlaceholderInfo
}

func mapBoxesOf(lm *types.LayoutMetadata) mapBoxes {
	b := mapBoxes{byID: map[string]types.PlaceholderInfo{}}
	for _, ph := range lm.Placeholders {
		if ph.ID == "" || types.IsAutoFilledPlaceholder(ph.ID) || types.IsDisclosurePlaceholder(ph) || ph.Role == types.PlaceholderRoleSectionNumber {
			continue
		}
		switch ph.Type {
		case types.PlaceholderTitle:
			t := ph
			b.title = &t
		case types.PlaceholderSubtitle, types.PlaceholderBody, types.PlaceholderContent:
			b.bodies = append(b.bodies, ph)
		case types.PlaceholderImage:
			b.images = append(b.images, ph)
		case types.PlaceholderChart:
			b.charts = append(b.charts, ph)
		case types.PlaceholderTable:
			b.tabs = append(b.tabs, ph)
		default:
			continue
		}
		b.byID[ph.ID] = ph
		b.ids = append(b.ids, ph.ID)
	}
	readingOrder(b.images)
	readingOrder(b.bodies)
	return b
}

// numeralBoxChars is the capacity under which a text box holds a numeral or
// a letter (a big section number), not text a kind's field can fill.
const numeralBoxChars = 8

// draftBoxesOf is mapBoxesOf less the text boxes too small to hold a field:
// the draft leaves a decorative numeral box to the agent.
func draftBoxesOf(lm *types.LayoutMetadata) mapBoxes {
	b := mapBoxesOf(lm)
	b.bodies = slices.DeleteFunc(b.bodies, func(ph types.PlaceholderInfo) bool {
		return ph.MaxChars > 0 && ph.MaxChars < numeralBoxChars
	})
	return b
}

// readingOrder sorts boxes top to bottom, left to right: boxes whose tops are
// within half a box height of one another read as one row.
func readingOrder(phs []types.PlaceholderInfo) {
	sort.SliceStable(phs, func(i, j int) bool {
		a, b := phs[i], phs[j]
		if d := a.Bounds.Y - b.Bounds.Y; absEMU(d) > min(a.Bounds.Height, b.Bounds.Height)/2 {
			return d < 0
		}
		return a.Bounds.X < b.Bounds.X
	})
}

func byArea(phs []types.PlaceholderInfo) []types.PlaceholderInfo {
	out := slices.Clone(phs)
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].Bounds.Width*out[i].Bounds.Height > out[j].Bounds.Width*out[j].Bounds.Height
	})
	return out
}

// DraftLayoutMapKind is the kind a layout's boxes most look made for ("" when
// none): the draft examine_template offers for a layout no kind reaches.
func DraftLayoutMapKind(lm *types.LayoutMetadata) string {
	b := draftBoxesOf(lm)
	switch {
	case len(b.charts) == 1 && len(b.tabs) == 0:
		return "chart_insight"
	case len(b.tabs) == 1 && len(b.charts) == 0:
		return "table"
	case len(b.images) >= 2 && (len(b.bodies) >= 1 || len(b.charts)+len(b.tabs) == 0):
		// Pictures without text (a trio of images, a gallery): items that carry
		// only an image (go-slide-creator-wqb5j).
		return "photo_grid"
	case len(b.images) == 1 && (len(b.bodies) >= 1 || len(b.charts)+len(b.tabs) == 0):
		return "image_case"
	case len(b.images) == 0 && len(b.bodies) >= 2:
		return "executive_summary"
	case len(b.images) == 0 && len(b.bodies) == 1 && len(b.charts)+len(b.tabs) == 0:
		// One text box and no title (a caption-only page): its statement.
		return "big_statement"
	}
	return ""
}

// DraftLayoutMap proposes a mapping entry for each layout `want` admits whose
// boxes look made for a kind, from the boxes' positions alone: a starting point
// the agent confirms or corrects.
func DraftLayoutMap(analysis *types.TemplateAnalysis, want func(*types.LayoutMetadata) bool) []LayoutMapEntry {
	if analysis == nil {
		return nil
	}
	var out []LayoutMapEntry
	for i := range analysis.Layouts {
		lm := &analysis.Layouts[i]
		if !want(lm) {
			continue
		}
		kind := DraftLayoutMapKind(lm)
		if kind == "" {
			continue
		}
		slots := draftSlots(kind, draftBoxesOf(lm))
		name := strings.TrimSpace(lm.Name)
		if layoutlabel.Described(lm) {
			name = layoutRef(lm)
		} else if name == "" || countLayoutName(analysis, strings.ToLower(name)) > 1 {
			name = lm.ID
		}
		out = append(out, LayoutMapEntry{Kind: kind, Layout: name, Slots: slots})
	}
	return out
}

// draftSlots maps a kind's slots onto a layout's boxes by position and size.
func draftSlots(kind string, b mapBoxes) map[string]string {
	slots := map[string]string{}
	if b.title != nil {
		slots["title"] = b.title.ID
	}
	switch kind {
	case "photo_grid":
		pairImagesWithText(slots, b, "item_", ".image", ".text")
	case "team":
		pairImagesWithText(slots, b, "member_", ".photo", ".text")
	case "image_case":
		draftImageCase(slots, b)
	case "chart_insight":
		if len(b.charts) > 0 {
			slots["chart"] = b.charts[0].ID
		}
		if len(b.bodies) > 0 {
			slots["body"] = byArea(b.bodies)[0].ID
		}
	case "table":
		if len(b.tabs) > 0 {
			slots["table"] = b.tabs[0].ID
		}
	case "comparison", "prose_2col", "executive_summary":
		for i, ph := range b.bodies {
			slots[columnSlotName(i)] = ph.ID
		}
	case "next_steps", "agenda", "checklist":
		if len(b.bodies) > 0 {
			slots["body"] = byArea(b.bodies)[0].ID
		}
	case "quote", "big_statement":
		draftStatement(kind, slots, b)
	}
	return slots
}

func columnSlotName(i int) string {
	if i == 0 {
		return "body"
	}
	return "body_" + strconv.Itoa(i+1)
}

// pairImagesWithText gives each picture, numbered in reading order, the text box
// nearest to it: pairs are taken closest first, each box once.
func pairImagesWithText(slots map[string]string, b mapBoxes, prefix, imageSuffix, textSuffix string) {
	type pair struct {
		img, txt int
		gap      float64
	}
	var pairs []pair
	for i, img := range b.images {
		slots[prefix+strconv.Itoa(i+1)+imageSuffix] = img.ID
		for j, txt := range b.bodies {
			pairs = append(pairs, pair{i, j, centreGap(img, txt)})
		}
	}
	sort.SliceStable(pairs, func(x, y int) bool { return pairs[x].gap < pairs[y].gap })
	imgDone, txtDone := map[int]bool{}, map[int]bool{}
	for _, p := range pairs {
		if imgDone[p.img] || txtDone[p.txt] {
			continue
		}
		imgDone[p.img], txtDone[p.txt] = true, true
		slots[prefix+strconv.Itoa(p.img+1)+textSuffix] = b.bodies[p.txt].ID
	}
}

// centreGap scores how far apart two boxes are: the space between their
// edges (0 where they touch or overlap: a caption under its picture), the
// distance of their centres only to break a tie.
func centreGap(a, b types.PlaceholderInfo) float64 {
	dx := max(a.Bounds.X-(b.Bounds.X+b.Bounds.Width), b.Bounds.X-(a.Bounds.X+a.Bounds.Width), 0)
	dy := max(a.Bounds.Y-(b.Bounds.Y+b.Bounds.Height), b.Bounds.Y-(a.Bounds.Y+a.Bounds.Height), 0)
	cx := float64(a.Bounds.X+a.Bounds.Width/2) - float64(b.Bounds.X+b.Bounds.Width/2)
	cy := float64(a.Bounds.Y+a.Bounds.Height/2) - float64(b.Bounds.Y+b.Bounds.Height/2)
	return math.Hypot(float64(dx), float64(dy)) + math.Hypot(cx, cy)*1e-3
}

func draftImageCase(slots map[string]string, b mapBoxes) {
	if len(b.images) > 0 {
		slots["image"] = b.images[0].ID
	}
	if len(b.bodies) == 0 {
		return
	}
	ranked := byArea(b.bodies)
	slots["body"] = ranked[0].ID
	if len(ranked) > 1 {
		// A box above the main text is its heading, one below its caption.
		if ranked[1].Bounds.Y < ranked[0].Bounds.Y {
			slots["heading"] = ranked[1].ID
		} else {
			slots["caption"] = ranked[1].ID
		}
	}
}

func draftStatement(kind string, slots map[string]string, b mapBoxes) {
	if len(b.bodies) == 0 {
		return
	}
	ranked := byArea(b.bodies)
	main, second := "statement", "context"
	if kind == "quote" {
		main, second = "quote", "attribution"
	}
	slots[main] = ranked[0].ID
	if len(ranked) > 1 {
		slots[second] = ranked[1].ID
	}
	if kind == "big_statement" && len(b.images) > 0 {
		slots["image"] = b.images[0].ID
	}
}

// LayoutDisplayName is how a listing names a layout: its description and id when
// it has no proper name, else its name, else its id.
func LayoutDisplayName(lm *types.LayoutMetadata) string {
	if name := layoutRef(lm); name != "" {
		return name
	}
	return lm.ID
}
