package patterns

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/sebahrens/json2pptx/internal/jsonschema"
	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/shapegrid"
	"github.com/sebahrens/json2pptx/internal/types"
)

// ---------------------------------------------------------------------------
// phase-roadmap pattern — N phases as one band of interlocking pentagon /
// chevron shapes (the current phase solid accent, the others a light accent
// tint), each heading a panel in the lightest neutral surface that holds its
// date range (bold) and description; optional milestone markers sit on the
// band and optional parallel tracks run under the panels as pointed bars.
// Differs from roadmap-phased (workstreams × time grid) by focusing on a
// single horizontal phase sequence with rich per-phase metadata
// (go-slide-creator-dlfm6).
// ---------------------------------------------------------------------------

func init() {
	Default().Register(&phaseRoadmap{})
}

type phaseRoadmap struct{}

func (pr *phaseRoadmap) Name() string { return "phase-roadmap" }
func (pr *phaseRoadmap) Description() string {
	return "Single-track phased roadmap: a chevron band of phases over per-phase panels (date range, description), optional milestones"
}
func (pr *phaseRoadmap) UseWhen() string {
	return "Project roadmap with 3-6 named phases each having date range and short description, optionally with an active phase highlight or per-phase milestone; prefer roadmap-phased when multiple parallel workstreams cross the phases, timeline-horizontal when stops are date milestones not phases with descriptions"
}
func (pr *phaseRoadmap) NotWhen() string {
	return "Multiple parallel workstreams cross the phases (use roadmap-phased), stops are single-line date milestones without descriptions (use timeline-horizontal), or steps are actions/decisions not time-bound phases (use process-flow)"
}
func (pr *phaseRoadmap) Version() int      { return 1 }
func (pr *phaseRoadmap) CellsHint() string { return "3-6 phases (× 3-4 rows)" }

func (pr *phaseRoadmap) Taxonomy() PatternTaxonomy {
	return PatternTaxonomy{
		Category:           "structural",
		NarrativeRole:      []string{"frame", "evidence"},
		PairsWith:          []string{"kpi-3up", "stylish-panels", "process-flow"},
		DensityClass:       "medium",
		AccentWeight:       "normal",
		SparseThresholdPct: 15,
	}
}

func (pr *phaseRoadmap) SupportsCallout() bool        { return true }
func (pr *phaseRoadmap) SupportsInlineMarkdown() bool { return true }

func (pr *phaseRoadmap) ExemplarValues() any {
	return &PhaseRoadmapValues{
		Phases: []PhaseRoadmapPhase{
			{
				Name:        "Plan",
				DateLabel:   "Mar–Apr 2025",
				Description: "Define scope, establish governance, align stakeholders.",
			},
			{
				Name:        "Build",
				DateLabel:   "May–Jul 2025",
				Description: "Implement core capabilities and run pilot.",
				Active:      true,
				Milestone:   "Pilot go-live",
			},
			{
				Name:        "Scale",
				DateLabel:   "Aug–Oct 2025",
				Description: "Roll out to remaining business units.",
			},
			{
				Name:        "Optimize",
				DateLabel:   "Nov–Dec 2025",
				Description: "Tune cost, capture lessons, hand to BAU.",
			},
		},
	}
}

// ---------------------------------------------------------------------------
// Types
// ---------------------------------------------------------------------------

// PhaseRoadmapPhase is a single named phase on the roadmap.
type PhaseRoadmapPhase struct {
	Name        string `json:"name"`
	DateLabel   string `json:"date_label,omitempty"`
	Description string `json:"description,omitempty"`
	Active      bool   `json:"active,omitempty"`
	Milestone   string `json:"milestone,omitempty"`
	// MilestoneAt places the milestone on the band: "start" (default) at the
	// phase's left edge, "end" at its right edge, the boundary with the next
	// phase, where a date the phase works toward (a sign-off, a go-live)
	// belongs.
	MilestoneAt string `json:"milestone_at,omitempty"`
}

// PhaseRoadmapValues holds the ordered phases for the roadmap.
type PhaseRoadmapValues struct {
	Phases []PhaseRoadmapPhase `json:"phases"`
	// ParallelTracks are cross-cutting workstreams that run alongside every
	// phase (governance, change management, …). Each renders as a full-width
	// pointed bar in the band's tint below the panels; ParallelLabel sits at
	// the left spanning them. Omitted or empty: the layout is unchanged.
	ParallelTracks []string `json:"parallel_tracks,omitempty"`
	ParallelLabel  string   `json:"parallel_label,omitempty"`
}

// Phase text limits, exported so the semantic roadmap kind's budgets and
// findings quote the numbers this pattern enforces (go-slide-creator-ptazs).
const (
	PhaseRoadmapNameMax        = 40
	PhaseRoadmapDateLabelMax   = 30
	PhaseRoadmapDescriptionMax = 160
	PhaseRoadmapMilestoneMax   = 60
	// PhaseRoadmapMaxTracks / PhaseRoadmapTrackMax / PhaseRoadmapLabelMax bound
	// the parallel tracks and their label.
	PhaseRoadmapMaxTracks = phaseRoadmapMaxTracks
	PhaseRoadmapTrackMax  = phaseRoadmapTrackMaxChars
	PhaseRoadmapLabelMax  = phaseRoadmapLabelMaxChars
)

// phaseRoadmapMilestoneAtEnd is the milestone_at value that stands a
// milestone on the boundary with the next phase.
const phaseRoadmapMilestoneAtEnd = "end"

// Parallel-track limits and geometry.
const (
	phaseRoadmapMaxTracks        = 4
	phaseRoadmapTrackMaxChars    = 90
	phaseRoadmapLabelMaxChars    = 24
	phaseRoadmapDefaultLabel     = "In parallel"
	phaseRoadmapTrackLabelColPct = 14.0 // label column share of the grid width
	phaseRoadmapTrackGapPt       = 4.0  // gap between stacked track bars
	phaseRoadmapTrackTopPadPt    = 8.0  // extra air between the panels and the tracks
	phaseRoadmapTrackBarPadPt    = 7.0  // top / bottom text margin of a track bar
	phaseRoadmapRowGapPt         = 4.0  // gap between the roadmap's rows
)

// parallelLabel returns the label shown beside the parallel tracks.
func (v *PhaseRoadmapValues) parallelLabel() string {
	if v.ParallelLabel != "" {
		return v.ParallelLabel
	}
	return phaseRoadmapDefaultLabel
}

// PhaseRoadmapOverrides is the standard text overrides.
type PhaseRoadmapOverrides = TextOverrides

// ---------------------------------------------------------------------------
// Interface methods
// ---------------------------------------------------------------------------

func (pr *phaseRoadmap) NewValues() any       { return &PhaseRoadmapValues{} }
func (pr *phaseRoadmap) NewOverrides() any    { return &PhaseRoadmapOverrides{} }
func (pr *phaseRoadmap) NewCellOverride() any { return &CellOverride{} }

// Readable targets were measured by TestPhaseRoadmapBudgetProbe against the
// written size on every shipped template at the pattern's default text sizes,
// every shape keeping the uniform 0.5 cm text margin.
func phaseRoadmapDateBudget(phases int) int {
	switch {
	case phases <= 3:
		return 30
	case phases == 4:
		return 28
	case phases == 5:
		return 21
	default:
		return 16
	}
}

// PhaseRoadmapMilestoneBudget is the readable milestone length for a roadmap
// of the given phase count: the one number the catalogue, the validate
// warning and the schema all quote.
func PhaseRoadmapMilestoneBudget(phases int) int { return phaseRoadmapMilestoneBudget(phases) }

func phaseRoadmapMilestoneBudget(phases int) int {
	switch {
	case phases <= 2:
		return 60
	case phases == 3:
		return 40
	case phases == 4:
		return 30
	case phases == 5:
		return 21
	default:
		return 16
	}
}

// phaseRoadmapDescriptionBudget / phaseRoadmapNameBudget are the readable
// description and name lengths, or 0 where the schema maximum holds.
func phaseRoadmapDescriptionBudget(phases int) int {
	switch {
	case phases == 5:
		return 142
	case phases >= 6:
		return 107
	}
	return 0
}

func phaseRoadmapNameBudget(phases int) int {
	if phases >= 6 {
		return 31
	}
	return 0
}

func (pr *phaseRoadmap) PostExpandWarnings(ctx ExpandContext, values, overrides any) []string {
	v := asPtr[PhaseRoadmapValues](values)
	if v == nil {
		return nil
	}
	if len(v.Phases) > 0 {
		ovr := asPtr[PhaseRoadmapOverrides](overrides)
		if w := phaseRoadmapFitWarnings(newPhaseRoadmapBuild(ctx, v, ovr, nil)); len(w) > 0 {
			// The height budget is the binding one: it already tells each
			// field what the area holds, so the per-count budgets below
			// would only repeat it with a larger number.
			return w
		}
	}
	dateBudget := phaseRoadmapDateBudget(len(v.Phases))
	milestoneBudget := phaseRoadmapMilestoneBudget(len(v.Phases))
	var warnings []string
	for i, phase := range v.Phases {
		if n := runeLen(phase.DateLabel); n > dateBudget {
			warnings = append(warnings, fmt.Sprintf("%s: phase-roadmap phases[%d].date_label is %d characters; %d phases hold about %d readable date-label characters per phase — shorten the range or use fewer phases", ErrCodeBodyTooLong, i, n, len(v.Phases), dateBudget))
		}
		if b := phaseRoadmapDescriptionBudget(len(v.Phases)); b > 0 && runeLen(phase.Description) > b {
			warnings = append(warnings, fmt.Sprintf("%s: phase-roadmap phases[%d].description is %d characters; %d phases hold about %d readable description characters per phase — shorten the description or use fewer phases", ErrCodeBodyTooLong, i, runeLen(phase.Description), len(v.Phases), b))
		}
		if b := phaseRoadmapNameBudget(len(v.Phases)); b > 0 && runeLen(phase.Name) > b {
			warnings = append(warnings, fmt.Sprintf("%s: phase-roadmap phases[%d].name is %d characters; %d phases hold about %d readable name characters per phase — shorten the name or use fewer phases", ErrCodeBodyTooLong, i, runeLen(phase.Name), len(v.Phases), b))
		}
		if n := runeLen(phase.Milestone); n > milestoneBudget {
			warnings = append(warnings, fmt.Sprintf("%s: phase-roadmap phases[%d].milestone is %d characters; %d phases hold about %d readable milestone characters per phase — shorten the milestone or use fewer phases", ErrCodeBodyTooLong, i, n, len(v.Phases), milestoneBudget))
		}
	}
	return warnings
}

func (pr *phaseRoadmap) Schema() *Schema {
	phaseSchema := ObjectSchema(
		map[string]*Schema{
			"name":         StringSchema(40).WithDescription("Phase name (e.g. \"Plan\", \"Build\"); about 31 readable characters with 6 phases"),
			"date_label":   StringSchema(30).WithDescription("Optional date range, the bold lead of the phase's panel; about 30 readable characters with 3 phases, 28 with 4, 21 with 5, or 16 with 6"),
			"description":  StringSchema(160).WithDescription("Short description set under the date range in the phase's panel; about 142 readable characters with 5 phases, 107 with 6"),
			"active":       BooleanSchema().WithDescription("When true, this phase is the band's one solid accent shape (the others are a light tint of the accent)"),
			"milestone":    StringSchema(60).WithDescription("Optional milestone: an accent diamond and a bold label set on the band over this phase. About 40 readable characters with 3 phases, 30 with 4, 21 with 5, or 16 with 6"),
			"milestone_at": EnumSchema("start", "end").WithDescription("Where the milestone stands on its phase: start (default) at the left edge, end at the right edge, the boundary with the next phase (a sign-off or go-live the phase works toward)"),
		},
		[]string{"name"},
	).WithAdditionalProperties(false)

	valuesSchema := ObjectSchema(
		map[string]*Schema{
			"phases": ArraySchema(phaseSchema, 3, 6).WithDescription("3-6 phases in left-to-right order"),
			"parallel_tracks": ArraySchema(StringSchema(phaseRoadmapTrackMaxChars), 0, phaseRoadmapMaxTracks).
				WithDescription("Optional 0-4 cross-cutting workstreams that run alongside every phase (e.g. governance, change management). Each renders as a full-width pointed bar in the band's tint below the panels, as tall as its one line of up to ~90 characters; on a short content area the rows give up padding before type size."),
			"parallel_label": StringSchema(phaseRoadmapLabelMaxChars).WithDescription("Label shown at the left of the parallel-track bars, spanning them (default \"In parallel\"). Ignored without parallel_tracks.").WithDefault(phaseRoadmapDefaultLabel),
		},
		[]string{"phases"},
	).WithAdditionalProperties(false)

	return ObjectSchema(
		map[string]*Schema{
			"values":         valuesSchema,
			"overrides":      textOverridesSchema(),
			"cell_overrides": CellOverridesSchema("cellOverride"),
		},
		[]string{"values"},
	).AsRoot().WithDefs(map[string]*Schema{
		"cellOverride": CellOverrideDefSchema(),
	}).WithDescription("Single-track phased roadmap: a chevron band of phases over per-phase panels, with optional milestones and parallel tracks")
}

func (pr *phaseRoadmap) Validate(values, overrides any, cellOverrides map[int]any) error {
	return withOverrideBounds(pr, overrides, pr.validate(values, overrides, cellOverrides))
}

func (pr *phaseRoadmap) validate(values, _ any, cellOverrides map[int]any) error {
	vals, err := valuesAs[PhaseRoadmapValues]("phase-roadmap", values)
	if err != nil {
		return err
	}

	const name = "phase-roadmap"
	var errs []error

	checkItemRange(&errs, name, "phases", len(vals.Phases), 3, 6,
		"(hint: use timeline-horizontal for date-based milestones or icon-row for fewer titled items)",
		"(hint: use roadmap-phased when workstreams cross many phases)")

	activeCount := 0
	for i, p := range vals.Phases {
		namePath := fmt.Sprintf("phases[%d].name", i)
		checkText(&errs, name, namePath, p.Name, PhaseRoadmapNameMax, textRequired)
		checkText(&errs, name, fmt.Sprintf("phases[%d].date_label", i), p.DateLabel, PhaseRoadmapDateLabelMax, textOptional)
		checkText(&errs, name, fmt.Sprintf("phases[%d].description", i), p.Description, PhaseRoadmapDescriptionMax, textOptional)
		checkText(&errs, name, fmt.Sprintf("phases[%d].milestone", i), p.Milestone, PhaseRoadmapMilestoneMax, textOptional)
		if at := p.MilestoneAt; at != "" && at != "start" && at != phaseRoadmapMilestoneAtEnd {
			errs = append(errs, newValidationError(name, fmt.Sprintf("phases[%d].milestone_at", i), ErrCodeUnknownEnum,
				fmt.Sprintf("phase-roadmap: phases[%d].milestone_at %q is not one of start, end", i, at), nil))
		}
		if p.Active {
			activeCount++
		}
	}
	checkMaxItems(&errs, name, "parallel_tracks", phaseRoadmapMaxTracks, len(vals.ParallelTracks),
		"(hint: merge related workstreams, or use roadmap-phased when workstreams differ by phase)")
	for i, t := range vals.ParallelTracks {
		path := fmt.Sprintf("parallel_tracks[%d]", i)
		checkText(&errs, name, path, t, phaseRoadmapTrackMaxChars, textRequiredTrimmed)
	}
	checkText(&errs, name, "parallel_label", vals.ParallelLabel, phaseRoadmapLabelMaxChars, textOptional)
	if activeCount > 1 {
		errs = append(errs, newValidationError(name, "phases", ErrCodeCountMismatch,
			fmt.Sprintf("phase-roadmap: at most one phase may set active=true, got %d", activeCount),
			ReplaceValueFix("phases[].active", 0, 1)))
	}

	totalCells := phaseRoadmapCellCount(vals)
	if coErr := validateCellOverrideKeys(name, cellOverrides, totalCells, ""); coErr != nil {
		errs = append(errs, coErr)
	}

	return errors.Join(errs...)
}

func (pr *phaseRoadmap) Expand(ctx ExpandContext, values, overrides any, cellOverrides map[int]any) (*jsonschema.ShapeGridInput, error) {
	vals, err := expandValuesAs[PhaseRoadmapValues]("phase-roadmap", values)
	if err != nil {
		return nil, err
	}
	ovr, err := expandOverridesAsNamed[PhaseRoadmapOverrides]("phase-roadmap", "PhaseRoadmapOverrides", overrides)
	if err != nil {
		return nil, err
	}

	b := newPhaseRoadmapBuild(ctx, vals, ovr, cellOverrides)
	laid := b.layout()
	grid := &jsonschema.ShapeGridInput{
		Columns: json.RawMessage(fmt.Sprintf(`%d`, len(vals.Phases))),
		// The column gap is the slanted hairline between two interlocking
		// phase shapes, and so the gutter between the panels under them.
		Gap:           phaseRoadmapColGapPt,
		RowGap:        ctx.Gap(phaseRoadmapRowGapPt),
		Rows:          laid.rows,
		VerticalAlign: GridVerticalAlignDefault,
	}
	if laid.elastic {
		grid.VerticalAlign = hugVerticalAlign
		grid.GrowFill = phaseRoadmapFillFrac
	}

	return grid, nil
}

func newPhaseRoadmapBuild(ctx ExpandContext, vals *PhaseRoadmapValues, ovr *PhaseRoadmapOverrides, cellOverrides map[int]any) phaseRoadmapBuild {
	if ovr == nil {
		ovr = &PhaseRoadmapOverrides{}
	}
	derived, derivedEnd := withDerivedDeadlineMilestones(vals)
	markDerived := derived != vals
	vals = derived
	for i, p := range vals.Phases {
		if p.Milestone != "" && p.MilestoneAt == phaseRoadmapMilestoneAtEnd && !markDerived {
			if derivedEnd == nil {
				derivedEnd = map[int]bool{}
			}
			derivedEnd[i] = true
		}
	}
	n := len(vals.Phases)
	hasMilestones, hasPanels, hasDescriptions := false, false, false
	for _, p := range vals.Phases {
		hasMilestones = hasMilestones || p.Milestone != ""
		hasPanels = hasPanels || p.DateLabel != "" || p.Description != ""
		hasDescriptions = hasDescriptions || p.Description != ""
	}

	// Cell index layout (used by cell_overrides). The indices keep the order
	// they had when the roadmap was a box row over a timeline rule, so a deck
	// written against it still validates:
	//   0..n-1     : phase shapes of the band
	//   n          : reserved (the former timeline rule; the band has no
	//                separate spine, so an override here changes nothing)
	//   n+1..2n    : date ranges (the bold first line of each panel)
	//   2n+1..3n   : milestone markers (only when any phase sets a milestone)
	//   then       : descriptions (the body of each panel)
	//   then       : parallel-track label, then one bar per track (only when
	//                parallel_tracks is non-empty)
	descIdx0 := 2*n + 1
	if hasMilestones {
		descIdx0 = 3*n + 1
	}
	return phaseRoadmapBuild{
		ctx: ctx, vals: vals, cellOverrides: cellOverrides,
		accent:          ctx.ResolveAccent(ovr.Accent, ovr.SemanticAccent),
		headerSize:      ResolveSize(ovr.HeaderSize, scaleSubheadPt),
		headerAuthored:  ovr.HeaderSize > 0,
		bodySize:        ResolveSize(ovr.BodySize, scaleCaptionPt),
		bodyAuthored:    ovr.BodySize > 0,
		hasMilestones:   hasMilestones,
		derivedMarks:    markDerived,
		derivedEnd:      derivedEnd,
		hasPanels:       hasPanels,
		hasDescriptions: hasDescriptions,
		phaseIdx0:       0, dateIdx0: n + 1, milestoneIdx0: 2*n + 1, descIdx0: descIdx0,
	}
}

// phaseRoadmapBuild carries what every row of one roadmap is built from.
type phaseRoadmapBuild struct {
	ctx           ExpandContext
	vals          *PhaseRoadmapValues
	cellOverrides map[int]any
	accent        string
	headerSize    float64
	bodySize      float64
	hasMilestones bool
	// derivedMarks: the milestones are the engine's own, so they
	// take the panels' text size rather than the caption step.
	derivedMarks bool
	// derivedEnd: phase indices whose derived mark stands at the phase's end
	// (the boundary with the next phase), not at its start.
	derivedEnd map[int]bool
	// hasPanels: some phase carries a date range or a description, so the
	// panel row is drawn.
	hasPanels bool
	// hasDescriptions: some phase carries a description. Panels that hold a
	// date range and nothing else stay at the height of that line: grown,
	// they stand empty under the dates (go-slide-creator-v6f8j).
	hasDescriptions bool
	// headerAuthored / bodyAuthored: overrides.header_size / body_size was
	// given, so the fit steps keep it.
	headerAuthored bool
	bodyAuthored   bool
	// trackSize is the parallel-track bars' size when they are grown over the
	// body size; 0 keeps the body size.
	trackSize float64

	phaseIdx0, dateIdx0, milestoneIdx0, descIdx0 int
}

// Geometry of the band and its panels (go-slide-creator-dlfm6).
const (
	// phaseRoadmapColGapPt is the column gap: the slanted hairline between
	// two interlocking phase shapes, not scaled with the template gutter.
	phaseRoadmapColGapPt = valueChainArrowGapPt
	// phaseRoadmapBandPt is the band's height at the roomy fit step; a name
	// that wraps grows it.
	phaseRoadmapBandPt = 50.0
	// phaseRoadmapDatePt is the date range's size: the panel's bold lead.
	phaseRoadmapDatePt = scaleSubheadPt
	// phaseRoadmapDateGapPt is the space between a panel's date range and its
	// description.
	phaseRoadmapDateGapPt = 4.0
	// phaseRoadmapLeadPt is the description size a roadmap of four phases or
	// fewer takes when its panels hold it with room to spare
	// (phaseRoadmapLeadHeadroom); denser copy keeps the body size.
	phaseRoadmapLeadPt       = scaleSubheadPt
	phaseRoadmapLeadMaxCount = 4
	phaseRoadmapLeadHeadroom = 1.0
	// phaseRoadmapFillFrac is the share of the content area the roadmap grows
	// its panels to, and phaseRoadmapPanelStretch the most a panel grows over
	// the height its text needs (no zone-fill floor above it: cards are sized to
	// their content, never a slab with an empty lower half): equal columns under the band, not a strip in
	// the middle of the slide and not a slab around a few lines: a panel's text
	// fills at least half its inner height.
	phaseRoadmapFillFrac     = 0.92
	phaseRoadmapPanelStretch = 1.7
	// phaseRoadmapTrackPointPt is the depth of a parallel track's point.
	phaseRoadmapTrackPointPt = 10.0
)

// colWPt is one phase column's width.
func (b phaseRoadmapBuild) colWPt() float64 {
	contentW, _ := contentAreaPt(b.ctx)
	return equalColumnWidthPt(contentW, len(b.vals.Phases), phaseRoadmapColGapPt)
}

// chevrons fits the band's shapes at one fit step: the point depth and the
// name size at which every name's words stay whole inside their shape
// (fitValueChainArrows — the band is a value-chain arrow row).
func (b phaseRoadmapBuild) chevrons(fit phaseRoadmapFit) valueChainArrowFit {
	size := b.headerSize
	if fit.headerSize > 0 {
		size = fit.headerSize
	}
	steps := make([]ValueChainStep, len(b.vals.Phases))
	for i, p := range b.vals.Phases {
		steps[i] = ValueChainStep{Label: p.Name}
	}
	f := fitValueChainArrows(b.ctx, steps, size)
	f.rowHPt = phaseRoadmapBandPt
	if fit.bandPt > 0 {
		f.rowHPt = fit.bandPt
	}
	f.notchPt = math.Min(f.notchPt, math.Max(math.Round(f.rowHPt*valueChainNotchFrac), valueChainMinNotchPt))
	return f
}

// bandRow builds the phase band: a pentagon followed by chevrons, each
// reaching left over the gap so its notch takes the point before it. The
// current phase is the one solid accent shape; the others are a light tint of
// the accent, and each name's ink is measured on its own fill.
func (b phaseRoadmapBuild) bandRow(fit phaseRoadmapFit) jsonschema.GridRowInput {
	ctx, accent := b.ctx, b.accent
	chev := b.chevrons(fit)
	cells := make([]*jsonschema.GridCellInput, len(b.vals.Phases))
	for i, p := range b.vals.Phases {
		tone := inactiveTintTone(accent)
		if p.Active {
			tone = fillTone{Color: accent}
		}
		ink := readableTextOn(ctx, tone, phaseRoadmapFallbackText(p.Active))
		cells[i] = &jsonschema.GridCellInput{
			BleedRight: b.bandBleedPt(chev, i),
			Shape: &jsonschema.ShapeSpecInput{
				Geometry:  b.bandGeometry(chev, i),
				TypeScale: peerTextTypeScale,
				Fill:      tone.fillJSON(),
				Line:      noLine,
				Text:      withTextInsets(boldCtrText(pptx.ConvertMarkdownEmphasis(p.Name), chev.labelPt, ink), valueChainArrowInsetPt),
			},
		}
		applyCellOverride(cells[i], b.cellOverrides, b.phaseIdx0+i, accent)
	}
	h := chev.rowHeightPt(ctx.themeFonts(), cells)
	// A name that sets on one line within a renderer's wider face of its shape
	// wraps there and is shrunk while its siblings are not: the band holds the
	// second line for it (shapegrid.RenderFaceSlack).
	for i, c := range cells {
		if c != nil && c.Shape != nil {
			h = math.Max(h, math.Ceil(writtenFitHeightPt(ctx.themeFonts(), c.Shape.Text, chev.textRectPt(i)/shapegrid.RenderFaceSlack, 0)))
		}
	}
	for i, c := range cells {
		short := math.Min(chev.colW(i)+b.bandBleedPt(chev, i), h)
		if short <= 0 {
			continue
		}
		c.Shape.Adjustments = map[string]int64{"adj": int64(math.Round(chev.notchPt / short * 100000))}
	}
	return jsonschema.GridRowInput{MinHeight: h, MaxHeight: h, Cells: cells}
}

// The band sits on its panels (go-slide-creator-v0u5u): a shape's shoulder,
// where its flat edge ends and its point begins, is the right edge of the
// panel under it, so the point reaches over the gap into the next column and
// the next shape's notch takes it. The last shape has no column to reach
// into: it keeps its notch and ends flat on its panel's edge.

// bandBleedPt is how far phase i's shape reaches right of its column: the
// depth of its point, and nothing for the last phase.
func (b phaseRoadmapBuild) bandBleedPt(chev valueChainArrowFit, i int) float64 {
	if i == len(b.vals.Phases)-1 {
		return 0
	}
	return chev.notchPt
}

// bandGeometry is phase i's shape: a pentagon, then chevrons, then a
// rectangle with the chevron's notch. A lone phase stays a pentagon.
func (b phaseRoadmapBuild) bandGeometry(chev valueChainArrowFit, i int) string {
	if i > 0 && i == len(b.vals.Phases)-1 {
		return string(pptx.GeomNotchedRect)
	}
	return chev.geometry(i)
}

// panelTone is the panel surface: the lightest neutral step, or the
// template's own subtle surface where it declares one that stays lighter than
// the band's tint — a panel darker than the phase that heads it would lead.
func (b phaseRoadmapBuild) panelTone() fillTone {
	tone := neutralTone(NeutralTint4)
	v, ok := declaredSurface(b.ctx, "subtle")
	if !ok || isPageColor(v) {
		return tone
	}
	declared := fillTone{Color: v}
	panel, okP := effectiveFillColor(b.ctx, declared)
	band, okB := effectiveFillColor(b.ctx, inactiveTintTone(b.accent))
	if okP && okB && panel.Luminance() < band.Luminance()+phaseRoadmapPanelLighterBy {
		return tone
	}
	return declared
}

// phaseRoadmapPanelLighterBy is how much lighter (relative luminance) than the
// band's tint a declared panel surface must be to be kept.
const phaseRoadmapPanelLighterBy = 0.05

// lightInk is the ink of the roadmap's text that sits on the slide itself
// (milestone and track labels): the ink the panels' text takes.
func (b phaseRoadmapBuild) lightInk() string {
	return readableTextOn(b.ctx, b.panelTone(), "dk1")
}

// panelRow builds the row of panels under the band — one per phase, in the
// lightest neutral surface, holding the date range (bold) over the
// description — and returns the height the tallest panel's text needs. A
// "- " description line is a native bullet.
func (b phaseRoadmapBuild) panelRow(fit phaseRoadmapFit, descSize float64) (jsonschema.GridRowInput, float64) {
	ctx := b.ctx
	fill := b.panelTone().fillJSON()
	ink := b.lightInk()
	colW := b.colWPt()
	textW := colW - 2*defaultShapeInsetLRPt
	margin := 2*defaultShapeInsetTBPt - rowPadTrimPt(fit.rowPad)
	dateSize := b.dateSize(fit, descSize)
	need := 0.0
	cells := make([]*jsonschema.GridCellInput, len(b.vals.Phases))
	for i, p := range b.vals.Phases {
		cells[i] = &jsonschema.GridCellInput{
			Shape: &jsonschema.ShapeSpecInput{Geometry: "rect", TypeScale: peerTextTypeScale, Fill: fill, Line: noLine},
		}
		var paras []textPara
		model := 0.0
		if p.DateLabel != "" {
			date := textPara{Content: pptx.ConvertMarkdownEmphasis(p.DateLabel), Size: dateSize, Bold: true, Color: ink, Align: "l"}
			if p.Description != "" {
				date.SpaceAfter = phaseRoadmapDateGapPt
				model += phaseRoadmapDateGapPt
			}
			paras = append(paras, b.overridden([]textPara{date}, b.dateIdx0+i)...)
			model += sizedTextHeightPt(ctx.Theme.BodyFont, textW, textParagraph{text: p.DateLabel, size: dateSize, bold: true})
		}
		if p.Description != "" {
			var desc []textPara
			for _, line := range strings.Split(pptx.ConvertMarkdownEmphasis(p.Description), "\n") {
				para := textPara{Size: descSize, Color: ink, Align: "l"}
				if rest, ok := strings.CutPrefix(line, "- "); ok {
					line = rest
					para.Bullet = true
				}
				if strings.TrimSpace(line) == "" {
					continue
				}
				para.Content = line
				desc = append(desc, para)
			}
			paras = append(paras, b.overridden(desc, b.descIdx0+i)...)
			model += phaseRoadmapDescHeightPt(ctx.Theme.BodyFont, textW, p.Description, descSize)
		}
		b.panelAccentBar(cells[i], i)
		if len(paras) == 0 {
			continue
		}
		text := withRowPad(textOf("l", "t", paras...), fit.rowPad)
		cells[i].Shape.Text = text
		// The theme-font model alone is not enough: a Calibri template is
		// measured with its metric clone, narrower than the writer's autofit
		// font, so the row is held at the writer's own fit too.
		need = math.Max(need, math.Max(math.Round(model+margin), math.Ceil(writtenNeedOrOverflowPt(ctx.Theme.BodyFont, text, colW))))
	}
	return jsonschema.GridRowInput{MinHeight: need, MaxHeight: need, Cells: cells, Rule: shapegrid.RowRuleSides}, need
}

// dateSize is the size of a panel's date range, the bold lead over its
// description. The phase name in the band over it is its peer (one bold lead
// per column), so the date never sets larger than the name does: a date at 18pt
// under a 14pt name is one role at two sizes.
func (b phaseRoadmapBuild) dateSize(fit phaseRoadmapFit, descSize float64) float64 {
	if b.bodyAuthored {
		return b.bodySize
	}
	size := math.Max(phaseRoadmapDatePt, descSize)
	if !b.headerAuthored {
		size = math.Min(size, b.chevrons(fit).labelPt)
	}
	return size
}

// overridden applies the cell override at idx to one part of a panel's text
// (its date range or its description), so each keeps its own index.
func (b phaseRoadmapBuild) overridden(paras []textPara, idx int) []textPara {
	co, ok := b.cellOverrides[idx].(*CellOverride)
	if !ok || co == nil || len(paras) == 0 {
		return paras
	}
	var out textBox
	if json.Unmarshal(applyCellTextOverrideToText(textBox{Paragraphs: paras}.json(), co), &out) != nil || len(out.Paragraphs) != len(paras) {
		return paras
	}
	return out.Paragraphs
}

// panelAccentBar outlines phase i's panel in the accent when the cell
// override of its date range or its description asks for accent_bar.
func (b phaseRoadmapBuild) panelAccentBar(cell *jsonschema.GridCellInput, i int) {
	for _, idx := range []int{b.dateIdx0 + i, b.descIdx0 + i} {
		if co, ok := b.cellOverrides[idx].(*CellOverride); ok && co != nil && co.AccentBar {
			markOutline(cell, b.accent)
		}
	}
}

// milestoneRow builds the optional milestone row at one fit step. It sits
// directly on the band: each milestone is an accent diamond and a bold label
// over the phase it belongs to.
func (b phaseRoadmapBuild) milestoneRow(fit phaseRoadmapFit, milestoneSize float64) jsonschema.GridRowInput {
	ctx, vals, cellOverrides, accent := b.ctx, b.vals, b.cellOverrides, b.accent
	n := len(vals.Phases)
	milestoneIdx0, ink := b.milestoneIdx0, b.lightInk()
	// A label that wraps at the column width keeps the two-line row the
	// milestone budgets were measured with, as a plain cell (a marker
	// sub-grid would lose its inset to an already squeezed row); short
	// labels get the one-line diamond marker. One wrapping label switches
	// the whole row, so the markers stay consistent.
	colW := b.colWPt()
	msH := phaseRoadmapMilestoneRowPt(milestoneSize)
	wraps := false
	for _, p := range vals.Phases {
		if p.Milestone != "" && !writtenFitsAt(ctx.themeFonts(), phaseRoadmapMilestoneText(pptx.ConvertMarkdownEmphasis(p.Milestone), milestoneSize, ink), colW, msH) {
			wraps = true
		}
	}
	if wraps {
		msH = math.Round(shapegrid.EffectiveTextSizePt(milestoneSize)*contentLineHeight*2 + 2*defaultShapeInsetTBPt)
	}
	// A marker's label has no margin of its own, so its row is the label's
	// line and the marker sits directly on the band; a wrapping label
	// carries the row padding, so a tightened row gives up only air.
	floor := 0.0
	for i, p := range vals.Phases {
		if p.Milestone == "" {
			continue
		}
		label := pptx.ConvertMarkdownEmphasis(p.Milestone)
		if wraps {
			floor = math.Max(floor, writtenFitHeightPt(ctx.themeFonts(), withRowPad(phaseRoadmapMilestoneText(label, milestoneSize, ink), fit.rowPad), colW, 0))
			continue
		}
		floor = math.Max(floor, phaseRoadmapMarkerRowPt(ctx, phaseRoadmapMilestoneCell(colW, label, milestoneSize, accent, ink, b.derivedEnd[i]), colW, msH))
	}
	if wraps {
		msH = math.Max(msH-rowPadTrimPt(fit.rowPad), math.Ceil(floor))
	} else {
		msH = math.Ceil(floor)
	}
	milestoneCells := make([]*jsonschema.GridCellInput, n)
	for i, p := range vals.Phases {
		label := pptx.ConvertMarkdownEmphasis(p.Milestone)
		switch {
		case p.Milestone == "":
			milestoneCells[i] = &jsonschema.GridCellInput{
				Shape: &jsonschema.ShapeSpecInput{
					Geometry: "rect",
					Fill:     noFill,
				},
			}
		case wraps:
			// Anchored to the bottom of the row, so the label sits on the
			// band whether it takes one line or two.
			milestoneCells[i] = &jsonschema.GridCellInput{
				Shape: &jsonschema.ShapeSpecInput{
					Geometry: "rect",
					Fill:     noFill,
					Text:     withRowPad(withVerticalAlign(phaseRoadmapMilestoneTextAligned(label, milestoneSize, ink, b.markAlign(i)), "b"), fit.rowPad),
				},
			}
		default:
			milestoneCells[i] = phaseRoadmapMilestoneCell(colW, label, milestoneSize, accent, ink, b.derivedEnd[i])
		}
		applyCellOverride(milestoneCells[i], cellOverrides, milestoneIdx0+i, accent)
	}
	return jsonschema.GridRowInput{MinHeight: msH, MaxHeight: msH, Cells: milestoneCells}
}

// phaseRoadmapCellCount returns the total addressable cell count for
// cell_overrides validation. Layout:
//
//	phases (n) + reserved (1) + date ranges (n) + descriptions (n)
//	+ milestones (n, only when any phase has a milestone)
func phaseRoadmapCellCount(vals *PhaseRoadmapValues) int {
	n := len(vals.Phases)
	total := 1 + 3*n
	for _, p := range vals.Phases {
		if p.Milestone != "" {
			total += n
			break
		}
	}
	if k := len(vals.ParallelTracks); k > 0 {
		total += 1 + k // label + one bar per track
	}
	return total
}

// phaseRoadmapTracks is the rendered parallel-track block: a nested grid of
// a label column (spanning every track) beside one tinted bar per track.
type phaseRoadmapTracks struct {
	grid  *jsonschema.ShapeGridInput
	label *jsonschema.GridCellInput
	bars  []*jsonschema.GridCellInput
	barPt float64 // one bar
	rowPt float64 // total block height, including the top padding
}

// buildPhaseRoadmapTracks builds the parallel-track block. A track is a bar,
// not a box: each is as tall as its own text (one line for most tracks) plus
// the fit step's bar padding, so two tracks stay lighter than the phase band
// they run under instead of taking a third of the content area
// (go-slide-creator-x1124). It speaks the band's language: a pointed bar in
// the tint of the phases that are not current, running the width of the
// roadmap (go-slide-creator-dlfm6).
func buildPhaseRoadmapTracks(ctx ExpandContext, vals *PhaseRoadmapValues, accent, labelInk string, labelTone fillTone, bodySize, trackSize, headerSize float64, fit phaseRoadmapFit) *phaseRoadmapTracks {
	k := len(vals.ParallelTracks)
	contentW, _ := contentAreaPt(ctx)
	tone := inactiveTintTone(accent)
	textColor := readableTextOn(ctx, tone, "dk1")
	// The pointed bar's own text rectangle stops short of its point.
	barW := contentW*(100-phaseRoadmapTrackLabelColPct)/100 - ctx.Gap(phaseRoadmapTrackGapPt)
	barTextW := barW - phaseRoadmapTrackPointPt - 2*defaultShapeInsetLRPt
	barTextH, barWrittenH := shapegrid.EffectiveTextSizePt(trackSize)*contentLineHeight, 0.0
	texts := make([]json.RawMessage, k)
	for i, t := range vals.ParallelTracks {
		barTextH = math.Max(barTextH, sizedTextHeightPt(ctx.Theme.BodyFont, barTextW, textParagraph{text: t, size: trackSize}))
		// As for the panels: the writer's fit, not only the theme-font
		// model, sets the bar height.
		texts[i] = withRowPad(withVerticalAlign(buildPhaseRoadmapPlainText(pptx.ConvertMarkdownEmphasis(t), trackSize, false, textColor, "l"), "ctr"), fit.barPad)
		barWrittenH = math.Max(barWrittenH, writtenNeedOrOverflowPt(ctx.Theme.BodyFont, texts[i], barTextW+2*defaultShapeInsetLRPt))
	}
	barPt := math.Max(math.Round(barTextH+2*defaultShapeInsetTBPt-rowPadTrimPt(fit.barPad)), math.Ceil(barWrittenH))

	labelSize := math.Max(bodySize+1, math.Min(headerSize-2, 12))
	if trackSize > bodySize {
		labelSize = math.Max(labelSize, trackSize) // never smaller than its bars
	}
	label := &jsonschema.GridCellInput{
		RowSpan: k,
		Shape: &jsonschema.ShapeSpecInput{
			Geometry: "rect",
			// The panels' surface: the label is the header cell of its row,
			// not an invisible box beside filled bars (go-slide-creator-6czy0).
			Fill: labelTone.fillJSON(),
			Text: buildPhaseRoadmapPlainText(pptx.ConvertMarkdownEmphasis(vals.parallelLabel()), labelSize, true, labelInk, "l"),
		},
	}
	// Centre the label on the stacked bars rather than pinning it to the top;
	// beside a single slim bar it takes the bar's padding. Its text starts
	// where the panels' text starts: the nested grid's own inset comes off
	// the uniform margin.
	label.Shape.Text = withTextInsetSides(withRowPad(withVerticalAlign(label.Shape.Text, "ctr"), fit.barPad), defaultShapeInsetLRPt-SubGridInsetPt, "inset_left")

	bars := make([]*jsonschema.GridCellInput, k)
	rows := make([]jsonschema.GridRowInput, k)
	for i := range vals.ParallelTracks {
		bars[i] = &jsonschema.GridCellInput{
			Shape: &jsonschema.ShapeSpecInput{
				Geometry:    "homePlate",
				TypeScale:   peerTextTypeScale,
				Adjustments: map[string]int64{"adj": int64(math.Round(phaseRoadmapTrackPointPt / math.Min(barPt, barW) * 100000))},
				Fill:        tone.fillJSON(),
				Line:        noLine,
				Text:        texts[i],
			},
		}
		cells := []*jsonschema.GridCellInput{bars[i]}
		if i == 0 {
			cells = []*jsonschema.GridCellInput{label, bars[i]}
		}
		rows[i] = jsonschema.GridRowInput{MinHeight: barPt, MaxHeight: barPt, Cells: cells}
	}

	colsJSON, _ := json.Marshal([]float64{phaseRoadmapTrackLabelColPct, 100 - phaseRoadmapTrackLabelColPct})
	blockPt := float64(k)*barPt + float64(k-1)*ctx.Gap(phaseRoadmapTrackGapPt)
	return &phaseRoadmapTracks{
		grid: &jsonschema.ShapeGridInput{
			Columns:       json.RawMessage(colsJSON),
			ColGap:        ctx.Gap(phaseRoadmapTrackGapPt),
			RowGap:        ctx.Gap(phaseRoadmapTrackGapPt),
			Rows:          rows,
			VerticalAlign: "bottom",
		},
		label: label,
		bars:  bars,
		barPt: barPt,
		rowPt: math.Round(blockPt + fit.topPad),
	}
}

// Milestone marker geometry: the diamond's size and the column it sits in.
const (
	phaseRoadmapMilestoneMarkerPt = 12.0
	phaseRoadmapMilestoneColPt    = 14.0
	// phaseRoadmapMilestoneGapPt is the gap between the diamond and its label
	// (an explicit one: a gap of 0 reads as unset and takes the 8pt default).
	phaseRoadmapMilestoneGapPt = 4.0
)

// phaseRoadmapMilestoneRowPt is the milestone row: one label line plus the
// uniform shape margin.
func phaseRoadmapMilestoneRowPt(size float64) float64 {
	return math.Round(shapegrid.EffectiveTextSizePt(size)*contentLineHeight + 2*defaultShapeInsetTBPt)
}

// phaseRoadmapMilestoneText is a milestone label: bold, left-aligned,
// centred in its row.
func phaseRoadmapMilestoneText(label string, size float64, ink string) json.RawMessage {
	return phaseRoadmapMilestoneTextAligned(label, size, ink, "l")
}

// phaseRoadmapMilestoneTextAligned is phaseRoadmapMilestoneText with the
// label's horizontal alignment: "r" for a mark at its phase's end.
func phaseRoadmapMilestoneTextAligned(label string, size float64, ink, align string) json.RawMessage {
	return withVerticalAlign(buildPhaseRoadmapPlainText(label, size, true, ink, align), "ctr")
}

// markAlign is the alignment of phase i's milestone label.
func (b phaseRoadmapBuild) markAlign(i int) string {
	if b.derivedEnd[i] {
		return "r"
	}
	return "l"
}

// phaseRoadmapMarkerPct is the milestone marker column's share of a
// subW-wide milestone sub-grid.
func phaseRoadmapMarkerPct(subW float64) float64 {
	if subW <= 0 {
		return 20
	}
	return math.Min(20, phaseRoadmapMilestoneColPt/subW*100)
}

// phaseRoadmapMarkerRowPt is the shortest row (at most maxPt) in which the
// writer stores a one-line milestone marker's label with no autofit shrink.
// The label has no margin of its own, so the row is its line plus the inset
// the renderer gives a nested grid.
func phaseRoadmapMarkerRowPt(ctx ExpandContext, cell *jsonschema.GridCellInput, colW, maxPt float64) float64 {
	var cols []float64
	if json.Unmarshal(cell.Grid.Columns, &cols) != nil || len(cols) != 2 {
		return maxPt
	}
	// The label is the cell with text: second for a mark at its phase's
	// start, first for one at its end.
	labelAt := 1
	if cell.Grid.Rows[0].Cells[0].Shape != nil && len(cell.Grid.Rows[0].Cells[0].Shape.Text) > 0 {
		labelAt = 0
	}
	label := cell.Grid.Rows[0].Cells[labelAt].Shape.Text
	labelW := (colW - 2*SubGridInsetPt - phaseRoadmapMilestoneGapPt) * cols[labelAt] / 100
	for h := math.Ceil(largestTextRunPt(label) * contentLineHeight); h+2*SubGridInsetPt < maxPt; h++ {
		if writtenFitsAt(ctx.themeFonts(), label, labelW, h) {
			return h + 2*SubGridInsetPt
		}
	}
	return maxPt
}

// largestTextRunPt is the largest run size of a text input, or the body size
// when it cannot be read.
func largestTextRunPt(text json.RawMessage) float64 {
	tb, err := shapegrid.ResolveTextInput(text)
	if err != nil || tb == nil {
		return scaleBodyPt
	}
	return math.Max(largestRunPt(tb), scaleBodyPt)
}

// phaseRoadmapMilestoneCell is one milestone marker in a colW-wide column: an
// accent diamond beside a one-line bold label with no fill. atEnd stands the
// diamond at the column's right end, label right-aligned before it: the mark
// of a date the phase works toward, on its boundary with the next phase.
func phaseRoadmapMilestoneCell(colW float64, label string, size float64, accent, ink string, atEnd bool) *jsonschema.GridCellInput {
	markerPct := phaseRoadmapMarkerPct(colW - 2*SubGridInsetPt)
	// The unfilled label needs no margin of its own: the marker column
	// supplies the left one, and the sub-grid inset and the column gap
	// separate it from its neighbours. Explicit margins are not clamped
	// in a squeezed row, so any would starve the text.
	align := "l"
	if atEnd {
		align = "r"
	}
	text := withTextInsets(phaseRoadmapMilestoneTextAligned(label, size, ink, align), 0)
	diamond := &jsonschema.GridCellInput{
		MaxHeight: phaseRoadmapMilestoneMarkerPt,
		Fit:       "contain",
		Shape: &jsonschema.ShapeSpecInput{
			Geometry: "diamond",
			Fill:     json.RawMessage(fmt.Sprintf(`"%s"`, accent)),
			Line:     noLine,
		},
	}
	name := &jsonschema.GridCellInput{
		Shape: &jsonschema.ShapeSpecInput{
			Geometry: "rect",
			Fill:     noFill,
			Text:     text,
		},
	}
	pcts, cells := []float64{markerPct, 100 - markerPct}, []*jsonschema.GridCellInput{diamond, name}
	if atEnd {
		pcts, cells = []float64{100 - markerPct, markerPct}, []*jsonschema.GridCellInput{name, diamond}
	}
	cols, _ := json.Marshal(pcts)
	return &jsonschema.GridCellInput{
		Grid: &jsonschema.ShapeGridInput{
			Columns: json.RawMessage(cols),
			ColGap:  phaseRoadmapMilestoneGapPt,
			Rows:    []jsonschema.GridRowInput{{Cells: cells}},
		},
	}
}

// ---------------------------------------------------------------------------
// Text builders
// ---------------------------------------------------------------------------

// phaseRoadmapFallbackText is the header text colour used when the theme
// cannot be resolved: light text on the full accent, dark on the tint.
func phaseRoadmapFallbackText(active bool) string {
	if active {
		return "lt1"
	}
	return "dk1"
}

func buildPhaseRoadmapPlainText(content string, size float64, bold bool, color, align string) json.RawMessage {
	if content == "" {
		content = " "
	}
	verticalAlign := "ctr"
	if align == "l" {
		verticalAlign = "t"
	}
	return simpleText(content, size, bold, color, align, verticalAlign)
}

// peerTextTypeScale opts a run of peer labels out of per-cell grow-to-fill.
// Grown one cell at a time, each peer took whatever its own box allowed — a
// waterfall's "−$12.5M" inside a short bar stayed at 12pt while its
// neighbours grew to 16pt, and roadmap descriptions landed at four different
// sizes — so peers that must read as one set keep the authored size
// (go-slide-creator-n83ml).
const peerTextTypeScale = "compact"

// peerGroupTypeScale marks a run of peers the fit pass may scale: the per-cell
// mechanisms keep them at the authored size (as peerTextTypeScale does), and
// FitTree grows them together, one size for the group
// (go-slide-creator-3871a).
const peerGroupTypeScale = shapegrid.TypeScalePeer

// phaseRoadmapBulletIndentPt is the hanging indent a "- " description line
// takes as a native bullet (pptx.BulletMarginLeft, 14pt).
const phaseRoadmapBulletIndentPt = float64(pptx.BulletMarginLeft) / types.EMUPerPoint

// phaseRoadmapDescHeightPt measures a description line by line, a bullet line
// in the width its hanging indent leaves.
func phaseRoadmapDescHeightPt(font string, widthPt float64, desc string, size float64) float64 {
	var h float64
	for _, line := range strings.Split(desc, "\n") {
		w := widthPt
		if rest, ok := strings.CutPrefix(line, "- "); ok {
			line, w = rest, widthPt-phaseRoadmapBulletIndentPt
		}
		h += sizedTextHeightPt(font, w, textParagraph{text: line, size: size})
	}
	return h
}

// phaseRoadmapFit is one step of the vertical tightening a roadmap takes when
// its rows do not fit the content area at the uniform 0.5 cm text margin.
type phaseRoadmapFit struct {
	barPad     float64 // top / bottom margin of a track bar
	topPad     float64 // air between the panels and the track block
	rowPad     float64 // top / bottom margin of the milestone row and the panels; 0 = uniform
	bandPt     float64 // band height; 0 = phaseRoadmapBandPt
	headerSize float64 // phase-name size; 0 = the resolved header size
}

// Band heights of the slimmer fit steps.
const (
	phaseRoadmapBandSlimPt  = 40.0
	phaseRoadmapBandSlimmer = 32.0
)

// phaseRoadmapFitSteps are the steps a roadmap tries, roomiest first. Air
// gives way before type: the padding of the milestone row and the panels
// (rowPadStepsPt, the steps a ruled list takes), then the track bars and the
// gap above them, then the band becomes slimmer, and only then does the phase
// name step down to the 12pt body floor — never below it, and an authored
// header size is kept. Descriptions, dates and milestones keep their size
// throughout (go-slide-creator-x1124).
func phaseRoadmapFitSteps(headerSize float64, headerAuthored bool) []phaseRoadmapFit {
	f := phaseRoadmapFit{barPad: phaseRoadmapTrackBarPadPt, topPad: phaseRoadmapTrackTopPadPt}
	steps := []phaseRoadmapFit{f}
	f.rowPad = rowPadStepsPt[0]
	steps = append(steps, f)
	f.rowPad, f.barPad = rowPadStepsPt[1], rowPadStepsPt[2]
	steps = append(steps, f)
	f.rowPad, f.topPad = rowPadStepsPt[2], phaseRoadmapTrackGapPt
	steps = append(steps, f)
	f.bandPt = phaseRoadmapBandSlimPt
	steps = append(steps, f)
	f.bandPt = phaseRoadmapBandSlimmer
	steps = append(steps, f)
	if !headerAuthored && headerSize > scaleBodyPt {
		f.headerSize = scaleBodyPt
		steps = append(steps, f)
	}
	return steps
}

// phaseRoadmapLaid is a roadmap laid out at one fit step, every row pinned in
// points.
type phaseRoadmapLaid struct {
	rows    []jsonschema.GridRowInput
	elastic bool // the panel row grows toward phaseRoadmapFillFrac (grid GrowFill)
	fit     phaseRoadmapFit
	needPt  float64 // smallest height the rows hold their text in at this step
	areaPt  float64 // height the grid may use
	panelPt float64 // the panel row's text need (0 without panels)
	barPt   float64 // one track bar (0 without tracks)
	descPt  float64 // description size the panels are set in
}

// fits reports whether the rows hold their text inside the content area.
func (t phaseRoadmapLaid) fits() bool { return t.needPt <= t.areaPt }

// layout is layoutBody with the parallel-track bars stepped up to
// phaseRoadmapTrackLeadPt where the same fit step still holds every row with
// them there: a short workstream name at 12pt in a slide-wide bar reads as a
// footnote (go-slide-creator-gt2fd).
func (b phaseRoadmapBuild) layout() phaseRoadmapLaid {
	t := b.layoutBody()
	if len(b.vals.ParallelTracks) == 0 || b.bodyAuthored || !b.ctx.growsType() || b.bodySize >= phaseRoadmapTrackLeadPt {
		return t
	}
	b.trackSize = phaseRoadmapTrackLeadPt
	if grown := b.layoutAt(t.fit, t.descPt); grown.fits() {
		return grown
	}
	return t
}

// phaseRoadmapTrackLeadPt is the size a parallel track takes when it fits.
const phaseRoadmapTrackLeadPt = scaleSubheadPt

// layoutBody lays the roadmap out at the first fit step that holds every row
// inside the content area, or at the tightest step when none does
// (PostExpandWarnings then reports what to cut). A roadmap of four phases or
// fewer first tries its descriptions at the lead size.
func (b phaseRoadmapBuild) layoutBody() phaseRoadmapLaid {
	steps := phaseRoadmapFitSteps(b.headerSize, b.headerAuthored)
	if !b.bodyAuthored && b.hasPanels && b.hasDescriptions {
		// The descriptions try the sizes the deck's type scale allows above
		// the body size, largest first: 18pt under presentation, 14pt under
		// comfortable, none under compact (go-slide-creator-byh7s).
		for _, lead := range phaseRoadmapLeadSizes(b.ctx) {
			// The phase names grow with the date ranges over the panels: one
			// bold lead per column, one size.
			fit := steps[0]
			if !b.headerAuthored && lead > b.headerSize {
				fit.headerSize = lead
			}
			if t := b.layoutAt(fit, lead); t.fits() && t.panelPt*phaseRoadmapLeadHeadroom <= t.areaPt-(t.needPt-t.panelPt) {
				return t
			}
		}
	}
	var t phaseRoadmapLaid
	for _, fit := range steps {
		if t = b.layoutAt(fit, b.bodySize); t.fits() {
			break
		}
	}
	return t
}

// phaseRoadmapLeadSizes are the description sizes above the body size a
// roadmap may try, largest first, under the deck's type scale.
func phaseRoadmapLeadSizes(ctx ExpandContext) []float64 {
	switch ctx.typeScaleMode() {
	case typeScaleCompact:
		return nil
	}
	if ctx.FitTree && deferToFit {
		// The body size is the start; the fit pass scales it.
		return nil
	}
	// A short roadmap (comfortable or presentation) tries the lead step before
	// the subhead one: the descriptions take the room instead of leaving the
	// lower half of the slide empty (road to 9/10, decision 3).
	return []float64{scaleLeadPt, phaseRoadmapLeadPt}
}

// layoutAt pins every row of the roadmap in points at one fit step: the
// milestone row, the band and the track block at their measured heights, and
// the panels at the height their tallest text needs, grown — equally — toward
// phaseRoadmapFillFrac of the content area when it has the room and some
// phase has a description to set in it (panels of date ranges alone are
// content-sized).
func (b phaseRoadmapBuild) layoutAt(fit phaseRoadmapFit, descSize float64) phaseRoadmapLaid {
	ctx := b.ctx
	_, areaH := sizingAreaPt(ctx)
	// A point in hand so rounding never over-commits the grid.
	t := phaseRoadmapLaid{fit: fit, areaPt: areaH - 1, descPt: descSize}
	var rows []jsonschema.GridRowInput
	if b.hasMilestones {
		rows = append(rows, b.milestoneRow(fit, b.milestoneSize(descSize)))
	}
	rows = append(rows, b.bandRow(fit))
	panelIdx := -1
	if b.hasPanels {
		row, need := b.panelRow(fit, descSize)
		panelIdx, t.panelPt = len(rows), need
		rows = append(rows, row)
	}
	if n := len(b.vals.Phases); len(b.vals.ParallelTracks) > 0 {
		tracks := buildPhaseRoadmapTracks(ctx, b.vals, b.accent, b.lightInk(), b.panelTone(), b.bodySize, math.Max(b.bodySize, b.trackSize), b.headerSize, fit)
		trackIdx0 := b.descIdx0 + n
		applyCellOverride(tracks.label, b.cellOverrides, trackIdx0, b.accent)
		for i, bar := range tracks.bars {
			applyCellOverride(bar, b.cellOverrides, trackIdx0+1+i, b.accent)
		}
		t.barPt = tracks.barPt
		rows = append(rows, jsonschema.GridRowInput{
			MinHeight: tracks.rowPt,
			MaxHeight: tracks.rowPt,
			Cells:     []*jsonschema.GridCellInput{{ColSpan: n, Grid: tracks.grid}},
		})
	}
	t.needPt = float64(len(rows)-1) * ctx.Gap(phaseRoadmapRowGapPt)
	for _, r := range rows {
		t.needPt += r.MinHeight
	}
	if panelIdx >= 0 && b.hasDescriptions && (!ctx.FitTree || !deferToFit) {
		// Under FitTree the boxes stay content-sized and the fit pass scales
		// them with the type, up to its panel-fill floor.
		// The panels are the one elastic row: the grid grows them toward
		// phaseRoadmapFillFrac of its bounds (GrowFill), at most
		// phaseRoadmapPanelStretch x their text need.
		rows[panelIdx].Grow = 1
		rows[panelIdx].GrowMax = math.Floor(t.panelPt * phaseRoadmapPanelStretch)
		t.elastic = true
	}
	t.rows = rows
	return t
}

// phaseRoadmapFitWarnings reports a roadmap that does not fit its content
// area at the tightest fit step, with a budget per field: each description
// that is too long is told how many characters the area holds; when the
// descriptions are not what overflows, the last track is told how many tracks
// the area has room for (go-slide-creator-x1124).
func phaseRoadmapFitWarnings(b phaseRoadmapBuild) []string {
	t := b.layout()
	if t.fits() {
		return nil
	}
	vals := b.vals
	n, k := len(vals.Phases), len(vals.ParallelTracks)
	beside := ""
	switch {
	case k == 1:
		beside = "1 parallel track"
	case k > 1:
		beside = fmt.Sprintf("%d parallel tracks", k)
	}
	drop := "drop a parallel track"
	if b.hasMilestones {
		if k == 0 {
			beside, drop = "the milestone row", "drop the milestones"
		} else {
			beside += " and the milestone row"
			drop += " or the milestones"
		}
	}
	if beside == "" {
		drop = "use fewer phases"
	} else {
		beside = "beside " + beside + " "
	}

	// Height the descriptions may take with every other row as it is.
	textW := b.colWPt() - 2*defaultShapeInsetLRPt
	lineH := shapegrid.EffectiveTextSizePt(t.descPt) * contentLineHeight
	margin := 2*defaultShapeInsetTBPt - rowPadTrimPt(t.fit.rowPad)
	dateH := 0.0
	for _, p := range vals.Phases {
		if p.DateLabel != "" {
			dateH = math.Max(dateH, phaseRoadmapDateGapPt+sizedTextHeightPt(b.ctx.Theme.BodyFont, textW, textParagraph{text: p.DateLabel, size: b.dateSize(t.fit, t.descPt), bold: true}))
		}
	}
	lines := int(math.Floor((t.areaPt - (t.needPt - t.panelPt) - margin - dateH) / lineH))
	var warnings []string
	if lines >= 1 {
		for i, p := range vals.Phases {
			budget := phaseRoadmapLineBudget(b.ctx.Theme.BodyFont, p.Description, t.descPt, textW, lines)
			if budget <= 0 || runeLen(p.Description) <= budget {
				continue
			}
			warnings = append(warnings, fmt.Sprintf("%s: phase-roadmap phases[%d].description is %d characters; %sthis content area (%.0fpt high) holds about %d description characters per phase (%s) — shorten the description, or %s",
				ErrCodeBodyTooLong, i, runeLen(p.Description), beside, t.areaPt, budget, countNoun(lines, "line"), drop))
		}
	}
	if len(warnings) > 0 {
		return warnings
	}
	if k == 0 {
		return []string{fmt.Sprintf("%s: phase-roadmap phases[%d]: %d phases %sneed about %.0fpt but the content area is %.0fpt high — shorten the names and descriptions, %s, or free height on the slide",
			ErrCodeBodyTooLong, n-1, n, beside, t.needPt, t.areaPt, drop)}
	}
	room := k - int(math.Ceil((t.needPt-t.areaPt)/(t.barPt+b.ctx.Gap(phaseRoadmapTrackGapPt))))
	advice := fmt.Sprintf("has room for %s", countNoun(max(room, 0), "track"))
	if room < 1 {
		advice = "has no room for a track block"
	}
	return []string{fmt.Sprintf("%s: phase-roadmap parallel_tracks[%d]: %d phases with %s need about %.0fpt but the content area is %.0fpt high and %s — %s, shorten the descriptions, or free height on the slide",
		ErrCodeBodyTooLong, k-1, n, strings.TrimSuffix(strings.TrimPrefix(beside, "beside "), " "), t.needPt, t.areaPt, advice, drop)}
}

// countNoun is "1 line" / "3 lines".
func countNoun(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}

// phaseRoadmapLineBudget is how many characters of desc (cut at a word) wrap
// to at most lines lines in a widthPt-wide text area, rounded down to 5; the
// whole length when it already fits.
func phaseRoadmapLineBudget(font, desc string, size, widthPt float64, lines int) int {
	if phaseRoadmapDescLines(font, widthPt, desc, size) <= lines {
		return runeLen(desc)
	}
	words := strings.Fields(strings.ReplaceAll(desc, "\n", " "))
	fit := 0
	for i := 1; i <= len(words); i++ {
		head := strings.Join(words[:i], " ")
		if measuredLines(head, font, false, shapegrid.EffectiveTextSizePt(size), widthPt) > lines {
			break
		}
		fit = runeLen(head)
	}
	return fit / 5 * 5
}

// phaseRoadmapDescLines counts a description's wrapped lines, a bullet line in
// the width its hanging indent leaves.
func phaseRoadmapDescLines(font string, widthPt float64, desc string, size float64) int {
	eff := shapegrid.EffectiveTextSizePt(size)
	return int(math.Round(phaseRoadmapDescHeightPt(font, widthPt, desc, size) / (eff * contentLineHeight)))
}

// withRowPad returns text with its top and bottom margins set to padPt; 0
// (or the uniform margin) leaves the text unchanged.
func withRowPad(text json.RawMessage, padPt float64) json.RawMessage {
	top, bottom := rowPadInsets(padPt, 0)
	if top == nil {
		return text
	}
	return setTextFields(text, map[string]any{"inset_top": *top, "inset_bottom": *bottom})
}

// phaseRoadmapDerivedMarksMax is the most deadline marks a roadmap derives:
// one date the plan turns on, and a second at most.
const phaseRoadmapDerivedMarksMax = 2

// withDerivedDeadlineMilestones marks the phase whose description names a
// dated freeze, deadline, decision, go-live or gate with that date as its
// milestone, so the plan's turning point stands on the band without being
// authored. A roadmap with any milestone of its own is left as written; the
// values are copied, never edited in place.
func withDerivedDeadlineMilestones(vals *PhaseRoadmapValues) (*PhaseRoadmapValues, map[int]bool) {
	for _, p := range vals.Phases {
		if p.Milestone != "" {
			return vals, nil
		}
	}
	var phases []PhaseRoadmapPhase
	var ends map[int]bool
	marks := 0
	for i, p := range vals.Phases {
		if marks == phaseRoadmapDerivedMarksMax {
			break
		}
		label, ok := deadlineMarkLabel(p.Description)
		if !ok || len([]rune(label)) > PhaseRoadmapMilestoneMax {
			continue
		}
		if phases == nil {
			phases = append([]PhaseRoadmapPhase(nil), vals.Phases...)
			ends = map[int]bool{}
		}
		phases[i].Milestone = label
		// The date the phase works toward ("go-live before the 1 October
		// freeze") falls at its end; one it follows ("after the freeze")
		// at its start.
		ends[i] = !deadlineMarkAfter(p.Description)
		marks++
	}
	if phases == nil {
		return vals, nil
	}
	out := *vals
	out.Phases = phases
	return &out, ends
}

// milestoneSize is the milestone label's size: the caption step an author's
// milestone has always had, or, for a mark the engine derived, the size of
// the panel text under it, so a drawn mark reads like the rest of the slide.
func (b phaseRoadmapBuild) milestoneSize(descSize float64) float64 {
	if b.derivedMarks {
		return math.Max(math.Max(b.bodySize, scaleBodyPt), descSize)
	}
	return b.bodySize
}
