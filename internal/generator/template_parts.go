package generator

import (
	"encoding/xml"
	"fmt"
	"path"
	"regexp"
	"strings"

	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/utils"
)

// Relationship types whose targets carry template reviewer / document
// identity. They are dropped together with the template slides.
const (
	relTypeThumbnail      = "http://schemas.openxmlformats.org/package/2006/relationships/metadata/thumbnail"
	relTypeCommentAuthors = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/commentAuthors"
	relTypeModernAuthors  = "http://schemas.microsoft.com/office/2018/10/relationships/authors"
	relTypeVBAProject     = "http://schemas.microsoft.com/office/2006/relationships/vbaProject"
)

// prunablePrefixes are the template part trees that are removed when no
// slide reaches them any more. Everything else in the template is copied
// verbatim.
var prunablePrefixes = []string{
	"ppt/slides/", "ppt/notesSlides/", "ppt/media/", "ppt/charts/",
	"ppt/embeddings/", "ppt/comments/", "ppt/tags/", "ppt/diagrams/",
	"ppt/ink/", "ppt/drawings/", "ppt/authors.xml", "ppt/commentAuthors.xml",
	"docProps/thumbnail.",
}

var (
	regexCustShowLst   = regexp.MustCompile(`(?s)<p:custShowLst>.*?</p:custShowLst>|<p:custShowLst\s*/>`)
	regexSectionExt    = regexp.MustCompile(`(?s)<p:ext\s+uri="\{521415D9-36F7-43E2-AB2F-B90AF26B5E84\}"[^>]*>.*?</p:ext>`)
	regexEmptyExtLst   = regexp.MustCompile(`(?s)<p:extLst>\s*</p:extLst>`)
	regexViewPropsSlds = regexp.MustCompile(`(?s)<p:sldLst>.*?</p:sldLst>|<p:sldLst\s*/>`)
	regexAppPartsProps = regexp.MustCompile(`(?s)\s*<HeadingPairs>.*?</HeadingPairs>|\s*<TitlesOfParts>.*?</TitlesOfParts>|\s*<Notes>[^<]*</Notes>`)
)

// resolvePartTarget resolves a relationship target against the directory of
// the part that owns the relationships. Returns "" for external targets.
func resolvePartTarget(sourcePart string, rel pptx.RelationshipXML) string {
	if strings.EqualFold(rel.TargetMode, "External") {
		return ""
	}
	if strings.HasPrefix(rel.Target, "/") {
		return strings.TrimPrefix(path.Clean(rel.Target), "/")
	}
	return path.Clean(path.Join(path.Dir(sourcePart), rel.Target))
}

// relsOwner returns the part a .rels file belongs to ("" for the package
// root) and whether name is a .rels file at all.
func relsOwner(name string) (string, bool) {
	if !strings.HasSuffix(name, ".rels") {
		return "", false
	}
	dir, file := path.Split(name)
	if !strings.HasSuffix(dir, "_rels/") {
		return "", false
	}
	return strings.TrimSuffix(dir, "_rels/") + strings.TrimSuffix(file, ".rels"), true
}

// relsPartPath returns the .rels path of a part ("" is the package root).
func relsPartPath(part string) string {
	dir, file := path.Split(part)
	return dir + "_rels/" + file + ".rels"
}

func isPrunablePart(name string) bool {
	for _, p := range prunablePrefixes {
		if strings.HasPrefix(name, p) {
			return true
		}
	}
	return false
}

// readTemplateRels reads and parses the relationships of a template part.
func (ctx *singlePassContext) readTemplateRels(part string) []pptx.RelationshipXML {
	data, err := utils.ReadFileFromZipIndex(ctx.templateIndex, relsPartPath(part))
	if err != nil {
		return nil
	}
	var rels pptx.RelationshipsXML
	if err := xml.Unmarshal(data, &rels); err != nil {
		return nil
	}
	return rels.Relationships
}

// planTemplateParts decides, before any template file is copied, which
// template parts do not belong in a deck that drops the template's sample
// slides: the slide parts (identified through presentation.xml.rels, not by
// file number), everything only they reached (notes, media, charts, comments,
// tags, ...), and the template's thumbnail and reviewer-author parts. The
// result is ctx.dropParts, a set of ZIP entry names including .rels files.
func (ctx *singlePassContext) planTemplateParts() {
	ctx.dropParts = nil
	if ctx.templateReader == nil || ctx.templateIndex == nil {
		return
	}
	macros := ctx.macroTemplateParts()
	if !ctx.excludeTemplateSlides {
		rootRels := ctx.readTemplateRels("")
		ctx.dropParts = mergeDropSets(macros, ctx.strayTemplateParts(ctx.reachableTemplateParts(map[string]bool{}, rootRels)))
		return
	}

	cut, rootRels := ctx.cutTemplateEdges()
	reachable := ctx.reachableTemplateParts(cut, rootRels)

	drop := make(map[string]bool)
	for name := range ctx.templateIndex {
		subject := name
		if owner, isRels := relsOwner(name); isRels {
			subject = owner
		}
		if cut[subject] || (isPrunablePart(subject) && !reachable[subject]) {
			drop[name] = true
		}
	}
	ctx.dropParts = mergeDropSets(drop, macros, ctx.strayTemplateParts(reachable))
}

// mergeDropSets unions drop sets into one; nil when all are empty.
func mergeDropSets(sets ...map[string]bool) map[string]bool {
	var out map[string]bool
	for _, set := range sets {
		for name := range set {
			if out == nil {
				out = make(map[string]bool)
			}
			out[name] = true
		}
	}
	return out
}

// strayTemplateParts returns template parts the generator never reaches and
// that the package cannot type: everything under "[trash]/" (a design-tool
// export's leftovers) and any unreachable part with neither an Override nor a
// Default content type. Copied verbatim they fail strict output validation
// (OPC_MISSING_CONTENT_TYPE_OVERRIDE) and make PowerPoint offer a repair; no
// relationship reaches them, so dropping them changes nothing the deck uses
// (go-slide-creator-9ptir).
func (ctx *singlePassContext) strayTemplateParts(reachable map[string]bool) map[string]bool {
	var ct *pptx.ContentTypes
	if data, err := utils.ReadFileFromZipIndex(ctx.templateIndex, PathContentTypes); err == nil {
		ct, _ = pptx.ParseContentTypes(data)
	}
	stray := make(map[string]bool)
	for name := range ctx.templateIndex {
		subject := name
		if owner, isRels := relsOwner(name); isRels {
			subject = owner
		}
		if name == PathContentTypes || strings.HasSuffix(name, "/") || reachable[subject] {
			continue
		}
		if strings.HasPrefix(subject, "[trash]/") || (ct != nil && !partHasContentType(ct, name)) {
			stray[name] = true
		}
	}
	return stray
}

// partHasContentType reports whether [Content_Types].xml types the part by an
// Override or by a Default for its extension.
func partHasContentType(ct *pptx.ContentTypes, name string) bool {
	if ct.HasOverride("/" + name) {
		return true
	}
	ext := strings.TrimPrefix(strings.ToLower(path.Ext(name)), ".")
	return ext != "" && ct.HasDefault(ext)
}

// cutTemplateEdges returns the parts whose incoming edges are cut (slide
// parts, thumbnail, reviewer authors) and the package's root relationships.
func (ctx *singlePassContext) cutTemplateEdges() (map[string]bool, []pptx.RelationshipXML) {
	cut := make(map[string]bool)
	for _, rel := range ctx.readTemplateRels(PathPresentationXML) {
		switch pptx.NormalizeRelType(rel.Type) {
		case pptx.RelTypeSlide, relTypeCommentAuthors, relTypeModernAuthors:
			if t := resolvePartTarget(PathPresentationXML, rel); t != "" {
				cut[t] = true
			}
		}
	}
	rootRels := ctx.readTemplateRels("")
	for _, rel := range rootRels {
		if pptx.NormalizeRelType(rel.Type) == relTypeThumbnail {
			if t := resolvePartTarget("", rel); t != "" {
				cut[t] = true
			}
		}
	}

	return cut, rootRels
}

// reachableTemplateParts walks the relationships from the package root,
// skipping cut parts, and returns every part still reachable.
func (ctx *singlePassContext) reachableTemplateParts(cut map[string]bool, rootRels []pptx.RelationshipXML) map[string]bool {
	reachable := map[string]bool{"": true}
	var queue []string
	visit := func(part string) {
		if part == "" || cut[part] || reachable[part] {
			return
		}
		if _, ok := ctx.templateIndex[part]; !ok {
			return
		}
		reachable[part] = true
		queue = append(queue, part)
	}
	for _, rel := range rootRels {
		visit(resolvePartTarget("", rel))
	}
	// Synthetic layouts may relate to template parts (media, themes).
	for name, data := range ctx.syntheticFiles {
		owner, ok := relsOwner(name)
		if !ok {
			continue
		}
		var rels pptx.RelationshipsXML
		if xml.Unmarshal(data, &rels) != nil {
			continue
		}
		for _, rel := range rels.Relationships {
			visit(resolvePartTarget(owner, rel))
		}
	}
	for len(queue) > 0 {
		part := queue[0]
		queue = queue[1:]
		for _, rel := range ctx.readTemplateRels(part) {
			visit(resolvePartTarget(part, rel))
		}
	}
	return reachable
}

// macroTemplateParts returns the macro project of a macro-enabled template
// (.potm): the VBA project part, its signature and their .rels. The deck is
// written as a plain presentation, whose main content type cannot carry
// them, so they leave with the template's main content type
// (go-slide-creator-eku0k). nil for any other template.
func (ctx *singlePassContext) macroTemplateParts() map[string]bool {
	ctData, err := utils.ReadFileFromZipIndex(ctx.templateIndex, PathContentTypes)
	if err != nil {
		return nil
	}
	var contentTypes pptx.ContentTypesXML
	if xml.Unmarshal(ctData, &contentTypes) != nil {
		return nil
	}
	macro := false
	for _, ovr := range contentTypes.Overrides {
		if ovr.PartName == "/"+PathPresentationXML && ovr.ContentType == pptx.ContentTypeTemplateMainMacro {
			macro = true
		}
	}
	if !macro {
		return nil
	}
	drop := map[string]bool{}
	var walk func(owner string)
	walk = func(owner string) {
		for _, rel := range ctx.readTemplateRels(owner) {
			if owner == PathPresentationXML && pptx.NormalizeRelType(rel.Type) != relTypeVBAProject {
				continue
			}
			target := resolvePartTarget(owner, rel)
			if target == "" || drop[target] {
				continue
			}
			if _, ok := ctx.templateIndex[target]; !ok {
				continue
			}
			drop[target] = true
			if _, ok := ctx.templateIndex[relsPartPath(target)]; ok {
				drop[relsPartPath(target)] = true
			}
			walk(target)
		}
	}
	walk(PathPresentationXML)
	return drop
}

// writeRelsWithoutDropped rewrites a surviving template .rels file without
// relationships to dropped parts. It reports whether it wrote the file; a file
// that references no dropped part is left for the verbatim copy.
func (ctx *singlePassContext) writeRelsWithoutDropped(name string) (bool, error) {
	owner, ok := relsOwner(name)
	if !ok || len(ctx.dropParts) == 0 {
		return false, nil
	}
	data, err := utils.ReadFileFromZipIndex(ctx.templateIndex, name)
	if err != nil {
		return false, nil
	}
	var rels pptx.RelationshipsXML
	if err := xml.Unmarshal(data, &rels); err != nil {
		return false, nil
	}
	kept := make([]pptx.RelationshipXML, 0, len(rels.Relationships))
	for _, rel := range rels.Relationships {
		if t := resolvePartTarget(owner, rel); t != "" && ctx.dropParts[t] {
			continue
		}
		kept = append(kept, rel)
	}
	if len(kept) == len(rels.Relationships) {
		return false, nil
	}
	rels.Relationships = kept
	out, err := xml.Marshal(rels)
	if err != nil {
		return false, fmt.Errorf("failed to marshal %s: %w", name, err)
	}
	fw, err := utils.ZipCreateDeterministic(ctx.outputWriter, name)
	if err != nil {
		return false, fmt.Errorf("failed to create %s: %w", name, err)
	}
	if _, err := fw.Write(append([]byte(xml.Header), out...)); err != nil {
		return false, fmt.Errorf("failed to write %s: %w", name, err)
	}
	return true, nil
}

// stripTemplateSlideReferences removes the presentation.xml elements that
// refer to the template's removed slides by id or relationship: the p14
// section list and the custom shows.
func stripTemplateSlideReferences(presentationXML string) string {
	s := regexCustShowLst.ReplaceAllString(presentationXML, "")
	s = regexSectionExt.ReplaceAllString(s, "")
	return regexEmptyExtLst.ReplaceAllString(s, "")
}

// writeRewrittenTemplatePart writes the template parts that change when the
// template's slides are dropped: viewProps.xml (outline slide list) and
// docProps/core.xml. It reports whether name was handled.
func (ctx *singlePassContext) writeRewrittenTemplatePart(name string) (bool, error) {
	if !ctx.excludeTemplateSlides {
		return false, nil
	}
	var data []byte
	switch name {
	case "ppt/viewProps.xml":
		src, err := utils.ReadFileFromZipIndex(ctx.templateIndex, name)
		if err != nil {
			return false, nil
		}
		data = []byte(regexViewPropsSlds.ReplaceAllString(string(src), ""))
	case "docProps/core.xml":
		data = ctx.coreProperties()
	default:
		return false, nil
	}
	fw, err := utils.ZipCreateDeterministic(ctx.outputWriter, name)
	if err != nil {
		return false, fmt.Errorf("failed to create %s: %w", name, err)
	}
	if _, err := fw.Write(data); err != nil {
		return false, fmt.Errorf("failed to write %s: %w", name, err)
	}
	return true, nil
}

// coreProperties builds docProps/core.xml for a deck that dropped the
// template's slides: no template author or dates, a fixed timestamp for
// determinism and the first slide's title when there is one.
func (ctx *singlePassContext) coreProperties() []byte {
	title := ""
	if len(ctx.slideSpecs) > 0 {
		for _, item := range ctx.slideSpecs[0].Content {
			if item.PlaceholderID != "title" || item.Type != ContentText {
				continue
			}
			if s, ok := item.Value.(string); ok {
				title = strings.TrimSpace(s)
				break
			}
		}
	}
	var esc strings.Builder
	_ = xml.EscapeText(&esc, []byte(title))
	ts := utils.DeterministicTimestamp.Format("2006-01-02T15:04:05Z")
	return []byte(xml.Header +
		`<cp:coreProperties xmlns:cp="http://schemas.openxmlformats.org/package/2006/metadata/core-properties" ` +
		`xmlns:dc="http://purl.org/dc/elements/1.1/" xmlns:dcterms="http://purl.org/dc/terms/" ` +
		`xmlns:dcmitype="http://purl.org/dc/dcmitype/" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance">` +
		`<dc:title>` + esc.String() + `</dc:title><dc:creator>json2pptx</dc:creator>` +
		`<cp:lastModifiedBy>json2pptx</cp:lastModifiedBy><cp:revision>1</cp:revision>` +
		`<dcterms:created xsi:type="dcterms:W3CDTF">` + ts + `</dcterms:created>` +
		`<dcterms:modified xsi:type="dcterms:W3CDTF">` + ts + `</dcterms:modified></cp:coreProperties>`)
}

// stripTemplateTitles removes the template's sample slide titles and notes
// count from docProps/app.xml (HeadingPairs, TitlesOfParts, Notes).
func stripTemplateTitles(appXML string) string {
	return regexAppPartsProps.ReplaceAllString(appXML, "")
}

// removeContentTypeOverrides drops the Override entries of parts in drop. It
// returns ctData unchanged when nothing matches.
func removeContentTypeOverrides(ctData []byte, drop map[string]bool) ([]byte, error) {
	if len(drop) == 0 {
		return ctData, nil
	}
	var contentTypes pptx.ContentTypesXML
	if err := xml.Unmarshal(ctData, &contentTypes); err != nil {
		return nil, fmt.Errorf("failed to parse [Content_Types].xml: %w", err)
	}
	kept := make([]pptx.ContentTypeOverride, 0, len(contentTypes.Overrides))
	for _, ovr := range contentTypes.Overrides {
		if drop[strings.TrimPrefix(ovr.PartName, "/")] {
			continue
		}
		kept = append(kept, ovr)
	}
	if len(kept) == len(contentTypes.Overrides) {
		return ctData, nil
	}
	contentTypes.Overrides = kept
	out, err := xml.Marshal(contentTypes)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal [Content_Types].xml: %w", err)
	}
	return append([]byte(xml.Header), out...), nil
}
