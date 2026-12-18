package semantic

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/diagnostics"
	"github.com/sebahrens/json2pptx/internal/semantic/slides"
	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/types"
)

// Slot-filled layout pages (go-slide-creator-jeehr).
//
// A layout_page slide names a template layout and fills its boxes by slot
// name. Validation here sees no template: it checks the shape of each slot's
// value. BindLayoutPages runs where the template is known, resolves the layout
// and checks every slot against its placeholders.

// layoutPageFamily is the visual family a layout page counts as in the deck's
// rhythm: by what its slots hold, since the layout itself is unknown to the
// planner. A page with no slot but a title is chrome.
func layoutPageFamily(body map[string]any) VisualFamily {
	slots, _ := body["slots"].(map[string]any)
	images := 0
	family := FamilyStructural
	for _, v := range slots {
		switch slides.SlotValueKind(v) {
		case slides.SlotChart:
			return FamilyChart
		case slides.SlotTable:
			return FamilyTable
		case slides.SlotImage:
			images++
		case slides.SlotText, slides.SlotBullets, slides.SlotLeadBullets:
			family = FamilyText
		}
	}
	if images > 1 {
		return FamilyCards
	}
	return family
}

// layoutPageSlotShapes are the value shapes a slot takes, named for a message.
const layoutPageSlotShapes = "a string (text), a list of strings (bullets), {lead, bullets} (lead paragraph over a list), {path|url, alt} (picture), {type, data, alt} (chart) or {headers, rows, alt} (table)"

// validateLayoutPage reports a slot whose value has none of the five shapes,
// and a title given twice. The layout and the slot names are checked against
// the template at render (BindLayoutPages).
func validateLayoutPage(path string, slide SlideSpec, s *semDiags) {
	slots, _ := slide.Body["slots"].(map[string]any)
	for _, name := range slides.SlotNames(slots) {
		kind := slides.SlotValueKind(slots[name])
		switch {
		case kind == "":
			s.hard(path+".slots."+name, diagnostics.CodeSemanticFieldType,
				fmt.Sprintf("slot %q is %s and its content is DROPPED; a slot takes %s", name, jsonTypeName(slots[name]), layoutPageSlotShapes))
		case name == "title" && kind != slides.SlotText:
			// The title box takes text. The slide's own title fills it, as the
			// slot were not written (go-slide-creator-cc33b).
			s.hard(path+".slots.title", diagnostics.CodeSemanticFieldType,
				fmt.Sprintf("slot \"title\" is %s and is DROPPED; the title box takes a string%s", slotShapeName(kind), titleFallbackNote(slide)))
		}
	}
	if slides.SlotTitleUsable(slots) && slide.String("title") != "" {
		s.advisory(path+".title", diagnostics.CodeSemanticFieldType,
			"title and slots.title both fill the layout's title box; slots.title is used, so drop one")
	}
}

// slotShapeName names a slot value kind for a message.
func slotShapeName(kind string) string {
	switch kind {
	case slides.SlotBullets, slides.SlotLeadBullets:
		return "a list"
	case slides.SlotImage:
		return "a picture"
	case slides.SlotChart:
		return "a chart"
	case slides.SlotTable:
		return "a table"
	}
	return "text"
}

// titleFallbackNote says which title a page uses when its title slot is dropped.
func titleFallbackNote(slide SlideSpec) string {
	if slide.String("title") != "" {
		return "; the slide's own title is used"
	}
	return ", and the slide has no title of its own: give it one"
}

// BindLayoutPages resolves the layout_page slides of a compiled deck against
// the template: the slide's layout becomes the template layout's id, and each
// slot is checked against that layout's placeholders. A slot no box answers to
// (a name that is none of the layout's, a value the box cannot hold) is
// dropped with an error naming the boxes the layout has; a text longer than a
// box's budget is a warning. maxChars is the budget of a placeholder (the one
// examine_template reports). It returns the number of slides placed.
func BindLayoutPages(result *CompileResult, input *deckinput.PresentationInput, analysis *types.TemplateAnalysis, maxChars func(*types.PlaceholderInfo) int) int {
	if result == nil || result.IR == nil || input == nil || analysis == nil || len(input.Slides) != len(result.IR.Slides) {
		return 0
	}
	placed := 0
	for i := range result.IR.Slides {
		si := &result.IR.Slides[i]
		if si.Kind != KindLayoutPage {
			continue
		}
		b := slotBinder{path: si.SourcePath, kind: si, maxChars: maxChars}
		if b.path == "" {
			b.path = "slides[" + strconv.Itoa(si.SourceIndex) + "]"
		}
		lm := b.layout(analysis)
		if lm == nil {
			// The error above says it; the generator need not repeat it.
			input.Slides[i].LayoutID = "content"
			result.Diagnostics = append(result.Diagnostics, b.out...)
			continue
		}
		sl := &input.Slides[i]
		sl.LayoutID = lm.ID
		sl.SlideType = layoutSlideType(lm)
		b.fit(sl, lm)
		result.Diagnostics = append(result.Diagnostics, b.out...)
		placed++
	}
	return placed
}

// slotBinder carries one slide's binding findings.
type slotBinder struct {
	path     string
	kind     *SlideIR
	maxChars func(*types.PlaceholderInfo) int
	out      []diagnostics.Diagnostic
}

func (b *slotBinder) add(path, code string, sev diagnostics.Severity, msg string, fix *diagnostics.Fix) {
	b.out = append(b.out, diagnostics.Diagnostic{Code: code, Path: path, Severity: sev, Message: msg, Fix: fix})
}

// layout is the template layout the slide names, or nil with an error when the
// name is none of them or several.
func (b *slotBinder) layout(analysis *types.TemplateAnalysis) *types.LayoutMetadata {
	name, _ := b.kind.Body["layout"].(string)
	if lm := templateLayoutNamed(analysis, name); lm != nil {
		return lm
	}
	msg, fix := unknownLayoutNameAdvice(b.path+".layout", name, analysis)
	b.add(b.path+".layout", string(diagnostics.CodeSemanticPatternNotAvailable), diagnostics.SeverityError, msg, fix)
	return nil
}

// unknownLayoutNameAdvice words the finding for a layout name that picks no one
// layout and gives its fix, which a validated patch can apply in one step
// (go-slide-creator-0m6gf): a unique nearest name is a rename; a name (as
// written or as corrected) that several layouts share lists their ids.
func unknownLayoutNameAdvice(path, name string, analysis *types.TemplateAnalysis) (string, *diagnostics.Fix) {
	var names, ids []string
	for i := range analysis.Layouts {
		lm := &analysis.Layouts[i]
		ids = append(ids, lm.ID)
		if lm.Name != "" {
			names = append(names, lm.Name)
		}
	}
	if same := layoutIDsNamed(analysis, name); len(same) > 1 {
		return fmt.Sprintf("layout name %q matches %d layouts (%s); name one by its id", name, len(same), listIDs(same)),
			&diagnostics.Fix{Kind: "use_one_of", Params: map[string]any{"path": path, "allowed": same}}
	}
	if sug := suggestKey(name, append(slices.Clone(names), ids...)); sug != "" {
		if same := layoutIDsNamed(analysis, sug); len(same) > 1 {
			return fmt.Sprintf("layout %q is not a layout of this template; the nearest name %q matches %d layouts (%s): name one by its id", name, sug, len(same), listIDs(same)),
				&diagnostics.Fix{Kind: "use_one_of", Params: map[string]any{"path": path, "allowed": same}}
		}
		return fmt.Sprintf("layout %q is not a layout of this template; did you mean %q?", name, sug),
			&diagnostics.Fix{Kind: "rename_field", Params: map[string]any{"from": name, "to": sug, "did_you_mean": sug, "path": path}}
	}
	return fmt.Sprintf("layout %q is not a layout of this template; examine_template lists their names and ids", name),
		&diagnostics.Fix{Kind: "use_one_of", Params: map[string]any{"path": path, "allowed": ids}}
}

// layoutIDsNamed lists the ids of the layouts a name (compared as templateLayoutNamed
// does) picks.
func layoutIDsNamed(analysis *types.TemplateAnalysis, name string) []string {
	want := strings.ToLower(strings.Join(strings.Fields(name), " "))
	var ids []string
	for i := range analysis.Layouts {
		if strings.ToLower(strings.Join(strings.Fields(analysis.Layouts[i].Name), " ")) == want {
			ids = append(ids, analysis.Layouts[i].ID)
		}
	}
	return ids
}

// listIDs joins up to eight ids and counts the rest.
func listIDs(ids []string) string {
	const shown = 8
	if len(ids) <= shown {
		return strings.Join(ids, ", ")
	}
	return strings.Join(ids[:shown], ", ") + fmt.Sprintf(", and %d more", len(ids)-shown)
}

func countLayoutName(analysis *types.TemplateAnalysis, want string) int {
	return len(layoutIDsNamed(analysis, want))
}

// fit keeps the content items the layout's boxes can hold and reports the
// rest.
func (b *slotBinder) fit(sl *deckinput.SlideInput, lm *types.LayoutMetadata) {
	boxes := map[string]*types.PlaceholderInfo{}
	var ids []string
	for i := range lm.Placeholders {
		ph := &lm.Placeholders[i]
		if ph.ID == "" || types.IsAutoFilledPlaceholder(ph.ID) {
			continue
		}
		boxes[ph.ID] = ph
		ids = append(ids, ph.ID)
	}
	// The layout's own text boxes answer to a slot too: the engine moves the
	// filled box onto the slide as a placeholder at the index given here.
	statics := map[string]*types.StaticTextBox{}
	for i := range lm.StaticText {
		st := &lm.StaticText[i]
		if boxes[st.Slot] != nil {
			continue
		}
		ph := st.AsPlaceholder()
		boxes[st.Slot] = &ph
		statics[st.Slot] = st
		ids = append(ids, st.Slot)
	}
	kept := sl.Content[:0]
	for _, c := range sl.Content {
		if b.holds(c, boxes, ids) {
			if st := statics[c.PlaceholderID]; st != nil {
				c.PlaceholderID = fmt.Sprintf("idx:%d", st.Index)
			}
			kept = append(kept, c)
		}
	}
	sl.Content = kept
	b.reportUnfilledStatic(lm, statics, kept)
}

// shortStaticText is a layout text box's words on one line, cut to n runes.
func shortStaticText(s string, n int) string {
	r := []rune(strings.Join(strings.Fields(s), " "))
	if len(r) > n {
		return string(r[:n]) + "…"
	}
	return string(r)
}

// reportUnfilledStatic says which of the layout's own text boxes the page
// leaves alone, so they keep showing the layout's sample words
// (go-slide-creator-5va5s). It is a warning when the page filled some of the
// boxes (a half-filled infographic) and an info when it filled none (the
// words may be the layout's brand text).
func (b *slotBinder) reportUnfilledStatic(lm *types.LayoutMetadata, statics map[string]*types.StaticTextBox, kept []deckinput.ContentInput) {
	if len(statics) == 0 {
		return
	}
	filled := map[string]bool{}
	for _, c := range kept {
		filled[c.PlaceholderID] = true
	}
	var left, names []string
	anyFilled := false
	for i := range lm.StaticText {
		st := &lm.StaticText[i]
		if statics[st.Slot] == nil {
			continue
		}
		if filled[fmt.Sprintf("idx:%d", st.Index)] {
			anyFilled = true
			continue
		}
		left = append(left, fmt.Sprintf("%q reads %q", st.Slot, shortStaticText(st.Text, 30)))
		names = append(names, st.Slot)
	}
	if len(left) == 0 {
		return
	}
	sev := diagnostics.SeverityInfo
	if anyFilled {
		sev = diagnostics.SeverityWarning
	}
	b.out = append(b.out, diagnostics.Diagnostic{
		Code: string(diagnostics.CodeSemanticLayoutRoute), Path: b.path + ".slots", Severity: sev,
		Message: fmt.Sprintf("the layout's own text boxes still show their sample words on this slide: %s; fill each in slots (or accept the words as the layout's own)", strings.Join(left, "; ")),
		Details: map[string]any{"route": "layout_page", "unfilled_text_boxes": names},
	})
}

// holds reports whether the layout has a box that takes the item, and says
// why not when it has none.
func (b *slotBinder) holds(c deckinput.ContentInput, boxes map[string]*types.PlaceholderInfo, ids []string) bool {
	slotPath := b.path + ".slots." + c.PlaceholderID
	ph := boxes[c.PlaceholderID]
	if slots, _ := b.kind.Body["slots"].(map[string]any); c.PlaceholderID == "title" && b.kind.Body["title"] != nil && !slides.SlotTitleUsable(slots) {
		// The slide's own title fills the box, so that is where a finding sits.
		slotPath = b.path + ".title"
	}
	if ph == nil && c.PlaceholderID == "subtitle" && b.kind.Body["subtitle"] != nil {
		if slots, _ := b.kind.Body["slots"].(map[string]any); slots["subtitle"] == nil {
			// The page's own subtitle line, on a layout with no subtitle box: the
			// line is dropped, which costs the slide nothing else.
			b.add(b.path+".subtitle", string(diagnostics.CodeSemanticUnknownField), diagnostics.SeverityWarning,
				fmt.Sprintf("this layout has no subtitle box, so the subtitle is DROPPED; its boxes are %s", joinQuoted(ids)), nil)
			return false
		}
	}
	if ph == nil {
		msg := fmt.Sprintf("this layout has no box %q, so its content is DROPPED; its boxes are %s", c.PlaceholderID, joinQuoted(ids))
		var fix *diagnostics.Fix
		if sug := suggestKey(c.PlaceholderID, ids); sug != "" {
			msg = fmt.Sprintf("this layout has no box %q, so its content is DROPPED; did you mean %q?", c.PlaceholderID, sug)
			fix = &diagnostics.Fix{Kind: "rename_field", Params: map[string]any{"from": c.PlaceholderID, "to": sug, "did_you_mean": sug}}
		}
		// A guessed box name drops its text but the page still renders: a
		// warning on a successful result, not a tool error that reads as a
		// failed render (go-slide-creator-8lvt3).
		b.add(slotPath, string(diagnostics.CodeSemanticUnknownField), diagnostics.SeverityWarning, msg, fix)
		return false
	}
	if want := boxShape(ph.Type); want != "" && !boxTakes(ph.Type, c.Type) {
		b.add(slotPath, string(diagnostics.CodeSemanticFieldType), diagnostics.SeverityError,
			fmt.Sprintf("box %q is %s, so this %s is DROPPED; give it %s", c.PlaceholderID, boxKind(ph.Type), slotShapeOf(c.Type), want), nil)
		return false
	}
	b.budget(slotPath, c, ph)
	return true
}

// budget warns when a text is longer than its box holds.
func (b *slotBinder) budget(slotPath string, c deckinput.ContentInput, ph *types.PlaceholderInfo) {
	limit := 0
	if b.maxChars != nil {
		limit = b.maxChars(ph)
	}
	if ph.Type == types.PlaceholderTitle && ph.Bounds.Width > 0 && ph.Bounds.Height > ph.Bounds.Width {
		limit = 0 // a rail title wraps down its column, whatever its length
	}
	n := 0
	switch {
	case c.TextValue != nil:
		n = len([]rune(*c.TextValue))
	case c.BulletsValue != nil:
		for _, s := range *c.BulletsValue {
			n += len([]rune(s))
		}
	case c.BodyAndBulletsValue != nil:
		n = len([]rune(c.BodyAndBulletsValue.Body))
		for _, s := range c.BodyAndBulletsValue.Bullets {
			n += len([]rune(s))
		}
	}
	// A title's budget is measured; a body's is the box's size estimate, which
	// the engine's fit-to-box shrink stretches by about half before it reports.
	over := limit
	if ph.Type != types.PlaceholderTitle && ph.Type != types.PlaceholderSubtitle {
		over = limit * 3 / 2
	}
	if limit > 0 && n > over {
		d := diagnostics.Diagnostic{
			Code: string(diagnostics.CodeSemanticDensity), Path: slotPath, Severity: diagnostics.SeverityWarning,
			Message: fmt.Sprintf("box %q is sized for about %d characters and this has %d: shorten it", c.PlaceholderID, limit, n),
			Details: map[string]any{"slot": c.PlaceholderID, "max_chars": limit, "chars": n},
		}
		b.out = append(b.out, d)
	}
}

// boxKind names a placeholder type for a message.
func boxKind(t types.PlaceholderType) string {
	switch t {
	case types.PlaceholderImage:
		return "a picture box"
	case types.PlaceholderChart:
		return "a chart box"
	case types.PlaceholderTable:
		return "a table box"
	}
	return "a text box"
}

// boxShape is the slot value a placeholder type takes, for a message; "" for a
// type any value may fill.
func boxShape(t types.PlaceholderType) string {
	switch t {
	case types.PlaceholderImage:
		return "{path|url, alt}"
	case types.PlaceholderChart:
		return "{type, data}"
	case types.PlaceholderTable:
		return "{headers, rows}"
	case types.PlaceholderTitle, types.PlaceholderSubtitle:
		return "a string"
	}
	return ""
}

// boxTakes reports whether a placeholder of the type takes a content item of
// the raw type: a body or content box takes any of them, a picture, chart or
// table box its own, a title or subtitle text.
func boxTakes(t types.PlaceholderType, contentType string) bool {
	switch t {
	case types.PlaceholderImage:
		return contentType == "image"
	case types.PlaceholderChart:
		return contentType == "diagram" || contentType == "chart"
	case types.PlaceholderTable:
		return contentType == "table"
	case types.PlaceholderTitle, types.PlaceholderSubtitle:
		return contentType == "text"
	}
	return true
}

// slotShapeOf names a raw content type as the slot value the author wrote.
func slotShapeOf(contentType string) string {
	switch contentType {
	case "image":
		return "picture"
	case "diagram":
		return "chart"
	case "table":
		return "table"
	case "bullets":
		return "bullet list"
	}
	return "text"
}

// layoutSlideType is the slide type a page on the layout carries: a title or
// section layout sets its title in the display size the template gives it, so
// the slide says which it is, as a raw slide's slide_type does.
func layoutSlideType(lm *types.LayoutMetadata) string {
	switch template.EffectiveCanonicalType(lm) {
	case types.CanonicalLayoutTitleSlide:
		return "title"
	case types.CanonicalLayoutSectionDivider:
		return "section"
	}
	return "content"
}
