package generator

import (
	"fmt"
	"log/slog"
	"strconv"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/slidepath"
	"github.com/sebahrens/json2pptx/internal/types"
	"strings"
)

// The bounded native-diagram adapter (go-slide-creator-3grgs).
//
// Every native diagram builder already takes a rectangle and a shape-ID base;
// none of them needs a placeholder. What tied them to body placeholders was
// the dispatch: twelve process*NativeShapes functions each read the
// placeholder's bounds, parsed the spec and registered an insert, and only
// SWOT and five forces had a second, grid-cell copy of that work. This file
// is the one seam both placements now share. layoutNativeDiagram parses a
// spec and lays it out in a rectangle; renderNativeInsert emits the group at a
// shape-ID base; nativeInsertShapeIDs says how many IDs that group consumes.
// The placeholder path feeds it the placeholder's bounds, the shape_grid /
// compose path the cell's — so a native diagram renders the same labels,
// values, fills and fonts wherever it sits.

// nativeDiagramEnv is the template context the native builders read.
type nativeDiagramEnv struct {
	fontName        string
	themeColors     []types.ThemeColor
	semanticAccents map[string]string
	// dark holds the dark-page rules of the slide's layout, nil on a light page.
	dark *patterns.DarkCanvas
}

// nativeDiagramSite locates the authored diagram for the findings layout
// emits: the 0-based slide index and the diagram's JSON pointer.
type nativeDiagramSite struct {
	slideIndex int
	path       string
}

// nativeDiagramLayout is a native diagram laid out in a rectangle.
type nativeDiagramLayout struct {
	// insert carries the parsed panels, the mode flags and the (possibly
	// content-sized) bounds. placeholderIdx, altText and contentPath are the
	// caller's to fill.
	insert panelShapeInsert
	// panelLayout is the panel-family layout mode ("columns", "rows",
	// "stat_cards", "stylish_panels"), or "" for every other type. Panel
	// icons are overlaid per card in this mode's geometry.
	panelLayout string
	// findings and warnings are what laying the diagram out discovered
	// (a sparse framework, shortened heatmap labels, dropped KPI metrics).
	findings []patterns.FitFinding
	warnings []string
}

// nativeLayoutCount summarises the layout for the registration log.
func (l nativeDiagramLayout) logAttrs() []any {
	b := l.insert.bounds
	return []any{
		"type", l.insert.diagramType,
		"panels", len(l.insert.panels),
		"bounds", fmt.Sprintf("%dx%d+%d+%d", b.Width, b.Height, b.X, b.Y),
	}
}

// layoutNativeDiagram parses spec and lays it out in bounds with the native
// builders' own sizing rules. It is the single bounded adapter shared by the
// placeholder and the shape_grid / compose dispatch. An error means the spec
// has no native renderer or carries nothing to draw.
func layoutNativeDiagram(spec *types.DiagramSpec, bounds types.BoundingBox, env nativeDiagramEnv, site nativeDiagramSite) (nativeDiagramLayout, error) { //nolint:gocognit,gocyclo // one case per native type
	var out nativeDiagramLayout
	if spec == nil {
		return out, fmt.Errorf("no diagram spec")
	}
	// A key the builder does not read would leave its text off the slide
	// (go-slide-creator-hdx2l): refuse it rather than draw empty labels.
	if err := ValidateNativeDiagramData(spec); err != nil {
		return out, err
	}
	ins := panelShapeInsert{bounds: bounds, diagramType: spec.Type}
	// The shared surface style, resolved against this template: the default
	// card of a taxonomy framework is neutral with an accent title that reads.
	ins.authoredTints = authoredTaxonomyColors(spec)
	surface := nativeSurface{colors: env.themeColors}
	card := func(titleSize int) func(int) taxonomyTint {
		tint := surface.cardTint(titleSize)
		return func(int) taxonomyTint { return tint }
	}
	fit := func(kind string, panels []nativePanelData, meta houseDiagramMeta) {
		var f *patterns.FitFinding
		ins.bounds, f = fitNativeFrameworkAt(kind, ins.bounds, panels, meta, env.fontName, site)
		if f != nil {
			out.findings = append(out.findings, *f)
		}
	}

	switch {
	case isPanelNativeLayout(spec):
		panels, err := panelLayoutPanels(spec)
		if err != nil {
			return out, err
		}
		mode := panelLayoutMode(spec)
		ins.panels = panels
		switch mode {
		case "rows":
			ins.kind = nativeKindRows
		case "stat_cards":
			ins.kind = nativeKindStatCards
		case "stylish_panels":
			ins.kind = nativeKindStylishPanels
		}
		out.panelLayout = mode

	case isSWOTDiagram(spec):
		ins.panels = swotPanels(spec)
		ins.kind = nativeKindSWOT
		ins.taxonomyTints = taxonomyPalette(spec, 4, swotTonalTints(surface))
		fit("swot", ins.panels, houseDiagramMeta{})

	case isPESTELDiagram(spec):
		// Supports a "segments" array or individual political/economic/...
		// keys (see parsePESTELSegments).
		ins.panels = parsePESTELSegments(spec.Data)
		if len(ins.panels) == 0 {
			return out, fmt.Errorf("pestel: no segments parsed")
		}
		ins.kind = nativeKindPESTEL
		open := surface.openTint(pestelHeaderFontSize, false)
		ins.taxonomyTints = taxonomyPalette(spec, len(pestelSegmentColors), func(int) taxonomyTint { return open })
		fit("pestel", ins.panels, houseDiagramMeta{})
		// A grid that cannot hold its bullets at 12pt says what a segment holds.
		if !layoutPESTEL(ins.panels, ins.bounds, env.fontName).fits {
			budget := pestelFitBudget(ins.panels, ins.bounds, env.fontName)
			ins.fitBudget = &budget
		}

	case isNineBoxDiagram(spec):
		ins.panels = nineBoxPanels(spec)
		ins.kind = nativeKindNineBox
		ins.nineBoxTints = nineBoxLadderTints(surface)
		// A grid that cannot hold its names at 12pt says what a cell holds.
		if !layoutNineBox(ins.panels, bounds, ins.nineBoxTints, env).fits {
			budget := nineBoxFitBudget(ins.panels, bounds, ins.nineBoxTints, env)
			ins.fitBudget = &budget
		}

	case isValueChainDiagram(spec):
		panels, meta := parseValueChainData(spec.Data)
		if len(panels) == 0 {
			return out, fmt.Errorf("value_chain: no activities parsed")
		}
		ins.panels = panels
		ins.kind = nativeKindValueChain
		ins.valueChainMeta = meta
		// A chain that cannot hold its items at 12pt says what a chevron holds.
		if !layoutValueChain(panels, bounds, meta, env.fontName).fits {
			budget := valueChainFitBudget(panels, bounds, meta, env.fontName)
			ins.fitBudget = &budget
		}

	case isKPIDashboardDiagram(spec):
		// Accepts a "metrics" or "kpis" key.
		metrics := parseKPIMetrics(spec.Data)
		if len(metrics) == 0 {
			return out, fmt.Errorf("kpi_dashboard: no metrics found")
		}
		// Enforce the documented capacity instead of silently accepting any count.
		if len(metrics) > kpiMaxMetrics {
			dropped := len(metrics) - kpiMaxMetrics
			reason := fmt.Sprintf(
				"kpi_dashboard holds at most %d metrics (declared max_nodes); %d of %d were dropped — split across two slides",
				kpiMaxMetrics, dropped, len(metrics))
			out.findings = append(out.findings, patterns.ContentDropped(
				site.path, fmt.Sprintf("%d kpi_dashboard metrics", dropped), reason))
			out.warnings = append(out.warnings, reason)
			metrics = metrics[:kpiMaxMetrics]
		}
		for _, m := range metrics {
			ins.panels = append(ins.panels, nativePanelData{
				title:     m.label,
				value:     m.displayValue(),
				body:      buildKPIDeltaText(m.delta, m.trend), // delta with trend arrow prefix
				deltaTone: m.deltaTone(),
			})
		}
		ins.kind = nativeKindKPIDashboard
		fit("kpi_dashboard", ins.panels, houseDiagramMeta{})

	case isPortersFiveForcesDiagram(spec):
		ins.panels = porterPanels(spec)
		if len(ins.panels) == 0 {
			return out, fmt.Errorf("porters_five_forces: no forces parsed")
		}
		ins.kind = nativeKindPortersFive
		// A cross that cannot hold its text at 12pt says what it can hold.
		if forces := porterForcesFromPanels(ins.panels); !layoutPorter(forces, bounds, env).fits {
			budget := porterFitBudget(forces, bounds, env)
			ins.fitBudget = &budget
		}

	case isBMCDiagram(spec):
		ins.panels = bmcPanels(spec)
		if ignored := BMCIgnoredKeys(spec.Data); len(ignored) > 0 {
			slog.Warn("native bmc: data keys are not canvas sections and are not drawn",
				"path", site.path, "keys", ignored)
		}
		ins.kind = nativeKindBMC
		// A canvas that cannot hold its bullets at 12pt says what it holds.
		if !bmcLayoutCells(ins.panels, bounds, env.fontName).fits {
			budget := bmcFitBudget(ins.panels, bounds, env.fontName)
			ins.fitBudget = &budget
		}
		ins.taxonomyTints = taxonomyPalette(spec, len(bmcSectionOrder), card(bmcHeaderFontSize))

	case isProcessFlowDiagram(spec):
		steps, connections, direction := parseProcessFlowDiagramData(spec.Data)
		if len(steps) == 0 {
			return out, fmt.Errorf("process_flow: no steps parsed")
		}
		// Steps and connections ride in the panel list; a connection is
		// marked by a "conn:" prefix in value.
		for _, s := range steps {
			ins.panels = append(ins.panels, nativePanelData{
				title: s.label,
				body:  s.description,
				value: fmt.Sprintf("%s:%s", s.stepType, s.id),
			})
		}
		for _, c := range connections {
			ins.panels = append(ins.panels, nativePanelData{
				title: c.label,
				value: fmt.Sprintf("conn:%s:%s:%s", c.from, c.to, c.style),
			})
		}
		ins.kind = nativeKindProcessFlow
		ins.processFlowMeta = processFlowMeta{
			themeColors:     env.themeColors,
			fontName:        env.fontName,
			stepCount:       len(steps),
			connectionCount: len(connections),
			direction:       direction,
		}

	case isHeatmapDiagram(spec):
		parsed, err := parseHeatmapData(spec.Data)
		if err != nil {
			return out, fmt.Errorf("heatmap: %w", err)
		}
		if len(parsed.values) == 0 || len(parsed.values[0]) == 0 {
			return out, fmt.Errorf("heatmap: empty values grid")
		}
		numRows, numCols := len(parsed.values), len(parsed.values[0])
		// Labels are measured against the boxes they will actually be drawn
		// into before the meta is encoded (go-slide-creator-3rkpt).
		if shortened := fitHeatmapLabels(&parsed, bounds); shortened > 0 {
			if f := heatmapLabelFinding(numRows, numCols, shortened, site.path); f != nil {
				out.findings = append(out.findings, *f)
			}
			slog.Warn("native heatmap shapes: labels shortened to fit",
				"path", site.path, "rows", numRows, "cols", numCols, "labels", shortened)
		}
		// Panel 0 is the metadata; panels 1..N are the cells, row-major,
		// each value encoded as its title.
		ins.panels = append(ins.panels, nativePanelData{title: "__heatmap_meta__", body: encodeHeatmapMeta(parsed)})
		for row := 0; row < numRows; row++ {
			for col := 0; col < numCols; col++ {
				v := 0.0
				if col < len(parsed.values[row]) {
					v = parsed.values[row][col]
				}
				ins.panels = append(ins.panels, nativePanelData{title: formatHeatmapVal(v)})
			}
		}
		ins.kind = nativeKindHeatmap
		ins.heatmapMeta = heatmapMeta{numRows: numRows, numCols: numCols, colorScale: parsed.colorScale}

	case isPyramidDiagram(spec):
		panels, err := pyramidPanels(spec)
		if err != nil {
			return out, fmt.Errorf("pyramid: %w", err)
		}
		if len(panels) == 0 {
			return out, fmt.Errorf("pyramid: no levels parsed")
		}
		ins.panels = panels
		ins.kind = nativeKindPyramid
		// A pyramid that cannot hold its tiers at 12pt says how many it holds.
		if _, _, _, fits := pyramidLevelLayout(panels, bounds, pyramidMeasureFont(env.fontName)); !fits {
			budget := pyramidFitBudget(bounds, env.fontName)
			ins.fitBudget = &budget
		}

	case isHouseDiagram(spec):
		panels, meta := parseHouseDiagramNativeData(spec.Data)
		if len(panels) == 0 {
			return out, fmt.Errorf("house_diagram: no panels parsed")
		}
		ins.panels = panels
		ins.kind = nativeKindHouseDiagram
		ins.houseDiagramMeta = meta
		fit("house_diagram", panels, meta)

	default:
		return out, fmt.Errorf("diagram type %q has no native renderer", spec.Type)
	}

	out.insert = ins
	return out, nil
}

// panelLayoutPanels parses a panel-family spec's "panels" list, resolving
// each optional icon into native SVG markup (bundled name, inline svg_data,
// or data URI). Icons are embedded as asvg:svgBlip overlays, never rasterized.
func panelLayoutPanels(spec *types.DiagramSpec) ([]nativePanelData, error) {
	panelsRaw, ok := spec.Data["panels"].([]any)
	if !ok {
		return nil, fmt.Errorf("%s: missing or invalid 'panels' data", spec.Type)
	}
	iconDefaultFill := panelIconDefaultFill(panelLayoutMode(spec))
	var panels []nativePanelData
	for _, item := range panelsRaw {
		m, ok := item.(map[string]any)
		if !ok {
			continue
		}
		panel := nativePanelData{}
		if title, ok := m["title"].(string); ok {
			panel.title = title
		}
		if value, ok := m["value"].(string); ok {
			panel.value = value
		}
		if body, ok := m["body"].(string); ok {
			panel.body = body
		}
		if icon, ok := m["icon"]; ok {
			if svg, alt, skip := resolvePanelIcon(icon, iconDefaultFill); len(svg) > 0 {
				panel.iconSVG = svg
				panel.iconAlt = alt
			} else if skip != "" {
				slog.Warn("panel native shapes: icon not embedded", "type", spec.Type, "reason", skip)
			}
		}
		panels = append(panels, panel)
	}
	if len(panels) == 0 {
		return nil, fmt.Errorf("%s: no panels parsed", spec.Type)
	}
	return panels, nil
}

// fitNativeFrameworkAt sizes a framework to its measured text while retaining
// the authored width and hanging the result from the region top. SWOT and
// PESTEL are the slide's exhibit: their cells share the whole region, and the
// writer grows the type when the text leaves room for it
// (go-slide-creator-2ul0b). Dense frameworks keep their original geometry. A sparse finding describes the
// remaining lack of content, rather than suggesting a shape-grid-only repair
// for a diagram.
func fitNativeFrameworkAt(kind string, bounds types.BoundingBox, panels []nativePanelData, meta houseDiagramMeta, fontName string, site nativeDiagramSite) (types.BoundingBox, *patterns.FitFinding) {
	if bounds.Width <= 0 || bounds.Height <= 0 || len(panels) == 0 {
		return bounds, nil
	}
	size := nativeFrameworkSize(kind, bounds, panels, meta, fontName)
	if size.box <= 0 {
		return bounds, nil
	}
	f := DetectSparseLayout(SparseLayoutInput{
		SlideIndex: site.slideIndex, Path: site.path,
		BoundsHeightEMU: bounds.Height, ContentHeightEMU: size.ink, AreaMeasured: size.ink == 0,
	})
	if f != nil {
		f.Pattern = kind
		f.Message = fmt.Sprintf("%s diagram text occupies %.0f%% of its allocated height; add supporting detail or use a smaller diagram region", kind, 100*float64(size.ink)/float64(bounds.Height))
		f.Fix = &patterns.FixSuggestion{Kind: "add_detail_or_resize", Params: map[string]any{
			"diagram_type": kind, "content_height": size.ink, "bounds_height": bounds.Height,
		}}
	}
	if kind == "swot" || kind == "pestel" {
		return bounds, f
	}
	return fitBoundsToFramework(bounds, size), f
}

// nativeKind says which native diagram a panelShapeInsert draws. The zero
// value is the plain column-panel layout.
type nativeKind string

const (
	nativeKindColumns       nativeKind = ""
	nativeKindRows          nativeKind = "rows"
	nativeKindStatCards     nativeKind = "stat_cards"
	nativeKindStylishPanels nativeKind = "stylish_panels"
	nativeKindSWOT          nativeKind = "swot"
	nativeKindPESTEL        nativeKind = "pestel"
	nativeKindNineBox       nativeKind = "nine_box"
	nativeKindValueChain    nativeKind = "value_chain"
	nativeKindKPIDashboard  nativeKind = "kpi_dashboard"
	nativeKindPortersFive   nativeKind = "porters_five_forces"
	nativeKindBMC           nativeKind = "bmc"
	nativeKindProcessFlow   nativeKind = "process_flow"
	nativeKindHeatmap       nativeKind = "heatmap"
	nativeKindPyramid       nativeKind = "pyramid"
	nativeKindHouseDiagram  nativeKind = "house_diagram"
)

// nativeKindBuilder is how one native kind renders and how many shape IDs its
// group consumes (the group plus its children).
type nativeKindBuilder struct {
	render   func(ins *panelShapeInsert, base uint32, env nativeDiagramEnv, surface nativeSurface) string
	shapeIDs func(ins *panelShapeInsert) uint32
}

// nativeKindBuilders is the one table a new native diagram adds an entry to
// (alongside its parse case in layoutNativeDiagram).
var nativeKindBuilders = map[nativeKind]nativeKindBuilder{
	nativeKindColumns: {
		render: func(ins *panelShapeInsert, base uint32, env nativeDiagramEnv, surface nativeSurface) string {
			return generatePanelGroupXML(ins.panels, ins.bounds, base, env.fontName, surface)
		},
		// 1 (group) + N×2 (header + body), which covers SWOT too.
		shapeIDs: func(ins *panelShapeInsert) uint32 { return uint32(len(ins.panels)*2 + 1) },
	},
	nativeKindRows: {
		render: func(ins *panelShapeInsert, base uint32, _ nativeDiagramEnv, surface nativeSurface) string {
			return generatePanelRowsGroupXML(ins.panels, ins.bounds, base, surface)
		},
		shapeIDs: func(ins *panelShapeInsert) uint32 { return uint32(len(ins.panels)*2 + 1) },
	},
	nativeKindStatCards: {
		render: func(ins *panelShapeInsert, base uint32, env nativeDiagramEnv, surface nativeSurface) string {
			return generateStatCardsGroupXML(ins.panels, ins.bounds, base, env.fontName, surface)
		},
		// 1 (group) + N×1 (single rect per card)
		shapeIDs: func(ins *panelShapeInsert) uint32 { return uint32(len(ins.panels) + 1) },
	},
	nativeKindStylishPanels: {
		render: func(ins *panelShapeInsert, base uint32, _ nativeDiagramEnv, _ nativeSurface) string {
			return generateStylishPanelsGroupXML(ins.panels, ins.bounds, base)
		},
		// N accents + N bodies + 1 ribbon + N headers + 1 group
		shapeIDs: func(ins *panelShapeInsert) uint32 { return stylishPanelsEstimateShapeCount(ins.panels) },
	},
	nativeKindSWOT: {
		render: func(ins *panelShapeInsert, base uint32, env nativeDiagramEnv, _ nativeSurface) string {
			return generateSWOTGroupXML(ins.panels, ins.bounds, base, ins.taxonomyTints, env.fontName)
		},
		shapeIDs: func(ins *panelShapeInsert) uint32 { return uint32(len(ins.panels)*2 + 1) },
	},
	nativeKindPESTEL: {
		render: func(ins *panelShapeInsert, base uint32, env nativeDiagramEnv, _ nativeSurface) string {
			return generatePESTELGroupXML(ins.panels, ins.bounds, base, ins.taxonomyTints, env.fontName)
		},
		// 1 (group) + N×(header + body + one further bullet column + rule)
		shapeIDs: func(ins *panelShapeInsert) uint32 { return uint32(len(ins.panels)*4 + 1) },
	},
	nativeKindNineBox: {
		render: func(ins *panelShapeInsert, base uint32, env nativeDiagramEnv, _ nativeSurface) string {
			return generateNineBoxGroupXML(ins.panels, ins.bounds, base, ins.nineBoxTints, env)
		},
		// 1 (group) + 9×(label + body + 2 further name columns) + 10 axis
		// shapes (2 lines, 2 titles, 6 tick labels)
		shapeIDs: func(*panelShapeInsert) uint32 { return 47 },
	},
	nativeKindValueChain: {
		render: func(ins *panelShapeInsert, base uint32, env nativeDiagramEnv, surface nativeSurface) string {
			return generateValueChainGroupXML(ins.panels, ins.bounds, base, ins.valueChainMeta, surface, env.fontName)
		},
		shapeIDs: func(ins *panelShapeInsert) uint32 {
			// 1 (group) + N support bars + N primary chevrons + 1 margin (optional)
			n := uint32(ins.valueChainMeta.supportCount + ins.valueChainMeta.primaryCount + 1)
			if ins.valueChainMeta.marginLabel != "" {
				n++
			}
			return n
		},
	},
	nativeKindKPIDashboard: {
		render: func(ins *panelShapeInsert, base uint32, _ nativeDiagramEnv, surface nativeSurface) string {
			return generateKPIDashboardGroupXML(ins.panels, ins.bounds, base, surface)
		},
		// 1 (group) + N metrics + up to N-1 dividers
		shapeIDs: func(ins *panelShapeInsert) uint32 { return uint32(2 * len(ins.panels)) },
	},
	nativeKindPortersFive: {
		render: func(ins *panelShapeInsert, base uint32, env nativeDiagramEnv, _ nativeSurface) string {
			return generatePortersFiveGroupXML(ins.panels, ins.bounds, base, env)
		},
		// 1 (group) + 5 force boxes + 2 band factor columns + 4 connectors
		shapeIDs: func(*panelShapeInsert) uint32 { return 12 },
	},
	nativeKindBMC: {
		render: func(ins *panelShapeInsert, base uint32, env nativeDiagramEnv, _ nativeSurface) string {
			return generateBMCGroupXML(ins.panels, ins.bounds, base, ins.taxonomyTints, env.fontName)
		},
		// 1 (group) + 9×2 (header+body per cell) + 2 further bullet columns
		// (one per bottom cell)
		shapeIDs: func(*panelShapeInsert) uint32 { return 21 },
	},
	nativeKindProcessFlow: {
		render: func(ins *panelShapeInsert, base uint32, _ nativeDiagramEnv, _ nativeSurface) string {
			return generateProcessFlowGroupXML(ins.panels, ins.bounds, base, ins.processFlowMeta)
		},
		// 1 (group) + N steps + M connectors + L labels
		shapeIDs: func(ins *panelShapeInsert) uint32 { return pfEstimateShapeCount(ins.panels) },
	},
	nativeKindHeatmap: {
		render: func(ins *panelShapeInsert, base uint32, env nativeDiagramEnv, _ nativeSurface) string {
			return generateHeatmapGroupXML(ins.panels, ins.bounds, base, ins.heatmapMeta, env.themeColors, env.semanticAccents)
		},
		shapeIDs: func(ins *panelShapeInsert) uint32 {
			// 1 (group) + R*C cells + R row labels + C col labels
			m := ins.heatmapMeta
			return uint32(m.numRows*m.numCols + m.numRows + m.numCols + 1)
		},
	},
	nativeKindPyramid: {
		render: func(ins *panelShapeInsert, base uint32, env nativeDiagramEnv, _ nativeSurface) string {
			return generatePyramidGroupXML(ins.panels, ins.bounds, base, env.fontName, env.themeColors...)
		},
		// 1 (group) + N level shapes
		shapeIDs: func(ins *panelShapeInsert) uint32 { return pyramidEstimateShapeCount(ins.panels) },
	},
	nativeKindHouseDiagram: {
		render: func(ins *panelShapeInsert, base uint32, env nativeDiagramEnv, _ nativeSurface) string {
			return generateHouseDiagramGroupXML(ins.panels, ins.bounds, base, ins.houseDiagramMeta, env)
		},
		// 1 (group) + one shape per panel + one accent rule per pillar
		shapeIDs: func(ins *panelShapeInsert) uint32 { return houseDiagramEstimateShapeCount(ins.panels) },
	},
}

// nativeBuilderFor is the builder for ins's kind; an unknown kind draws as
// column panels.
func nativeBuilderFor(ins *panelShapeInsert) nativeKindBuilder {
	if b, ok := nativeKindBuilders[ins.kind]; ok {
		return b
	}
	return nativeKindBuilders[nativeKindColumns]
}

// renderNativeInsert emits ins as one <p:grpSp> whose shape IDs start at base
// and stay below base+nativeInsertShapeIDs(ins). The group carries no
// description; callers apply the alt text.
func renderNativeInsert(ins *panelShapeInsert, base uint32, env nativeDiagramEnv) string {
	if ins.fallbackLabel != "" {
		return nativeMediaPlaceholderXML(ins, base, env.fontName)
	}
	surface := nativeSurface{colors: env.themeColors, authored: ins.authoredTints}
	return darkenNativeXML(neutraliseNativeSurfaces(nativeBuilderFor(ins).render(ins, base, env, surface), env.themeColors), env.dark)
}

// nativeInsertShapeIDs is how many consecutive shape IDs renderNativeInsert
// consumes for ins: the group plus its children.
func nativeInsertShapeIDs(ins *panelShapeInsert) uint32 {
	return nativeBuilderFor(ins).shapeIDs(ins)
}

// nativeInsertIDSpan is how many shape IDs from base the rendered group xml
// actually occupies: the larger of the builder's estimate and the highest
// cNvPr id it wrote. A few builders skip or add IDs past their estimate (the
// heatmap's colour scale, the gaps stat cards and rows leave), and a span
// shorter than the IDs drawn lets the next group reuse them.
func nativeInsertIDSpan(ins *panelShapeInsert, xml string, base uint32) uint32 {
	n := nativeInsertShapeIDs(ins)
	for _, m := range renderedShapeIDRE.FindAllStringSubmatch(xml, -1) {
		id, err := strconv.ParseUint(m[1], 10, 32)
		if err != nil || uint32(id) < base {
			continue
		}
		if span := uint32(id) - base + 1; span > n {
			n = span
		}
	}
	return n
}

// processNativeDiagramShapes lays a native diagram out in the placeholder it
// targets and registers the group that replaces that placeholder. The group
// XML itself is generated in finalizePanelGroupXML, once shape IDs are known.
func (ctx *singlePassContext) processNativeDiagramShapes(slideNum, contentIdx int, item ContentItem, shapeIdx int) {
	spec, ok := item.Value.(*types.DiagramSpec)
	if !ok {
		slog.Warn("native diagram shapes: invalid diagram spec", "slide", slideNum)
		return
	}
	if ctx.themeOverride != nil && isPortersFiveForcesDiagram(spec) {
		slog.Warn("porters native shapes: themeOverride is set but scheme color refs won't reflect overrides",
			"slide", slideNum)
	}

	slide := ctx.templateSlideData[slideNum]
	shape := &slide.CommonSlideData.ShapeTree.Shapes[shapeIdx]
	bounds := getPlaceholderBounds(shape, nil)
	// A poster or an oversize canvas lays the diagram out in the reference
	// frame and scales the group it writes (go-slide-creator-8gvch).
	frame := ctx.slideFrameScale()
	if frame != 1 {
		bounds = types.BoundingBox{X: frameDiv(bounds.X, frame), Y: frameDiv(bounds.Y, frame), Width: frameDiv(bounds.Width, frame), Height: frameDiv(bounds.Height, frame)}
	}

	layout, err := layoutNativeDiagram(spec, bounds, ctx.nativeDiagramEnv(slideNum), nativeDiagramSite{
		slideIndex: slideNum - 1,
		path:       slidepath.ContentIndex(slideNum-1, contentIdx),
	})
	if err != nil {
		slog.Warn("native diagram shapes: not rendered", "slide", slideNum, "error", err)
		ctx.warnings = append(ctx.warnings, fmt.Sprintf("slide %d: diagram not rendered: %v", slideNum, err))
		return
	}
	for _, f := range layout.findings {
		ctx.emitFitFinding(f)
	}
	for _, w := range layout.warnings {
		ctx.warnings = append(ctx.warnings, fmt.Sprintf("slide %d: %s", slideNum, w))
	}
	slog.Info("native diagram shapes: registered", append([]any{"slide", slideNum}, layout.logAttrs()...)...)

	ins := layout.insert
	ins.frame = frame
	ins.altText = diagramAltText(item)
	ins.placeholderIdx = shapeIdx
	ctx.panelShapeInserts[slideNum] = append(ctx.panelShapeInserts[slideNum], ins)

	// Panel icons are native SVG overlays (asvg:svgBlip) positioned over each
	// card. Registered here (not in the deferred group-XML pass) because the
	// card geometry is derived from the bounds, which are known now.
	if layout.panelLayout != "" {
		ctx.registerPanelIconInserts(slideNum, layout.panelLayout, ins.bounds, ins.panels, frame)
	}
}

// nativeDiagramEnv is the environment for native diagram geometry on the
// numbered slide: that slide's layout theme.
func (ctx *singlePassContext) nativeDiagramEnv(slideNum int) nativeDiagramEnv {
	theme := ctx.themeForSlide(slideNum)
	return nativeDiagramEnv{
		fontName:        theme.bodyFont,
		themeColors:     theme.colors,
		semanticAccents: ctx.semanticAccents,
		dark:            ctx.darkCanvasForSlide(slideNum),
	}
}

func nativeMediaPlaceholderXML(ins *panelShapeInsert, id uint32, font string) string {
	paras := []pptx.Paragraph{}
	for _, text := range strings.Split(ins.fallbackLabel, "\n") {
		paras = append(paras, pptx.Paragraph{Align: "ctr", NoBullet: true, Runs: []pptx.Run{{Text: text, FontFamily: "+mn-lt", FontSize: 1400, Color: pptx.SchemeFill("dk2")}}})
	}
	xml, err := pptx.GenerateShape(pptx.ShapeOptions{ID: id, Name: "Media unavailable", Bounds: pptx.RectEmu{X: ins.bounds.X, Y: ins.bounds.Y, CX: ins.bounds.Width, CY: ins.bounds.Height}, Geometry: pptx.GeomRect, Fill: pptx.SchemeFill("lt2"), Line: pptx.NoLine(), Text: &pptx.TextBody{Anchor: "ctr", Wrap: "square", AutoFit: "normAutofit", ThemeFonts: pptx.ThemeFonts{Minor: font}, Paragraphs: paras}})
	if err != nil {
		return ""
	}
	return string(xml)
}

// nativeShapeXML renders one shape; on a generation error it logs msg and
// returns "" so the diagram drops that shape rather than failing.
func nativeShapeXML(msg string, opts pptx.ShapeOptions) string {
	b, err := pptx.GenerateShape(opts)
	if err != nil {
		slog.Warn(msg, "name", opts.Name, "error", err)
		return ""
	}
	return string(b)
}

// nativeGroupXML renders one group; on a generation error it logs msg and
// returns "".
func nativeGroupXML(msg string, opts pptx.GroupOptions) string {
	b, err := pptx.GenerateGroup(opts)
	if err != nil {
		slog.Warn(msg, "name", opts.Name, "error", err)
		return ""
	}
	return string(b)
}

// nativeHeaderText is the text body of a diagram header band: one bold,
// centred-anchor title in the tint's title ink, with the given insets.
func nativeHeaderText(title string, fontSize int, insets [4]int64, tint taxonomyTint) pptx.TextBody {
	return pptx.TextBody{
		Wrap:    "square",
		Anchor:  "ctr",
		Insets:  insets,
		AutoFit: "noAutofit",
		Paragraphs: []pptx.Paragraph{{
			Align:    nativeHeaderAlign,
			NoBullet: true,
			Runs: []pptx.Run{{
				Text:     title,
				Lang:     "en-US",
				FontSize: fontSize,
				Bold:     true,
				Dirty:    true,
				Color:    tint.titleFill(),
			}},
		}},
	}
}

// nativeCardShapeXML produces one text-bearing shape of a diagram cell: a
// card in the cell's tint, or — with no tint — an unfilled text box over one.
func nativeCardShapeXML(name string, rect pptx.RectEmu, shapeID uint32, tint *taxonomyTint, text pptx.TextBody) string {
	opts := pptx.ShapeOptions{
		ID:       shapeID,
		Name:     name,
		Bounds:   rect,
		Geometry: pptx.GeomRect,
		Fill:     pptx.NoFill(),
		TxBox:    true,
		Text:     &text,
	}
	if tint != nil {
		opts.Geometry = nativeSurfaceGeometry
		opts.Fill = tint.fill()
		opts.Line = pptx.Line{Width: panelBorderWidth, Fill: pptx.NoFill()}
		opts.TxBox = false
	}
	return nativeShapeXML("nativeCardShapeXML failed", opts)
}
