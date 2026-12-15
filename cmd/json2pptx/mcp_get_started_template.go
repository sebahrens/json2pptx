package main

import (
	"fmt"
	"os"
	"strings"
	"sync"

	"github.com/sebahrens/json2pptx/internal/semantic"
	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/types"
)

// getStartedTemplate is what get_started(task:brief, template) says about the
// template itself, so an agent that never calls examine_template (225 KB for a
// large designer file) still learns the two things that decide the deck's look
// (go-slide-creator-5fap4): the layout_map that reaches the template's own page
// designs, and the brand text and logos it draws on every slide.
type getStartedTemplate struct {
	Name string `json:"name"`
	// LayoutMap is a paste-ready meta.layout_map for the layouts no kind
	// reaches on its own, present when the template has any.
	LayoutMap []semantic.LayoutMapEntry `json:"layout_map,omitempty"`
	// LayoutMapUse is the one line telling the agent what to do with it.
	LayoutMapUse string `json:"layout_map_use,omitempty"`
	// BrandRisks are the static text and logo pictures the template draws on
	// the slides of the deck's layout family.
	BrandRisks     []template.BrandRisk `json:"brand_risks,omitempty"`
	BrandRisksMore int                  `json:"brand_risks_more,omitempty"`
	BrandRisksUse  string               `json:"brand_risks_use,omitempty"`
	// LayoutLabels asks the agent to describe layouts that measurement cannot
	// tell apart, from a contact sheet of just those layouts. It is present
	// once per template and process, and only on a genuine ambiguity
	// (go-slide-creator-dgxkb, go-slide-creator-420xj).
	LayoutLabels *layoutLabelAsk `json:"layout_labels,omitempty"`
}

// templateBriefHints reads the template and returns its get_started block, nil
// when the template cannot be read or has nothing to say.
func (mc *mcpConfig) templateBriefHints(name string) *getStartedTemplate {
	name = strings.TrimSpace(name)
	if name == "" || mc == nil {
		return nil
	}
	template.RegisterLabelsDir(mc.outputDir)
	path, cleanup, err := resolveTemplatePath(name, mc.templatesDir)
	if err != nil {
		return nil
	}
	defer cleanup()
	return mc.templateBriefHintsAt(name, path)
}

// templateBriefHintsAt is templateBriefHints for a template file already
// resolved (a registered name, or a template_path inside base_dir).
func (mc *mcpConfig) templateBriefHintsAt(name, path string) *getStartedTemplate {
	// Reading a large designer template takes seconds; the same file is asked
	// about by get_started and by every first validate of a deck.
	key := name
	if fi, statErr := os.Stat(path); statErr == nil {
		key = fmt.Sprintf("%s|%s|%d|%d", name, path, fi.Size(), fi.ModTime().UnixNano())
	}
	if cached, ok := templateHintsCache.Load(key); ok {
		if h, isHints := cached.(*getStartedTemplate); isHints {
			return mc.askOnce(key, h)
		}
	}
	hints := readTemplateBriefHints(name, path, mc.outputDir)
	templateHintsCache.Store(key, hints)
	return mc.askOnce(key, hints)
}

// askOnce lets the layout-labelling ask through the first time a template's
// hints are returned and strips it afterwards: an agent that resends a full
// spec for every validate (a new deck each time) must not meet a 1 KB question
// 16 times (go-slide-creator-420xj). A hints block left with nothing is nil.
func (mc *mcpConfig) askOnce(key string, h *getStartedTemplate) *getStartedTemplate {
	if h == nil || h.LayoutLabels == nil {
		return h
	}
	if _, shown := mc.labelAskShown.LoadOrStore(key, true); !shown {
		return h
	}
	rest := *h
	rest.LayoutLabels = nil
	if len(rest.LayoutMap) == 0 && len(rest.BrandRisks) == 0 {
		return nil
	}
	return &rest
}

// templateHintsCache memoises templateBriefHints per template file version.
var templateHintsCache sync.Map

// readTemplateBriefHints analyses the template file for its get_started block.
func readTemplateBriefHints(name, path, outDir string) *getStartedTemplate {
	analysis, err := analyzeAndInstallFonts(path, nil)
	if err != nil || analysis == nil {
		return nil
	}
	hints := &getStartedTemplate{Name: name}
	fillLayoutMapHint(hints, analysis)
	if reader, err := template.OpenTemplate(path); err == nil {
		defer func() { _ = reader.Close() }()
		fillBrandRiskHint(hints, reader, analysis.Layouts)
	}
	hints.LayoutLabels = buildLayoutLabelAsk(name, path, outDir, analysis)
	if len(hints.LayoutMap) == 0 && len(hints.BrandRisks) == 0 && hints.LayoutLabels == nil {
		return nil
	}
	return hints
}

// fillLayoutMapHint sets the draft meta.layout_map of the layouts no kind
// reaches.
func fillLayoutMapHint(h *getStartedTemplate, analysis *types.TemplateAnalysis) {
	draft := semantic.FamilyLayoutMapDraft(analysis)
	if len(draft) == 0 {
		return
	}
	h.LayoutMap = draft
	h.LayoutMapUse = fmt.Sprintf("Paste layout_map into the DeckSpec as meta.layout_map: %d of this template's own page designs are reached by no kind unless the deck maps them. Drop entries you will not use; the product never applies the map by itself.", len(draft))
}

// fillBrandRiskHint sets the brand text and logos the template draws.
func fillBrandRiskHint(h *getStartedTemplate, reader *template.Reader, layouts []types.LayoutMetadata) {
	risks, more, err := template.BrandRisks(reader, layouts)
	if err != nil || len(risks) == 0 {
		return
	}
	h.BrandRisks, h.BrandRisksMore = risks, more
	h.BrandRisksUse = "The template draws these on every slide of its layouts whatever the deck says and the deck cannot remove them. role template_mark is the template's own brand mark on its master, carried on every slide: mention it once as part of the template and do not ask the user to decide. Other entries (some layouts only) are worth one line to the user in case the name is not theirs."
}
