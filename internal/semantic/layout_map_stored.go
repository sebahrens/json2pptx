package semantic

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
	"github.com/sebahrens/json2pptx/internal/layoutmapstore"
	"github.com/sebahrens/json2pptx/internal/types"
)

// The stored layout map (go-slide-creator-bmuwc): <template>.layoutmap.json
// beside the template holds the entries an agent confirmed and the CLI
// verified. A deck without a meta.layout_map entry for a kind takes the stored
// one exactly as if it had been written there; an authored entry wins.

// StoredLayoutMap is what the sidecar of the template at templatePath says: the
// entries and the never-list when it describes the template file as it is.
// Stale says the sidecar exists but belongs to another version of the file and
// is ignored; Err is a sidecar that cannot be read.
type StoredLayoutMap struct {
	Entries []LayoutMapEntry
	Never   []string
	Stale   bool
	Err     error
}

// LoadStoredLayoutMap reads the sidecar beside the template. A template
// without one returns the zero value.
func LoadStoredLayoutMap(templatePath string) StoredLayoutMap {
	f, st, err := layoutmapstore.Load(templatePath)
	switch {
	case err != nil:
		return StoredLayoutMap{Err: err}
	case st == layoutmapstore.Missing:
		return StoredLayoutMap{}
	case st == layoutmapstore.Stale:
		return StoredLayoutMap{Stale: true}
	}
	out := StoredLayoutMap{Never: f.Never}
	for _, e := range f.LayoutMap {
		out.Entries = append(out.Entries, LayoutMapEntry{Kind: e.Kind, Layout: e.Layout, Slots: e.Slots})
	}
	return out
}

// StoreEntries converts layout_map entries to the sidecar's shape.
func StoreEntries(entries []LayoutMapEntry) []layoutmapstore.Entry {
	out := make([]layoutmapstore.Entry, 0, len(entries))
	for _, e := range entries {
		out = append(out, layoutmapstore.Entry{Kind: e.Kind, Layout: e.Layout, Slots: e.Slots})
	}
	return out
}

// ApplyStoredLayoutMap adds the stored entries of the template at templatePath
// to the deck's layout map for every kind the deck does not map itself, and
// says so once. A stale sidecar is ignored with one info finding. It changes
// nothing for a template without a sidecar.
func ApplyStoredLayoutMap(cr *CompileResult, templatePath string) {
	if cr == nil || cr.IR == nil {
		return
	}
	stored := LoadStoredLayoutMap(templatePath)
	switch {
	case stored.Err != nil:
		cr.Diagnostics = append(cr.Diagnostics, storedMapInfo(fmt.Sprintf("the stored layout map beside the template could not be read (%v) and is ignored", stored.Err)))
		return
	case stored.Stale:
		cr.Diagnostics = append(cr.Diagnostics, storedMapInfo("the stored layout map beside the template was verified against another version of the file and is ignored; re-run onboard-template --layout-map to verify and store it again"))
		return
	}
	authored := map[string]bool{}
	for _, e := range cr.IR.LayoutMap {
		authored[e.Kind] = true
	}
	inDeck := map[string]bool{}
	for i := range cr.IR.Slides {
		inDeck[string(cr.IR.Slides[i].Kind)] = true
	}
	var applied []string
	merged := append([]LayoutMapEntry(nil), cr.IR.LayoutMap...)
	for _, e := range stored.Entries {
		if authored[e.Kind] || !inDeck[e.Kind] {
			continue
		}
		merged = append(merged, e)
		if !slices.Contains(applied, e.Kind) {
			applied = append(applied, e.Kind)
		}
	}
	if len(applied) == 0 {
		return
	}
	cr.IR.LayoutMap = merged
	cr.Diagnostics = append(cr.Diagnostics, storedMapInfo(fmt.Sprintf("the template's stored layout map applies to %s; an entry in meta.layout_map for a kind overrides it", strings.Join(applied, ", "))))
}

func storedMapInfo(msg string) diagnostics.Diagnostic {
	return diagnostics.Diagnostic{
		Code: string(diagnostics.CodeSemanticLayoutRoute), Path: "meta.layout_map",
		Severity: diagnostics.SeverityInfo, Message: msg,
	}
}

// LayoutMapProblem is one finding about the entry at Index of a checked list.
type LayoutMapProblem struct {
	Index      int
	Diagnostic diagnostics.Diagnostic
}

// CheckLayoutMapEntries runs on a list of entries the checks meta.layout_map
// gets: the spec checks (kind, slot names, a box used once, no entry twice) and
// the template checks (the layout and its boxes exist, a box can hold its slot,
// the layout is not vertical text and carries the kind), and rejects an entry
// whose layout the never-list excludes.
func CheckLayoutMapEntries(entries []LayoutMapEntry, never []string, analysis *types.TemplateAnalysis) []LayoutMapProblem {
	spec := &DeckSpec{}
	spec.Meta.LayoutMap = entries
	s := &semDiags{strict: StrictnessWarn}
	validateMetaLayoutMap(spec, s)
	var out []LayoutMapProblem
	for _, d := range s.out {
		if d.Severity == diagnostics.SeverityError {
			out = append(out, LayoutMapProblem{Index: entryIndexOfPath(d.Path), Diagnostic: d})
		}
	}
	for i, e := range entries {
		path := fmt.Sprintf("meta.layout_map[%d]", i)
		if lm := templateLayoutNamed(analysis, e.Layout); lm != nil && layoutListedNever(never, lm) {
			out = append(out, LayoutMapProblem{Index: i, Diagnostic: diagnostics.Diagnostic{
				Code: string(diagnostics.CodeSemanticPatternNotAvailable), Path: path + ".layout", Severity: diagnostics.SeverityError,
				Message: fmt.Sprintf("layout %q is in the never list; a layout cannot be both mapped and never selected", e.Layout),
			}})
			continue
		}
		if !BindableKind(e.Kind) {
			continue // the spec check reported it
		}
		if _, diags := mapEntryLayout(path, e, analysis); len(diags) > 0 {
			for _, d := range diags {
				out = append(out, LayoutMapProblem{Index: i, Diagnostic: d})
			}
		}
	}
	return out
}

func layoutListedNever(never []string, lm *types.LayoutMetadata) bool {
	for _, n := range never {
		n = strings.ToLower(strings.Join(strings.Fields(n), " "))
		if n != "" && (n == strings.ToLower(lm.ID) || n == strings.ToLower(strings.Join(strings.Fields(lm.Name), " "))) {
			return true
		}
	}
	return false
}

// entryIndexOfPath is the N of a path that starts meta.layout_map[N], or -1.
func entryIndexOfPath(path string) int {
	rest, ok := strings.CutPrefix(path, "meta.layout_map[")
	if !ok {
		return -1
	}
	var n int
	if _, err := fmt.Sscanf(rest, "%d]", &n); err != nil {
		return -1
	}
	return n
}

// ApplyStoredToMenu makes the template-layouts listing of a template show the
// stored bindings as an authored map would: a kind with stored entries lists
// the stored layouts in place of the layouts the template binds by itself.
func ApplyStoredToMenu(menu *TemplateLayoutMenu, analysis *types.TemplateAnalysis) {
	if menu == nil || analysis == nil {
		return
	}
	stored := LoadStoredLayoutMap(analysis.TemplatePath)
	byKind := map[string][]string{}
	for i, e := range stored.Entries {
		lm := templateLayoutNamed(analysis, e.Layout)
		if lm == nil || !BindableKind(e.Kind) {
			continue
		}
		if l, _ := mapEntryLayout(fmt.Sprintf("meta.layout_map[%d]", i), e, analysis); l == nil {
			continue
		}
		name := strings.TrimSpace(lm.Name)
		if name == "" {
			name = lm.ID
		}
		byKind[e.Kind] = append(byKind[e.Kind], name)
	}
	if len(byKind) == 0 {
		return
	}
	if menu.ByKind == nil {
		menu.ByKind = map[string][]string{}
	}
	if menu.Stored == nil {
		menu.Stored = map[string]string{}
	}
	for kind, names := range byKind {
		menu.Stored[kind] = StoredSlotsNote(stored.Entries, kind)
		key := kind
		if mapped, ok := catalogKindNames[kind]; ok {
			key = mapped
		}
		menu.ByKind[key] = names
	}
}

// StoredSlotsNote spells the stored binding of a kind for list_slide_kinds's
// layout_slots: "stored: Layout (slot=box, ...)", or "" when none.
func StoredSlotsNote(entries []LayoutMapEntry, kind string) string {
	var parts []string
	for _, e := range entries {
		if e.Kind != kind {
			continue
		}
		part := e.Layout
		if len(e.Slots) > 0 {
			var slots []string
			for _, name := range sortedKeys(e.Slots) {
				slots = append(slots, name+"="+e.Slots[name])
			}
			part += " (" + strings.Join(slots, ", ") + ")"
		}
		parts = append(parts, part)
	}
	if len(parts) == 0 {
		return ""
	}
	return "Stored for this template: " + strings.Join(parts, "; ") + "."
}

func sortedKeys(m map[string]string) []string {
	return slices.Sorted(maps.Keys(m))
}
