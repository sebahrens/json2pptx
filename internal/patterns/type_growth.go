package patterns

// growStep is one size above a pattern's fit ladder: a lead (heading, label
// or headline) over a body (support, description or detail) size in points.
type growStep struct{ lead, body float64 }

// The deck's type scale (meta.type_scale, or overrides.type_scale on a block)
// reaches the patterns as ExpandContext.TypeScale. "compact" asks for no
// growth: a pattern keeps the ladder it measured. "comfortable" lets short
// content take the lead step (18pt over 14pt); "presentation" also lets the
// support follow to 18pt. An empty value is a context built without a deck
// (tests, previews) and reads as comfortable (go-slide-creator-byh7s).
const (
	typeScaleCompact      = "compact"
	typeScaleComfortable  = "comfortable"
	typeScalePresentation = "presentation"
)

// typeScaleMode is the context's scale with the empty value settled.
func (c ExpandContext) typeScaleMode() string {
	if c.TypeScale == "" {
		return typeScaleComfortable
	}
	return c.TypeScale
}

// growsType reports whether the deck's type scale lets content grow.
func (c ExpandContext) growsType() bool { return c.typeScaleMode() != typeScaleCompact }

// growSteps are the steps above a fit ladder the type scale allows, largest
// first. Compact has none.
func (c ExpandContext) growSteps() []growStep {
	switch c.typeScaleMode() {
	case typeScalePresentation:
		return []growStep{{scaleDisplayPt, scaleLeadPt}, {scaleLeadPt, scaleSubheadPt}}
	case typeScaleCompact:
		return nil
	}
	if c.wide() {
		return []growStep{{scaleDisplayPt, scaleLeadPt}, {scaleLeadPt, scaleSubheadPt}}
	}
	return []growStep{{scaleLeadPt, scaleSubheadPt}}
}

// wide reports a content area from which growth takes the wide ceiling: on a
// 13.33in slide the 14pt body step the narrow ceiling stops at sits under a
// 40pt title (go-slide-creator-jbugk).
func (c ExpandContext) wide() bool {
	w, _ := sizingAreaPt(c)
	return w >= wideAreaPt
}

// TemplateBodyPt is the size the template sets its own body text at (the body
// placeholder of the slide's layout), 0 when the context has none: the growth
// ceilings are raised to it (tokens.GrowBodyCeilingPt, go-slide-creator-jbugk).
func (c ExpandContext) TemplateBodyPt() float64 {
	if c.ContentZone == nil {
		return 0
	}
	return c.ContentZone.BodyPt
}

// bodyCeilingPt is the largest body size a growing pattern may set: the cap
// the engine's own grow-to-fill applies to body text under the same scale
// (shapegrid typeScalePolicy). Compact returns the 12pt body step.
func (c ExpandContext) bodyCeilingPt() float64 {
	switch c.typeScaleMode() {
	case typeScalePresentation:
		return scaleLeadPt
	case typeScaleCompact:
		return scaleBodyPt
	}
	if c.wide() {
		return scaleLeadPt
	}
	return scaleSubheadPt
}

// wideAreaPt is the content width from which a growing pattern takes the wide
// ceiling (shapegrid.wideGridEMU: 10.5in): the ceiling follows the template's
// slide size, not a constant (go-slide-creator-jbugk).
const wideAreaPt = 756.0
