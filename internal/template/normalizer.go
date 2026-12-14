package template

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"log/slog"
	"sort"
	"strings"

	"github.com/sebahrens/json2pptx/internal/placeholderrole"
	"github.com/sebahrens/json2pptx/internal/types"
)

// NormalizationResult records all changes made by placeholder normalization.
type NormalizationResult struct {
	Renames   []PlaceholderRename // Shape name renames
	TypeFixes []TypeInjection     // Placeholders that had type="body" injected
	Warnings  []string            // Structural warnings (e.g., duplicate canonical names)

	// PlaceholderCount is the number of placeholder shapes seen. Metadata is
	// only updated by position when its placeholder list has the same length.
	PlaceholderCount int
}

// HasChanges returns true if any renames or type fixes were applied.
func (r NormalizationResult) HasChanges() bool {
	return len(r.Renames) > 0 || len(r.TypeFixes) > 0
}

// PlaceholderRename records a shape name change.
//
// ShapePos / PlaceholderPos identify the shape (1-based; 0 = unknown) so a
// rename never depends on names being unique: ShapePos is the position among
// the spTree's direct <p:sp> children, PlaceholderPos the position among the
// placeholder shapes (the order of LayoutMetadata.Placeholders).
type PlaceholderRename struct {
	OldName        string
	NewName        string
	ShapePos       int
	PlaceholderPos int
}

// TypeInjection records a type attribute injection for an implicit body placeholder.
type TypeInjection struct {
	ShapeName string // Shape name (after rename)
	PhIndex   int    // Placeholder index attribute value
	ShapePos  int    // 1-based position among the spTree's <p:sp> children (0 = unknown)
}

// shapeRef tracks a shape's index and visual position for sorting.
type shapeRef struct {
	shapeIdx int
	x        int64
	y        int64
}

// columnSnapEMU is the x distance within which two placeholders share a column:
// 0.25% of the 13.33 in reference slide width. Designers leave columns a few
// thousand EMU apart; reading order must follow y inside one column
// (go-slide-creator-ifxre).
const columnSnapEMU = refSlideWidth / 400

// sortRefsByColumn orders placeholders left to right by column and top to
// bottom inside a column. Columns are runs of x offsets within columnSnapEMU of
// the run's first offset.
func sortRefsByColumn(refs []shapeRef) {
	sort.SliceStable(refs, func(i, j int) bool { return refs[i].x < refs[j].x })
	col := make([]int, len(refs))
	for i := 1; i < len(refs); i++ {
		col[i] = col[i-1]
		start := i - 1
		for start > 0 && col[start-1] == col[i-1] {
			start--
		}
		if refs[i].x-refs[start].x > columnSnapEMU {
			col[i]++
		}
	}
	idx := make([]int, len(refs))
	for i := range idx {
		idx[i] = i
	}
	sort.SliceStable(idx, func(a, b int) bool {
		if col[idx[a]] != col[idx[b]] {
			return col[idx[a]] < col[idx[b]]
		}
		return refs[idx[a]].y < refs[idx[b]].y
	})
	out := make([]shapeRef, len(refs))
	for i, k := range idx {
		out[i] = refs[k]
	}
	copy(refs, out)
}

// NormalizePlaceholderNames computes and applies canonical names to placeholder
// shapes in-place. It also injects type="body" for implicit body placeholders
// (those with no explicit type attribute).
//
// Canonical naming scheme:
//
//	title       - type="title" or type="ctrTitle"
//	subtitle    - type="subTitle"
//	body        - first body/implicit body/obj placeholder (by visual order)
//	body_2      - second body/implicit body/obj placeholder
//	image       - first pic placeholder
//	image_2     - second pic placeholder
//	table       - first tbl placeholder (table_2, ...)
//	chart       - first chart placeholder (chart_2, ...)
//	dt/ftr/sldNum/hdr - utility placeholders (preserved as-is)
//
// Visual order: sort by column (X offsets within columnSnapEMU are one column),
// left-to-right, then Y offset (top-to-bottom) inside a column.
func NormalizePlaceholderNames(shapes []shapeXML) NormalizationResult { //nolint:gocognit,gocyclo // one flat pass per placeholder naming rule
	var result NormalizationResult

	// phPos[i] is the 1-based position of shape i among placeholder shapes.
	phPos := make([]int, len(shapes))
	for i := range shapes {
		if shapes[i].NonVisualProperties.Placeholder != nil {
			result.PlaceholderCount++
			phPos[i] = result.PlaceholderCount
		}
	}

	// Phase 1: Inject type="body" for implicit body placeholders.
	// In OOXML, a placeholder with no explicit type attribute (but with an idx)
	// is a generic content placeholder that defaults to body behavior.
	for i := range shapes {
		ph := shapes[i].NonVisualProperties.Placeholder
		if ph == nil {
			continue
		}
		if ph.Type == "" {
			ph.Type = "body"
			idx := 0
			if ph.Index != nil {
				idx = *ph.Index
			}
			result.TypeFixes = append(result.TypeFixes, TypeInjection{
				ShapeName: shapes[i].NonVisualProperties.ConnectionNonVisual.Name,
				PhIndex:   idx,
				ShapePos:  i + 1,
			})
		}
	}

	// Phase 2: Collect placeholders by semantic role.
	var titles []shapeRef
	var subtitles []shapeRef
	var bodies []shapeRef
	var images []shapeRef
	var tables []shapeRef
	var charts []shapeRef

	for i := range shapes {
		ph := shapes[i].NonVisualProperties.Placeholder
		if ph == nil {
			continue
		}

		var x, y int64
		if t := shapes[i].ShapeProperties.Transform; t != nil {
			if t.Offset != nil {
				x = t.Offset.X
				y = t.Offset.Y
			}
		}

		ref := shapeRef{shapeIdx: i, x: x, y: y}
		name := shapes[i].NonVisualProperties.ConnectionNonVisual.Name
		if placeholderrole.IsDisclosureAlias(name) && placeholderrole.IsDisclosureTextType(ph.Type) {
			if name != "legal_disclosure" {
				shapes[i].NonVisualProperties.ConnectionNonVisual.Name = "legal_disclosure"
				result.Renames = append(result.Renames, PlaceholderRename{OldName: name, NewName: "legal_disclosure", ShapePos: i + 1, PlaceholderPos: phPos[i]})
			}
			continue
		}

		switch ph.Type {
		case "title", "ctrTitle":
			titles = append(titles, ref)
		case "subTitle":
			subtitles = append(subtitles, ref)
		case "body":
			// Preserve "Section Number" named shapes — they use a semantic
			// convention that the resolver recognizes for section_number aliases.
			if strings.EqualFold(shapes[i].NonVisualProperties.ConnectionNonVisual.Name, "Section Number") {
				continue
			}
			bodies = append(bodies, ref)
		case "obj":
			// An explicit generic content placeholder is the same slot as an
			// untyped one (type defaults to obj): it takes a body name.
			bodies = append(bodies, ref)
		case "tbl":
			tables = append(tables, ref)
		case "chart":
			charts = append(charts, ref)
		case "pic":
			images = append(images, ref)
		case "dt", "ftr", "sldNum", "hdr":
			// Utility placeholders — preserve names as-is
		}
	}

	// Phase 3: Sort by visual position (X column primary, Y tiebreaker).
	sortByPosition := sortRefsByColumn

	sortByPosition(bodies)
	sortByPosition(images)
	sortByPosition(tables)
	sortByPosition(charts)

	// Phase 4: Assign canonical names.
	rename := func(ref shapeRef, newName string) {
		old := shapes[ref.shapeIdx].NonVisualProperties.ConnectionNonVisual.Name
		if old != newName {
			shapes[ref.shapeIdx].NonVisualProperties.ConnectionNonVisual.Name = newName
			result.Renames = append(result.Renames, PlaceholderRename{
				OldName:        old,
				NewName:        newName,
				ShapePos:       ref.shapeIdx + 1,
				PlaceholderPos: phPos[ref.shapeIdx],
			})
		}
	}

	for _, ref := range titles {
		rename(ref, "title")
	}
	for _, ref := range subtitles {
		rename(ref, "subtitle")
	}
	for i, ref := range bodies {
		if i == 0 {
			rename(ref, "body")
		} else {
			rename(ref, fmt.Sprintf("body_%d", i+1))
		}
	}
	for i, ref := range images {
		if i == 0 {
			rename(ref, "image")
		} else {
			rename(ref, fmt.Sprintf("image_%d", i+1))
		}
	}
	for i, ref := range tables {
		if i == 0 {
			rename(ref, "table")
		} else {
			rename(ref, fmt.Sprintf("table_%d", i+1))
		}
	}
	for i, ref := range charts {
		if i == 0 {
			rename(ref, "chart")
		} else {
			rename(ref, fmt.Sprintf("chart_%d", i+1))
		}
	}

	// Phase 5: Validate — check for duplicate canonical names.
	seen := make(map[string]bool)
	for i := range shapes {
		if shapes[i].NonVisualProperties.Placeholder == nil {
			continue
		}
		name := shapes[i].NonVisualProperties.ConnectionNonVisual.Name
		if name == "" {
			continue
		}
		if seen[name] {
			result.Warnings = append(result.Warnings,
				fmt.Sprintf("duplicate canonical name %q in layout", name))
		}
		seen[name] = true
	}

	return result
}

// normalizeParsedLayout runs NormalizePlaceholderNames on a copy of the
// layout's shapes, so a parse shared through Reader.parsedLayoutPart is never
// mutated. NormalizePlaceholderNames writes only the shape name and the
// placeholder type, so copying the shape slice and its placeholder elements is
// a complete isolation.
func normalizeParsedLayout(layout *slideLayoutXML) NormalizationResult {
	src := layout.CommonSlideData.ShapeTree.Shapes
	shapes := make([]shapeXML, len(src))
	copy(shapes, src)
	for i := range shapes {
		if ph := shapes[i].NonVisualProperties.Placeholder; ph != nil {
			cp := *ph
			shapes[i].NonVisualProperties.Placeholder = &cp
		}
	}
	return NormalizePlaceholderNames(shapes)
}

// ApplyNormalizationToBytes applies name renames and type injections to raw
// layout XML bytes. Returns modified bytes (or the original if no changes).
//
// Renames and injections that carry a ShapePos are applied by shape identity:
// the Nth <p:sp> child of the shape tree is rewritten in place, so duplicate,
// empty or entity-escaped shape names cannot redirect an edit onto another
// shape, the layout's <p:cSld name>, or the root group. Entries without a
// ShapePos (hand-built results) fall back to first-occurrence name matching.
func ApplyNormalizationToBytes(rawXML []byte, result NormalizationResult) []byte {
	if !result.HasChanges() {
		return rawXML
	}

	modified := rawXML

	edits := make(map[int]shapeEdit)
	for _, rename := range result.Renames {
		if rename.ShapePos > 0 {
			e := edits[rename.ShapePos]
			e.rename, e.newName = true, rename.NewName
			edits[rename.ShapePos] = e
			continue
		}
		// Legacy name-keyed fallback.
		old := []byte(fmt.Sprintf(`name="%s"`, rename.OldName))
		new := []byte(fmt.Sprintf(`name="%s"`, rename.NewName))
		modified = bytes.Replace(modified, old, new, 1)
	}

	// Apply type injections: add type="body" to <p:ph> elements without a type attribute.
	for _, injection := range result.TypeFixes {
		if injection.ShapePos > 0 {
			e := edits[injection.ShapePos]
			e.injectBody = true
			edits[injection.ShapePos] = e
			continue
		}
		modified = injectPhTypeAttr(modified, injection.PhIndex, "body")
	}

	if len(edits) > 0 {
		modified = applyShapeEdits(modified, edits)
	}

	return modified
}

// shapeEdit is a pending rewrite of one <p:sp> shape.
type shapeEdit struct {
	rename     bool
	newName    string
	injectBody bool // add type="body" to a <p:ph> that has an idx and no type
}

// applyShapeEdits rewrites the cNvPr name / ph type of the spTree's direct
// <p:sp> children selected by 1-based position. It walks the XML tokens, so only
// the first cNvPr and the p:ph of the targeted shape are touched.
func applyShapeEdits(raw []byte, edits map[int]shapeEdit) []byte {
	var patches []shapePatch

	dec := xml.NewDecoder(bytes.NewReader(raw))
	var stack []string
	shapePos := 0        // position of the current spTree <sp> child
	shapeDepth := 0      // len(stack) inside the targeted shape (0 = none)
	var cur shapeEdit    // edit for the current shape
	namePatched := false // first cNvPr of the current shape handled

	for {
		before := int(dec.InputOffset())
		tok, err := dec.RawToken()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			end := int(dec.InputOffset())
			local := t.Name.Local
			if shapeDepth == 0 && local == "sp" && len(stack) >= 2 &&
				stack[len(stack)-1] == "spTree" && stack[len(stack)-2] == "cSld" {
				shapePos++
				if e, ok := edits[shapePos]; ok {
					cur, shapeDepth, namePatched = e, len(stack)+1, false
				}
			} else if shapeDepth > 0 {
				parent := ""
				if len(stack) > 0 {
					parent = stack[len(stack)-1]
				}
				if p, ok := editShapeChild(raw, before, end, local, parent, cur, &namePatched); ok {
					patches = append(patches, p)
				}
			}
			stack = append(stack, local)
		case xml.EndElement:
			if len(stack) > 0 {
				if shapeDepth > 0 && len(stack) == shapeDepth {
					shapeDepth = 0
				}
				stack = stack[:len(stack)-1]
			}
		}
	}

	return splicePatches(raw, patches)
}

// shapePatch replaces raw[start:end] with repl.
type shapePatch struct {
	start, end int
	repl       []byte
}

// editShapeChild returns the patch the edit makes to one start tag inside the
// targeted shape: the first cNvPr's name or a ph's injected body type.
func editShapeChild(raw []byte, before, end int, local, parent string, cur shapeEdit, namePatched *bool) (shapePatch, bool) {
	switch {
	case local == "cNvPr" && parent == "nvSpPr" && !*namePatched:
		*namePatched = true
		if cur.rename {
			return shapePatch{before, end, setTagAttr(raw[before:end], "name", cur.newName)}, true
		}
	case local == "ph" && parent == "nvPr" && cur.injectBody:
		if tag, ok := injectTypeInTag(raw[before:end]); ok {
			return shapePatch{before, end, tag}, true
		}
	}
	return shapePatch{}, false
}

// splicePatches applies the patches, in order, to raw.
func splicePatches(raw []byte, patches []shapePatch) []byte {
	if len(patches) == 0 {
		return raw
	}
	out := make([]byte, 0, len(raw)+64)
	pos := 0
	for _, p := range patches {
		out = append(out, raw[pos:p.start]...)
		out = append(out, p.repl...)
		pos = p.end
	}
	return append(out, raw[pos:]...)
}

// tagAttr locates one attribute of a start tag, skipping quoted values so an
// attribute name inside another value (descr="... name=x") is never matched.
// It returns the value span (without quotes), whether the attribute exists, and
// the offset just after the element name.
func tagAttr(tag []byte, attr string) (valStart, valEnd, afterName int, found bool) {
	i := 1 // past '<'
	for i < len(tag) && !isXMLSpace(tag[i]) && tag[i] != '>' && tag[i] != '/' {
		i++
	}
	afterName = i
	for i < len(tag) {
		for i < len(tag) && isXMLSpace(tag[i]) {
			i++
		}
		ns := i
		for i < len(tag) && !isXMLSpace(tag[i]) && tag[i] != '=' && tag[i] != '>' && tag[i] != '/' {
			i++
		}
		name := string(tag[ns:i])
		for i < len(tag) && isXMLSpace(tag[i]) {
			i++
		}
		if i >= len(tag) || tag[i] != '=' {
			return 0, 0, afterName, false
		}
		i++
		for i < len(tag) && isXMLSpace(tag[i]) {
			i++
		}
		if i >= len(tag) || (tag[i] != '"' && tag[i] != '\'') {
			return 0, 0, afterName, false
		}
		q := tag[i]
		vs := i + 1
		ve := bytes.IndexByte(tag[vs:], q)
		if ve < 0 {
			return 0, 0, afterName, false
		}
		ve += vs
		if name == attr {
			return vs, ve, afterName, true
		}
		i = ve + 1
	}
	return 0, 0, afterName, false
}

func isXMLSpace(c byte) bool { return c == ' ' || c == '\t' || c == '\n' || c == '\r' }

// setTagAttr returns tag with attr set to value (a plain, unescaped value).
func setTagAttr(tag []byte, attr, value string) []byte {
	var esc bytes.Buffer
	_ = xml.EscapeText(&esc, []byte(value))
	vs, ve, after, found := tagAttr(tag, attr)
	out := make([]byte, 0, len(tag)+esc.Len()+len(attr)+4)
	if found {
		out = append(out, tag[:vs]...)
		out = append(out, esc.Bytes()...)
		return append(out, tag[ve:]...)
	}
	out = append(out, tag[:after]...)
	out = append(out, fmt.Sprintf(` %s="%s"`, attr, esc.String())...)
	return append(out, tag[after:]...)
}

// injectTypeInTag adds type="body" to a <p:ph> tag that has an idx but no type.
func injectTypeInTag(tag []byte) ([]byte, bool) {
	if _, _, _, has := tagAttr(tag, "type"); has {
		return tag, false
	}
	_, _, after, hasIdx := tagAttr(tag, "idx")
	if !hasIdx {
		return tag, false
	}
	out := make([]byte, 0, len(tag)+12)
	out = append(out, tag[:after]...)
	out = append(out, ` type="body"`...)
	return append(out, tag[after:]...), true
}

// injectPhTypeAttr adds a type attribute to a <p:ph> element identified by its idx value.
// Only injects if the element doesn't already have a type attribute.
func injectPhTypeAttr(xml []byte, idx int, phType string) []byte {
	// Find the idx="N" pattern
	idxPattern := []byte(fmt.Sprintf(`idx="%d"`, idx))
	pos := bytes.Index(xml, idxPattern)
	if pos < 0 {
		return xml
	}

	// Find the opening <p:ph before this position
	prefix := xml[:pos]
	phStart := bytes.LastIndex(prefix, []byte("<p:ph"))
	if phStart < 0 {
		return xml
	}

	// Find the end of this element (/>)
	phEnd := bytes.Index(xml[phStart:], []byte("/>"))
	if phEnd < 0 {
		return xml
	}
	phEnd += phStart

	// Extract the full element to check for existing type=
	element := xml[phStart : phEnd+2]
	if bytes.Contains(element, []byte("type=")) {
		return xml
	}

	// Inject type="body" after "<p:ph "
	insertPos := phStart + len("<p:ph ")
	injection := []byte(fmt.Sprintf(`type="%s" `, phType))

	result := make([]byte, 0, len(xml)+len(injection))
	result = append(result, xml[:insertPos]...)
	result = append(result, injection...)
	result = append(result, xml[insertPos:]...)

	return result
}

// NormalizeLayoutBytes normalizes a single layout XML byte slice in one shot.
// It parses the XML, computes canonical names, and applies changes to the raw
// bytes. Returns the (possibly modified) bytes and true if any changes were made.
// This is the preferred entry point for callers that have raw bytes rather than
// a Reader + LayoutMetadata.
func NormalizeLayoutBytes(rawXML []byte) ([]byte, bool) {
	var xmlLayout slideLayoutXML
	if err := xml.Unmarshal(rawXML, &xmlLayout); err != nil {
		return rawXML, false
	}

	normResult := normalizeParsedLayout(&xmlLayout)
	if !normResult.HasChanges() {
		return rawXML, false
	}

	return ApplyNormalizationToBytes(rawXML, normResult), true
}

// NormalizeLayoutFiles reads each layout's XML from the template, normalizes
// placeholder names, updates layout metadata IDs in-place, and returns a map
// of layout path → normalized XML bytes suitable for SyntheticFiles injection.
//
// Layouts that require no normalization (no renames or type injections) are
// skipped — the generator will read them directly from the template ZIP.
func NormalizeLayoutFiles(reader *Reader, layouts []types.LayoutMetadata) (map[string][]byte, error) {
	normalizedFiles := make(map[string][]byte)

	for i := range layouts {
		layout := &layouts[i]
		filename := fmt.Sprintf("ppt/slideLayouts/%s.xml", layout.ID)

		// The layout was parsed once for ParseLayouts; the normalizer works on
		// a copy of its shapes (normalizeParsedLayout) so the shared tree
		// stays untouched.
		parsed := reader.parsedLayoutPart(filename)
		if parsed.readErr != nil {
			// Layout not in template ZIP (e.g., synthetic layout) — skip
			continue
		}
		if parsed.parseErr != nil {
			slog.Debug("normalization: failed to parse layout",
				slog.String("file", filename),
				slog.String("error", parsed.parseErr.Error()),
			)
			continue
		}
		data := parsed.data

		normResult := normalizeParsedLayout(&parsed.layout)
		if !normResult.HasChanges() {
			continue
		}

		// Update layout metadata placeholder IDs to canonical names
		updateLayoutPlaceholderIDs(layout, normResult)

		// Apply changes to raw bytes for SyntheticFiles
		normalizedData := ApplyNormalizationToBytes(data, normResult)
		normalizedFiles[filename] = normalizedData

		if len(normResult.Warnings) > 0 {
			slog.Warn("layout has duplicate placeholder names after normalization",
				slog.String("layout", layout.Name),
				slog.String("id", layout.ID),
				slog.Any("warnings", normResult.Warnings),
			)
		}
		slog.Debug("normalized layout placeholders",
			slog.String("layout", layout.Name),
			slog.String("id", layout.ID),
			slog.Int("renames", len(normResult.Renames)),
			slog.Int("type_fixes", len(normResult.TypeFixes)),
		)
		for _, r := range normResult.Renames {
			slog.Debug("  rename",
				slog.String("old", r.OldName),
				slog.String("new", r.NewName),
			)
		}
		for _, t := range normResult.TypeFixes {
			slog.Debug("  type_inject",
				slog.String("shape", t.ShapeName),
				slog.Int("idx", t.PhIndex),
			)
		}
	}

	return normalizedFiles, nil
}

// NormalizeSyntheticLayouts gives synthesised layouts the same canonical
// placeholder names as native ones: for every layout whose XML is in files
// (the synthesis manifest's SyntheticFiles) the XML is rewritten in place and
// the layout's metadata IDs follow. Without it a synthesised two-column layout
// is addressable only as slot1 / slot2, never as body / body_2.
func NormalizeSyntheticLayouts(layouts []types.LayoutMetadata, files map[string][]byte) {
	for i := range layouts {
		layout := &layouts[i]
		filename := fmt.Sprintf("ppt/slideLayouts/%s.xml", layout.ID)
		data, ok := files[filename]
		if !ok {
			continue
		}
		var xmlLayout slideLayoutXML
		if err := xml.Unmarshal(data, &xmlLayout); err != nil {
			continue
		}
		normResult := normalizeParsedLayout(&xmlLayout)
		if !normResult.HasChanges() {
			continue
		}
		updateLayoutPlaceholderIDs(layout, normResult)
		files[filename] = ApplyNormalizationToBytes(data, normResult)
	}
}

// updateLayoutPlaceholderIDs updates PlaceholderInfo.ID fields to reflect
// canonical names from the normalization result.
func updateLayoutPlaceholderIDs(layout *types.LayoutMetadata, result NormalizationResult) {
	// Renames that carry a placeholder position are applied by identity when
	// the metadata lists the same placeholders as the XML (names may repeat or
	// be empty, so name matching cannot be trusted).
	byPos := result.PlaceholderCount > 0 && len(layout.Placeholders) == result.PlaceholderCount
	// Remaining renames apply sequentially: each consumes the first placeholder
	// that still has the old name (handles duplicate names in document order).
	for _, r := range result.Renames {
		if byPos && r.PlaceholderPos > 0 {
			layout.Placeholders[r.PlaceholderPos-1].ID = r.NewName
			continue
		}
		for i := range layout.Placeholders {
			if layout.Placeholders[i].ID == r.OldName {
				layout.Placeholders[i].ID = r.NewName
				break
			}
		}
	}

	// Also update placeholder type for type injections:
	// Placeholders that had type="" (mapped to PlaceholderContent) should
	// now be PlaceholderBody since we injected type="body".
	for i := range layout.Placeholders {
		if layout.Placeholders[i].Type == types.PlaceholderContent {
			layout.Placeholders[i].Type = types.PlaceholderBody
		}
	}
}
