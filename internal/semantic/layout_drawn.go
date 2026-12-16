package semantic

import (
	"fmt"
	"strings"

	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/diagnostics"
	"github.com/sebahrens/json2pptx/internal/gridgeom"
	"github.com/sebahrens/json2pptx/internal/layout"
	"github.com/sebahrens/json2pptx/internal/types"
)

// Drawn kinds on a requested layout (go-slide-creator-jrfnd). A slide drawn by a
// pattern, shape grid or composition can sit on any template layout that has a
// title and a content zone big enough for the exhibit: the pattern is drawn in
// that zone and the body or content placeholders the slide does not fill are
// not emitted, so no empty prompt shows. A layout holding a picture, chart,
// table or other placeholder is refused (the exhibit would cover it), and so is
// one whose zone is too small.
const (
	// drawnZoneMinWidthPct and drawnZoneMinHeightPct are the least share of the
	// slide a layout's content zone must span to hold a drawn exhibit: a half
	// column of a two-content layout is under the first, a one-line sub-header
	// under the second.
	drawnZoneMinWidthPct  = 55
	drawnZoneMinHeightPct = 30
	// drawnFitNamed is how many fitting layouts a refusal names.
	drawnFitNamed = 4
)

// drawableLayout reports whether a pattern-drawn slide can sit on the layout:
// one title, no picture, chart, table or other placeholder, and (when it has
// body placeholders) a content zone of the size drawnZoneFits asks for. The
// string is why not, "" when it can.
func drawableLayout(lm *types.LayoutMetadata, analysis *types.TemplateAnalysis) (bool, string) {
	return drawableShape(lm, analysis, shapeOf(lm))
}

// drawableShape is drawableLayout for the placeholder shape s the caller has
// read from lm (and may have adjusted to what the slide needs).
func drawableShape(lm *types.LayoutMetadata, analysis *types.TemplateAnalysis, s implicitShape) (bool, string) {
	if why := coverageReason(s); why != "" {
		return false, why
	}
	if len(s.bodies)+s.badges == 0 {
		return true, ""
	}
	if !drawnZoneFits(lm, analysis.SlideWidth, analysis.SlideHeight) {
		return false, zoneTooSmallReason(lm, analysis)
	}
	return true, ""
}

// zoneTooSmallReason is the refusal of a layout whose content zone spans less
// than a drawn exhibit is designed for, with the zone it measured against the
// least it asks (go-slide-creator-i2z5m).
func zoneTooSmallReason(lm *types.LayoutMetadata, analysis *types.TemplateAnalysis) string {
	z := gridgeom.ContentZoneFromLayout(lm, analysis.SlideWidth, analysis.SlideHeight)
	if z == nil || z.SlideWidth <= 0 || z.SlideHeight <= 0 {
		return zoneTooSmallPrefix + " (it has none)"
	}
	w, h := z.RightEdge-z.LeftMargin, z.FooterTop-z.TitleBottom
	return fmt.Sprintf("%s: %.1fin x %.1fin, %d%% x %d%% of the slide, where %d%% x %d%% is the least a drawn slide asks",
		zoneTooSmallPrefix, float64(w)/types.EMUPerInch, float64(h)/types.EMUPerInch,
		w*100/z.SlideWidth, h*100/z.SlideHeight, drawnZoneMinWidthPct, drawnZoneMinHeightPct)
}

// zoneTooSmallPrefix starts every zone-size reason; an author-named layout
// whose only fault is this one is used anyway, because the fitters measure the
// slide into the zone it has and only text below the readable floor refuses.
const zoneTooSmallPrefix = "the layout's content zone is too small for the drawn slide"

// coverageReason says, truthfully, why a layout cannot take a slide drawn over
// its content zone: what it holds (or lacks) that the drawn slide would cover
// or could not title. "" when nothing of the kind is in the way. The old single
// message blamed a picture, chart or table on layouts that hold none: a
// layout with no placeholders at all, or no title, was refused for a "picture
// placeholder" it did not have.
func coverageReason(s implicitShape) string {
	switch {
	case s.title == 0 && s.image+s.chart+s.table+s.other+len(s.bodies)+s.badges == 0:
		return "the layout has no placeholders: its text and artwork are fixed on the layout, so the slide's words have nowhere to go (layout_page takes it as it is)"
	case s.title == 0:
		return "the layout has no title placeholder, and the slide needs one"
	case s.title > 1:
		return fmt.Sprintf("the layout has %d title placeholders, and the slide has one title", s.title)
	}
	var held []string
	for _, h := range []struct {
		n    int
		what string
	}{{s.image, "picture"}, {s.chart, "chart"}, {s.table, "table"}, {s.other, "other"}} {
		if h.n > 0 {
			held = append(held, h.what)
		}
	}
	if len(held) == 0 {
		return ""
	}
	return "the layout holds a " + strings.Join(held, ", ") + " placeholder" + coverWouldCover
}

// coverWouldCover ends the reason of a layout whose picture, chart, table or
// other placeholder a drawn slide would cover.
const coverWouldCover = " the drawn slide would cover"

// drawnZoneFits reports whether the zone the pattern is drawn in on lm (the one
// the generator resolves) spans enough of the slide.
func drawnZoneFits(lm *types.LayoutMetadata, slideW, slideH int64) bool {
	z := gridgeom.ContentZoneFromLayout(lm, slideW, slideH)
	if z == nil || z.SlideWidth <= 0 || z.SlideHeight <= 0 {
		return false
	}
	return (z.RightEdge-z.LeftMargin)*100 >= z.SlideWidth*drawnZoneMinWidthPct &&
		(z.FooterTop-z.TitleBottom)*100 >= z.SlideHeight*drawnZoneMinHeightPct
}

// fittingDrawnLayouts is up to drawnFitNamed of drawnLayoutNames, quoted.
func fittingDrawnLayouts(analysis *types.TemplateAnalysis, skipID string) []string {
	names := drawnLayoutNames(analysis, skipID)
	if len(names) > drawnFitNamed {
		names = names[:drawnFitNamed]
	}
	for i, n := range names {
		names[i] = fmt.Sprintf("%q", n)
	}
	return names
}

// drawnLayoutNames lists the display names of the template's own layouts a
// drawn slide can sit on, content layouts first, never the one asked for.
func drawnLayoutNames(analysis *types.TemplateAnalysis, skipID string) []string {
	onPrimary := layout.PrimaryMasterTest(analysis.Layouts)
	var content, titleOnly []string
	for i := range analysis.Layouts {
		lm := &analysis.Layouts[i]
		if lm.ID == skipID || lm.Name == "" || !onPrimary(*lm) || lm.Synthesized || layoutNeverChosen(lm) || framingLayout(lm) {
			continue
		}
		if ok, _ := drawableLayout(lm, analysis); !ok || namedLayoutPreferPrimary(analysis, layoutRef(lm)) != lm {
			continue
		}
		if s := shapeOf(lm); len(s.bodies)+s.badges > 0 {
			content = append(content, layoutRef(lm))
		} else {
			titleOnly = append(titleOnly, layoutRef(lm))
		}
	}
	return append(content, titleOnly...)
}

// refusedDrawnLayout is the warning for a named layout a drawn slide cannot sit
// on: why, and the template layouts it could.
func refusedDrawnLayout(d diagnostics.Diagnostic, kind string, lm *types.LayoutMetadata, why string, analysis *types.TemplateAnalysis) diagnostics.Diagnostic {
	d.Severity = diagnostics.SeverityWarning
	d.Message = fmt.Sprintf("template layout %q is not used for the drawn %s slide, which keeps its own layout: %s", layoutRef(lm), kind, why)
	d.Details = map[string]any{"route": "pattern", "layout_id": lm.ID}
	if fit := fittingDrawnLayouts(analysis, lm.ID); len(fit) > 0 {
		d.Message += "; layouts it fits: " + strings.Join(fit, ", ")
		d.Details["fits"] = fit
	}
	d.Message += "; meta.layout_map binds a kind to a layout deck-wide"
	return d
}

// namedLayoutPreferPrimary is templateLayoutNamed for a template whose layouts
// repeat a name across masters: of several layouts with the name, the one with
// a solid background (the page a name like "(White)" promises) before one on a
// picture, then the primary master's, then the first in file order.
func namedLayoutPreferPrimary(analysis *types.TemplateAnalysis, name string) *types.LayoutMetadata {
	if lm := templateLayoutNamed(analysis, name); lm != nil {
		return lm
	}
	want := strings.ToLower(strings.Join(strings.Fields(name), " "))
	onPrimary := layout.PrimaryMasterTest(analysis.Layouts)
	rank := func(lm *types.LayoutMetadata) int {
		r := 0
		if lm.BackgroundHex != "" && !lm.BackgroundUnknown {
			r += 2
		}
		if onPrimary(*lm) {
			r++
		}
		return r
	}
	var best *types.LayoutMetadata
	for i := range analysis.Layouts {
		lm := &analysis.Layouts[i]
		if strings.ToLower(strings.Join(strings.Fields(lm.Name), " ")) != want {
			continue
		}
		if best == nil || rank(lm) > rank(best) {
			best = lm
		}
	}
	return best
}

// sameNamedLayout reports that the layout with id carries the display name of
// lm: a slide a binder put on another copy of a name a template repeats across
// masters sits where the author asked.
func sameNamedLayout(analysis *types.TemplateAnalysis, lm *types.LayoutMetadata, id string) bool {
	other := templateLayoutByID(analysis, id)
	return other != nil && lm.Name != "" && strings.EqualFold(strings.Join(strings.Fields(other.Name), " "), strings.Join(strings.Fields(lm.Name), " "))
}

// dropDeclinedLayoutRoutes removes the "rendered with its pattern" findings of
// a slide the named-layout binder then took: the layout binder declined the
// layout for the kind's own slots, and the drawn route accepted it, so the
// warning would say the opposite of what happened.
func dropDeclinedLayoutRoutes(result *CompileResult, path string) {
	kept := result.Diagnostics[:0]
	for _, d := range result.Diagnostics {
		if d.Code == string(diagnostics.CodeSemanticLayoutRoute) && d.Path == path && d.Severity == diagnostics.SeverityWarning && d.Details["route"] == "pattern" {
			continue
		}
		kept = append(kept, d)
	}
	result.Diagnostics = kept
}

// boundKindMissReason says, truthfully, why a template layout the author named
// cannot host a slide of a kind that binds slot by slot (image_case, big
// statement, ...). The drawn-slide check (coverageReason) is the wrong one for
// such a slide: it blames a "picture placeholder the drawn slide would cover"
// on a layout that is the very frame an image_case slide fills
// (go-slide-creator-i2z5m).
func boundKindMissReason(kind string, lm *types.LayoutMetadata, analysis *types.TemplateAnalysis) string {
	s := shapeOf(lm)
	switch {
	case s.title == 0:
		return "the layout has no title placeholder, and a " + kind + " slide fills one"
	case kind == string(KindImageCase) && s.image == 0:
		return "the layout has no picture placeholder, and an image_case slide fills one"
	case kind == string(KindImageCase) && s.image > 1:
		return fmt.Sprintf("the layout has %d picture placeholders, and an image_case slide has one picture", s.image)
	case len(s.bodies)+s.badges == 0:
		return "the layout has no text placeholder for a " + kind + " slide's words"
	}
	why := fmt.Sprintf("the layout's placeholders do not match the slots a %s slide fills", kind)
	if kinds := NamedLayoutKinds(analysis, lm); len(kinds) > 0 {
		why += "; it hosts " + strings.Join(kinds, ", ") + " slides"
	}
	return why
}

// drawnSlide reports a slide a pattern, shape grid or composition draws.
func drawnSlide(sl *deckinput.SlideInput) bool {
	return sl.Pattern != nil || sl.ShapeGrid != nil || sl.Compose != nil
}

// textPageSlide reports a plain page of text the engine has not yet placed on a
// layout of the template: a title and text in the body placeholder (a plain
// list, or a kind that fell back to bullets) on the canonical content page.
// Such a slide moves to any layout with a title and a content zone, like a
// drawn one (go-slide-creator-5fap4).
func textPageSlide(sl *deckinput.SlideInput) bool {
	if drawnSlide(sl) || sl.Stencil != nil || (sl.LayoutID != "" && !layout.IsCanonicalName(strings.ToLower(sl.LayoutID))) {
		return false
	}
	for _, c := range sl.Content {
		switch c.Type {
		case "text", "bullets", "bullet_groups", "body_and_bullets", "body_and_lead":
		default:
			return false
		}
		if c.PlaceholderID != "title" && c.PlaceholderID != "body" {
			return false
		}
	}
	return len(sl.Content) > 0
}
