package patterns

// Layout-catalog findings (beads 73zsf and dm4g5).
//
//   - LayoutGeometryUnsuitable: a pattern / shape_grid / compose slide sits on
//     a layout whose title and footer leave no usable content area (a title
//     across the bottom or down a side, or a title band that covers most of
//     the slide).
//   - LayoutDeprecated: a slide names, by id, alias or display name, a layout
//     its template metadata marks deprecated. Auto selection never picks one.
//   - LayoutVerticalText: a slide names a layout whose title or body text runs
//     rotated (go-slide-creator-c0d3w). Auto selection never picks one.
const (
	ErrCodeLayoutGeometryUnsuitable = "LAYOUT_GEOMETRY_UNSUITABLE"
	ErrCodeLayoutDeprecated         = "LAYOUT_DEPRECATED"
	ErrCodeLayoutVerticalText       = "LAYOUT_VERTICAL_TEXT"
)

func init() {
	findingMetaRegistry[ErrCodeLayoutGeometryUnsuitable] = FindingMeta{
		Code:        ErrCodeLayoutGeometryUnsuitable,
		Summary:     "The slide's layout leaves too little room around its title for a pattern, shape_grid or compose block.",
		Severity:    "review",
		WhenEmitted: "Preflight resolves the content zone of the slide's explicit layout (the area between its title, footer and side art) and finds it under a quarter of the slide tall or under 40% of its width. A title across the bottom or down one side of the layout is reserved from its own edge, so only a layout that is mostly title, or art, still gets here. The cause is the layout's geometry, not the content: shrinking the content does not help.",
		RemediationSteps: []string{
			"Pick a layout whose title is a band across the top: set layout_id to blank-title (fix.params.layout_id) or a canonical id such as content.",
			"Or keep the layout and give the slide a block that fits the area left (fix.params.area_in), such as a short list or a single stat.",
		},
		RelatedCodes: []string{ErrCodeLayoutUnresolvable, ErrCodeLayoutDeprecated},
	}
	findingMetaRegistry[ErrCodeLayoutDeprecated] = FindingMeta{
		Code:        ErrCodeLayoutDeprecated,
		Summary:     "The slide addresses a layout its template marks deprecated.",
		Severity:    "info",
		WhenEmitted: "slide.layout_id (a slideLayoutN id, an alias or a display name) resolves to a layout whose layout_hints entry sets deprecated: true. Deprecated layouts are never chosen by auto selection or by canonical ids such as content, but an explicit address still works.",
		RemediationSteps: []string{
			"Drop layout_id to let auto selection choose a current layout, or use a canonical id such as content.",
			"Keep the explicit layout_id if the old layout is intended; the finding is informational.",
		},
		RelatedCodes: []string{ErrCodeLayoutUnresolvable, ErrCodeLayoutGeometryUnsuitable},
	}
	findingMetaRegistry[ErrCodeLayoutVerticalText] = FindingMeta{
		Code:        ErrCodeLayoutVerticalText,
		Summary:     "The slide's layout sets vertical text, so its title or body renders rotated.",
		Severity:    "info",
		WhenEmitted: "slide.layout_id (a slideLayoutN id, an alias or a display name) resolves to a layout whose title or body placeholder is vertical (type vertTx or vertTitleAndTx, a vertical bodyPr or orient=vert). Such layouts are never chosen by auto selection, as a fallback or by a canonical id; only naming one reaches it.",
		RemediationSteps: []string{
			"Drop layout_id, or use a canonical id such as content, so a horizontal layout is chosen.",
			"Keep the layout only for vertical-script text (CJK) the template meant it for.",
		},
		RelatedCodes: []string{ErrCodeLayoutDeprecated},
	}
}
