package generator

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"log/slog"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/utils"
)

// regexSldLayoutID extracts the id attribute from <p:sldLayoutId id="NNN" .../> entries.
var regexSldLayoutID = regexp.MustCompile(`<p:sldLayoutId\b[^>]*\bid="(\d+)"`)

// regexSldMasterID extracts the id attribute from <p:sldMasterId id="NNN" .../> entries.
var regexSldMasterID = regexp.MustCompile(`<p:sldMasterId\b[^>]*\bid="(\d+)"`)

// tableFrameIDRegex matches the table frame's cNvPr so insertTableFrames can
// renumber its id. The optional trailing group is the alt text GenerateTableXML
// wrote; the replacement carries it through rather than dropping it.
var tableFrameIDRegex = regexp.MustCompile(`<p:cNvPr id="\d+" name="Table 1"( descr="[^"]*")?/>`)

// writeOutput performs the single-pass write operation.
// This orchestrates the writing of all components in the correct order.
//
// The function has been decomposed into smaller, focused methods:
//   - writeTemplateFiles: copies unchanged template files
//   - writeSlides: writes presentation.xml and new slides
//   - writeRelationships: writes all relationship files
//   - writeContentTypes: writes [Content_Types].xml
//   - writeMediaFiles: writes all media (images, charts, SVGs)
func (ctx *singlePassContext) writeOutput() error {
	// Pre-allocate relationship IDs for media inserts (images, charts, infographics)
	// This must be done before writing slides so p:pic elements have correct rIds
	ctx.allocateMediaRelIDs()

	// Pre-allocate relationship IDs for native SVG inserts
	// This must be done before writing slides so p:pic elements have correct rIds
	ctx.allocateNativeSVGRelIDs()

	// Generate the final panel group XML. Must run after allocateNativeSVGRelIDs()
	// so native-SVG panel icon rel IDs are already assigned.
	ctx.finalizePanelGroupXML()

	// Pre-allocate relationship IDs for background images.
	// This must be done after all other rel ID allocations so IDs don't conflict.
	ctx.allocateBackgroundRelIDs()

	// Stage a populated tableStyles.xml when tables were rendered. This must
	// run before writeTemplateFiles so the original file is skipped in favour
	// of the synthetic override.
	ctx.installTableStylesOverride()

	// Stage patched theme parts when a theme_override is set. This must run
	// before writeTemplateFiles so the template's original theme is skipped in
	// favour of the override (go-slide-creator-p327).
	ctx.applyThemeOverrideToThemeParts()

	// Resolve (or synthesize) the notes master that notes slides must relate
	// to. Runs after the theme override so a synthesized notes-master theme
	// copies the patched theme (go-slide-creator-s1uvj.28).
	if err := ctx.prepareNotesMaster(); err != nil {
		return err
	}

	// Decide which template parts are dropped with the sample slides.
	ctx.planTemplateParts()

	// Step 1: Copy unchanged template files
	if err := ctx.writeTemplateFiles(); err != nil {
		return err
	}

	// Step 1.5: Write synthetic layout files (from SynthesisManifest)
	if err := ctx.writeSyntheticFiles(); err != nil {
		return err
	}

	// Step 1.6: Write updated docProps/app.xml (if modified)
	if err := ctx.writeDocPropsApp(); err != nil {
		return err
	}

	// Step 2: Write modified presentation.xml and new slides
	if err := ctx.writeSlides(); err != nil {
		return err
	}

	// Step 3: Write all relationships files
	if err := ctx.writeRelationships(); err != nil {
		return err
	}

	// Step 4: Write [Content_Types].xml with image extensions
	if err := ctx.writeContentTypes(); err != nil {
		return err
	}

	// Step 5: Write media files (images, charts, SVGs)
	if err := ctx.writeMediaFiles(); err != nil {
		return err
	}

	// Step 6: Write speaker notes slides (notesSlide XML + rels)
	if err := ctx.writeNotesSlides(); err != nil {
		return err
	}

	return nil
}

// writeTemplateFiles copies unchanged files from the template to the output ZIP.
// It skips files that will be written separately (presentation.xml, slides, relationships).
// When excludeTemplateSlides is true, all template slide files are skipped.
func (ctx *singlePassContext) writeTemplateFiles() error { //nolint:gocognit,gocyclo // one skip rule per kind of template part, in copy order
	for _, f := range ctx.templateReader.File {
		// Skip presentation.xml - we have a modified version
		if f.Name == PathPresentationXML {
			continue
		}

		// Template slides, their notes and the media only they reached, and
		// the template's thumbnail / reviewer parts (planTemplateParts).
		if ctx.dropParts[f.Name] {
			continue
		}

		// Skip docProps/app.xml when we have an updated version
		if f.Name == PathDocPropsApp {
			if _, ok := ctx.modifiedFiles[PathDocPropsApp]; ok {
				continue
			}
		}

		// Skip presentation.xml.rels - we'll update it with new slide relationships
		if f.Name == PathPresentationRels {
			continue
		}

		// Skip [Content_Types].xml - we'll update it
		if f.Name == PathContentTypes {
			continue
		}

		// Parts rewritten without the template's slide references.
		if handled, err := ctx.writeRewrittenTemplatePart(f.Name); err != nil {
			return err
		} else if handled {
			continue
		}

		// Check if this is a template slide file
		if slideNum, ok := parseSlideNum(f.Name); ok {
			// This is a slide in the template
			if ctx.excludeTemplateSlides && slideNum <= ctx.existingSlides {
				// Skip all template slides when excluding them
				continue
			}
			if slideNum > ctx.existingSlides {
				// This shouldn't happen since we're creating new slides
				// but skip just in case
				continue
			}
		}

		// Check if this is a relationships file for a template slide
		if relSlideNum, ok := parseSlideRelsNum(f.Name); ok {
			// Skip template slide relationships when excluding template slides
			if ctx.excludeTemplateSlides && relSlideNum <= ctx.existingSlides {
				continue
			}
			if _, hasUpdates := ctx.slideRelUpdates[relSlideNum]; hasUpdates {
				// We'll write this later with updates
				continue
			}
			if _, hasNativeSVG := ctx.nativeSVGInserts[relSlideNum]; hasNativeSVG {
				// We'll write this later with native SVG relationships
				continue
			}
			if _, hasPanel := ctx.panelShapeInserts[relSlideNum]; hasPanel {
				// We'll write this later with panel icon relationships
				continue
			}
		}

		// Skip notes slide files that will be re-written by writeNotesSlides().
		// Templates like template_2 have existing notesSlide files; writing them
		// again creates duplicate ZIP entries that crash LibreOffice.
		//
		// Also skip template notes-slide files (and their .rels) tied to slides
		// that are being dropped via excludeTemplateSlides. Their rels target
		// ppt/slides/slideN.xml parts that no longer exist, which would emit
		// OPC_DANGLING_REL blocking findings.
		if strings.HasPrefix(f.Name, PathNotesSlides) {
			if noteSlideNum, ok := parseNotesSlideNum(f.Name); ok {
				if _, willRewrite := ctx.slideNotes[noteSlideNum]; willRewrite {
					continue
				}
				if ctx.excludeTemplateSlides && noteSlideNum <= ctx.existingSlides {
					continue
				}
			}
			if noteSlideNum, ok := parseNotesSlideRelsNum(f.Name); ok {
				if _, willRewrite := ctx.slideNotes[noteSlideNum]; willRewrite {
					continue
				}
				if ctx.excludeTemplateSlides && noteSlideNum <= ctx.existingSlides {
					continue
				}
			}
		}

		// Skip files that have been placed in syntheticFiles (e.g. normalized
		// slideLayout XMLs). writeSyntheticFiles() will write the updated
		// version; copying the template original here would create duplicate
		// ZIP entries that violate OPC and trigger PowerPoint's repair dialog.
		if _, willRewrite := ctx.syntheticFiles[f.Name]; willRewrite {
			continue
		}

		// When synthetic layouts exist, intercept slide master rels files
		// to add relationships for the synthetic layouts.
		if len(ctx.syntheticFiles) > 0 && strings.HasSuffix(f.Name, ".xml.rels") &&
			strings.Contains(f.Name, "slideMasters/_rels/") {
			if err := ctx.writeSlideMasterRelsWithSynthetic(f); err != nil {
				return fmt.Errorf("failed to write updated %s: %w", f.Name, err)
			}
			continue
		}

		// When synthetic layouts exist, intercept slide master XML files
		// to add <p:sldLayoutId> entries in <p:sldLayoutIdLst>.
		if len(ctx.syntheticFiles) > 0 && strings.HasSuffix(f.Name, ".xml") &&
			strings.Contains(f.Name, "ppt/slideMasters/") &&
			!strings.Contains(f.Name, "_rels/") {
			if err := ctx.writeSlideMasterXMLWithSynthetic(f); err != nil {
				return fmt.Errorf("failed to write updated %s: %w", f.Name, err)
			}
			continue
		}

		// Relationships to dropped template parts (thumbnail, viewProps slide
		// list, ...) are removed from surviving .rels files.
		if wrote, err := ctx.writeRelsWithoutDropped(f.Name); err != nil {
			return err
		} else if wrote {
			continue
		}

		// Copy unchanged file. A no-write run discards the archive, so the
		// copy (the cost of the template's size) is skipped: every phase that
		// can refuse a deck has already run.
		if ctx.noWrite {
			continue
		}
		if err := utils.CopyZipFile(ctx.outputWriter, f); err != nil {
			return fmt.Errorf("failed to copy %s: %w", f.Name, err)
		}
	}
	return nil
}

// writeSyntheticFiles writes synthetic layout files from SynthesisManifest to the output ZIP.
// These are layout XML and .rels files generated during template analysis when the template
// lacks required capabilities (e.g., two-column layouts).
func (ctx *singlePassContext) writeSyntheticFiles() error {
	if len(ctx.syntheticFiles) == 0 {
		return nil
	}

	// Sort paths for deterministic output ordering
	paths := make([]string, 0, len(ctx.syntheticFiles))
	for path := range ctx.syntheticFiles {
		paths = append(paths, path)
	}
	slices.Sort(paths)

	for _, path := range paths {
		fw, err := utils.ZipCreateDeterministic(ctx.outputWriter, path)
		if err != nil {
			return fmt.Errorf("failed to create synthetic file %s: %w", path, err)
		}
		if _, err := fw.Write(ctx.syntheticFiles[path]); err != nil {
			return fmt.Errorf("failed to write synthetic file %s: %w", path, err)
		}
	}
	return nil
}

// writeDocPropsApp writes the updated docProps/app.xml from modifiedFiles (if present).
func (ctx *singlePassContext) writeDocPropsApp() error {
	data, ok := ctx.modifiedFiles[PathDocPropsApp]
	if !ok {
		return nil
	}
	fw, err := utils.ZipCreateDeterministic(ctx.outputWriter, PathDocPropsApp)
	if err != nil {
		return fmt.Errorf("failed to create %s: %w", PathDocPropsApp, err)
	}
	if _, err := fw.Write(data); err != nil {
		return fmt.Errorf("failed to write %s: %w", PathDocPropsApp, err)
	}
	return nil
}

// updateAppProperties reads docProps/app.xml from the template, updates the slide count
// and word/paragraph estimates, and stores the result in modifiedFiles.
func (ctx *singlePassContext) updateAppProperties(slideCount int) {
	data, err := utils.ReadFileFromZipIndex(ctx.templateIndex, PathDocPropsApp)
	if err != nil {
		// No app.xml in template — nothing to update
		return
	}

	// Use lenient parsing: preserve the full XML as a string and only update
	// the specific elements we need to change. This preserves template-specific
	// extended properties (Company, TitlesOfParts, etc.) that a strict struct
	// would lose.
	content := string(data)

	// Count words and paragraphs from slide content
	words, paragraphs := ctx.countWordsAndParagraphs()

	content = replaceOrInsertXMLElement(content, "Slides", fmt.Sprintf("%d", slideCount))
	content = replaceOrInsertXMLElement(content, "Words", fmt.Sprintf("%d", words))
	content = replaceOrInsertXMLElement(content, "Paragraphs", fmt.Sprintf("%d", paragraphs))
	content = replaceOrInsertXMLElement(content, "HiddenSlides", "0")
	content = replaceOrInsertXMLElement(content, "TotalTime", "0")
	if ctx.excludeTemplateSlides {
		// The template's sample slide titles and notes count do not apply.
		content = stripTemplateTitles(content)
	}

	ctx.modifiedFiles[PathDocPropsApp] = []byte(content)

	slog.Debug("updated docProps/app.xml",
		slog.Int("slides", slideCount),
		slog.Int("words", words),
		slog.Int("paragraphs", paragraphs))
}

// countWordsAndParagraphs estimates word and paragraph counts from slide content.
func (ctx *singlePassContext) countWordsAndParagraphs() (words, paragraphs int) {
	for _, spec := range ctx.slideSpecs {
		for _, item := range spec.Content {
			switch item.Type {
			case ContentText:
				if text, ok := item.Value.(string); ok && text != "" {
					words += countWords(text)
					paragraphs++
				}
			case ContentBullets:
				if bullets, ok := item.Value.([]string); ok {
					for _, b := range bullets {
						words += countWords(b)
						paragraphs++
					}
				}
			}
		}
	}
	return words, paragraphs
}

// countWords counts whitespace-delimited tokens in a string.
func countWords(s string) int {
	return len(strings.Fields(s))
}

// replaceOrInsertXMLElement replaces <Tag>...</Tag> with <Tag>value</Tag>,
// or inserts it before </Properties> if not present.
func replaceOrInsertXMLElement(xml, tag, value string) string {
	openTag := "<" + tag + ">"
	closeTag := "</" + tag + ">"
	replacement := openTag + value + closeTag

	// Try to find and replace existing element
	startIdx := strings.Index(xml, openTag)
	if startIdx != -1 {
		endIdx := strings.Index(xml[startIdx:], closeTag)
		if endIdx != -1 {
			return xml[:startIdx] + replacement + xml[startIdx+endIdx+len(closeTag):]
		}
	}

	// Element not found — insert before </Properties>
	closingProps := "</Properties>"
	insertPos := strings.LastIndex(xml, closingProps)
	if insertPos == -1 {
		return xml // Can't find closing tag; return unchanged
	}
	return xml[:insertPos] + "  " + replacement + "\n" + xml[insertPos:]
}

// writeSlideMasterRelsWithSynthetic reads a slide master .rels file from the template,
// appends relationships for all synthetic layouts, and writes the updated version.
func (ctx *singlePassContext) writeSlideMasterRelsWithSynthetic(f *zip.File) error {
	// Read original rels data
	data, err := utils.ReadFileFromZipIndex(ctx.templateIndex, f.Name)
	if err != nil {
		return fmt.Errorf("failed to read %s: %w", f.Name, err)
	}

	// Parse existing relationships
	var rels pptx.RelationshipsXML
	if err := xml.Unmarshal(data, &rels); err != nil {
		return fmt.Errorf("failed to parse %s: %w", f.Name, err)
	}

	// Find the highest existing rId number
	maxRID := 0
	for _, rel := range rels.Relationships {
		if strings.HasPrefix(rel.ID, "rId") {
			if num, err := strconv.Atoi(rel.ID[3:]); err == nil && num > maxRID {
				maxRID = num
			}
		}
	}

	// Collect the synthetic layouts this master owns (sorted for deterministic
	// rId assignment); a layout is related from the one master its own rels name.
	layoutNames := ctx.syntheticLayoutNamesFor(strings.Replace(
		strings.Replace(f.Name, "slideMasters/_rels/", "slideMasters/", 1), ".xml.rels", ".xml", 1))

	// Add a relationship for each synthetic layout
	for _, name := range layoutNames {
		maxRID++
		rels.Relationships = append(rels.Relationships, pptx.RelationshipXML{
			ID:     fmt.Sprintf("rId%d", maxRID),
			Type:   pptx.RelTypeSlideLayout,
			Target: "../slideLayouts/" + name,
		})
	}

	// Marshal and write
	output, err := xml.Marshal(rels)
	if err != nil {
		return fmt.Errorf("failed to marshal %s: %w", f.Name, err)
	}

	fw, err := utils.ZipCreateDeterministic(ctx.outputWriter, f.Name)
	if err != nil {
		return fmt.Errorf("failed to create %s: %w", f.Name, err)
	}
	if _, err := fw.Write([]byte(xml.Header)); err != nil {
		return err
	}
	if _, err := fw.Write(output); err != nil {
		return err
	}

	slog.Debug("updated slide master rels with synthetic layouts",
		slog.String("path", f.Name),
		slog.Int("synthetic_count", len(layoutNames)))

	return nil
}

// syntheticLayoutNames returns the sorted list of truly new synthetic layout XML
// filenames (e.g., ["slideLayout99.xml"]). Layouts that already exist in the
// template (e.g., normalized existing layouts) are excluded — they don't need
// new relationships. This is used by both the .rels writer and the master XML
// writer to ensure consistent ordering and rId assignment.
func (ctx *singlePassContext) syntheticLayoutNames() []string {
	var names []string
	for path := range ctx.syntheticFiles {
		if strings.HasPrefix(path, "ppt/slideLayouts/") && strings.HasSuffix(path, ".xml") &&
			!strings.Contains(path, "_rels/") {
			// Skip layouts that already exist in the template — these were
			// merely normalized, not newly created, so they already have
			// relationships in the slide master rels.
			if _, exists := ctx.templateIndex[path]; exists {
				continue
			}
			names = append(names, strings.TrimPrefix(path, "ppt/slideLayouts/"))
		}
	}
	slices.Sort(names)
	return names
}

// slideMasterPathRe matches a slide master part path.
var slideMasterPathRe = regexp.MustCompile(`^ppt/slideMasters/slideMaster\d+\.xml$`)

// templateMasterPaths returns the template's slide master parts, sorted.
func (ctx *singlePassContext) templateMasterPaths() []string {
	var masters []string
	for name := range ctx.templateIndex {
		if slideMasterPathRe.MatchString(name) {
			masters = append(masters, name)
		}
	}
	slices.Sort(masters)
	return masters
}

// syntheticLayoutOwner returns the slide master part a synthetic layout is
// registered in: the one its own rels relate to. A layout whose rels name no
// master the template has goes to the first master, so it is registered once.
func (ctx *singlePassContext) syntheticLayoutOwner(layoutName string) string {
	masters := ctx.templateMasterPaths()
	readSynthetic := func(name string) ([]byte, error) {
		if data, ok := ctx.syntheticFiles[name]; ok {
			return data, nil
		}
		return nil, os.ErrNotExist
	}
	if target, err := template.MasterPathForLayout(readSynthetic, strings.TrimSuffix(layoutName, ".xml")); err == nil {
		if _, ok := ctx.templateIndex[target]; ok {
			return target
		}
	}
	if len(masters) > 0 {
		return masters[0]
	}
	return ""
}

// syntheticLayoutNamesFor returns the synthetic layouts registered in one
// slide master, sorted.
func (ctx *singlePassContext) syntheticLayoutNamesFor(masterPath string) []string {
	var names []string
	for _, name := range ctx.syntheticLayoutNames() {
		if owner := ctx.syntheticLayoutOwner(name); owner == masterPath || owner == "" {
			names = append(names, name)
		}
	}
	return names
}

// syntheticLayoutIDs allocates one sldLayoutId per synthetic layout, above
// every sldMasterId (presentation.xml) and sldLayoutId (every master) already
// in the package, in the order of the sorted layout names.
func (ctx *singlePassContext) syntheticLayoutIDs() map[string]int64 {
	if ctx.syntheticIDs != nil {
		return ctx.syntheticIDs
	}
	maxID := int64(2147483648)
	scan := func(re *regexp.Regexp, data []byte) {
		for _, match := range re.FindAllSubmatch(data, -1) {
			if id, err := strconv.ParseInt(string(match[1]), 10, 64); err == nil && id > maxID {
				maxID = id
			}
		}
	}
	if data, ok := ctx.modifiedFiles[PathPresentationXML]; ok {
		scan(regexSldMasterID, data)
	} else if data, err := utils.ReadFileFromZipIndex(ctx.templateIndex, PathPresentationXML); err == nil {
		scan(regexSldMasterID, data)
	}
	for _, master := range ctx.templateMasterPaths() {
		if data, err := utils.ReadFileFromZipIndex(ctx.templateIndex, master); err == nil {
			scan(regexSldLayoutID, data)
		}
	}
	ids := map[string]int64{}
	for _, name := range ctx.syntheticLayoutNames() {
		maxID++
		ids[name] = maxID
	}
	ctx.syntheticIDs = ids
	return ids
}

// writeSlideMasterXMLWithSynthetic reads a slide master XML from the template,
// appends <p:sldLayoutId> entries in <p:sldLayoutIdLst> for all synthetic layouts,
// and writes the updated version. The r:id values are derived using the same logic
// as writeSlideMasterRelsWithSynthetic to ensure consistency.
func (ctx *singlePassContext) writeSlideMasterXMLWithSynthetic(f *zip.File) error {
	layoutNames := ctx.syntheticLayoutNamesFor(f.Name)
	if len(layoutNames) == 0 {
		// No synthetic layout XMLs; just copy the master file unchanged
		return utils.CopyZipFile(ctx.outputWriter, f)
	}

	// Read the corresponding .rels file to compute the same rId assignments.
	// Path: ppt/slideMasters/slideMaster1.xml → ppt/slideMasters/_rels/slideMaster1.xml.rels
	baseName := f.Name[strings.LastIndex(f.Name, "/")+1:]
	relsPath := strings.Replace(f.Name, baseName, "_rels/"+baseName+".rels", 1)

	relsData, err := utils.ReadFileFromZipIndex(ctx.templateIndex, relsPath)
	if err != nil {
		// No .rels file found; copy master unchanged (shouldn't happen in valid PPTX)
		slog.Warn("no rels file found for slide master, copying unchanged",
			slog.String("master", f.Name), slog.String("expected_rels", relsPath))
		return utils.CopyZipFile(ctx.outputWriter, f)
	}

	// Find the max existing rId (same logic as writeSlideMasterRelsWithSynthetic)
	var rels pptx.RelationshipsXML
	if err := xml.Unmarshal(relsData, &rels); err != nil {
		return fmt.Errorf("failed to parse %s: %w", relsPath, err)
	}
	maxRID := 0
	for _, rel := range rels.Relationships {
		if strings.HasPrefix(rel.ID, "rId") {
			if num, err := strconv.Atoi(rel.ID[3:]); err == nil && num > maxRID {
				maxRID = num
			}
		}
	}

	// Build rId map: layoutName → rId (same assignment order as writeSlideMasterRelsWithSynthetic)
	rIDMap := make(map[string]string, len(layoutNames))
	for i, name := range layoutNames {
		rIDMap[name] = fmt.Sprintf("rId%d", maxRID+i+1)
	}

	// Read the master XML
	masterData, err := utils.ReadFileFromZipIndex(ctx.templateIndex, f.Name)
	if err != nil {
		return fmt.Errorf("failed to read %s: %w", f.Name, err)
	}

	masterStr := string(masterData)

	// Build the new entries. The ids come from one allocation above every
	// sldMasterId and sldLayoutId in the package, so no two collide.
	ids := ctx.syntheticLayoutIDs()
	var entries strings.Builder
	for _, name := range layoutNames {
		fmt.Fprintf(&entries, `<p:sldLayoutId id="%d" r:id="%s"/>`, ids[name], rIDMap[name])
	}

	// Find </p:sldLayoutIdLst> and insert before it
	insertTag := "</p:sldLayoutIdLst>"
	insertPos := strings.Index(masterStr, insertTag)
	if insertPos == -1 {
		// No <p:sldLayoutIdLst> found — this is unusual but handle gracefully
		slog.Warn("no <p:sldLayoutIdLst> found in slide master, copying unchanged",
			slog.String("path", f.Name))
		return utils.CopyZipFile(ctx.outputWriter, f)
	}

	// Splice in the new entries
	modified := masterStr[:insertPos] + entries.String() + masterStr[insertPos:]

	// Write the modified master XML
	fw, err := utils.ZipCreateDeterministic(ctx.outputWriter, f.Name)
	if err != nil {
		return fmt.Errorf("failed to create %s: %w", f.Name, err)
	}
	if _, err := io.WriteString(fw, modified); err != nil {
		return err
	}

	slog.Debug("updated slide master XML with synthetic layout IDs",
		slog.String("path", f.Name),
		slog.Int("synthetic_count", len(layoutNames)))

	return nil
}

// writeSlides writes the modified presentation.xml and all new slides to the output ZIP.
func (ctx *singlePassContext) writeSlides() error {
	// Write modified presentation.xml
	if data, ok := ctx.modifiedFiles[PathPresentationXML]; ok {
		fw, err := utils.ZipCreateDeterministic(ctx.outputWriter, PathPresentationXML)
		if err != nil {
			return fmt.Errorf("failed to create presentation.xml: %w", err)
		}
		if _, err := fw.Write(data); err != nil {
			return fmt.Errorf("failed to write presentation.xml: %w", err)
		}
	}

	// Write presentation.xml.rels with new slide relationships
	if err := ctx.writePresentationRelationships(); err != nil {
		return err
	}

	// Write new slides in deterministic order (sorted by slide number)
	slideNums := make([]int, 0, len(ctx.templateSlideData))
	for slideNum := range ctx.templateSlideData {
		slideNums = append(slideNums, slideNum)
	}
	slices.Sort(slideNums)

	for _, slideNum := range slideNums {
		if err := ctx.writeSingleSlide(slideNum, ctx.templateSlideData[slideNum]); err != nil {
			return err
		}
	}
	return nil
}

// writePresentationRelationships writes ppt/_rels/presentation.xml.rels with new slide relationships.
// Each new slide needs a relationship entry in this file to be recognized by PowerPoint/LibreOffice.
// When excludeTemplateSlides is true, template slide relationships are removed.
func (ctx *singlePassContext) writePresentationRelationships() error {
	// Skip if no template reader (e.g., in tests that don't set up full context)
	if ctx.templateReader == nil {
		return nil
	}

	// Skip if no new slides to add
	if len(ctx.slideSpecs) == 0 {
		return nil
	}

	relsFileName := PathPresentationRels

	// Read existing relationships from template
	existingRelsData, err := utils.ReadFileFromZipIndex(ctx.templateIndex, relsFileName)
	if err != nil {
		return fmt.Errorf("failed to read %s: %w", relsFileName, err)
	}

	// Parse existing relationships
	var existingRels pptx.RelationshipsXML
	if err := xml.Unmarshal(existingRelsData, &existingRels); err != nil {
		return fmt.Errorf("failed to parse %s: %w", relsFileName, err)
	}

	// When excluding template slides, filter out slide relationships and
	// those to other dropped template parts (reviewer authors, macros).
	if ctx.excludeTemplateSlides || len(ctx.dropParts) > 0 {
		filteredRels := make([]pptx.RelationshipXML, 0, len(existingRels.Relationships))
		for _, rel := range existingRels.Relationships {
			// Keep non-slide relationships (masters, layouts, themes, etc.)
			if ctx.excludeTemplateSlides && pptx.NormalizeRelType(rel.Type) == pptx.RelTypeSlide {
				continue
			}
			if t := resolvePartTarget(PathPresentationXML, rel); t != "" && ctx.dropParts[t] {
				continue
			}
			filteredRels = append(filteredRels, rel)
		}
		existingRels.Relationships = filteredRels
	}

	// Calculate starting slide number
	startSlideNum := ctx.existingSlides + 1
	if ctx.excludeTemplateSlides {
		startSlideNum = 1
	}

	// Add relationships for each new slide
	// Relationship IDs must match those used in presentation.xml's p:sldIdLst
	// The rId mapping is built in prepareSlides to ensure unique IDs
	for i := range ctx.slideSpecs {
		slideNum := startSlideNum + i
		rID := ctx.slideRelIDs[slideNum]
		existingRels.Relationships = append(existingRels.Relationships, pptx.RelationshipXML{
			ID:     rID,
			Type:   "http://schemas.openxmlformats.org/officeDocument/2006/relationships/slide",
			Target: fmt.Sprintf("slides/slide%d.xml", slideNum), // Relative to ppt/_rels/
		})
	}
	if nm := ctx.notesMaster; nm != nil && nm.synthesized {
		existingRels.Relationships = append(existingRels.Relationships, pptx.RelationshipXML{
			ID:     nm.presRelID,
			Type:   pptx.RelTypeNotesMaster,
			Target: strings.TrimPrefix(nm.part, "ppt/"),
		})
	}

	if _, ok := ctx.syntheticFiles[PathTableStyles]; ok {
		addTableStylesRelationship(&existingRels)
	}

	// Marshal and write
	relsOutput, err := xml.Marshal(existingRels)
	if err != nil {
		return fmt.Errorf("failed to marshal %s: %w", relsFileName, err)
	}

	fw, err := utils.ZipCreateDeterministic(ctx.outputWriter, relsFileName)
	if err != nil {
		return fmt.Errorf("failed to create %s: %w", relsFileName, err)
	}
	if _, err := fw.Write([]byte(xml.Header)); err != nil {
		return fmt.Errorf("failed to write XML header for %s: %w", relsFileName, err)
	}
	if _, err := fw.Write(relsOutput); err != nil {
		return fmt.Errorf("failed to write %s: %w", relsFileName, err)
	}

	return nil
}

// writeSingleSlide writes a single slide to the output ZIP, handling media and native SVG inserts.
func (ctx *singlePassContext) writeSingleSlide(slideNum int, slide *slideXML) error {
	slidePath := SlidePath(slideNum)
	_, linkIDs, err := ctx.hyperlinkRelationships(slideNum)
	if err != nil {
		return err
	}

	slide, lay := ctx.pruneSlide(slideNum, slide)

	// Marshal slide XML (no indentation — saves ~15-25% marshal time in ZIP archives)
	slideData, err := xml.Marshal(slide)
	if err != nil {
		return fmt.Errorf("failed to marshal slide %d: %w", slideNum, err)
	}

	slideData, err = ctx.insertSlideLayers(slideNum, slideData, lay, linkIDs)
	if err != nil {
		return err
	}
	slideData = ctx.finishSlideXML(slideNum, slideData, linkIDs)

	fw, err := utils.ZipCreateDeterministic(ctx.outputWriter, slidePath)
	if err != nil {
		return fmt.Errorf("failed to create %s: %w", slidePath, err)
	}
	if _, err := fw.Write([]byte(xml.Header)); err != nil {
		return fmt.Errorf("failed to write XML header: %w", err)
	}
	if _, err := fw.Write(slideData); err != nil {
		return fmt.Errorf("failed to write slide data: %w", err)
	}
	return nil
}

// slideLayers records which insert layers a slide carries. pruneSlide finds
// them while removing the placeholder shapes they replace; insertSlideLayers
// writes them back into the marshalled XML.
type slideLayers struct {
	tableInserts []tableInsert
	hasTable     bool
	mediaRels    []mediaRel
	hasMedia     bool
	panelInserts []panelShapeInsert
	hasPanel     bool
	nativeSVGs   []nativeSVGInsert
	hasNativeSVG bool
	// skipFooter is true when the deck footer is suppressed on this slide.
	skipFooter bool
}

// pruneSlide removes the placeholder shapes that an insert layer replaces, the
// template footer placeholders and any placeholder left empty, and reports the
// layers the slide carries.
func (ctx *singlePassContext) pruneSlide(slideNum int, slide *slideXML) (*slideXML, slideLayers) {
	var lay slideLayers

	// Every insert records the index of the placeholder it replaces in the
	// UNFILTERED shape list, so the indices are gathered first and the list is
	// filtered once: filtering after each kind shifted the later indices and
	// deleted populated neighbours (go-slide-creator-ue9tg).
	remove := make(map[int]bool)
	lay.tableInserts, lay.hasTable = ctx.tableInserts[slideNum]
	for _, t := range lay.tableInserts {
		remove[t.placeholderIdx] = true
	}
	lay.mediaRels, lay.hasMedia = ctx.slideRelUpdates[slideNum]
	for _, mr := range lay.mediaRels {
		remove[mr.placeholderIdx] = true
	}
	lay.panelInserts, lay.hasPanel = ctx.panelShapeInserts[slideNum]
	for _, ins := range lay.panelInserts {
		remove[ins.placeholderIdx] = true
	}
	lay.nativeSVGs, lay.hasNativeSVG = ctx.nativeSVGInserts[slideNum]
	for _, svg := range lay.nativeSVGs {
		remove[svg.placeholderIdx] = true
	}
	slide = removeShapesAt(slide, remove)

	slide, lay.skipFooter = ctx.pruneFooterPlaceholders(slideNum, slide)

	// Remove any remaining empty placeholder shapes that were not populated
	// with content. Layout-inherited placeholders (e.g., subtitle on closing
	// slides) can appear as blank shapes that overlap populated content in
	// PowerPoint, even though LibreOffice ignores them.
	return removeEmptyPlaceholders(slide), lay
}

// pruneFooterPlaceholders removes the template footer placeholder shapes
// (dt, ftr, sldNum) and reports whether the deck footer is skipped on this
// slide.
// When our footer feature is enabled, remove ALL footer placeholders
// (we inject our own populated footer shapes later as raw XML).
// When footers are disabled (or skipped for this slide), remove only EMPTY
// footer placeholders to prevent blank shapes from reserving space.
func (ctx *singlePassContext) pruneFooterPlaceholders(slideNum int, slide *slideXML) (*slideXML, bool) {
	skipFooterThisSlide := false
	// Fit the left footer line once for the whole deck, so every slide drops
	// the same segments (go-slide-creator-m2tlt).
	ctx.resolveFooterLineForDeck()
	if spec, ok := ctx.slideContentMap[slideNum]; ok {
		skipFooterThisSlide = spec.SkipFooter
	}
	// A photo under the footer band leaves the footer text and page number
	// unverifiable against its pixels: omit them, as on title / closing
	// slides, and say so (go-slide-creator-3bph8).
	if !skipFooterThisSlide && ctx.footerConfig != nil && ctx.footerConfig.Enabled && ctx.suppressChromeOverPicture(slideNum) {
		skipFooterThisSlide = true
	}
	if ctx.footerConfig != nil && ctx.footerConfig.Enabled && !skipFooterThisSlide {
		// A layout that declares the footer placeholders has them filled with
		// the deck's chrome afterwards (insertFooterPlaceholders); remember
		// which the slide carries before they leave the tree.
		if spec, ok := ctx.slideContentMap[slideNum]; ok && ctx.footerPlacementForLayout(spec.LayoutID).mode == footerModeFill {
			if ctx.footerPlaceholderRefs == nil {
				ctx.footerPlaceholderRefs = map[int][]footerPlaceholderRef{}
			}
			ctx.footerPlaceholderRefs[slideNum] = footerPlaceholderRefsOf(slide)
		}
		slide = removeFooterPlaceholders(slide)
	} else if ctx.footerConfig != nil && ctx.footerConfig.Enabled {
		// The deck's own footer is suppressed on this slide (title/closing):
		// the template's literal footer text ("Confidential 2024") must not
		// show here while every other slide carries the deck footer
		// (go-slide-creator-csclk.89).
		slide = removeFooterPlaceholders(slide)
	} else {
		slide = removeEmptyFooterPlaceholders(slide)
	}
	return slide, skipFooterThisSlide
}

// insertSlideLayers writes every shape layer into the marshalled slide XML.
// The layers are inserted in z-order: insertion order decides what paints on
// top, so it must not change.
func (ctx *singlePassContext) insertSlideLayers(slideNum int, slideData []byte, lay slideLayers, linkIDs map[string]string) ([]byte, error) {
	var err error

	// Insert table graphicFrame elements (replacing removed placeholder shapes)
	if lay.hasTable {
		slideData, err = insertTableFrames(slideData, lay.tableInserts)
		if err != nil {
			return nil, fmt.Errorf("failed to insert table frames for slide %d: %w", slideNum, err)
		}
	}

	// Scrims under text on a picture go in before the pictures: each insertion
	// at the start of the tree lands beneath the last, so the pictures end up
	// below the scrim and the text above it (go-slide-creator-zpmwi).
	slideData, err = ctx.insertTextScrims(slideNum, slideData)
	if err != nil {
		return nil, err
	}

	// Insert p:pic elements for regular media (images, charts, infographics)
	// We do this by string manipulation after marshaling (since our XML structs
	// don't include p:pic support, and the pptx.GeneratePic generates proper XML)
	if lay.hasMedia {
		slideData, err = ctx.insertMediaPics(slideNum, slideData, lay.mediaRels)
		if err != nil {
			return nil, fmt.Errorf("failed to insert media pics for slide %d: %w", slideNum, err)
		}
	}

	// Insert native panel group shapes (p:grpSp elements)
	if lay.hasPanel {
		slideData, err = insertPanelGroups(slideData, lay.panelInserts)
		if err != nil {
			return nil, fmt.Errorf("failed to insert panel groups for slide %d: %w", slideNum, err)
		}
	}

	// Insert raw shape XML fragments (e.g., from shape_grid)
	slideData, err = ctx.insertGridRawShapes(slideNum, slideData)
	if err != nil {
		return nil, err
	}

	// Cloned stencil shapes (stencil_render.go), with their own ids and rIds.
	slideData, err = ctx.insertStencilShapes(slideNum, slideData)
	if err != nil {
		return nil, fmt.Errorf("failed to insert stencil shapes for slide %d: %w", slideNum, err)
	}

	// Deferred base pictures are inserted after grid XML so InsertAtStart
	// places them below their native overlays and layers.
	if lay.hasMedia {
		slideData, err = ctx.insertMediaPicsPhase(slideNum, slideData, ctx.slideRelUpdates[slideNum], true)
		if err != nil {
			return nil, fmt.Errorf("insert layered base pictures for slide %d: %w", slideNum, err)
		}
	}

	slideData, err = ctx.insertBackgroundScrim(slideNum, slideData)
	if err != nil {
		return nil, err
	}

	slideData, err = ctx.insertContentScrim(slideNum, slideData)
	if err != nil {
		return nil, err
	}

	slideData, err = ctx.insertCoverFurniture(slideNum, slideData)
	if err != nil {
		return nil, err
	}

	slideData, err = ctx.insertNavigator(slideNum, slideData)
	if err != nil {
		return nil, err
	}

	// Insert native SVG icon pics AFTER raw shapes so icons render on top
	// of the accent-colored shape_grid cells (later in spTree = higher z-order)
	if lay.hasNativeSVG {
		slideData, err = ctx.insertNativeSVGPics(slideNum, slideData, lay.nativeSVGs)
		if err != nil {
			return nil, fmt.Errorf("failed to insert native SVG pics for slide %d: %w", slideNum, err)
		}
	}

	// Overlays go in LAST of the shape layers, so a numbered badge or an arrow
	// paints on top of the screenshot, chart or grid cell it annotates. They used
	// to ride along in RawShapeXML, which is inserted at the START of the spTree,
	// and a badge placed squarely on a picture was simply invisible
	// (go-slide-creator-yomm).
	if spec, ok := ctx.slideContentMap[slideNum]; ok && len(spec.OverlayShapeXML) > 0 {
		slideData, err = insertOverlayShapes(slideData, spec.OverlayShapeXML)
		if err != nil {
			return nil, fmt.Errorf("failed to insert overlay shapes for slide %d: %w", slideNum, err)
		}
	}

	ctx.reportContentOverChrome(slideNum, slideData)
	ctx.reportBusyBackground(slideNum)

	slideData, err = ctx.insertTakeawayAndSource(slideNum, slideData, linkIDs)
	if err != nil {
		return nil, err
	}

	// Insert footer shapes if enabled and not skipped for this slide
	if ctx.footerConfig != nil && ctx.footerConfig.Enabled && !lay.skipFooter {
		slideData = ctx.insertEngineFooters(slideNum, slideData)
	}
	slideData = ctx.fixEngineTextOnGround(slideNum, slideData)
	return slideData, nil
}

// insertEngineFooters draws the engine's own footer boxes, for a layout that
// leaves the footer to the engine. A layout that declares footer placeholders
// has them filled in finishSlideXML, after the case pin (they inherit the
// layout's capitalisation); one that declares none carries no footer chrome on
// purpose.
func (ctx *singlePassContext) insertEngineFooters(slideNum int, slideData []byte) []byte {
	layoutID := ""
	if spec, ok := ctx.slideContentMap[slideNum]; ok {
		layoutID = spec.LayoutID
	}
	if ctx.footerOwnsPlaceholders(layoutID) {
		return slideData
	}
	return ctx.insertSlideFooters(slideNum, slideData)
}

// insertGridRawShapes inserts the raw shape XML fragments the slide carries
// (e.g. from shape_grid), first enforcing text contrast inside each grid cell.
func (ctx *singlePassContext) insertGridRawShapes(slideNum int, slideData []byte) ([]byte, error) {
	spec, ok := ctx.slideContentMap[slideNum]
	if !ok || len(spec.RawShapeXML) == 0 {
		return slideData, nil
	}
	shapes := spec.RawShapeXML
	// Enforce WCAG AA text contrast within each shape_grid cell,
	// unless the slide opts out via contrast_check: false.
	if spec.ContrastCheck == nil || *spec.ContrastCheck {
		// Map the 1-based slideNum back to the 0-based input slides index so
		// contrast swap finding paths align with the rest of the fit report.
		slideIndex := slideNum - ctx.calculateStartingSlideNum()
		layoutTheme := ctx.themeForLayout(spec.LayoutID)
		var gridSwaps []ContrastSwap
		original := slices.Clone(shapes)
		shapes, gridSwaps = enforceShapeGridContrast(shapes, layoutTheme.colors, layoutTheme.whiteTextSafeHex, slideIndex, canvasOf(ctx.shapeGridBackgrounds[slideNum]))
		// Cells on a picture background (an unknown canvas) were left alone;
		// each is judged against the artwork under its own frame.
		if ctx.shapeGridBackgrounds[slideNum] == "" && spec.Background == nil {
			gridSwaps = append(gridSwaps, ctx.fixGridTextOverLayoutArt(shapes, spec.LayoutID, slideIndex)...)
		}
		shapes, gridSwaps = ctx.fixGridTextOnGround(original, shapes, gridSwaps, spec, slideIndex, ctx.shapeGridBackgrounds[slideNum])
		shapes, gridSwaps = ctx.fixGridTextOnPanels(original, shapes, gridSwaps, spec, slideIndex, ctx.shapeGridBackgrounds[slideNum])
		AttributeGridSwaps(gridSwaps, spec.RawShapeSources, slideIndex)
		ctx.contrastSwaps = append(ctx.contrastSwaps, gridSwaps...)
	}
	ctx.reportGridReadability(shapes, spec.RawShapeSources, spec.GridTextRoles, slideNum-ctx.calculateStartingSlideNum(), spec.GridFrameScale)
	shapes = wrapExhibitGroup(slideData, shapes, len(spec.IconInserts) > 0 || len(spec.ImageInserts) > 0 || len(spec.OverlayShapeXML) > 0)
	slideData, err := insertRawShapes(slideData, shapes)
	if err != nil {
		return nil, fmt.Errorf("failed to insert raw shapes for slide %d: %w", slideNum, err)
	}
	return slideData, nil
}

// insertBackgroundScrim inserts the background scrim.
// The background scrim goes in AFTER the grid shapes so it lands first in
// the tree: above the background image (which lives in <p:bg>, outside the
// tree) and below every placeholder, grid cell and picture
// (go-slide-creator-uy5s).
func (ctx *singlePassContext) insertBackgroundScrim(slideNum int, slideData []byte) ([]byte, error) {
	spec, ok := ctx.slideContentMap[slideNum]
	if !ok || spec.Background == nil || spec.Background.Overlay == nil {
		return slideData, nil
	}
	scrimID := pptx.NewShapeIDAllocator(slideData).Alloc()
	scrim, scrimErr := backgroundScrimXML(spec.Background.Overlay, ctx.slideWidth, ctx.slideHeight, scrimID)
	if scrimErr != nil {
		return nil, fmt.Errorf("slide %d: %w", slideNum, scrimErr)
	}
	if len(scrim) == 0 {
		return slideData, nil
	}
	slideData, err := insertRawShapes(slideData, [][]byte{scrim})
	if err != nil {
		return nil, fmt.Errorf("failed to insert background scrim for slide %d: %w", slideNum, err)
	}
	return slideData, nil
}

// insertTakeawayAndSource inserts the takeaway headline and source note into
// the band stack the template profile derives from this layout (body column
// x-range, above the footer chrome). Takeaway goes BEFORE the source note so
// attribution renders below it. When the bands do not fit the layout, they are
// skipped rather than overlapping title/footer chrome; preflight reports the
// same condition as a chrome_band_no_fit finding.
func (ctx *singlePassContext) insertTakeawayAndSource(slideNum int, slideData []byte, linkIDs map[string]string) ([]byte, error) {
	slideData, err := ctx.insertPictureCaptions(slideNum, slideData)
	if err != nil {
		return nil, fmt.Errorf("failed to insert picture caption for slide %d: %w", slideNum, err)
	}
	takeawayText, hasTakeaway := ctx.slideTakeaways[slideNum]
	sourceText, hasSource := ctx.slideSources[slideNum]
	if !hasTakeaway && !hasSource {
		return slideData, nil
	}
	frame := ctx.chromeFrameForSlide(slideNum)
	if !frame.Fits {
		ctx.warnings = append(ctx.warnings, fmt.Sprintf("slide %d: takeaway/source band does not fit layout %q; band skipped (chrome_band_no_fit)", slideNum, ctx.slideContentMap[slideNum].LayoutID))
		return slideData, nil
	}
	place := ctx.placeBands(slideNum, slideData, frame, hasTakeaway, frame.TakeawayBeside, hasSource)
	if hasTakeaway && place.takeawayShown {
		st := ctx.themeForSlide(slideNum)
		layoutID := ctx.slideContentMap[slideNum].LayoutID
		// The band's accent steps to a theme colour that reads against the
		// layout's own background, as a pattern's default accent does: navy on
		// a navy layout is a band that vanishes (go-slide-creator-olhno).
		canvas, _ := ctx.slideCanvasHex(slideNum, layoutID)
		style := takeawayStyle{FontName: st.bodyFont, InkHex: ctx.takeawayInkForSlide(slideNum, layoutID), Accent: patterns.PrimaryFillOnCanvas(st.colors, canvas), Frame: ctx.slideFrameScale()}
		if frame.TakeawayBeside {
			slideData, err = insertBesideTakeaway(slideData, takeawayText, besideTakeawayBounds(slideData, takeawayText, frame, style), style, ctx.corners)
		} else {
			slideData, err = insertStyledTakeaway(slideData, takeawayText, place.takeaway, style)
		}
		if err != nil {
			return nil, fmt.Errorf("failed to insert takeaway for slide %d: %w", slideNum, err)
		}
	}
	if hasSource && place.sourceShown {
		var slideJump bool
		if spec, ok := ctx.slideContentMap[slideNum]; ok && spec.SourceLink != nil {
			slideJump = spec.SourceLink.Slide > 0
		}
		slideData, err = insertLinkedSourceNoteAt(slideData, sourceText, place.source, linkIDs["source"], slideJump, framedHPt(sourceNoteFontSize, ctx.slideFrameScale()), ctx.sourceNoteInkForSlide(slideNum, ctx.slideContentMap[slideNum].LayoutID))
		if err != nil {
			return nil, fmt.Errorf("failed to insert source note for slide %d: %w", slideNum, err)
		}
	}
	return slideData, nil
}

// insertSlideFooters inserts the deck footer shapes. A failure is a warning,
// not an error: the slide is still written without its footer.
func (ctx *singlePassContext) insertSlideFooters(slideNum int, slideData []byte) []byte {
	var footerPositions map[string]*transformXML
	layoutID := ""
	if spec, ok := ctx.slideContentMap[slideNum]; ok {
		footerPositions = alignFooterWithInsetContent(ctx.getFooterPositionsForLayout(spec.LayoutID), ctx.chromeFrameForLayout(spec.LayoutID, "", false))
		layoutID = spec.LayoutID
	}
	// Chrome is injected as schemeClr tx1, which a layout that inverts its
	// color map renders in its own background color — an invisible footer and
	// no finding anywhere (go-slide-creator-hln7). Pick the color against the
	// background the slide will actually show.
	slideIndex := slideNum - ctx.calculateStartingSlideNum()
	colorHex := ctx.chromeTextColorForLayout(layoutID, slideIndex)
	if hex := ctx.chromeOverPictureInk[slideNum]; hex != "" {
		colorHex = hex // the colour chosen against the photo under the footer
	}
	obstacles := ctx.footerObstaclesForLayout(layoutID)
	slideData, err := insertFootersAvoiding(slideData, ctx.footerWithoutLayoutDuplicate(layoutID, slideIndex), footerPositions, ctx.themeForLayout(layoutID).bodyFont, colorHex, slideIndex, obstacles, ctx.slideWidth)
	if err != nil {
		ctx.warnings = append(ctx.warnings, fmt.Sprintf("failed to insert footer for slide %d: %v", slideNum, err))
	}
	return slideData
}

// finishSlideXML applies the passes that run on the fully assembled slide XML:
// the readability report, namespace fix, transition, background and hyperlink
// relationship ids.
func (ctx *singlePassContext) finishSlideXML(slideNum int, slideData []byte, linkIDs map[string]string) []byte {
	// Every shape now stores the shrink it needs; say so when that shrink leaves
	// the text unreadable (go-slide-creator-wvr0).
	ctx.reportUnreadableAutofit(slideData, slideNum)

	// Fix OOXML namespace prefixes for compatibility with LibreOffice/PowerPoint
	slideData = fixOOXMLNamespaces(slideData)
	slideData = pinAuthoredCase(slideData)
	slideData = ctx.insertFooterPlaceholders(slideNum, slideData)
	// Last over the text: every placeholder and added box is in place and
	// carries its prefixes.
	slideData = ctx.uniformOpenGroundInk(slideNum, slideData)

	// Insert transition and build animation XML if present. This MUST run after
	// fixOOXMLNamespaces: the insertion anchors (<p:clrMapOvr>, </p:cSld>,
	// </p:sld>) only exist once prefixes have been applied.
	if spec, ok := ctx.slideContentMap[slideNum]; ok {
		slideData = insertTransitionAndBuild(slideData, spec.Transition, spec.TransitionSpeed, spec.Build)
	}

	// Insert the background after the namespace fix (it uses already-prefixed
	// p: and a: tags). An image wins the <p:bg> slot when both are set — it
	// paints over the fill anyway (go-slide-creator-uy5s).
	bgMedia, hasBg := ctx.slideBgMedia[slideNum]
	switch {
	case hasBg && bgMedia.relID != "":
		slideData = insertBackgroundImage(slideData, bgMedia.relID)
	default:
		if spec, ok := ctx.slideContentMap[slideNum]; ok && spec.Background != nil {
			slideData = insertBackgroundColor(slideData, spec.Background.Color)
		}
	}
	for marker, id := range linkIDs {
		if marker == "source" {
			continue
		}
		slideData = bytes.ReplaceAll(slideData, []byte(`r:id="`+marker+`"`), []byte(`r:id="`+id+`"`))
	}
	return localizeLang(pptx.FloorFontSizes(slideData), ctx.lang)
}

// insertTableFrames inserts <p:graphicFrame> elements for tables before </p:spTree>.
func insertTableFrames(slideData []byte, tables []tableInsert) ([]byte, error) {
	var frames []string
	nextShapeID := findMaxShapeID(slideData) + 1
	for i, t := range tables {
		name := t.name
		if name == "" {
			name = fmt.Sprintf("Table %d", i+1)
		}
		var esc bytes.Buffer
		_ = xml.EscapeText(&esc, []byte(name)) // bytes.Buffer writes cannot fail
		frame := tableFrameIDRegex.ReplaceAllString(t.graphicFrameXML, fmt.Sprintf(`<p:cNvPr id="%d" name="%s"${1}/>`, nextShapeID, strings.ReplaceAll(esc.String(), "$", "$$")))
		frames = append(frames, frame)
		nextShapeID++
	}

	insertion := strings.Join(frames, "\n")
	return pptx.InsertIntoSpTree(slideData, []byte(insertion), pptx.InsertAtEnd)
}

// insertMediaPics inserts p:pic elements for media content (images, charts, infographics).
// Pictures sit below text placeholders so a full-bleed image cannot hide a
// populated title or subtitle. Raw shape-grid cells are inserted later at the
// start of the tree, leaving their pictures above the cells as before.
// Relationship IDs are already assigned during writeNewSlideRelationships.
func (ctx *singlePassContext) insertMediaPics(slideNum int, slideData []byte, mediaRels []mediaRel) ([]byte, error) {
	return ctx.insertMediaPicsPhase(slideNum, slideData, mediaRels, false)
}

func (ctx *singlePassContext) insertMediaPicsPhase(slideNum int, slideData []byte, mediaRels []mediaRel, behindRawShapes bool) ([]byte, error) {
	slog.Debug("insertMediaPics: processing media relationships",
		slog.Int("slide_num", slideNum),
		slog.Int("media_rel_count", len(mediaRels)))
	for i, mr := range mediaRels {
		slog.Debug("insertMediaPics: media relationship details",
			slog.Int("index", i),
			slog.String("rel_id", mr.relID),
			slog.String("media_file_name", mr.mediaFileName),
			slog.Int("placeholder_idx", mr.placeholderIdx),
			slog.Int64("extent_cx", mr.extentCX),
			slog.Int64("extent_cy", mr.extentCY))
	}

	// Find the next shape ID using pre-compiled regex (faster than O(n) string scan)
	maxID := findMaxShapeID(slideData)
	nextShapeID := maxID + 1
	if nextShapeID < 100 {
		nextShapeID = 100 // Start high to avoid conflicts with typical OOXML IDs
	}

	// Generate p:pic elements for each media item
	var picsToInsert []string
	for i := range mediaRels {
		mr := &mediaRels[i]
		if mr.behindRawShapes != behindRawShapes {
			continue
		}
		mr.shapeID = nextShapeID
		nextShapeID++

		// Skip if no dimensions (shape wasn't properly configured)
		if mr.extentCX == 0 && mr.extentCY == 0 {
			continue
		}

		if mr.chartPart > 0 {
			picsToInsert = append(picsToInsert, string(chartFrameXML(mr)))
			continue
		}

		// Generate p:pic XML using the pptx package
		// relID is assigned during writeNewSlideRelationships (rId2, rId3, etc.)
		picXML, err := pptx.GeneratePic(pptx.PicOptions{
			ID:             mr.shapeID,
			PNGRelID:       mr.relID,
			Description:    mr.description,
			OffsetX:        mr.offsetX,
			OffsetY:        mr.offsetY,
			ExtentCX:       mr.extentCX,
			ExtentCY:       mr.extentCY,
			OmitNamespaces: true,
			SrcRect:        mr.crop,
			Geometry:       mr.geometry,
			PlaceholderXML: mr.origin.PlaceholderXML,
			Rot:            mr.origin.Rot,
			FlipH:          mr.origin.FlipH,
			FlipV:          mr.origin.FlipV,
			GeometryXML:    mr.origin.GeometryXML,
			LineXML:        mr.origin.LineXML,
		})
		if err != nil {
			return nil, fmt.Errorf("failed to generate p:pic for media: %w", err)
		}
		picsToInsert = append(picsToInsert, string(picXML))
	}

	// Store the updated media rels back (with shape IDs)
	ctx.slideRelUpdates[slideNum] = mediaRels

	if len(picsToInsert) == 0 {
		return slideData, nil
	}

	// Insert pictures below native text shapes (earlier in the shape tree).
	insertion := strings.Join(picsToInsert, "\n")
	return pptx.InsertIntoSpTree(slideData, []byte(insertion), pptx.InsertAtStart)
}

// writeRelationships writes all relationship files for slides that have media or native SVG inserts.
func (ctx *singlePassContext) writeRelationships() error {
	// Write relationships for ALL new slides in deterministic order
	relSlideNums := make([]int, 0, len(ctx.slideContentMap))
	for slideNum := range ctx.slideContentMap {
		relSlideNums = append(relSlideNums, slideNum)
	}
	slices.Sort(relSlideNums)

	for _, slideNum := range relSlideNums {
		if err := ctx.writeNewSlideRelationships(slideNum, ctx.slideContentMap[slideNum].LayoutID); err != nil {
			return err
		}
	}
	return nil
}

// writeNewSlideRelationships writes the relationships file for a new slide.
// Every slide needs at minimum a relationship to its slide layout.
func (ctx *singlePassContext) writeNewSlideRelationships(slideNum int, layoutID string) error {
	relsFileName := SlideRelsPath(slideNum)

	// Start with base relationship to layout
	rels := pptx.RelationshipsXML{
		XMLName: xml.Name{Space: pptx.NsPackageRels, Local: "Relationships"},
		Relationships: []pptx.RelationshipXML{
			{
				ID:     "rId1",
				Type:   "http://schemas.openxmlformats.org/officeDocument/2006/relationships/slideLayout",
				Target: fmt.Sprintf("../slideLayouts/%s.xml", layoutID), // Relative to ppt/slides/_rels/
			},
		},
	}

	nextRelID := 2

	// Add relationships for regular media if present and assign relIDs
	if mediaRels, hasMedia := ctx.slideRelUpdates[slideNum]; hasMedia {
		for i := range mediaRels {
			relID := fmt.Sprintf("rId%d", nextRelID)
			mediaRels[i].relID = relID // Store relID for p:pic generation
			rel := pptx.RelationshipXML{
				ID:     relID,
				Type:   "http://schemas.openxmlformats.org/officeDocument/2006/relationships/image",
				Target: "../media/" + mediaRels[i].mediaFileName,
			}
			if n := mediaRels[i].chartPart; n > 0 {
				rel.Type, rel.Target = pptx.RelTypeChart, "../"+strings.TrimPrefix(ctx.nativeChart.chartPath(n), "ppt/")
			}
			rels.Relationships = append(rels.Relationships, rel)
			nextRelID++
		}
		// Update the slice back since we modified it
		ctx.slideRelUpdates[slideNum] = mediaRels
	}

	// Add relationships for native SVG inserts if present.
	// Use the pre-allocated rIds from allocateNativeSVGRelIDs() to stay in sync
	// with the p:pic elements already written to slide XML.
	if nativeSVGs, hasNativeSVG := ctx.nativeSVGInserts[slideNum]; hasNativeSVG {
		for _, svg := range nativeSVGs {
			rels.Relationships = append(rels.Relationships, pptx.RelationshipXML{
				ID:     svg.pngRelID,
				Type:   "http://schemas.openxmlformats.org/officeDocument/2006/relationships/image",
				Target: "../media/" + svg.pngMediaFile,
			})
			rels.Relationships = append(rels.Relationships, pptx.RelationshipXML{
				ID:     svg.svgRelID,
				Type:   "http://schemas.openxmlformats.org/officeDocument/2006/relationships/image",
				Target: "../media/" + svg.svgMediaFile,
			})
		}
		// Advance nextRelID past the pre-allocated SVG rIds (2 per insert: PNG + SVG)
		nextRelID += len(nativeSVGs) * 2
	}

	// Add relationship for background image if present (uses pre-allocated relID)
	if bgMedia, hasBg := ctx.slideBgMedia[slideNum]; hasBg && bgMedia.relID != "" {
		rels.Relationships = append(rels.Relationships, pptx.RelationshipXML{
			ID:     bgMedia.relID,
			Type:   "http://schemas.openxmlformats.org/officeDocument/2006/relationships/image",
			Target: "../media/" + bgMedia.mediaFileName,
		})
		nextRelID++
	}

	// Add relationship to notes slide if this slide has speaker notes
	if _, hasNotes := ctx.slideNotes[slideNum]; hasNotes {
		rels.Relationships = append(rels.Relationships, pptx.RelationshipXML{
			ID:     fmt.Sprintf("rId%d", nextRelID),
			Type:   pptx.RelTypeNotesSlide,
			Target: fmt.Sprintf("../notesSlides/notesSlide%d.xml", slideNum),
		})
	}
	links, _, err := ctx.hyperlinkRelationships(slideNum)
	if err != nil {
		return err
	}
	rels.Relationships = append(rels.Relationships, links...)

	return ctx.writeRelationshipsFile(relsFileName, rels)
}

// writeRelationshipsFile writes a relationships XML file to the output ZIP.
func (ctx *singlePassContext) writeRelationshipsFile(relsFileName string, rels pptx.RelationshipsXML) error {
	// Ensure the xmlns attribute is set for LibreOffice compatibility
	rels.Xmlns = pptx.NsPackageRels
	relsOutput, err := xml.Marshal(rels)
	if err != nil {
		return fmt.Errorf("failed to marshal relationships for %s: %w", relsFileName, err)
	}

	fw, err := utils.ZipCreateDeterministic(ctx.outputWriter, relsFileName)
	if err != nil {
		return fmt.Errorf("failed to create %s: %w", relsFileName, err)
	}
	if _, err := fw.Write([]byte(xml.Header)); err != nil {
		return fmt.Errorf("failed to write XML header for %s: %w", relsFileName, err)
	}
	if _, err := fw.Write(relsOutput); err != nil {
		return fmt.Errorf("failed to write relationships for %s: %w", relsFileName, err)
	}
	return nil
}

// writeContentTypes writes the [Content_Types].xml file with image extensions, slide overrides, and notes overrides.
func (ctx *singlePassContext) writeContentTypes() error {
	ctData, err := updateContentTypes(ctx.templateIndex, ctx.usedExtensions)
	if err != nil {
		return fmt.Errorf("failed to update [Content_Types].xml: %w", err)
	}

	// Drop overrides of template parts that were not copied.
	ctData, err = removeContentTypeOverrides(ctData, ctx.dropParts)
	if err != nil {
		return fmt.Errorf("failed to prune [Content_Types].xml: %w", err)
	}

	ctData, err = addNativeChartContentTypes(ctData, &ctx.nativeChart)
	if err != nil {
		return err
	}

	// Add content type overrides for new slides (required by OOXML spec)
	ctData, err = addSlideContentTypeOverrides(ctData, ctx.slideContentMap, ctx.existingSlides, ctx.excludeTemplateSlides)
	if err != nil {
		return fmt.Errorf("failed to add slide content types: %w", err)
	}

	// A tableStyles part written for a template that had none needs its own
	// content type, or the package is not valid.
	if _, ok := ctx.syntheticFiles[PathTableStyles]; ok {
		ctData, err = addTableStylesContentType(ctData)
		if err != nil {
			return fmt.Errorf("failed to add table styles content type: %w", err)
		}
	}

	// Add content type overrides for synthetic layout files
	if len(ctx.syntheticFiles) > 0 {
		ctData, err = addSyntheticLayoutContentTypes(ctData, ctx.syntheticFiles)
		if err != nil {
			return fmt.Errorf("failed to add synthetic layout content types: %w", err)
		}
	}

	// Add content type overrides for notes slides
	if len(ctx.slideNotes) > 0 {
		ctData, err = addNotesSlideContentTypes(ctData, ctx.slideNotes)
		if err != nil {
			return fmt.Errorf("failed to add notes slide content types: %w", err)
		}
		ctData, err = addNotesMasterContentTypes(ctData, ctx.notesMaster)
		if err != nil {
			return err
		}
	}

	parts := make([]string, 0, len(ctx.templateIndex))
	for name := range ctx.templateIndex {
		if !ctx.dropParts[name] {
			parts = append(parts, name)
		}
	}
	ctData, err = ensureContentTypeDefaults(ctData, parts)
	if err != nil {
		return err
	}

	fw, err := utils.ZipCreateDeterministic(ctx.outputWriter, PathContentTypes)
	if err != nil {
		return fmt.Errorf("failed to create [Content_Types].xml: %w", err)
	}
	if _, err := fw.Write(ctData); err != nil {
		return fmt.Errorf("failed to write [Content_Types].xml: %w", err)
	}
	return nil
}

// addSlideContentTypeOverrides adds Override entries for all generated slides.
// When excludeTemplateSlides is true, existing template slide overrides are removed
// and replaced with overrides for the new slides starting from slide1.
// When false, existing overrides are kept and new ones are appended.
func addSlideContentTypeOverrides(ctData []byte, slideContentMap map[int]SlideSpec, existingSlides int, excludeTemplateSlides bool) ([]byte, error) {
	var contentTypes pptx.ContentTypesXML
	if err := xml.Unmarshal(ctData, &contentTypes); err != nil {
		return nil, fmt.Errorf("failed to parse [Content_Types].xml for slides: %w", err)
	}

	// When excluding template slides, remove stale slide overrides.
	// Also strip template notes-slide overrides whose slide number is in the
	// excluded range — the matching notesSlideN.xml parts are no longer present
	// in the output, so leaving the Override entries would point at missing parts.
	if excludeTemplateSlides {
		filtered := make([]pptx.ContentTypeOverride, 0, len(contentTypes.Overrides))
		for _, ovr := range contentTypes.Overrides {
			if ovr.ContentType == pptx.ContentTypeSlide {
				continue
			}
			if ovr.ContentType == pptx.ContentTypeNotesSlide {
				if num, ok := parseNotesSlideOverridePartName(ovr.PartName); ok && num <= existingSlides {
					continue
				}
			}
			filtered = append(filtered, ovr)
		}
		contentTypes.Overrides = filtered
	}

	// Build set of existing slide overrides to avoid duplicates
	existingOverrides := make(map[string]bool)
	for _, ovr := range contentTypes.Overrides {
		existingOverrides[ovr.PartName] = true
	}

	// Add overrides for new slides in deterministic order
	slideNums := make([]int, 0, len(slideContentMap))
	for slideNum := range slideContentMap {
		slideNums = append(slideNums, slideNum)
	}
	slices.Sort(slideNums)

	for _, slideNum := range slideNums {
		partName := "/" + SlidePath(slideNum)
		if existingOverrides[partName] {
			continue
		}
		contentTypes.Overrides = append(contentTypes.Overrides, pptx.ContentTypeOverride{
			PartName:    partName,
			ContentType: pptx.ContentTypeSlide,
		})
	}

	modifiedData, err := xml.Marshal(contentTypes)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal [Content_Types].xml with slides: %w", err)
	}

	return append([]byte(xml.Header), modifiedData...), nil
}

// addSyntheticLayoutContentTypes adds content type overrides for synthetic layout files.
// Only .xml layout files (not .rels) need overrides.
func addSyntheticLayoutContentTypes(ctData []byte, syntheticFiles map[string][]byte) ([]byte, error) {
	var contentTypes pptx.ContentTypesXML
	if err := xml.Unmarshal(ctData, &contentTypes); err != nil {
		return nil, fmt.Errorf("failed to parse [Content_Types].xml for synthetic layouts: %w", err)
	}

	// Build set of existing overrides to avoid duplicates.
	// Normalized layouts that replace existing template layouts share the same
	// part name — adding another Override would create duplicate entries that
	// violate OPC and trigger PowerPoint's repair dialog.
	existingOverrides := make(map[string]bool)
	for _, ovr := range contentTypes.Overrides {
		existingOverrides[ovr.PartName] = true
	}

	// Collect layout XML paths (skip .rels files) and sort for determinism
	var layoutPaths []string
	for path := range syntheticFiles {
		if strings.HasSuffix(path, ".xml") && strings.Contains(path, "slideLayout") {
			layoutPaths = append(layoutPaths, path)
		}
	}
	slices.Sort(layoutPaths)

	for _, path := range layoutPaths {
		partName := "/" + path
		if existingOverrides[partName] {
			continue
		}
		contentTypes.Overrides = append(contentTypes.Overrides, pptx.ContentTypeOverride{
			PartName:    partName,
			ContentType: pptx.ContentTypeSlideLayout,
		})
	}

	modifiedData, err := xml.Marshal(contentTypes)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal [Content_Types].xml with synthetic layouts: %w", err)
	}

	return append([]byte(xml.Header), modifiedData...), nil
}

// writeMediaFiles writes all media files to the output ZIP.
// This includes file-based images, byte-based charts, and native SVG files.
func (ctx *singlePassContext) writeMediaFiles() error {
	// Write file-based media (images)
	if err := ctx.writeFileBasedMedia(); err != nil {
		return err
	}

	// Write byte-based media (charts)
	ctx.writeByteBasedMedia()

	// Write native SVG media files (both SVG and PNG for each insert)
	ctx.writeNativeSVGMedia()

	// Native chart parts (chart_output "native").
	ctx.writeNativeChartParts()

	return nil
}

// writeFileBasedMedia writes file-based images to the output ZIP.
// AC2 (C2 fix): Stream images in chunks instead of loading entirely into memory.
func (ctx *singlePassContext) writeFileBasedMedia() error {
	// Sort image paths for deterministic output ordering
	imagePaths := make([]string, 0, len(ctx.mediaFiles))
	for imagePath := range ctx.mediaFiles {
		imagePaths = append(imagePaths, imagePath)
	}
	slices.Sort(imagePaths)

	for _, imagePath := range imagePaths {
		mediaFileName := ctx.mediaFiles[imagePath]
		mediaPath := MediaPath(mediaFileName)
		if err := streamImageToZip(ctx.outputWriter, imagePath, mediaPath); err != nil {
			ctx.warnings = append(ctx.warnings, fmt.Sprintf("failed to stream image %s: %v", imagePath, err))
			// Continue with other files instead of failing
		}
	}
	return nil
}

// writeByteBasedMedia writes byte-based media (charts) directly from memory.
// This eliminates temp file I/O for chart images.
func (ctx *singlePassContext) writeByteBasedMedia() {
	// Track which media files have been written to avoid duplicates
	writtenMedia := make(map[string]bool)
	for imagePath := range ctx.mediaFiles {
		writtenMedia[ctx.mediaFiles[imagePath]] = true
	}

	// Sort slide numbers for deterministic output ordering
	byteSlideNums := make([]int, 0, len(ctx.slideRelUpdates))
	for slideNum := range ctx.slideRelUpdates {
		byteSlideNums = append(byteSlideNums, slideNum)
	}
	slices.Sort(byteSlideNums)

	for _, slideNum := range byteSlideNums {
		for _, mr := range ctx.slideRelUpdates[slideNum] {
			// Skip if already written (file-based) or no data (file path based)
			if writtenMedia[mr.mediaFileName] || mr.data == nil {
				continue
			}
			mediaPath := MediaPath(mr.mediaFileName)
			if err := streamBytesToZip(ctx.outputWriter, mr.data, mediaPath); err != nil {
				ctx.warnings = append(ctx.warnings, fmt.Sprintf("failed to write chart image %s: %v", mr.mediaFileName, err))
				continue
			}
			writtenMedia[mr.mediaFileName] = true
		}
	}
}

// writeNativeSVGMedia writes native SVG media files (both SVG and PNG for each insert).
func (ctx *singlePassContext) writeNativeSVGMedia() {
	// Sort slide numbers for deterministic output ordering
	svgSlideNums := make([]int, 0, len(ctx.nativeSVGInserts))
	for slideNum := range ctx.nativeSVGInserts {
		svgSlideNums = append(svgSlideNums, slideNum)
	}
	slices.Sort(svgSlideNums)

	for _, slideNum := range svgSlideNums {
		for _, svg := range ctx.nativeSVGInserts[slideNum] {
			// Write SVG file (from byte data or file path)
			svgMediaPath := MediaPath(svg.svgMediaFile)
			if len(svg.svgData) > 0 {
				if err := streamBytesToZip(ctx.outputWriter, svg.svgData, svgMediaPath); err != nil {
					ctx.warnings = append(ctx.warnings, fmt.Sprintf("failed to write SVG data %s: %v", svg.svgMediaFile, err))
					continue
				}
			} else {
				if err := streamImageToZip(ctx.outputWriter, svg.svgPath, svgMediaPath); err != nil {
					ctx.warnings = append(ctx.warnings, fmt.Sprintf("failed to stream SVG %s: %v", svg.svgPath, err))
					continue
				}
			}

			// Write PNG fallback file (from byte data or file path)
			pngMediaPath := MediaPath(svg.pngMediaFile)
			if len(svg.pngData) > 0 {
				if err := streamBytesToZip(ctx.outputWriter, svg.pngData, pngMediaPath); err != nil {
					ctx.warnings = append(ctx.warnings, fmt.Sprintf("failed to write PNG data %s: %v", svg.pngMediaFile, err))
					continue
				}
			} else {
				if err := streamImageToZip(ctx.outputWriter, svg.pngPath, pngMediaPath); err != nil {
					ctx.warnings = append(ctx.warnings, fmt.Sprintf("failed to stream PNG fallback %s: %v", svg.pngPath, err))
					continue
				}
			}
		}
	}
}

// streamImageToZip streams an image file directly to the ZIP archive.
// AC2 (C2 fix): Given a slide with a 50MB image, When generating PPTX,
// Then peak memory increase is less than 5MB above baseline.
//
// This avoids loading the entire image into memory by using io.Copy
// which streams in small chunks (typically 32KB).
func streamImageToZip(w *zip.Writer, imagePath, zipPath string) error {
	// Open source file
	src, err := os.Open(imagePath)
	if err != nil {
		return fmt.Errorf("failed to open image: %w", err)
	}
	defer func() { _ = src.Close() }()

	// Create destination in ZIP with deterministic timestamp
	dst, err := utils.ZipCreateDeterministic(w, zipPath)
	if err != nil {
		return fmt.Errorf("failed to create ZIP entry: %w", err)
	}

	// Stream in chunks (io.Copy uses 32KB buffer by default)
	if _, err := io.Copy(dst, src); err != nil {
		return fmt.Errorf("failed to stream image data: %w", err)
	}

	return nil
}

// insertRawShapes inserts pre-generated <p:sp> XML fragments at the start of the
// spTree (just after the mandatory group properties), so shape_grid cells render
// BEHIND the native title/body placeholders rather than on top of them. Inserting
// at the end (on top) meant any minor geometry intrusion into title space became a
// full visual cover-up because cards/charts painted over the title. Native SVG icon
// pics that should sit on top of grid cells are inserted in a later step
// (insertNativeSVGPics, InsertAtEnd), so they remain above these shapes.
func insertRawShapes(slideData []byte, shapes [][]byte) ([]byte, error) {
	var parts []string
	for _, s := range shapes {
		parts = append(parts, string(s))
	}
	insertion := strings.Join(parts, "\n")
	return pptx.InsertIntoSpTree(slideData, []byte(insertion), pptx.InsertAtStart)
}

// insertOverlayShapes appends free-floating overlay shapes at the END of the
// spTree, so they paint above every other shape, picture and icon on the slide.
func insertOverlayShapes(slideData []byte, shapes [][]byte) ([]byte, error) {
	var parts []string
	for _, s := range shapes {
		parts = append(parts, string(s))
	}
	insertion := strings.Join(parts, "\n")
	return pptx.InsertIntoSpTree(slideData, []byte(insertion), pptx.InsertAtEnd)
}

// insertBackgroundImage injects a <p:bg> element into slide XML before <p:spTree>.
// The OOXML structure is: <p:cSld> <p:bg>...</p:bg> <p:spTree>... </p:spTree> </p:cSld>
//
// Called AFTER fixOOXMLNamespaces, so all tags are already namespace-prefixed.
// The fill inside p:bgPr uses DrawingML (a:) namespace for blipFill, blip, stretch, fillRect.
func insertBackgroundImage(slideData []byte, relID string) []byte {
	for _, marker := range [][]byte{[]byte("<p:spTree>"), []byte("<p:spTree ")} {
		if pos := bytes.Index(slideData, marker); pos != -1 {
			bgXML := fmt.Sprintf(
				`<p:bg><p:bgPr>`+
					`<a:blipFill><a:blip r:embed="%s"/>`+
					`<a:stretch><a:fillRect/></a:stretch>`+
					`</a:blipFill>`+
					`<a:effectLst/>`+
					`</p:bgPr></p:bg>`,
				relID,
			)
			result := make([]byte, 0, len(slideData)+len(bgXML))
			result = append(result, slideData[:pos]...)
			result = append(result, bgXML...)
			result = append(result, slideData[pos:]...)
			return result
		}
	}
	return slideData
}

// streamBytesToZip writes byte data directly to the ZIP archive.
// This is used for chart images that are rendered in-memory, avoiding temp file I/O.
// Memory is bounded by the size of the data parameter (largest single part).
func streamBytesToZip(w *zip.Writer, data []byte, zipPath string) error {
	// Create destination in ZIP with deterministic timestamp
	dst, err := utils.ZipCreateDeterministic(w, zipPath)
	if err != nil {
		return fmt.Errorf("failed to create ZIP entry: %w", err)
	}

	// Write bytes directly
	if _, err := dst.Write(data); err != nil {
		return fmt.Errorf("failed to write data: %w", err)
	}

	return nil
}

// removeShapesAt drops the shapes at the given indices of the slide's current
// shape list in one pass.
func removeShapesAt(slide *slideXML, idxs map[int]bool) *slideXML {
	shapes := slide.CommonSlideData.ShapeTree.Shapes
	filtered := make([]shapeXML, 0, len(shapes))
	for i, shape := range shapes {
		if !idxs[i] {
			filtered = append(filtered, shape)
		}
	}
	slide.CommonSlideData.ShapeTree.Shapes = filtered
	return slide
}
