package template

import (
	"fmt"
	"log/slog"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
	"github.com/sebahrens/json2pptx/internal/layoutlabel"
	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/types"
)

var defaultAnalysisCache = NewMemoryCacheWithMaxSize(time.Hour, 128)

// Analyze returns the shared, normalized template analysis used by discovery,
// validation and rendering. Cached analyses are read-only; per-deck overrides
// belong on a copy of Theme, outside this function.
func Analyze(path string, cache types.TemplateCache, strictMode bool) (*types.TemplateAnalysis, error) {
	value := reflect.ValueOf(cache)
	if !value.IsValid() || (value.Kind() == reflect.Pointer && value.IsNil()) {
		cache = defaultAnalysisCache
	}
	if cached, ok := cachedAnalysis(cache, path); ok {
		if strictMode && len(cached.Warnings) > 0 {
			return nil, fmt.Errorf("template validation failed: %s", cached.Warnings[0].Message)
		}
		return cached, nil
	}
	reader, err := OpenTemplate(path)
	if err != nil {
		return nil, fmt.Errorf("open template: %w", err)
	}
	defer func() { _ = reader.Close() }()
	layouts, err := ParseLayouts(reader)
	if err != nil {
		return nil, fmt.Errorf("parse template layouts: %w", err)
	}
	validation := ValidateTemplateMetadata(reader, strictMode)
	if !validation.Valid {
		return nil, fmt.Errorf("template validation failed: %v", validation.AllIssues())
	}
	metadata := validation.Metadata
	ApplyMetadataHints(layouts, metadata)
	layoutlabel.Apply(layouts)
	applyStoredNever(path, layouts)
	theme := ParseTheme(reader)
	if metadata != nil {
		theme.SemanticAccents = metadata.SemanticAccents
		theme.SurfaceTints = metadata.SurfaceTints
	}
	width, height := ParseSlideDimensions(reader)
	aspect := AspectRatio(width, height)
	if metadata != nil && metadata.AspectRatio != "" {
		aspect = metadata.AspectRatio
	}
	analysis := &types.TemplateAnalysis{
		TemplatePath: path, Hash: reader.Hash(), AnalyzedAt: time.Now(),
		SlideWidth: width, SlideHeight: height, AspectRatio: aspect,
		Layouts: layouts, Theme: theme, Metadata: metadata,
	}
	if w := layoutMapSidecarWarning(path); w != nil {
		analysis.Warnings = append(analysis.Warnings, *w)
	}
	if c := reader.CanvasRescale(); c != nil {
		analysis.Warnings = append(analysis.Warnings, types.TemplateWarning{Code: string(diagnostics.CodeTemplateCanvasRescaled), Message: c.Message()})
	}
	for _, d := range validation.Diagnostics {
		analysis.Warnings = append(analysis.Warnings, types.TemplateWarning{Code: d.Code, Message: d.Message})
		slog.Warn("template metadata warning", "template", path, "code", d.Code, "message", d.Message)
	}
	for _, style := range reader.TableStyles() {
		analysis.TableStyles = append(analysis.TableStyles, types.TableStyleInfo{ID: style.ID, Name: style.Name})
	}
	SynthesizeIfNeeded(reader, analysis)
	if analysis.Synthesis != nil {
		NormalizeSyntheticLayouts(analysis.Layouts, analysis.Synthesis.SyntheticFiles)
		markSynthesized(analysis)
	}
	AnnotateBodySpan(analysis.Layouts)
	normalized, err := NormalizeLayoutFiles(reader, analysis.Layouts)
	if err != nil {
		return nil, fmt.Errorf("normalize template layouts: %w", err)
	}
	if len(normalized) > 0 {
		if analysis.Synthesis == nil {
			analysis.Synthesis = &types.SynthesisManifest{}
		}
		if analysis.Synthesis.SyntheticFiles == nil {
			analysis.Synthesis.SyntheticFiles = make(map[string][]byte)
		}
		for name, data := range normalized {
			analysis.Synthesis.SyntheticFiles[name] = data
		}
	}
	storeAnalysis(cache, path, analysis, reader.sidecars)
	return analysis, nil
}

// cachedAnalysis looks path up in cache, with mod-time validation when the
// cache supports it.
func cachedAnalysis(cache types.TemplateCache, path string) (*types.TemplateAnalysis, bool) {
	if fast, supported := cache.(types.FastValidationCache); supported {
		return fast.GetWithFastValidation(path)
	}
	return cache.Get(path)
}

// storeAnalysis caches analysis under path, recording the file's mod time when
// the cache supports it and the file can be stat'ed.
func storeAnalysis(cache types.TemplateCache, path string, analysis *types.TemplateAnalysis, sidecars MetadataSidecars) {
	if fast, supported := cache.(types.FastValidationCache); supported {
		if info, statErr := (OSFileStat{}).Stat(path); statErr == nil && info.Exists {
			if memory, ok := cache.(*MemoryCache); ok {
				memory.setWithInputs(path, analysis, info.ModTime, sidecars.digest())
			} else {
				fast.SetWithModTime(path, analysis, info.ModTime)
			}
			return
		}
	}
	cache.Set(path, analysis)
}

// markSynthesized flags the layouts synthesis added.
func markSynthesized(analysis *types.TemplateAnalysis) {
	for i := range analysis.Layouts {
		analysis.Layouts[i].Synthesized = slices.Contains(analysis.Synthesis.LayoutIDs, analysis.Layouts[i].ID)
	}
}

// AnalysisFindings preserves template-level advice on both cold and cached
// analyses. Native layout normalization never masquerades as synthesis.
func AnalysisFindings(analysis *types.TemplateAnalysis) []patterns.FitFinding {
	if analysis == nil {
		return nil
	}
	findings := synthesisFindings(analysis)
	for _, warning := range analysis.Warnings {
		findings = append(findings, patterns.FitFinding{
			ValidationError: patterns.ValidationError{Code: warning.Code, Message: warning.Message, Path: "template.metadata"},
			Action:          "review",
		})
	}
	return findings
}

func synthesisFindings(analysis *types.TemplateAnalysis) []patterns.FitFinding {
	if analysis.Synthesis == nil {
		return nil
	}
	if analysis.Synthesis.FromBase {
		return []patterns.FitFinding{baseSynthesisFinding(analysis)}
	}
	var findings []patterns.FitFinding
	for _, id := range analysis.Synthesis.LayoutIDs {
		name := id
		for _, layout := range analysis.Layouts {
			if layout.ID == id {
				name = layout.Name
				break
			}
		}
		findings = append(findings, patterns.FitFinding{
			ValidationError: patterns.ValidationError{
				Code: "layout_synthesized", Path: "template.layouts",
				Message: fmt.Sprintf("layout %q synthesized from base layout %q — visual identity may differ from template brand", name, analysis.Synthesis.BaseLayoutID),
				Fix: &patterns.FixSuggestion{Kind: "review_layout", Params: map[string]any{
					"layout_id": id, "capability": name, "base_layout_id": analysis.Synthesis.BaseLayoutID,
				}},
			},
			Action: "review",
		})
	}
	return findings
}

// baseSynthesisFinding is the one deck-level layout_synthesized finding for a
// template with no content layout to clone: the layouts drawn on the base
// layout's background and chrome are named together (go-slide-creator-sa1q0).
func baseSynthesisFinding(analysis *types.TemplateAnalysis) patterns.FitFinding {
	var names, ids []string
	for _, id := range analysis.Synthesis.LayoutIDs {
		for _, layout := range analysis.Layouts {
			if layout.ID == id {
				names = append(names, layout.Name)
				ids = append(ids, id)
				break
			}
		}
	}
	return patterns.FitFinding{
		ValidationError: patterns.ValidationError{
			Code: "layout_synthesized", Path: "template.layouts",
			Message: fmt.Sprintf("the template has no title, section, closing or content layout to start from: synthesized %s on base layout %q, keeping its background and chrome — visual identity may differ from template brand", strings.Join(names, ", "), analysis.Synthesis.BaseLayoutID),
			Fix: &patterns.FixSuggestion{Kind: "review_layout", Params: map[string]any{
				"layout_ids": ids, "capability": strings.Join(names, ", "), "base_layout_id": analysis.Synthesis.BaseLayoutID,
			}},
		},
		Action: "review",
	}
}

// PlaceholderShapeNames returns the authored shape name (cNvPr name) of every
// placeholder shape of the layout part ppt/slideLayouts/<layoutID>.xml, in the
// order ParseLayouts lists the layout's placeholders. Analyze renames duplicate
// or generic names to the canonical body / body_2 ids, so this is the only way
// to show an author which shape of the source file a canonical id came from.
// It returns nil when the part cannot be read or parsed.
func PlaceholderShapeNames(reader *Reader, layoutID string) []string {
	parsed := reader.parsedLayoutPart(fmt.Sprintf("ppt/slideLayouts/%s.xml", layoutID))
	if parsed.readErr != nil || parsed.parseErr != nil {
		return nil
	}
	var names []string
	for _, shape := range parsed.layout.CommonSlideData.ShapeTree.Shapes {
		if shape.NonVisualProperties.Placeholder != nil {
			names = append(names, shape.NonVisualProperties.ConnectionNonVisual.Name)
		}
	}
	return names
}
