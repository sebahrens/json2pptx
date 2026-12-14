package generator

import (
	"encoding/xml"
	"fmt"
	"strings"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/slidepath"
)

// Static layout text (go-slide-creator-pew5q). A designer layout often prints
// a literal in a non-placeholder text shape: a closing page's "corp.com", a
// brand mark beside the footer. A slide that authors the same words, in the
// footer line or in a placeholder, shows them twice. The check reads the
// layout (and the master it shows) once, not the slide, because a slide keeps
// only the layout's placeholder shapes: the static text never reaches it.

// normalizeStaticText folds case and whitespace so "Corp.com " and "corp.com"
// compare equal.
func normalizeStaticText(s string) string {
	return strings.ToLower(strings.Join(strings.Fields(s), " "))
}

// staticTextPart is the shape tree of a layout or master, whichever the root.
type staticTextPart struct {
	CommonSlideData commonSlideDataXML `xml:"cSld"`
}

// staticTextsOf returns the normalised text of every non-placeholder text
// shape of a layout or master part.
func staticTextsOf(partXML []byte) map[string]bool {
	var part staticTextPart
	if err := xml.Unmarshal(partXML, &part); err != nil {
		return nil
	}
	var out map[string]bool
	for i := range part.CommonSlideData.ShapeTree.Shapes {
		shape := &part.CommonSlideData.ShapeTree.Shapes[i]
		if shape.NonVisualProperties.NvPr.Placeholder != nil {
			continue
		}
		if text := normalizeStaticText(getShapeText(shape)); text != "" {
			if out == nil {
				out = map[string]bool{}
			}
			out[text] = true
		}
	}
	return out
}

// layoutStaticTexts returns the static texts a slide on this layout shows: the
// layout's own and, unless the layout hides the master's artwork, the
// master's.
func (ctx *singlePassContext) layoutStaticTexts(layoutID string) map[string]bool {
	if texts, ok := ctx.layoutStaticTextCache[layoutID]; ok {
		return texts
	}
	var texts map[string]bool
	if layoutData, err := ctx.readLayoutFile(layoutID); err == nil {
		texts = staticTextsOf(layoutData)
		if !regexShowMasterSpOff.Match(layoutData) {
			for text := range staticTextsOf(ctx.masterXMLForLayout(layoutID)) {
				if texts == nil {
					texts = map[string]bool{}
				}
				texts[text] = true
			}
		}
	}
	if ctx.layoutStaticTextCache == nil {
		ctx.layoutStaticTextCache = map[string]map[string]bool{}
	}
	ctx.layoutStaticTextCache[layoutID] = texts
	return texts
}

// layoutPrintsText reports whether a slide on layoutID already shows text.
func (ctx *singlePassContext) layoutPrintsText(layoutID, text string) bool {
	norm := normalizeStaticText(text)
	return norm != "" && ctx.layoutStaticTexts(layoutID)[norm]
}

// footerWithoutLayoutDuplicate returns the footer config a slide is drawn
// with: the deck's, except that a left footer line the layout already prints
// as static text is not drawn a second time.
func (ctx *singlePassContext) footerWithoutLayoutDuplicate(layoutID string, slideIndex int) *FooterConfig {
	cfg := ctx.footerConfig
	if cfg == nil || !ctx.layoutPrintsText(layoutID, cfg.LeftTextFor(slideIndex)) {
		return cfg
	}
	ctx.warnings = append(ctx.warnings, fmt.Sprintf(
		"slide %d: layout %s already prints %q: the footer text is not drawn a second time",
		slideIndex+1, layoutID, cfg.LeftTextFor(slideIndex)))
	out := *cfg
	out.LeftText = ""
	out.LeftTextBySlide = nil
	return &out
}

// reportLayoutTextDuplicate emits LAYOUT_TEXT_DUPLICATED for an authored text
// block that repeats a static text of the slide's layout.
func (ctx *singlePassContext) reportLayoutTextDuplicate(item ContentItem, layoutID string, slideIndex, j int) {
	text, ok := item.Value.(string)
	if !ok || item.Type != ContentText || !ctx.layoutPrintsText(layoutID, text) {
		return
	}
	ctx.emitFitFinding(patterns.LayoutTextDuplicated(slidepath.ContentIndex(slideIndex, j), slideIndex+1, item.PlaceholderID, layoutID, strings.TrimSpace(text)))
}

// dropTextForChromePlaceholder reports whether an authored text block targets
// a footer, slide-number or date placeholder that the deck footer is about to
// replace, and says so: those slots are chrome, not content, and the deck
// footer removes them whatever they hold (go-slide-creator-seerq). With the
// footer off the placeholder stays a normal text slot.
func (ctx *singlePassContext) dropTextForChromePlaceholder(shape *shapeXML, item ContentItem, layoutID string, slideIndex, j int) bool {
	ph := shape.NonVisualProperties.NvPr.Placeholder
	if ph == nil || !footerPlaceholderTypes[ph.Type] || ctx.footerConfig == nil || !ctx.footerConfig.Enabled || !contentItemHasText(item) {
		return false
	}
	locator := fmt.Sprintf("content block %d (%s)", j+1, item.Type)
	ctx.emitFitFinding(patterns.ContentDroppedChrome(slidepath.ContentIndex(slideIndex, j), locator, item.PlaceholderID, layoutID))
	ctx.warnings = append(ctx.warnings, fmt.Sprintf("slide %d: %s dropped: %q is footer chrome the deck footer replaces; use footer.left_text / footer.page_number_format", slideIndex+1, locator, item.PlaceholderID))
	return true
}
