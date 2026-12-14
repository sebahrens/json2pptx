package main

import (
	"encoding/json"
	"fmt"
	"sort"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
	"github.com/sebahrens/json2pptx/internal/examine"
	"github.com/sebahrens/json2pptx/internal/semantic"
)

// ---------------------------------------------------------------------------
// examine_template summary (go-slide-creator-57uj7)
//
// The full report of a 117-layout designer template is ~225 KB, 210 KB of it
// layouts[]. An agent whose client truncates tool output at 8 KB never reached
// the part it needs: which layouts no kind reaches and the draft meta.layout_map
// for them. The default response is now a summary of at most
// examineSummaryMaxBytes with exactly that; layouts[] come with fields:"full"
// (paged with page_size), a layout selector, or fields:"index".
// ---------------------------------------------------------------------------

const (
	examineSummaryMaxBytes = 8 * 1024
	examineFieldsSummary   = "summary"
	examineRouteLayouts    = 4
	examineMaxFindings     = 8
)

// examineKindRoute is where one DeckSpec kind lands on this template.
type examineKindRoute struct {
	Count   int      `json:"layout_count"`
	Layouts []string `json:"layouts"`
}

// examineFamilySummary is a layout family without its layout ids.
type examineFamilySummary struct {
	Name      string   `json:"name"`
	Master    string   `json:"master,omitempty"`
	Layouts   int      `json:"layout_count"`
	Kinds     []string `json:"kinds,omitempty"`
	TitleOnly bool     `json:"title_only,omitempty"`
}

// examineSummary is the default examine_template response.
type examineSummary struct {
	Detail            string                               `json:"detail"`
	Template          string                               `json:"template"`
	SHA256            string                               `json:"sha256,omitempty"`
	AspectRatio       string                               `json:"aspect_ratio"`
	Slide             examine.SlideDimensions              `json:"slide"`
	Theme             examine.ThemeReport                  `json:"theme"`
	Layouts           []examine.LayoutReport               `json:"layouts"`
	LayoutPage        *layoutPage                          `json:"layout_page,omitempty"`
	LayoutCount       int                                  `json:"layout_count"`
	CanonicalCoverage map[string]examine.CanonicalCoverage `json:"canonical_coverage"`
	LayoutFamilies    []examineFamilySummary               `json:"layout_families,omitempty"`
	KindRouting       map[string]examineKindRoute          `json:"kind_routing"`
	UnreachedLayouts  []string                             `json:"unreached_layouts"`
	UnreachedMore     int                                  `json:"unreached_layouts_more,omitempty"`
	DraftLayoutMap    []semantic.LayoutMapEntry            `json:"draft_layout_map"`
	DraftMapMore      int                                  `json:"draft_layout_map_more,omitempty"`
	UnboundReasons    map[string]string                    `json:"unbound_reasons,omitempty"`
	StoredLayoutMap   int                                  `json:"stored_layout_map_entries,omitempty"`
	AgentNotes        string                               `json:"agent_notes,omitempty"`
	Findings          diagnostics.FindingEnvelope          `json:"findings"`
	FindingsMore      int                                  `json:"findings_more,omitempty"`
	Next              string                               `json:"next"`
	// LayoutDescriptions is the outcome of layout_descriptions, when sent.
	LayoutDescriptions *layoutDescriptionResult `json:"layout_descriptions,omitempty"`
}

// buildExamineSummary condenses report to at most examineSummaryMaxBytes.
func buildExamineSummary(report *examine.Report) examineSummary {
	s := examineSummary{
		Detail: examineFieldsSummary, Layouts: []examine.LayoutReport{}, LayoutPage: &layoutPage{Total: len(report.Layouts)}, Template: report.Template, SHA256: report.SHA256, AspectRatio: report.AspectRatio,
		Slide: report.Slide, Theme: report.Theme, LayoutCount: len(report.Layouts),
		CanonicalCoverage: report.CanonicalCoverage,
		KindRouting:       kindRouting(report),
		UnreachedLayouts:  append([]string{}, report.UnreachedLayouts...),
		DraftLayoutMap:    append([]semantic.LayoutMapEntry{}, report.DraftLayoutMap...),
		UnboundReasons:    report.UnboundReasons,
		StoredLayoutMap:   len(report.StoredLayoutMap),
		AgentNotes:        report.AgentNotes,
		Findings:          report.Findings,
	}
	for _, f := range report.LayoutFamilies {
		s.LayoutFamilies = append(s.LayoutFamilies, examineFamilySummary{Name: f.Name, Master: f.Master, Layouts: len(f.Layouts), Kinds: f.Kinds, TitleOnly: f.TitleOnly})
	}
	if n := len(s.Findings.Findings); n > examineMaxFindings {
		s.FindingsMore = n - examineMaxFindings
		s.Findings.Findings = s.Findings.Findings[:examineMaxFindings]
	}
	s.fitTo(examineSummaryMaxBytes)
	s.Next = examineSummaryNext(len(report.Layouts), len(s.DraftLayoutMap), s.DraftMapMore, len(report.UnreachedLayouts) > 0)
	return s
}

// kindRouting lists, per kind, how many layouts take it and the first few.
func kindRouting(report *examine.Report) map[string]examineKindRoute {
	out := map[string]examineKindRoute{}
	for i := range report.Layouts {
		l := &report.Layouts[i]
		for _, k := range l.Kinds {
			r := out[k]
			r.Count++
			if len(r.Layouts) < examineRouteLayouts {
				r.Layouts = append(r.Layouts, l.Name)
			}
			out[k] = r
		}
	}
	return out
}

// examineDraftFloor is the fewest draft_layout_map entries the summary keeps:
// an empty map that says "paste it" sent agents away empty-handed
// (go-slide-creator-rzdmr).
const examineDraftFloor = 4

func examineSummaryNext(layouts, draft, draftMore int, unreached bool) string {
	next := fmt.Sprintf("Summary of %d layouts. fields:\"full\" with page_size (1-200) returns layouts[]; layouts, tags or name_contains select some; fields:\"index\" lists id, name, tags.", layouts)
	switch {
	case draft > 0 && draftMore > 0:
		next += fmt.Sprintf(" draft_layout_map holds %d of %d entries (one per kind first); fields:\"full\" lists all. Paste the ones you want as meta.layout_map.", draft, draft+draftMore)
	case draft > 0:
		next += " Confirm draft_layout_map and paste it as meta.layout_map to reach unreached_layouts."
	case unreached:
		next += " No draft_layout_map entry could be built for the unreached layouts (see unbound_reasons); fields:\"full\" lists them."
	}
	return next
}

// topPerKind keeps at most n entries of each kind, in order, so a truncated
// draft still offers every kind a page design.
func topPerKind(entries []semantic.LayoutMapEntry, n int) []semantic.LayoutMapEntry {
	seen := map[string]int{}
	out := make([]semantic.LayoutMapEntry, 0, len(entries))
	for _, e := range entries {
		if seen[e.Kind] < n {
			seen[e.Kind]++
			out = append(out, e)
		}
	}
	return out
}

// fitTo drops the least useful parts until the JSON fits max bytes: findings
// beyond three, the reasons, the kind routing's layout names, the families and
// the unreached names go first; the draft map is cut last, to the first of each
// kind and never below examineDraftFloor entries.
func (s *examineSummary) fitTo(max int) {
	size := func() int {
		raw, err := json.Marshal(s)
		if err != nil {
			return 0
		}
		return len(raw)
	}
	if size() > max && len(s.Findings.Findings) > 3 {
		s.FindingsMore += len(s.Findings.Findings) - 3
		s.Findings.Findings = s.Findings.Findings[:3]
	}
	if size() > max {
		s.UnboundReasons = nil
	}
	if size() > max {
		names := make([]string, 0, len(s.KindRouting))
		for k := range s.KindRouting {
			names = append(names, k)
		}
		sort.Strings(names)
		for _, k := range names {
			r := s.KindRouting[k]
			r.Layouts = nil
			s.KindRouting[k] = r
		}
	}
	for size() > max && len(s.LayoutFamilies) > 0 {
		s.LayoutFamilies = s.LayoutFamilies[:len(s.LayoutFamilies)/2]
	}
	for size() > max && len(s.UnreachedLayouts) > 0 {
		keep := len(s.UnreachedLayouts) / 2
		s.UnreachedMore += len(s.UnreachedLayouts) - keep
		s.UnreachedLayouts = s.UnreachedLayouts[:keep]
	}
	if size() > max && len(s.DraftLayoutMap) > examineDraftFloor {
		kept := topPerKind(s.DraftLayoutMap, 1)
		if len(kept) < examineDraftFloor {
			kept = s.DraftLayoutMap[:examineDraftFloor]
		}
		s.DraftMapMore += len(s.DraftLayoutMap) - len(kept)
		s.DraftLayoutMap = kept
	}
	for size() > max && len(s.DraftLayoutMap) > examineDraftFloor {
		keep := (len(s.DraftLayoutMap) + examineDraftFloor) / 2
		s.DraftMapMore += len(s.DraftLayoutMap) - keep
		s.DraftLayoutMap = s.DraftLayoutMap[:keep]
	}
}
