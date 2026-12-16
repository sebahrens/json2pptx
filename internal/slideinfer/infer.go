package slideinfer

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/generator"
	"github.com/sebahrens/json2pptx/internal/layout"
	"github.com/sebahrens/json2pptx/internal/placeholderrole"
	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/types"
)

// InferSlideType determines the SlideType from an explicit hint or content analysis.
func InferSlideType(slide deckinput.SlideInput, layouts ...types.LayoutMetadata) types.SlideType {
	if slide.SlideType != "" {
		return types.SlideType(slide.SlideType)
	}
	if IsSectionSlideInput(slide, layouts) {
		return types.SlideTypeSection
	}

	hasChart := false
	hasDiagram := false
	hasImage := false
	hasTable := false
	bodyTextCount := 0    // text items that are NOT title/subtitle
	captionTextCount := 0 // as bodyTextCount, plus text with no placeholder_id
	hasBullets := false

	for _, item := range slide.Content {
		switch item.Type {
		case "chart":
			hasChart = true
		case "diagram":
			hasDiagram = true
		case "image":
			hasImage = true
		case "table":
			hasTable = true
		case "text":
			if !IsTitlePlaceholderID(item.PlaceholderID) && !IsLikelySubtitle(item.PlaceholderID) {
				captionTextCount++
				if item.PlaceholderID != "" {
					bodyTextCount++
				}
			}
		case "bullets", "body_and_bullets", "bullet_groups":
			hasBullets = true
		}
	}

	if hasChart || hasDiagram {
		if hasChart {
			return types.SlideTypeChart
		}
		return types.SlideTypeDiagram
	}
	// Only body copy beside the picture makes a two-column slide; a headline
	// (title / subtitle) over one picture is an image slide, which wants a
	// full-width frame, not half of Two Content (go-slide-creator-f0l85).
	if hasImage && (captionTextCount > 0 || hasBullets) {
		return types.SlideTypeTwoColumn
	}
	if hasImage {
		return types.SlideTypeImage
	}
	if hasTable {
		return types.SlideTypeContent
	}
	// A slide with only title/subtitle text (no body text, no bullets) is a
	// title-type slide — this covers both opening and closing slides (e.g.,
	// "Thank You" + "Questions?" on slideLayout5). An explicitly chosen
	// content layout is different: a lone title there is a nearly empty
	// argument slide, not an opener or closer.
	if bodyTextCount == 0 && !hasBullets {
		if explicitContentLayout(slide.LayoutID, layouts) {
			return types.SlideTypeContent
		}
		return types.SlideTypeTitle
	}
	return types.SlideTypeContent
}

func explicitContentLayout(layoutID string, layouts []types.LayoutMetadata) bool {
	if strings.EqualFold(layoutID, "content") {
		return true
	}
	for i := range layouts {
		if layouts[i].ID != layoutID {
			continue
		}
		if template.EffectiveCanonicalType(&layouts[i]).Family() == types.LayoutFamilyOneContent {
			return true
		}
		return hasLayoutTag(layouts[i].Tags, "content") || hasLayoutTag(layouts[i].Tags, "two-column")
	}
	return false
}

func IsSectionSlideInput(slide deckinput.SlideInput, layouts []types.LayoutMetadata) bool {
	if types.SlideType(slide.SlideType) == types.SlideTypeSection {
		return true
	}
	if strings.EqualFold(slide.LayoutID, "section") {
		return true
	}
	for _, l := range layouts {
		if l.ID != slide.LayoutID {
			continue
		}
		if l.CanonicalType == types.CanonicalLayoutSectionDivider {
			return true
		}
		for _, tag := range l.Tags {
			if tag == "section-header" {
				return true
			}
		}
	}
	return false
}

// IsTitlePlaceholderID returns true if the placeholder ID targets the title area
// (not subtitle, body, or other content areas).
func IsTitlePlaceholderID(id string) bool {
	lower := strings.ToLower(id)
	return lower == "title" || strings.HasPrefix(lower, "title_")
}

// JSONSlideToDefinition builds a types.SlideDefinition from JSON input
// for the layout heuristic engine. It translates deckinput.ContentInput items into the
// SlideContent fields that the heuristic scorer expects.
// slotContentTypes maps a content item type to its slot content type; types
// without a slot equivalent map to the zero value.
var slotContentTypes = map[string]types.SlotContentType{
	"bullets":          types.SlotContentBullets,
	"body_and_bullets": types.SlotContentBodyAndBullets,
	"bullet_groups":    types.SlotContentBulletGroups,
	"chart":            types.SlotContentChart,
	"diagram":          types.SlotContentInfographic,
	"table":            types.SlotContentTable,
	"image":            types.SlotContentImage,
	"text":             types.SlotContentText,
}

func JSONSlideToDefinition(slide deckinput.SlideInput) types.SlideDefinition { //nolint:gocognit,gocyclo // one branch per slide field, kept in input order
	def := types.SlideDefinition{
		Type: InferSlideType(slide),
	}

	for _, item := range slide.Content {
		resolved, _ := item.ResolveValue()

		// Populate Slots map for content items with slot markers so that
		// HasSlots() returns true and layout selection requires enough
		// content placeholders (prevents silent slot2 content loss).
		if IsSlotMarker(item.PlaceholderID) {
			slotNum, _ := strconv.Atoi(item.PlaceholderID[4:])
			if def.Slots == nil {
				def.Slots = make(map[int]*types.SlotContent)
			}
			sc := &types.SlotContent{SlotNumber: slotNum}
			sc.Type = slotContentTypes[item.Type]
			def.Slots[slotNum] = sc
		}

		switch item.Type {
		case "text":
			if def.Title == "" {
				if text, ok := resolved.(string); ok {
					def.Title = text
				}
			} else {
				if text, ok := resolved.(string); ok {
					def.Content.Body = text
				}
			}
		case "bullets":
			if bullets, ok := resolved.([]string); ok {
				def.Content.Bullets = bullets
			}
		case "body_and_bullets":
			if bab, ok := resolved.(*deckinput.BodyAndBulletsInput); ok {
				def.Content.Body = bab.Body
				def.Content.Bullets = bab.Bullets
				def.Content.BodyAfterBullets = bab.TrailingBody
			}
		case "bullet_groups":
			if bg, ok := resolved.(*deckinput.BulletGroupsInput); ok {
				var groups []types.BulletGroup
				for _, g := range bg.Groups {
					groups = append(groups, types.BulletGroup{
						Header:  g.Header,
						Body:    g.Body,
						Bullets: g.Bullets,
					})
					// Populate flat Bullets for backward compatibility with
					// layout scoring (mirrors markdown parser behavior).
					def.Content.Bullets = append(def.Content.Bullets, g.Bullets...)
				}
				def.Content.BulletGroups = groups
				if bg.Body != "" {
					def.Content.Body = bg.Body
				}
			}
		case "chart", "diagram":
			if spec := ContentDiagramSpec(item); spec != nil {
				def.Content.DiagramSpec = spec
			}
		case "table":
			def.Content.TableRaw = "table" // Signal presence for heuristic
		case "image":
			if img, ok := resolved.(*deckinput.ImageInput); ok {
				def.Content.ImagePath = img.Path
			} else if len(item.Value) > 0 {
				var img struct {
					Path string `json:"path"`
				}
				if json.Unmarshal(item.Value, &img) == nil {
					def.Content.ImagePath = img.Path
				}
			}
		}
	}

	// When the content array (no explicit ::slotN:: markers) targets two or more
	// distinct content placeholders (e.g., body + body_2, or left + right), model
	// the slide as multi-slot so layout selection requires a layout with enough
	// content placeholders. Without this, a two-column slide whose per-column
	// bullet counts exceed a multi-content layout's small MaxBullets is scored
	// down on capacity and loses to a single-content layout — collapsing both
	// columns into one placeholder (the second silently overwrites the first).
	if len(def.Slots) == 0 {
		if slots := synthesizeContentSlots(slide.Content); len(slots) >= 2 {
			def.Slots = slots
		}
	}

	// Pattern, compose, and shape_grid slides expand into a full-area shape grid
	// rendered into the body content zone. Their `content` array usually carries
	// only a title, so InferSlideType classifies them as title-type slides — and
	// the heuristic then happily assigns a Section Divider / title / closing
	// layout whose tiny content area (~0.58in tall) the expanded grid overflows
	// (silently dropped under --partial, hard error otherwise). Model them as
	// full-area visual slides so layout selection reuses isLayoutSuitable's
	// rejection of section-header/closing/two-column layouts and its minimum
	// body-placeholder size guard, steering to a real content layout instead.
	// Composition requirements take precedence over a generic slide_type hint:
	// semantic compilation intentionally emits slide_type=content, but the
	// pattern still requires a full visual canvas.
	if HasPatternContent(slide) {
		def.Type = types.SlideTypeDiagram
	}

	return def
}

func FindLayoutMetadataByID(layouts []types.LayoutMetadata, id string) *types.LayoutMetadata {
	for i := range layouts {
		if layouts[i].ID == id {
			return &layouts[i]
		}
	}
	return nil
}

func hasLayoutTag(tags []string, want string) bool {
	for _, tag := range tags {
		if strings.EqualFold(tag, want) {
			return true
		}
	}
	return false
}

func IsCompositionLayoutCompatible(candidate types.LayoutMetadata) bool {
	if hasLayoutTag(candidate.Tags, "blank-title") || hasLayoutTag(candidate.Tags, "content") {
		return true
	}
	for _, incompatible := range []string{"section-header", "closing", "two-column", "title-slide"} {
		if hasLayoutTag(candidate.Tags, incompatible) {
			return false
		}
	}
	// Unclassified explicit layouts remain backward compatible. Their actual
	// geometry is still clamped by resolveGridGeometry.
	return true
}

// HasPatternContent reports whether a slide carries pattern, compose, or
// shape_grid content that expands into a full-area shape grid. These three
// envelopes are mutually exclusive (XOR-enforced in convertSinglePresentationSlide).
func HasPatternContent(slide deckinput.SlideInput) bool {
	return slide.Pattern != nil || slide.Compose != nil || slide.ShapeGrid != nil
}

// synthesizeContentSlots derives a slot map from the distinct content-bearing
// placeholder IDs referenced by a slide's content array. Title, subtitle, and
// section-number placeholders are excluded because they are chrome, not content
// columns. Slot numbers are assigned 1..N in order of first appearance so that
// downstream position-sensitive checks (narrow-diagram penalty, per-slot height
// guards) map slots to content placeholders left-to-right.
func synthesizeContentSlots(content []deckinput.ContentInput) map[int]*types.SlotContent {
	slots := make(map[int]*types.SlotContent)
	order := make(map[string]int) // normalized placeholder ID -> slot number
	next := 1

	for _, item := range content {
		id := item.PlaceholderID
		if id == "" {
			continue
		}
		if IsTitlePlaceholderID(id) || IsLikelySubtitle(id) || placeholderrole.IsSectionNumberAlias(id) {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(id))
		if _, seen := order[key]; seen {
			continue
		}
		slotNum := next
		next++
		order[key] = slotNum

		sc := &types.SlotContent{SlotNumber: slotNum}
		sc.Type = slotContentTypes[item.Type]
		// Attach the diagram spec so width-sensitive scoring (narrow-diagram
		// penalty) can evaluate this slot's placeholder.
		if sc.Type == types.SlotContentChart || sc.Type == types.SlotContentInfographic {
			sc.DiagramSpec = ContentDiagramSpec(item)
		}
		slots[slotNum] = sc
	}

	return slots
}

// AutoMapPlaceholders assigns placeholder IDs to content items that lack them,
// using the selected layout's placeholder metadata. It also resolves virtual
// slot markers ("slot1", "slot2", ...) to actual content placeholder IDs.
func AutoMapPlaceholders(items []deckinput.ContentInput, selectedLayout types.LayoutMetadata) []deckinput.ContentInput {
	result := make([]deckinput.ContentInput, len(items))
	copy(result, items)

	targets := newPlaceholderTargets(selectedLayout)

	titleAssigned := false
	for i := range result {
		// Resolve virtual placeholder IDs (slots and well-known names).
		if phID, ok := targets.textSlotMap[result[i].PlaceholderID]; ok && isTextContentType(result[i].Type) {
			result[i].PlaceholderID = phID
			continue
		}
		if phID, ok := targets.slotMap[result[i].PlaceholderID]; ok {
			result[i].PlaceholderID = phID
			continue
		}
		if phID, ok := targets.virtualMap[result[i].PlaceholderID]; ok {
			if result[i].PlaceholderID == "title" {
				titleAssigned = true
			}
			result[i].PlaceholderID = phID
			continue
		}

		if result[i].PlaceholderID != "" {
			continue // Already has explicit placeholder
		}

		result[i].PlaceholderID = targets.defaultFor(result[i].Type, &titleAssigned)
	}

	return result
}

// placeholderTargets are the placeholders a layout offers to content items that
// name none, and the virtual names ("slotN", "title", "body_2", ...) that
// resolve to them.
type placeholderTargets struct {
	titlePH, bodyPH, subtitlePH, imagePH, chartPH, tablePH *types.PlaceholderInfo

	slotMap     map[string]string
	textSlotMap map[string]string
	virtualMap  map[string]string
}

// newPlaceholderTargets reads selectedLayout's placeholder metadata.
func newPlaceholderTargets(selectedLayout types.LayoutMetadata) placeholderTargets {
	// Build slot-to-placeholder mapping for "slot1", "slot2", etc.
	// This mirrors the logic in generator.BuildSlotContentItems.
	contentPlaceholders := generator.FilterContentPlaceholders(selectedLayout.Placeholders)
	slotMap := make(map[string]string, len(contentPlaceholders))
	for i, ph := range contentPlaceholders {
		slotMap[fmt.Sprintf("slot%d", i+1)] = placeholderIDStr(ph)
	}

	// The canonical body list ("body", "body_2", ... by position) is the one the
	// template normaliser names and examine_template reports. body_N and text
	// slots resolve against it so pic/chart/table placeholders with a lower idx
	// cannot shift the numbering onto themselves.
	canonicalBodies := canonicalBodyPlaceholders(selectedLayout)

	titlePH := findFirstPlaceholder(selectedLayout, types.PlaceholderTitle)
	bodyPH := findFirstPlaceholder(selectedLayout, types.PlaceholderBody)
	if bodyPH == nil {
		bodyPH = findFirstPlaceholder(selectedLayout, types.PlaceholderContent)
	}
	if len(canonicalBodies) > 0 {
		bodyPH = &canonicalBodies[0]
	}
	subtitlePH := findVirtualPlaceholder(selectedLayout, "subtitle", types.PlaceholderSubtitle)
	// A cover whose small line comes first (a small title slot above a large
	// subtitle slot) takes the deck title in the prominent placeholder
	// (go-slide-creator-71zol).
	if titlePH != nil && subtitlePH != nil && subtitlePH.FontSize > titlePH.FontSize && titlePH.FontSize > 0 {
		titlePH, subtitlePH = subtitlePH, titlePH
	}
	imagePH := findFirstPlaceholder(selectedLayout, types.PlaceholderImage)
	chartPH := findFirstPlaceholder(selectedLayout, types.PlaceholderChart)
	tablePH := findFirstPlaceholder(selectedLayout, types.PlaceholderTable)

	// Build a map of well-known virtual IDs to actual placeholder IDs.
	// JSON producers use "title", "subtitle", "body" as logical names,
	// but the actual OOXML placeholder types may differ (e.g., "ctrTitle", "subTitle").
	virtualMap := make(map[string]string)
	if titlePH != nil {
		virtualMap["title"] = placeholderIDStr(*titlePH)
	} else if bodyPH != nil {
		// Section divider layouts may lack a title placeholder entirely,
		// using only a body placeholder for the section title text.
		// Fall back to the body placeholder so "title" content items render.
		virtualMap["title"] = placeholderIDStr(*bodyPH)
	}
	if subtitlePH != nil {
		virtualMap["subtitle"] = placeholderIDStr(*subtitlePH)
	}
	if bodyPH != nil {
		virtualMap["body"] = placeholderIDStr(*bodyPH)
	}
	// Map "body_2", "body_3", etc. to the 2nd, 3rd, ... content placeholders.
	// This ensures two-column (and multi-column) layouts populated via "body"/"body_2"
	// target the correct physical placeholder instead of relying on semantic fallback
	// which sorts by area and may map both to the same shape.
	if len(canonicalBodies) > 0 {
		for i := 1; i < len(canonicalBodies); i++ {
			virtualMap[fmt.Sprintf("body_%d", i+1)] = placeholderIDStr(canonicalBodies[i])
		}
	} else {
		for i := 1; i < len(contentPlaceholders); i++ {
			key := fmt.Sprintf("body_%d", i+1) // body_2, body_3, ...
			virtualMap[key] = placeholderIDStr(contentPlaceholders[i])
		}
	}
	// On layouts that mix picture/chart/table and text slots, "slotN" on a text
	// item means the Nth body, not the Nth placeholder of any kind.
	textSlotMap := map[string]string{}
	if len(canonicalBodies) > 0 && len(canonicalBodies) != len(contentPlaceholders) {
		for i, ph := range canonicalBodies {
			textSlotMap[fmt.Sprintf("slot%d", i+1)] = placeholderIDStr(ph)
		}
	}

	// Template-metadata slot names (layout_hints.<layout>.slots) address a
	// placeholder by its OOXML idx; they never shadow the well-known names.
	if selectedLayout.Hint != nil {
		for name := range selectedLayout.Hint.Slots {
			if id, ok := selectedLayout.SlotPlaceholderID(name); ok {
				if _, taken := virtualMap[name]; !taken {
					virtualMap[name] = id
				}
			}
		}
	}

	return placeholderTargets{
		titlePH: titlePH, bodyPH: bodyPH, subtitlePH: subtitlePH,
		imagePH: imagePH, chartPH: chartPH, tablePH: tablePH,
		slotMap: slotMap, textSlotMap: textSlotMap, virtualMap: virtualMap,
	}
}

// defaultFor returns the placeholder ID an unplaced content item of
// contentType takes, or "" when the layout has none for it. The first text item
// takes the title, once (titleAssigned).
func (t *placeholderTargets) defaultFor(contentType string, titleAssigned *bool) string {
	switch contentType {
	case "text":
		if !*titleAssigned && t.titlePH != nil {
			*titleAssigned = true
			return placeholderIDStr(*t.titlePH)
		} else if t.bodyPH != nil {
			return placeholderIDStr(*t.bodyPH)
		} else if t.subtitlePH != nil {
			return placeholderIDStr(*t.subtitlePH)
		}
	case "table":
		if t.tablePH != nil {
			return placeholderIDStr(*t.tablePH)
		} else if t.bodyPH != nil {
			return placeholderIDStr(*t.bodyPH)
		}
	case "bullets", "body_and_bullets", "bullet_groups":
		if t.bodyPH != nil {
			return placeholderIDStr(*t.bodyPH)
		}
	case "chart", "diagram":
		if t.chartPH != nil {
			return placeholderIDStr(*t.chartPH)
		} else if t.bodyPH != nil {
			return placeholderIDStr(*t.bodyPH)
		}
	case "image":
		if t.imagePH != nil {
			return placeholderIDStr(*t.imagePH)
		}
	}
	return ""
}

// isTextContentType reports whether a content item carries text for a body slot.
func isTextContentType(t string) bool {
	switch t {
	case "text", "bullets", "body_and_bullets", "bullet_groups":
		return true
	}
	return false
}

// canonicalBodyPlaceholders returns the layout's text placeholders named by the
// template normaliser ("body", "body_2", ...), ordered by their number. It is
// empty for layouts whose placeholders are not normalised.
func canonicalBodyPlaceholders(layout types.LayoutMetadata) []types.PlaceholderInfo {
	var bodies []types.PlaceholderInfo
	for _, ph := range layout.Placeholders {
		if ph.Type != types.PlaceholderBody && ph.Type != types.PlaceholderContent {
			continue
		}
		if canonicalBodyNumber(ph.ID) > 0 {
			bodies = append(bodies, ph)
		}
	}
	slices.SortFunc(bodies, func(a, b types.PlaceholderInfo) int {
		return canonicalBodyNumber(a.ID) - canonicalBodyNumber(b.ID)
	})
	// A gap (body, body_3) means the names are not a normaliser list.
	for i, ph := range bodies {
		if canonicalBodyNumber(ph.ID) != i+1 {
			return nil
		}
	}
	return bodies
}

// canonicalBodyNumber returns 1 for "body", N for "body_N" and 0 otherwise.
func canonicalBodyNumber(id string) int {
	if id == "body" {
		return 1
	}
	if rest, ok := strings.CutPrefix(id, "body_"); ok {
		if n, err := strconv.Atoi(rest); err == nil && n >= 2 && strconv.Itoa(n) == rest {
			return n
		}
	}
	return 0
}

// InjectSectionNumber appends an auto-assigned section number to a
// section-divider slide's content. When the resolved layout exposes a
// decorative section_number placeholder, the number is routed there via the
// virtual ID "section_number" (resolved downstream by the generator's
// section-number alias chain). Otherwise it falls back to the body/tagline slot
// so templates without a dedicated number frame keep their prior behavior.
//
// It is a no-op when num is empty (non-section slide) or when the chosen target
// is already populated by user-supplied content.
func InjectSectionNumber(content []deckinput.ContentInput, layout *types.LayoutMetadata, num string) []deckinput.ContentInput {
	if num == "" {
		return content
	}
	target := "body"
	if layout != nil && LayoutHasSectionNumberPlaceholder(*layout) {
		target = "section_number"
	}
	if target == "section_number" && layout != nil && sectionNumberSharesTitleSlot(*layout) {
		// The only slot the number could take is the body that also carries
		// the divider's title (no title placeholder): address it as "body" so
		// the converter merges the two, instead of leaving a virtual ID the
		// layout cannot resolve (go-slide-creator-kg3mp).
		target = "body"
	}
	if layout != nil && !sectionNumberHasSlot(*layout, content) {
		// No spare slot for the number (no body, or the only body is already
		// the divider's title): skip it rather than drop it with CONTENT_DROPPED,
		// which refuses the whole deck (go-slide-creator-kg3mp).
		return content
	}
	if contentTargetsSectionSlot(content, target) {
		return content
	}
	if target == "body" && layout != nil && findFirstPlaceholder(*layout, types.PlaceholderSubtitle) == nil {
		// With no subtitle slot a subtitle already takes the body slot.
		for _, ci := range content {
			if ci.PlaceholderID == "subtitle" {
				return content
			}
		}
	}
	n := num
	return append(content, deckinput.ContentInput{
		PlaceholderID: target,
		Type:          "text",
		TextValue:     &n,
	})
}

// sectionNumberHasSlot reports whether a divider layout has a text slot for
// the section number. A layout with no title placeholder hands its body slot to
// the title; the number then shares that slot and the converter merges the two
// text items into one (template_2 style dividers).
func sectionNumberHasSlot(l types.LayoutMetadata, _ []deckinput.ContentInput) bool {
	for _, ph := range l.Placeholders {
		// A body strip the template classes as footer furniture (too short for a
		// line at the readable size) is no place for the number
		// (go-slide-creator-ti89n).
		if ph.Role == types.PlaceholderRoleFooter {
			continue
		}
		if (ph.Type == types.PlaceholderBody || ph.Type == types.PlaceholderContent || ph.Role == types.PlaceholderRoleSectionNumber) && !types.IsDisclosurePlaceholder(ph) {
			return true
		}
	}
	return false
}

// sectionNumberSharesTitleSlot reports a divider layout with no title
// placeholder and a single text body, which therefore takes both the title
// and the section number.
func sectionNumberSharesTitleSlot(l types.LayoutMetadata) bool {
	bodies := 0
	for _, ph := range l.Placeholders {
		switch {
		case types.IsDisclosurePlaceholder(ph):
		case ph.Type == types.PlaceholderTitle:
			return false
		case ph.Type == types.PlaceholderBody || ph.Type == types.PlaceholderContent:
			bodies++
		}
	}
	return bodies == 1
}

// IsSectionNumberContentTarget distinguishes the decorative number from a
// section title that happens to have the same text (e.g. a title of "01").
// Auto-mapping may replace the virtual section_number ID with a physical
// placeholder ID, so the layout's canonical role is the final authority.
func IsSectionNumberContentTarget(id string, layout *types.LayoutMetadata) bool {
	if placeholderrole.IsSectionNumberAlias(id) {
		return true
	}
	lower := strings.ToLower(id)
	if strings.Contains(lower, "section") && strings.Contains(lower, "number") {
		return true
	}
	if layout == nil {
		return id == "body" // fallback when no metadata is available
	}
	for _, ph := range layout.Placeholders {
		if ph.ID == id && ph.Role == types.PlaceholderRoleSectionNumber {
			return true
		}
	}
	return id == "body" && !LayoutHasSectionNumberPlaceholder(*layout)
}

// LayoutHasSectionNumberPlaceholder reports whether a layout exposes a
// decorative section_number placeholder. It trusts the canonical Role
// classification first, then falls back to alias IDs (section_number, section_no,
// large_number) and the conventional "Section Number" name.
func LayoutHasSectionNumberPlaceholder(layout types.LayoutMetadata) bool {
	for _, ph := range layout.Placeholders {
		if ph.Role == types.PlaceholderRoleSectionNumber {
			return true
		}
		if placeholderrole.IsSectionNumberAlias(ph.ID) {
			return true
		}
		lid := strings.ToLower(ph.ID)
		if strings.Contains(lid, "section") && strings.Contains(lid, "number") {
			return true
		}
	}
	return false
}

// contentTargetsSectionSlot reports whether the content already populates the
// chosen section-number target, so the auto-injection can be skipped. For the
// "section_number" target it matches any section-number alias or "Section
// Number" name; for the "body" fallback it matches an exact "body" ID, mirroring
// the original guard.
func contentTargetsSectionSlot(content []deckinput.ContentInput, target string) bool {
	for _, ci := range content {
		if target == "section_number" {
			if placeholderrole.IsSectionNumberAlias(ci.PlaceholderID) {
				return true
			}
			lid := strings.ToLower(ci.PlaceholderID)
			if strings.Contains(lid, "section") && strings.Contains(lid, "number") {
				return true
			}
		} else if ci.PlaceholderID == target {
			return true
		}
	}
	return false
}

// HasVirtualPlaceholders returns true if any content item uses a virtual
// placeholder ID that needs resolution (e.g., "slot1", "title", "subtitle", "body").
func HasVirtualPlaceholders(items []deckinput.ContentInput) bool {
	for _, item := range items {
		switch item.PlaceholderID {
		case "title", "subtitle", "body":
			return true
		}
		if IsSlotMarker(item.PlaceholderID) {
			return true
		}
		if IsBodyNMarker(item.PlaceholderID) {
			return true
		}
	}
	return false
}

// UsesLayoutSlotNames reports whether any item addresses the layout by a
// metadata slot name.
func UsesLayoutSlotNames(items []deckinput.ContentInput, layout *types.LayoutMetadata) bool {
	for _, item := range items {
		if _, ok := layout.SlotPlaceholderID(item.PlaceholderID); ok {
			return true
		}
	}
	return false
}

// IsBodyNMarker returns true if the placeholder ID is a virtual body_N marker (e.g., "body_2", "body_3").
func IsBodyNMarker(id string) bool {
	if !strings.HasPrefix(id, "body_") {
		return false
	}
	_, err := strconv.Atoi(id[5:])
	return err == nil
}

// IsSlotMarker returns true if the placeholder ID is a virtual slot marker (e.g., "slot1", "slot2").
func IsSlotMarker(id string) bool {
	if !strings.HasPrefix(id, "slot") {
		return false
	}
	_, err := strconv.Atoi(id[4:])
	return err == nil
}

// findFirstPlaceholder returns the first placeholder of a given type in a layout.
func findFirstPlaceholder(layout types.LayoutMetadata, phType types.PlaceholderType) *types.PlaceholderInfo {
	for i := range layout.Placeholders {
		// A legal-disclosure slot shares the subTitle type on some templates
		// (p-style Closing) but must never receive ordinary subtitle copy.
		if layout.Placeholders[i].Type == phType && !types.IsDisclosurePlaceholder(layout.Placeholders[i]) {
			return &layout.Placeholders[i]
		}
	}
	return nil
}

// findVirtualPlaceholder prefers a placeholder whose canonical ID equals the
// virtual name ("subtitle"), then the first non-disclosure one of the type.
func findVirtualPlaceholder(layout types.LayoutMetadata, id string, phType types.PlaceholderType) *types.PlaceholderInfo {
	for i := range layout.Placeholders {
		if layout.Placeholders[i].ID == id && layout.Placeholders[i].Type == phType {
			return &layout.Placeholders[i]
		}
	}
	return findFirstPlaceholder(layout, phType)
}

// placeholderIDStr returns the placeholder's canonical ID.
// After normalization, placeholder IDs are unique within a layout
// (e.g., "title", "body", "body_2", "image").
func placeholderIDStr(ph types.PlaceholderInfo) string {
	return ph.ID
}

// CompositionFallbackLayoutID returns the layout a pattern / shape_grid /
// compose slide can always be placed on: the title canvas when the template has
// one (so the slide keeps its heading), else the bare Blank layout.
func CompositionFallbackLayoutID(layouts []types.LayoutMetadata) (string, bool) {
	canvases := []string{"blank-title", "blank-canvas", "blank"}
	// A layout the template tags as a canvas comes before the nearest usable
	// stand-in for blank-title, which may be the cover.
	for _, canonical := range canvases {
		if id, ok := layout.ResolveCanonicalLayoutIDStrict(canonical, layouts); ok && id != canonical {
			return id, true
		}
	}
	for _, canonical := range canvases {
		if id, ok := layout.ResolveCanonicalLayoutID(canonical, layouts); ok && id != canonical {
			return id, true
		}
	}
	return "", false
}

// AuthoredSlideType returns the slide_type the AUTHOR wrote, so an error names
// their input rather than the type the engine coerced it to internally (a
// pattern slide authored as "content" was reported as "diagram").
func AuthoredSlideType(slide deckinput.SlideInput) string {
	if slide.SlideType != "" {
		return slide.SlideType
	}
	return "(unset)"
}

// CompositionKind names which composition surface a slide carries, for warning
// messages.
func CompositionKind(slide deckinput.SlideInput) string {
	switch {
	case slide.Pattern != nil:
		return "pattern \"" + slide.Pattern.Name + "\""
	case slide.Compose != nil:
		return "compose"
	case slide.ShapeGrid != nil:
		return "shape_grid"
	default:
		return "composition"
	}
}

func ImageHasText(content []deckinput.ContentInput) bool {
	image, text := false, false
	for _, item := range content {
		if item.Type == "image" {
			image = true
		}
		if item.Type != "image" && item.PlaceholderID != "title" && item.PlaceholderID != "subtitle" {
			text = true
		}
	}
	return image && text
}

func PortableImageContent(content []deckinput.ContentInput, side string) []deckinput.ContentInput {
	result := append([]deckinput.ContentInput(nil), content...)
	imageID, textID := "body", "body_2"
	if side == "right" {
		imageID, textID = textID, imageID
	}
	for i := range result {
		item := &result[i]
		if item.PlaceholderID == "title" || item.PlaceholderID == "subtitle" {
			continue
		}
		if item.Type == "image" {
			item.PlaceholderID = imageID
		} else {
			item.PlaceholderID = textID
		}
	}
	return result
}

// IsLikelySubtitle returns true if a placeholder ID looks like a subtitle placeholder.
func IsLikelySubtitle(placeholderID string) bool {
	lower := strings.ToLower(placeholderID)
	return strings.Contains(lower, "subtitle") || strings.Contains(lower, "subheading")
}

// ContentDiagramSpec returns the diagram spec a chart or diagram content item
// draws, from the typed field or the legacy value, or nil.
func ContentDiagramSpec(item deckinput.ContentInput) *types.DiagramSpec {
	if item.Type != "diagram" && item.Type != "chart" {
		return nil
	}
	resolved, err := item.ResolveValue()
	if err != nil {
		return nil // parse errors are reported elsewhere
	}
	switch v := resolved.(type) {
	case *types.DiagramSpec:
		return v
	case *types.ChartSpec: //nolint:staticcheck // backward compat
		if v != nil {
			return v.ToDiagramSpec()
		}
		return nil
	}
	if len(item.Value) == 0 {
		return nil
	}
	if item.Type == "chart" {
		var chart types.ChartSpec //nolint:staticcheck // backward compat
		if json.Unmarshal(item.Value, &chart) != nil || chart.Type == "" {
			return nil
		}
		return chart.ToDiagramSpec()
	}
	var diagram types.DiagramSpec
	if json.Unmarshal(item.Value, &diagram) != nil || diagram.Type == "" {
		return nil
	}
	return &diagram
}

// FindLayoutByID returns a pointer to the layout with the given ID, or nil if
// no layout matches (or id is empty).
func FindLayoutByID(layouts []types.LayoutMetadata, id string) *types.LayoutMetadata {
	if id == "" {
		return nil
	}
	for i := range layouts {
		if layouts[i].ID == id {
			return &layouts[i]
		}
	}
	return nil
}

// CanonicalGridLayoutID resolves a canonical layout alias ("blank-title") to the template's layout ID, or returns id unchanged.
func CanonicalGridLayoutID(id string, layouts []types.LayoutMetadata) string {
	if id != "" {
		if resolved, ok := layout.ResolveCanonicalLayoutID(id, layouts); ok {
			return resolved
		}
	}
	return id
}

// IsBlankCanvasLayout reports whether layoutID names a true blank canvas.
func IsBlankCanvasLayout(layoutID string, layouts []types.LayoutMetadata) bool {
	if strings.EqualFold(strings.TrimSpace(layoutID), "blank-canvas") {
		return true
	}
	resolved := CanonicalGridLayoutID(layoutID, layouts)
	if l := FindLayoutByID(layouts, resolved); l != nil {
		return template.IsTrueBlankLayout(l)
	}
	return false
}

// HeadlineLayout reports whether a slide on layoutID draws its title as a
// headline text box: a true blank canvas, or a layout that has body
// placeholders but no title placeholder of its own (go-slide-creator-i2z5m).
func HeadlineLayout(layoutID string, layouts []types.LayoutMetadata) bool {
	if IsBlankCanvasLayout(layoutID, layouts) {
		return true
	}
	l := FindLayoutByID(layouts, CanonicalGridLayoutID(layoutID, layouts))
	if l == nil {
		return false
	}
	body := false
	for _, ph := range l.Placeholders {
		if ph.Type == types.PlaceholderTitle || ph.Role == types.PlaceholderRoleTitle {
			return false
		}
		if ph.Type == types.PlaceholderBody || ph.Type == types.PlaceholderContent {
			body = true
		}
	}
	return body
}

// IsHeadlinePlaceholderID reports whether the placeholder ID names a
// title-class slot for the headline word-count budget. Subtitles are
// excluded — taglines have different length expectations.
func IsHeadlinePlaceholderID(id string) bool {
	if IsTitlePlaceholderID(id) {
		return true
	}
	switch id {
	case "headline", "ctrTitle":
		return true
	}
	return false
}

// ExtractTitleText returns the first non-empty title-placeholder text on the
// slide, along with the placeholder ID that carried it. Returns empty strings
// when no title text is present.
func ExtractTitleText(slide deckinput.SlideInput) (string, string) {
	id, text, _ := ExtractTitleTextAt(slide)
	// The title as plain words: an accent phrase's markers are not text
	// (go-slide-creator-f2bzu).
	return id, pptx.StripAccentMarkup(text)
}

// ExtractTitleTextAt also returns the exact authored content index. This
// matters when a slide has multiple title-like placeholders or an empty title
// preceding the populated one.
func ExtractTitleTextAt(slide deckinput.SlideInput) (string, string, int) {
	for i := range slide.Content {
		item := &slide.Content[i]
		if item.Type != "text" {
			continue
		}
		if !IsHeadlinePlaceholderID(item.PlaceholderID) {
			continue
		}
		if item.TextValue != nil {
			if trimmed := strings.TrimSpace(*item.TextValue); trimmed != "" {
				return item.PlaceholderID, trimmed, i
			}
			continue
		}
		if resolved, err := item.ResolveValue(); err == nil {
			if s, ok := resolved.(string); ok {
				if trimmed := strings.TrimSpace(s); trimmed != "" {
					return item.PlaceholderID, trimmed, i
				}
			}
		}
	}
	return "", "", -1
}

// NormalizeTitleText lower-cases the input, collapses runs of whitespace to a
// single space, and trims leading/trailing whitespace so that "  Next   Steps"
// compares equal to "next steps".
func NormalizeTitleText(s string) string {
	return strings.ToLower(strings.Join(strings.Fields(s), " "))
}

// FindPlaceholderByID finds a placeholder by its ID within a layout.
func FindPlaceholderByID(id string, phs []types.PlaceholderInfo) *types.PlaceholderInfo {
	for i := range phs {
		if _, ok := PlaceholderByID(phs[i:i+1], id); ok {
			return &phs[i]
		}
	}
	return nil
}

// PlaceholderByID resolves a placeholder_id against a layout: an exact ID, or
// "idx:N" for the placeholder whose OOXML index is N (the form the generator's
// resolver accepts and its ambiguity warning recommends).
func PlaceholderByID(placeholders []types.PlaceholderInfo, id string) (types.PlaceholderInfo, bool) {
	if rest, ok := strings.CutPrefix(id, "idx:"); ok {
		if n, err := strconv.Atoi(rest); err == nil {
			for _, ph := range placeholders {
				if ph.Index == n {
					return ph, true
				}
			}
		}
		return types.PlaceholderInfo{}, false
	}
	for _, ph := range placeholders {
		if ph.ID == id {
			return ph, true
		}
	}
	return types.PlaceholderInfo{}, false
}
