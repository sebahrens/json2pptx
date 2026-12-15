package semantic

import (
	"fmt"
	"strings"

	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/diagnostics"
	"github.com/sebahrens/json2pptx/internal/layoutvocab"
	"github.com/sebahrens/json2pptx/internal/types"
)

// Cover and closing pictures (go-slide-creator-miywk).
//
// A title or closing slide that carries an `image` needs a layout with a
// picture placeholder, or the photo is dropped. When the author names no
// layout and the one the slide sits on has no picture slot, the slide moves
// to the template's own cover (closing) layout that has one: a title, at most
// one line of text and a picture, on the same master and in the same tone as
// the layout it leaves. A layout the author named is kept (the author wins);
// with no such layout the render says, in a warning, that the picture is not
// shown and which kinds can carry it.

// BindCoverPictures moves title and closing slides with a picture onto the
// template's cover layout that holds one. It returns the number moved.
func BindCoverPictures(result *CompileResult, input *deckinput.PresentationInput, analysis *types.TemplateAnalysis) int {
	if result == nil || result.IR == nil || input == nil || analysis == nil || len(input.Slides) != len(result.IR.Slides) {
		return 0
	}
	moved := 0
	for i := range result.IR.Slides {
		si, sl := &result.IR.Slides[i], &input.Slides[i]
		if (si.Kind != KindTitle && si.Kind != KindClosing) || !hasImageContent(sl) {
			continue
		}
		if name, _ := si.Body["layout"].(string); strings.TrimSpace(name) != "" {
			continue // the author's own layout wins
		}
		cur := currentSlideLayout(sl.LayoutID, analysis)
		if cur != nil && shapeOf(cur).image > 0 {
			continue
		}
		dark := false
		if v, _ := si.Body["variant"].(string); strings.EqualFold(strings.TrimSpace(v), "dark") {
			dark = true
		}
		pick := coverPictureLayout(analysis, cur, si.Kind, sl, dark)
		if pick == nil {
			continue
		}
		path := si.SourcePath
		if path == "" {
			path = fmt.Sprintf("slides[%d]", si.SourceIndex)
		}
		sl.LayoutID = pick.ID
		sl.OptionalPictureSlots = true
		moved++
		result.Diagnostics = append(result.Diagnostics, diagnostics.Diagnostic{
			Code: string(diagnostics.CodeSemanticLayoutRoute), Path: path + ".image", Severity: diagnostics.SeverityInfo,
			Message: fmt.Sprintf("%s slide with a picture drawn on template layout %q, which holds a picture", si.Kind, layoutRef(pick)),
			Details: map[string]any{"route": "cover_picture", "layout_id": pick.ID},
		})
	}
	return moved
}

func hasImageContent(sl *deckinput.SlideInput) bool {
	for _, c := range sl.Content {
		if c.Type == "image" && c.ImageValue != nil {
			return true
		}
	}
	return false
}

// coverPictureLayout is the best layout of the kind's cover role that holds one
// picture, nil when the template has none: the closing role for a closing
// slide (then the cover role), the cover role for a title slide, each on the
// master and in the tone of the layout the slide leaves.
func coverPictureLayout(analysis *types.TemplateAnalysis, cur *types.LayoutMetadata, kind SlideKind, sl *deckinput.SlideInput, dark bool) *types.LayoutMetadata {
	var best *types.LayoutMetadata
	bestRank := -1
	for i := range analysis.Layouts {
		c := &analysis.Layouts[i]
		if c.Synthesized || layoutNeverChosen(c) || c.IsVerticalText() {
			continue
		}
		s := shapeOf(c)
		if s.image != 1 || s.title != 1 || len(s.bodies)+subtitleSlots(c) > 1 || s.other > subtitleSlots(c) || s.chart+s.table+s.badges > 0 || titlePlaceholder(c) == nil {
			continue
		}
		if ok, _ := coverHostable(c, sl); !ok {
			continue
		}
		rank := coverPictureRank(c, kind)
		if rank < 0 || dark && !groundIsPlainDark(c) {
			continue
		}
		if cur != nil {
			if c.MasterPath == cur.MasterPath {
				rank += 4
			}
			if groundIsPlainDark(c) == groundIsPlainDark(cur) {
				rank += 2
			}
		}
		if variantName(c) {
			rank--
		}
		if rank > bestRank {
			best, bestRank = c, rank
		}
	}
	return best
}

// subtitleSlots counts a layout's subtitle placeholders (shapeOf files them
// under other).
func subtitleSlots(lm *types.LayoutMetadata) int {
	n := 0
	for _, ph := range lm.Placeholders {
		if ph.Type == types.PlaceholderSubtitle {
			n++
		}
	}
	return n
}

// coverPictureRank rates a picture layout as the kind's cover: 3 for the
// kind's own role, 1 for the other cover role, -1 for a layout that is no cover.
func coverPictureRank(lm *types.LayoutMetadata, kind SlideKind) int {
	vocab := layoutvocab.For(lm.TemplatePath)
	closing := lm.CanonicalType == types.CanonicalLayoutClosing || hasTag(lm, "closing") || hasTag(lm, "thank-you") ||
		vocab.Match(layoutvocab.RoleEnding, lm.Name)
	opening := lm.CanonicalType == types.CanonicalLayoutTitleSlide || hasTag(lm, "title-slide") ||
		vocab.Match(layoutvocab.RoleCover, lm.Name)
	switch {
	case kind == KindClosing && closing, kind == KindTitle && opening && !closing:
		return 3
	case closing || opening:
		return 1
	}
	return -1
}
