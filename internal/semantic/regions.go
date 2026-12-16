package semantic

// Regions slides: the closed region contract, its JSON Schema, and the
// validator (go-slide-creator-fn2ka). The compiler is slides.CompileRegions.
//
// A region has no fallback to degrade to — a timeline that does not fit the
// third of a slide it was given cannot become a bullet slide without taking
// the chart and the KPI with it — so every region rule here is an error that
// points at the region field to edit, and a regions slide that validates
// compiles to exactly the grid it describes.

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
	"github.com/sebahrens/json2pptx/internal/semantic/slides"
)

// regionCommonFields are accepted on every region.
func regionCommonFields() map[string]payloadField {
	return map[string]payloadField{
		"kind":     {typ: "string", desc: "Region kind.", enum: slides.RegionKinds},
		"size_pct": {typ: "number", desc: "This region's share (15–85) along the arrangement's axis; for main_* stacks, of its side. Unset shares split by kind, and a stacked region's is raised to the height its kind reads in on the shortest shipped content area."},
		"heading":  strField("Optional bold label above the region, ≤60 chars."),
		"source":   strField("Source of this region's figures; joins the slide's source line."),
	}
}

// regionPayloadFields is the closed per-region-kind contract: the common
// fields plus the fields of the like-named slide kind the region reads.
var regionPayloadFields = map[string]map[string]payloadField{
	slides.RegionChart: withFields(map[string]payloadField{
		"chart": {typ: "object", objectKeys: chartObjectKeys,
			desc: "Chart {type, title?, data}: bar/line/area data {categories, series:[{name, values}]}; pie/donut {categories, values}; waterfall {points:[{label, value, type}]}. The axis starts at zero; data.y_min / y_max zoom it (a y_min that would cut a bar is rejected). Emphasis in data: highlight (bars: category names or 0-based indexes; multi-series: series; [] none), sort (desc|asc|none; charts over one category list on a slide should share one), orientation (horizontal for rankings), data_labels (true or {format}), annotations [{kind: reference_line, value, label} (benchmark), {kind: callout, x, y, text}, {kind: trendline, series}, {kind: reference_band, axis, from, to, label} (shaded range), {kind: marker, x, y, label}, {kind: bracket, from, to, label} (bars)]; stacked_bar/area data.normalize \"percent\" = 100% stack; line series style dashed, null = gap."},
		"unit": strField("Unit of the chart's values (e.g. \"€m\"), shown after the heading. ≤12 chars."),
		"alt":  strField("Alt text for the chart; defaults to the heading or chart title."),
	}, regionCommonFields()),
	slides.RegionStat: withFields(map[string]payloadField{
		"value":   strField("The number, formatted as it should read (e.g. \"32%\"). ≤20 chars."),
		"label":   strField("The words beneath the number. ≤80 chars."),
		"unit":    strField("Short suffix beside the number. ≤10 chars."),
		"context": strField("One line of context beneath the label. ≤120 chars."),
	}, regionCommonFields()),
	slides.RegionKPIs: withFields(map[string]payloadField{
		"kpis": {typ: "array", itemKeys: kpiItemKeys, desc: "2–4 KPI objects {value, label, delta?, comparator?}."},
	}, regionCommonFields()),
	slides.RegionTable: withFields(map[string]payloadField{
		"headers":           textList("Column headers (≤4)."),
		"column_widths":     {typ: "array", schema: tableColumnWidthsSchema, desc: "Positive relative widths, one per header."},
		"rows":              {typ: "array", desc: "Data rows (≤5): a list of cells, or an object keyed by header label."},
		"column_alignments": textList("Per-column alignment: left / center / right."),
	}, regionCommonFields()),
	slides.RegionTimeline: withFields(map[string]payloadField{
		"orientation": {typ: "string", enum: []string{"horizontal", "vertical"}, desc: "Native timeline orientation; vertical is suited to narrow columns."},
		"milestones": {typ: "array", itemStrings: true, itemKeys: timelineStopKeys,
			desc: "3–7 milestones: strings or {label, date?, end_date?, body?}. Label ≤60 chars, date ≤30, body ≤200."},
	}, regionCommonFields()),
	slides.RegionImage: withFields(map[string]payloadField{
		"image":   {typ: "object", objectKeys: imageCaseImageKeys, desc: "The picture: a path/URL string or {path|url, alt?, fit?} (fit \"cover\" default, or \"contain\"). A region draws no callouts on it: for callouts pointing at parts of a picture use the image_case kind (callouts [{label, x, y}])."},
		"caption": strField("Italic line under the picture. ≤120 chars."),
	}, regionCommonFields()),
	slides.RegionText: withFields(map[string]payloadField{
		"body":    strField("Narrative text, ≤400 chars; a newline starts a paragraph."),
		"bullets": {typ: "array", itemStrings: true, desc: "Up to 6 bullets."},
	}, regionCommonFields()),
	slides.RegionCycle: withFields(cycleRegionFields(), regionCommonFields()),
	slides.RegionProcess: withFields(map[string]payloadField{
		"steps": {typ: "array", itemKeys: []string{"label", "description"}, itemRequired: []string{"label"}, desc: "3–6 ordered steps {label, description?}; Label ≤40 chars, description ≤80; use short labels and details for six steps. Native numbered steps in reading order; final fit is measured in the region."},
	}, regionCommonFields()),
}

// regionItemKeys narrows the item keys of a pattern-backed region's lists to
// the canonical ones; a nil list is a plain list of strings.
var regionItemKeys = map[string][]string{
	"criteria": {"label", "scale"}, "options": {"name", "detail", "scores"},
	"likelihood_levels": nil, "impact_levels": nil,
}

// slideKindFields copies the named fields of a slide kind's contract, so a
// pattern-backed region reads exactly the fields the like-named kind does. A
// description in short replaces the kind's: the region schema rides in every
// tools/list, which is within bytes of its budget.
func slideKindFields(kind SlideKind, short map[string]string) map[string]payloadField {
	out := make(map[string]payloadField, len(short))
	for name, desc := range short {
		f := kindPayloadFields[kind][name]
		f.desc = desc
		if name != "columns" {
			f.itemKeySchemas = nil // a bridge keeps its typed value and type
		}
		if keys, narrow := regionItemKeys[name]; narrow {
			// A region reads the canonical keys only: the aliases a slide
			// kind accepts would be refused as unknown fields.
			f.itemKeys = keys
		}
		out[name] = f
	}
	return out
}

func init() {
	// The pattern-backed region kinds (go-slide-creator-qt3n6): the fields are
	// the like-named slide kind's, minus its aliases and slide-level fields.
	regionPayloadFields[slides.RegionOptionMatrix] = withFields(slideKindFields(KindOptionMatrix, map[string]string{
		"criteria": "2–6 criteria: labels or {label, scale?}.", "options": "2–6 options {name, detail?, scores[]}.",
		"scale": "harvey (default), rag or text.", "recommended": "Recommended option: name or row index.",
		"decisive_criterion": "Deciding criterion: name or column index.", "highlight_label": "Badge on the recommended row.",
		"corner_label": "Top-left corner label."}), regionCommonFields())
	regionPayloadFields[slides.RegionRiskHeatmap] = withFields(slideKindFields(KindRiskHeatmap, map[string]string{
		"items": "1–20 risks {name, likelihood, impact}.", "size": "Grid size: 3 or 5.", "likelihood_label": "Horizontal axis title.",
		"impact_label": "Vertical axis title.", "likelihood_levels": "Level labels, lowest first.", "impact_levels": "Level labels, lowest first."}), regionCommonFields())
	regionPayloadFields[slides.RegionBridge] = withFields(slideKindFields(KindBridge, map[string]string{
		"columns": "3–10 bars {label, type: total|delta|subtotal, value?}.", "unit": "Value-label unit, ≤8 chars.", "caption": "Scale note, ≤60 chars."}), regionCommonFields())
	regionRequired[slides.RegionOptionMatrix] = "options"
	regionRequired[slides.RegionRiskHeatmap] = "items"
	regionRequired[slides.RegionBridge] = "columns"
	regionContentRules[slides.RegionOptionMatrix] = regionPatternRule("options")
	regionContentRules[slides.RegionRiskHeatmap] = regionPatternRule("items")
	regionContentRules[slides.RegionBridge] = regionPatternRule("columns")
}

// regionPatternRule is the content rule of a pattern-backed region: the
// pattern must be able to draw the payload, because a region has no content
// slide to degrade to.
func regionPatternRule(field string) func(regionCheck) {
	return func(c regionCheck) {
		if issue := slides.RegionPatternIssue(c.r); issue != "" {
			c.dense(field, fmt.Sprintf("%s region %s", strPayloadField(c.r, "kind"), issue))
		}
	}
}

// regionRequired lists each region kind's required content field.
var regionRequired = map[string]string{
	slides.RegionChart:    "chart",
	slides.RegionStat:     "value",
	slides.RegionKPIs:     "kpis",
	slides.RegionTable:    "headers",
	slides.RegionTimeline: "milestones",
	slides.RegionProcess:  "steps",
	slides.RegionImage:    "image",
	slides.RegionCycle:    "phases",
}

// wireSchemaOmits are the pattern-backed regions' optional fields the wire
// schema does not name.
var wireSchemaOmits = map[string]bool{
	"corner_label": true, "highlight_label": true, "likelihood_label": true, "impact_label": true,
	"likelihood_levels": true, "impact_levels": true, "caption": true,
}

// regionsSchema is the regions field's schema: a list of 2–3 entries, each one
// closed region variant selected by its kind.
func regionsSchema() map[string]any {
	variants := make([]any, 0, len(slides.RegionKinds))
	exhibits := []any{}
	for _, kind := range slides.RegionKinds {
		if slides.IsPatternRegion(kind) {
			exhibits = append(exhibits, kind)
			continue
		}
		fields := regionPayloadFields[kind]
		props := map[string]any{}
		for name, f := range fields {
			props[name] = payloadFieldSchema(f, "")
		}
		if kind == slides.RegionProcess {
			props["steps"] = map[string]any{"type": "array", "minItems": 3, "maxItems": 6, "items": map[string]any{"type": "object", "additionalProperties": false, "required": []any{"label"}, "properties": map[string]any{"label": map[string]any{"type": "string", "minLength": 1, "maxLength": 40}, "description": map[string]any{"type": "string", "maxLength": 80}}}}
		}
		props["kind"] = map[string]any{"const": kind}
		props["size_pct"] = map[string]any{"type": "number", "minimum": slides.RegionMinSizePct, "maximum": slides.RegionMaxSizePct}
		required := []any{"kind"}
		if field := regionRequired[kind]; field != "" {
			required = append(required, field)
		}
		v := map[string]any{
			"type": "object", "title": kind + " region",
			"properties": props, "required": required, "additionalProperties": false,
		}
		if kind == slides.RegionText {
			v["anyOf"] = []any{map[string]any{"required": []any{"body"}}, map[string]any{"required": []any{"bullets"}}}
		}
		variants = append(variants, v)
	}
	// The pattern-backed kinds read their slide kind's fields (list_slide_kinds
	// names them) and are checked by the validator: one open variant keeps the
	// schema, which rides in every tools/list, inside its byte budget.
	exhibitProps := map[string]any{}
	for _, kind := range slides.RegionKinds {
		if !slides.IsPatternRegion(kind) {
			continue
		}
		for name, f := range regionPayloadFields[kind] {
			exhibitProps[name] = payloadFieldSchema(f, "")
			if _, common := regionCommonFields()[name]; !common {
				// Named, not typed: the validator checks the content. The
				// rarely set fields (labels, levels, caption) are left out of
				// the wire schema to keep it inside its byte budget; the
				// validator still accepts them.
				if wireSchemaOmits[name] {
					delete(exhibitProps, name)
					continue
				}
				exhibitProps[name] = map[string]any{}
			}
		}
	}
	exhibitProps["kind"] = map[string]any{"enum": exhibits}
	exhibitProps["size_pct"] = map[string]any{"type": "number", "minimum": slides.RegionMinSizePct, "maximum": slides.RegionMaxSizePct}
	variants = append(variants, map[string]any{
		"type": "object", "title": "exhibit region",
		"properties": exhibitProps, "required": []any{"kind"}, "additionalProperties": false,
	})
	return map[string]any{
		"type": "array", "minItems": 2, "maxItems": 4,
		"items": map[string]any{"oneOf": variants},
	}
}

// regionFieldNames returns a region kind's sorted field names.
func regionFieldNames(kind string) []string {
	fields := regionPayloadFields[kind]
	out := make([]string, 0, len(fields))
	for name := range fields {
		out = append(out, name)
	}
	return slices.Sorted(slices.Values(out))
}

// validateRegions checks a regions slide: the arrangement, the region count
// and shares, and every region against its kind's contract and budgets.
func validateRegions(path string, slide SlideSpec, s *semDiags) {
	arrangement := slides.RegionArrangementOf(slide.Body)
	if !slices.Contains(slides.RegionArrangements, arrangement) {
		s.hard(path+".arrangement", diagnostics.CodeSemanticFieldType,
			fmt.Sprintf("unknown arrangement %q; expected one of %s", arrangement, joinQuoted(slides.RegionArrangements)))
		return
	}
	raw, isList := slide.Body["regions"].([]any)
	if !isList {
		// Absent: the required-field gate reports it; wrong type: the shape check.
		return
	}
	lo, hi := slides.RegionCountBounds(arrangement)
	if len(raw) < lo || len(raw) > hi {
		s.hard(path+".regions", diagnostics.CodeSemanticDensity,
			fmt.Sprintf("arrangement %q takes %s regions; found %d. %s", arrangement, slides.RegionCountWords(lo, hi), len(raw), slides.RegionCountAdvice(arrangement, len(raw))))
		return
	}

	if arrangement == slides.ArrangeTilesOverPanels && strPayloadField(slides.RegionList(slide.Body)[0], "kind") != slides.RegionKPIs {
		s.hard(path+".regions[0].kind", diagnostics.CodeSemanticFieldType, "tiles_over_panels requires a kpis region first")
	}
	if _, _, err := slides.RegionGap(slide.Body); err != nil {
		s.hard(path+".gap", diagnostics.CodeSemanticFieldType, err.Error())
	}
	sharesOK := true
	for i, entry := range raw {
		rpath := fmt.Sprintf("%s.regions[%d]", path, i)
		region, ok := entry.(map[string]any)
		if !ok {
			s.hard(rpath, diagnostics.CodeSemanticFieldType,
				fmt.Sprintf("a region must be an object {kind, …} but is %s", jsonTypeName(entry)))
			sharesOK = false
			continue
		}
		if !validateRegion(rpath, region, arrangement, i, s) {
			sharesOK = false
		}
	}
	for i := range raw {
		if msg := slides.CycleRegionWidthIssue(slide.Body, i); msg != "" {
			s.hard(fmt.Sprintf("%s.regions[%d].style", path, i), diagnostics.CodeSemanticDensity, "cycle region: "+msg)
		}
	}
	if !sharesOK {
		return
	}
	if _, _, err := slides.RegionGroupShares(slide.Body); err != nil {
		s.hard(path+".regions", diagnostics.CodeSemanticDensity, fmt.Sprintf("region sizes do not fit: %v", err))
	}
}

// regionKindHint says which region draws a slide kind an author wrote as a
// region kind, parenthesised for the unknown-kind message: a bridge beside
// text is a chart region with a waterfall chart, a kpi_snapshot a kpis
// region. The hint sits before the "; expected one of" tail so the MCP
// remedy, which replaces that tail with a pointer to evidence.available,
// keeps it (go-slide-creator-ptazs).
func regionKindHint(kind string) string {
	switch SlideKind(strings.ToLower(strings.TrimSpace(kind))) {
	case KindKPISnapshot:
		return " (KPIs beside text are a region kind \"kpis\")"
	case KindChartInsight:
		return " (a chart beside text is a region kind \"chart\")"
	case KindImageCase:
		return " (a picture beside text is a region kind \"image\")"
	}
	return ""
}

// validateRegion checks one region and reports whether its size_pct is usable.
func validateRegion(rpath string, r map[string]any, arrangement string, index int, s *semDiags) bool {
	kind, _ := r["kind"].(string)
	fields, known := regionPayloadFields[kind]
	if !known {
		if strings.TrimSpace(kind) == "" {
			s.hard(rpath+".kind", diagnostics.CodeSemanticRequired,
				fmt.Sprintf("region is missing its \"kind\"; expected one of %s", joinQuoted(slides.RegionKinds)))
		} else {
			s.hard(rpath+".kind", diagnostics.CodeSemanticUnknownKind,
				fmt.Sprintf("unknown region kind %q%s; expected one of %s", kind, regionKindHint(kind), joinQuoted(slides.RegionKinds)))
		}
		return false
	}

	sizeOK := true
	where := kind + " region"
	for _, key := range slices.Sorted(maps.Keys(r)) {
		f, ok := fields[key]
		if !ok {
			// "callouts" is one edit from "caption", so the generic refusal
			// would suggest the wrong field (go-slide-creator-n3j96).
			if key == "callouts" && kind == slides.RegionImage {
				s.hard(rpath+"."+key, diagnostics.CodeSemanticUnknownField,
					"an image region draws no callouts, so these are DROPPED; put the picture on an image_case slide, whose callouts [{label, x, y, units?}] point at parts of it")
				continue
			}
			s.unknownField(rpath+"."+key, key, regionFieldNames(kind), where)
			continue
		}
		if !validateRegionField(rpath, where, key, f, r[key], s) && key == "size_pct" {
			sizeOK = false
		}
	}

	if pct := slides.RegionSizePct(r); sizeOK && r["size_pct"] != nil && (pct < slides.RegionMinSizePct || pct > slides.RegionMaxSizePct) {
		s.hard(rpath+".size_pct", diagnostics.CodeSemanticDensity,
			fmt.Sprintf("size_pct is %g; a region takes %d–%d%% of its axis", pct, slides.RegionMinSizePct, slides.RegionMaxSizePct))
		sizeOK = false
	}
	if n := runeLen(slides.RegionHeading(r)); n > slides.RegionHeadingMax {
		s.cap(rpath+".heading", diagnostics.CodeSemanticDensity,
			fmt.Sprintf("heading is %d characters; a region heading holds %d", n, slides.RegionHeadingMax))
	}
	if rule := regionContentRules[kind]; rule != nil {
		rule(regionCheck{path: rpath, r: r, s: s, arrangement: arrangement, index: index})
	}
	return sizeOK
}

// validateRegionField checks one known region field's JSON type and the keys
// of its list entries / object, reporting whether the type was usable.
func validateRegionField(rpath, where, key string, f payloadField, v any, s *semDiags) bool {
	if v == nil {
		return true
	}
	if f.schema != nil {
		// A field with a schema of its own takes more than one JSON type (a
		// cycle's center is a string or an object): the slide kind's shape
		// table says which.
		shape, typed := kindFieldShapes[KindCycle][key]
		if !typed || shapeMatches(v, shape) {
			return true
		}
		s.hard(rpath+"."+key, diagnostics.CodeSemanticFieldType,
			fmt.Sprintf("%q must be %s but is %s; the %s drops it", key, shape.label(), jsonTypeName(v), where))
		return false
	}
	if _, isString := v.(string); isString && key == "image" {
		// A path or URL string is the picture, as it is on image_case and photo_grid.
		return true
	}
	if !regionValueTypeOK(f.typ, v) {
		s.hard(rpath+"."+key, diagnostics.CodeSemanticFieldType,
			fmt.Sprintf("%q must be %s but is %s; the %s drops it", key, typePhrase(f.typ), jsonTypeName(v), where))
		return false
	}
	switch {
	case f.typ == "array" && len(f.itemKeys) > 0:
		list, _ := v.([]any)
		for j, e := range list {
			m, isMap := e.(map[string]any)
			if !isMap {
				continue
			}
			for _, ik := range slices.Sorted(maps.Keys(m)) {
				if !slices.Contains(f.itemKeys, ik) {
					s.unknownField(fmt.Sprintf("%s.%s[%d].%s", rpath, key, j, ik), ik, slices.Sorted(slices.Values(f.itemKeys)), where+" "+key+" entry")
				}
			}
		}
	case f.typ == "object" && len(f.objectKeys) > 0:
		m, _ := v.(map[string]any)
		for _, ck := range slices.Sorted(maps.Keys(m)) {
			if !slices.Contains(f.objectKeys, ck) {
				s.unknownField(rpath+"."+key+"."+ck, ck, slices.Sorted(slices.Values(f.objectKeys)), where+" "+key+" object")
			}
		}
	}
	return true
}

// regionCheck is one region under validation.
type regionCheck struct {
	path        string
	r           map[string]any
	s           *semDiags
	arrangement string
	index       int
}

func (c regionCheck) required(field, msg string) {
	c.s.hard(c.path+"."+field, diagnostics.CodeSemanticRequired, msg)
}

// dense reports a region the pattern cannot draw at all (a count out of range,
// a value off its scale): an error.
func (c regionCheck) dense(field, msg string) {
	c.s.hard(c.path+"."+field, diagnostics.CodeSemanticDensity, msg)
}

// capped reports a content budget the region exceeds. It is a warning, never a
// refusal: a dense, well-set region renders (the fitters grow and shrink within
// the readable floor) and only measured overflow or text below the floor
// blocks (go-slide-creator-evhyx).
func (c regionCheck) capped(field, msg string) {
	c.s.cap(c.path+"."+field, diagnostics.CodeSemanticDensity, msg)
}

// regionContentRules are each region kind's content rules: what it must carry
// and the budgets its visual holds.
var regionContentRules = map[string]func(regionCheck){
	slides.RegionChart: func(c regionCheck) {
		if chart, ok := c.r["chart"].(map[string]any); ok {
			validateChartValueFormat(c.path+".chart", chart, c.s)
		}
		chart, ok := c.r["chart"].(map[string]any)
		if !ok {
			c.required("chart", "chart region requires a chart {type, data}")
			return
		}
		if slides.RegionChartSpec(c.r) == nil {
			shape, _ := chartDataShape(strPayloadField(chart, "type"))
			c.required("chart.data", fmt.Sprintf("chart region needs chart.type and chart.data as %s", shape))
			return
		}
		data, _ := chart["data"].(map[string]any)
		validateChartSeriesAlignment(c.path+".chart.data", data, strPayloadField(chart, "type"), c.s)
		if msg := regionChartRepeatedLabel(c.r, chart); msg != "" {
			c.s.advisory(c.path+".chart.title", diagnostics.CodeSemanticDuplicateCallout, msg)
		}
		if n := runeLen(strPayloadField(c.r, "unit")); n > 12 {
			c.capped("unit", fmt.Sprintf("unit is %d characters; a region unit holds 12", n))
		}
	},
	slides.RegionStat: func(c regionCheck) {
		if strPayloadField(c.r, "value") == "" {
			c.required("value", "stat region requires a value")
			return
		}
		for _, issue := range slides.StatBudgetIssues(c.r) {
			c.dense(issue.Field, "stat region "+issue.Message)
		}
	},
	slides.RegionKPIs: func(c regionCheck) {
		n := slides.RegionKPICount(c.r)
		switch {
		case n == 0:
			c.required("kpis", "kpis region requires 2–4 kpis {value, label}")
		case n < slides.RegionKPIMin || n > slides.RegionKPIMax:
			c.s.hard(c.path+".kpis", diagnostics.CodeSemanticDensity, fmt.Sprintf("kpis region has %d metrics; it holds %d–%d (one number is a stat region)", n, slides.RegionKPIMin, slides.RegionKPIMax))
		default:
			if reason := slides.RegionKPIBudgetReason(c.r); reason != "" {
				c.dense("kpis", "kpis region does not fit its cards: "+reason)
			}
		}
	},
	slides.RegionTable: func(c regionCheck) {
		columns, rows := slides.UsableTableCounts(c.r)
		validateTableColumnWidths(c.path, c.r, columns, c.s)
		switch {
		case columns == 0:
			c.required("headers", "table region requires headers")
			return
		case rows == 0:
			c.required("rows", "table region requires at least one row")
			return
		}
		maxColumns, maxLines := slides.RegionTableLimits(c.arrangement, c.index)
		if columns > maxColumns {
			c.capped("headers", fmt.Sprintf("table region has %d columns; a region this wide holds %d — give the table its own slide", columns, maxColumns))
		}
		if rows+1 > maxLines {
			c.capped("rows", fmt.Sprintf("table region has %d rows including the header; a region this tall holds %d — give the table its own slide", rows+1, maxLines))
		}
	},
	slides.RegionProcess: func(c regionCheck) {
		if reason := slides.RegionProcessIssue(c.r); reason != "" {
			c.dense("steps", reason)
		}
	},
	slides.RegionTimeline: func(c regionCheck) {
		for _, d := range slides.TimelineDroppedContent(c.r) {
			c.s.hard(c.path+"."+d.Field, diagnostics.CodeSemanticFieldType, d.Message)
		}
		if slides.UsableTimelineStopCount(c.r) == 0 {
			c.required("milestones", "timeline region requires 3–7 milestones")
			return
		}
		if over := slides.RegionTimelineIssue(c.r); over != "" {
			c.dense("milestones", "timeline region "+over)
		}
	},
	slides.RegionImage: func(c regionCheck) {
		if image, ok := c.r["image"].(map[string]any); ok {
			validateImageFocalPoint(c.path+".image", image, c.s)
		}
		if !slides.RegionHasImage(c.r) {
			c.required("image", "image region requires image {path|url}")
		}
		if n := runeLen(strPayloadField(c.r, "caption")); n > 120 {
			c.capped("caption", fmt.Sprintf("caption is %d characters; it holds 120", n))
		}
	},
	slides.RegionCycle: func(c regionCheck) {
		if style := strPayloadField(c.r, "style"); !slides.CycleStyleKnown(style) {
			c.s.hard(c.path+".style", diagnostics.CodeSemanticFieldType,
				fmt.Sprintf("unknown style %q; expected one of %s", style, joinQuoted(slides.CycleStyles)))
			return
		}
		if slides.UsableCyclePhaseCount(c.r) == 0 {
			c.required(slides.CyclePhasesField(c.r), "cycle region requires phases: 3–8 strings or {label, description?}")
			return
		}
		for _, d := range slides.CycleDroppedFields(c.r) {
			c.s.hard(c.path+"."+d.Field, diagnostics.CodeSemanticUnknownField, d.Message)
		}
		for _, issue := range slides.CycleIssues(c.r) {
			if issue.Invalid {
				c.s.hard(c.path+"."+issue.Field, diagnostics.CodeSemanticFieldType, "cycle region: "+issue.Message)
				continue
			}
			if issue.Required {
				c.required(issue.Field, "cycle region: "+issue.Message)
				continue
			}
			c.capped(issue.Field, "cycle region: "+issue.Message)
		}
	},
	slides.RegionText: func(c regionCheck) {
		bodyRunes, bullets := slides.RegionTextCounts(c.r)
		if bodyRunes == 0 && bullets == 0 {
			c.required("body", "text region requires a body or bullets")
			return
		}
		if bodyRunes > slides.RegionTextBodyMax {
			c.capped("body", fmt.Sprintf("body is %d characters; a text region holds %d", bodyRunes, slides.RegionTextBodyMax))
		}
		if bullets > slides.RegionTextBulletsMax {
			c.capped("bullets", fmt.Sprintf("text region has %d bullets; it holds %d", bullets, slides.RegionTextBulletsMax))
		}
	},
}

// regionValueTypeOK reports whether v has the contract's JSON type.
func regionValueTypeOK(typ string, v any) bool {
	switch typ {
	case "string":
		_, ok := v.(string)
		return ok
	case "number":
		switch v.(type) {
		case float64, int, int64:
			return true
		}
		return false
	case "array":
		_, ok := v.([]any)
		return ok
	case "object":
		_, ok := v.(map[string]any)
		return ok
	}
	return true
}

func typePhrase(typ string) string {
	switch typ {
	case "array", "object":
		return "an " + typ
	default:
		return "a " + typ
	}
}

func runeLen(s string) int { return len([]rune(s)) }

// dottedToPointer spells a dotted raw path ("slides[1].shape_grid.rows[0]")
// as the JSON Pointer render findings use ("/slides/1/shape_grid/rows/0").
func dottedToPointer(p string) string {
	p = strings.NewReplacer("[", ".", "]", "").Replace(normalizePath(p))
	return "/" + strings.ReplaceAll(p, ".", "/")
}

// regionsFamily is the visual family a regions slide counts as for deck
// rhythm: its main (first) region's.
func regionsFamily(body map[string]any) VisualFamily {
	regions := slides.RegionList(body)
	if len(regions) == 0 || regions[0] == nil {
		return FamilyChart
	}
	switch strPayloadField(regions[0], "kind") {
	case slides.RegionStat, slides.RegionKPIs:
		return FamilyKPI
	case slides.RegionTimeline:
		return FamilyTimeline
	case slides.RegionCycle, slides.RegionProcess:
		return FamilyProcess
	case slides.RegionTable, slides.RegionOptionMatrix:
		return FamilyTable
	case slides.RegionText, slides.RegionImage:
		return FamilyText
	default:
		return FamilyChart
	}
}

// regionsCarryData reports whether a regions slide shows figures (a chart,
// KPIs, a stat or a table), so the deck's evidence checks count it.
func regionsCarryData(body map[string]any) bool {
	for _, r := range slides.RegionList(body) {
		switch strPayloadField(r, "kind") {
		case slides.RegionChart, slides.RegionKPIs, slides.RegionStat, slides.RegionTable, slides.RegionBridge:
			return true
		}
	}
	return false
}

// regionChartRepeatedLabel names a chart region label that is drawn twice: the
// chart title restating the heading, or the heading already carrying the unit
// the region appends to it (go-slide-creator-dm1j1).
func regionChartRepeatedLabel(r, chart map[string]any) string {
	norm := func(s string) string { return strings.ToLower(strings.TrimSpace(s)) }
	heading, unit, title := norm(strPayloadField(r, "heading")), norm(strPayloadField(r, "unit")), norm(strPayloadField(chart, "title"))
	if title != "" && heading != "" && (strings.Contains(heading, title) || strings.Contains(title, heading)) {
		return "chart.title repeats the region heading, so the label is drawn twice; drop chart.title"
	}
	if title != "" && unit != "" && containsWord(title, unit) && heading != "" {
		return "chart.title repeats the unit the region heading already shows; drop chart.title"
	}
	if heading != "" && unit != "" && containsWord(heading, unit) {
		return "heading already names the unit and the region appends it again: " + unit + " shows twice; drop unit or reword heading"
	}
	return ""
}

// containsWord reports whether unit appears in s delimited by non-letters, so a
// unit "m" is not found inside "Revenue".
func containsWord(s, unit string) bool {
	for from := 0; ; {
		i := strings.Index(s[from:], unit)
		if i < 0 {
			return false
		}
		i += from
		end := i + len(unit)
		before := i == 0 || !unicode.IsLetter(rune(s[i-1]))
		after := end == len(s) || !unicode.IsLetter(rune(s[end]))
		if before && after {
			return true
		}
		from = i + 1
	}
}
