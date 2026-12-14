// Package onboard drafts a layout_hints catalog for a template and renders a
// contact sheet of it, so a person reviews 50-90 layouts instead of writing
// metadata for each (go-slide-creator-z3kv7).
//
// Build is pure: it works on analysed layouts, never opens a file, and never
// needs LibreOffice. The draft is a proposal. Every entry carries a confidence;
// layouts the classifier cannot place are listed rather than guessed, and an
// entry a person marked reviewed is kept verbatim on every later run.
package onboard

import (
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/sebahrens/json2pptx/internal/layout"
	"github.com/sebahrens/json2pptx/internal/layoutvocab"
	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/types"
)

// SidecarVersion is the schema version of the draft sidecar JSON.
const SidecarVersion = "1"

// Entry statuses.
const (
	StatusProposed = "proposed"      // new entry drafted by the engine
	StatusMerged   = "merged"        // unreviewed entry: proposal plus the fields already declared
	StatusKept     = "kept-reviewed" // reviewed entry, copied unchanged
	reviewConf     = 0.6             // entries below this confidence are listed for review
	maxAliasLen    = 48              // longest alias slug
	sigQuantumEMU  = int64(228600)   // 0.25 inch: geometry bucket of a layout signature
)

// Entry is the sidecar record of one layout's catalog entry: what was
// proposed and how sure the engine is. It is also the key that matches a layout
// across runs (name plus signature), so a reorder or renumbering does not
// invalidate a reviewed catalog.
type Entry struct {
	Key        string   `json:"key"`
	LayoutID   string   `json:"layout_id"`
	Name       string   `json:"name"`
	Signature  string   `json:"signature"`
	Role       string   `json:"role,omitempty"`
	Family     string   `json:"family,omitempty"`
	Confidence float64  `json:"confidence"`
	Status     string   `json:"status"`
	Reasons    []string `json:"reasons,omitempty"`
}

// ReviewItem is a layout (or a pair) a person has to look at.
type ReviewItem struct {
	LayoutID string `json:"layout_id"`
	Name     string `json:"name,omitempty"`
	Reason   string `json:"reason"`
}

// Drift reports what changed in the template since the last draft.
type Drift struct {
	Added   []string `json:"added,omitempty"`
	Removed []string `json:"removed,omitempty"`
	Changed []string `json:"changed,omitempty"`
}

// Empty reports no drift.
func (d Drift) Empty() bool { return len(d.Added)+len(d.Removed)+len(d.Changed) == 0 }

// Family is one family of layouts with its proposed base.
type Family struct {
	Name    string   `json:"name"`
	Base    string   `json:"base"`
	Members []string `json:"members"`
}

// Draft is the result of Build and the sidecar JSON written for review.
type Draft struct {
	Version      string                      `json:"version"`
	Template     string                      `json:"template,omitempty"`
	LayoutCount  int                         `json:"layout_count"`
	LayoutHints  map[string]types.LayoutHint `json:"layout_hints"`
	Entries      []Entry                     `json:"entries"`
	Families     []Family                    `json:"families,omitempty"`
	Review       []ReviewItem                `json:"review,omitempty"`
	Unclassified []ReviewItem                `json:"unclassified,omitempty"`
	Drift        Drift                       `json:"drift"`
}

// Input is what Build drafts from.
type Input struct {
	Template string
	// Layouts are the analysed layouts (ParseLayouts + classification).
	Layouts []types.LayoutMetadata
	// AuthoredNames maps a layout ID to the authored shape names of its
	// placeholders, parallel to Layouts[i].Placeholders. Optional: slot labels
	// fall back to the placeholder IDs.
	AuthoredNames map[string][]string
	// Embedded is the template's current metadata (nil when it has none).
	Embedded *types.TemplateMetadata
	// Previous is the sidecar of an earlier run (nil on the first run).
	Previous *Draft
}

// info is the working record of one layout.
type info struct {
	l         *types.LayoutMetadata
	num       int
	norm      string // normalised display name
	structure string // placeholder counts by role, geometry-free
	sig       string // structure plus bucketed geometry plus sldLayout type
	stem      string // name minus tone / number words
	extras    int    // tokens removed to reach the stem
	tone      string
	image     string
	count     int
	role      string
	conf      float64
	tags      []string
	key       string
	existing  *types.LayoutHint // matched existing entry, nil when none
	prevKey   string
	reviewed  bool
	status    string
}

// Build drafts the catalog. It is deterministic and independent of layout
// order.
func Build(in Input) *Draft {
	d := &Draft{
		Version: SidecarVersion, Template: in.Template, LayoutCount: len(in.Layouts),
		LayoutHints: map[string]types.LayoutHint{},
	}
	infos := make([]*info, len(in.Layouts))
	for i := range in.Layouts {
		infos[i] = analyse(&in.Layouts[i])
	}
	sort.SliceStable(infos, func(a, b int) bool {
		if infos[a].num != infos[b].num {
			return infos[a].num < infos[b].num
		}
		return infos[a].l.ID < infos[b].l.ID
	})

	existing := existingHints(in)
	d.Drift = matchExisting(infos, in, existing)
	assignKeys(infos)

	// Aliases already claimed by entries that are kept as they are.
	taken := map[string]bool{}
	for _, f := range infos {
		if f.existing != nil && f.reviewed {
			for _, a := range f.existing.Aliases {
				taken[strings.ToLower(strings.TrimSpace(a))] = true
			}
		}
	}

	proposals := make(map[*info]types.LayoutHint, len(infos))
	reasons := make(map[*info][]string, len(infos))
	for _, f := range infos {
		h, rs, items := propose(f, in.AuthoredNames[f.l.ID], taken)
		proposals[f], reasons[f] = h, rs
		d.Review = append(d.Review, items...)
	}

	fams, famItems := groupFamilies(infos, proposals, reasons)
	d.Families = fams
	d.Review = append(d.Review, famItems...)
	proposePreferred(infos, proposals, reasons)

	// Overlay what is already declared, then freeze the hints.
	for _, f := range infos {
		h := proposals[f]
		switch {
		case f.existing != nil && f.reviewed:
			h = *f.existing
			f.status = StatusKept
		case f.existing != nil:
			h = overlay(h, *f.existing)
			f.status = StatusMerged
		default:
			f.status = StatusProposed
		}
		d.LayoutHints[f.key] = h
	}
	resolveVariantRefs(infos, d.LayoutHints)
	remapStaleRefs(infos, d.LayoutHints)

	for _, f := range infos {
		h := d.LayoutHints[f.key]
		conf := f.conf
		if f.status == StatusKept {
			conf = 1
		}
		e := Entry{
			Key: f.key, LayoutID: f.l.ID, Name: f.l.Name, Signature: f.sig, Role: f.role,
			Family: h.Family, Confidence: round2(conf), Status: f.status, Reasons: reasons[f],
		}
		d.Entries = append(d.Entries, e)
		item := ReviewItem{LayoutID: f.l.ID, Name: f.l.Name}
		switch {
		case f.status == StatusKept:
		case f.role == "" && f.kindless(h):
			item.Reason = "not classified: no canonical role and no structural tag; describe it by hand or mark it deprecated"
			d.Unclassified = append(d.Unclassified, item)
		case conf < reviewConf:
			item.Reason = fmt.Sprintf("low confidence (%.2f): %s", conf, strings.Join(reasons[f], "; "))
			d.Review = append(d.Review, item)
		}
	}
	sort.SliceStable(d.Review, func(a, b int) bool { return layoutNum(d.Review[a].LayoutID) < layoutNum(d.Review[b].LayoutID) })
	return d
}

func (f *info) kindless(h types.LayoutHint) bool { return h.Kind == "" }

func findInfo(infos []*info, id string) *info {
	for _, f := range infos {
		if f.l.ID == id {
			return f
		}
	}
	return nil
}

// displayRef is the stable way to name a layout in variant_of: its first
// alias, else its display name when unique, else its slideLayoutN id.
func displayRef(f *info, hints map[string]types.LayoutHint) string {
	if f == nil {
		return ""
	}
	if h, ok := hints[f.key]; ok && len(h.Aliases) > 0 {
		return h.Aliases[0]
	}
	return f.key
}

// ---- analysis of one layout ------------------------------------------------

func isChrome(ph types.PlaceholderInfo) bool {
	if ph.Type == types.PlaceholderOther {
		return true
	}
	switch ph.Role {
	case types.PlaceholderRoleFooter, types.PlaceholderRolePageNumber, types.PlaceholderRoleDate:
		return true
	}
	return false
}

func layoutNum(id string) int {
	n, err := strconv.Atoi(strings.TrimPrefix(strings.ToLower(id), "slidelayout"))
	if err != nil {
		return 1 << 30
	}
	return n
}

func analyse(l *types.LayoutMetadata) *info {
	f := &info{l: l, num: layoutNum(l.ID), norm: normName(l.Name), tags: l.Tags}
	f.role = string(template.EffectiveCanonicalType(l))
	f.conf = l.CanonicalConfidence
	if f.role == "" {
		f.conf = 0.2
	} else if f.conf == 0 {
		f.conf = 0.5
	}

	counts := map[string]int{}
	var geo []string
	for _, ph := range l.Placeholders {
		if isChrome(ph) {
			continue
		}
		role := string(ph.Role)
		if role == "" {
			role = string(ph.Type)
		}
		counts[role]++
		geo = append(geo, fmt.Sprintf("%s:%d:%d,%d,%d,%d", role, ph.Index,
			ph.Bounds.X/sigQuantumEMU, ph.Bounds.Y/sigQuantumEMU, ph.Bounds.Width/sigQuantumEMU, ph.Bounds.Height/sigQuantumEMU))
	}
	names := make([]string, 0, len(counts))
	for r, n := range counts {
		names = append(names, fmt.Sprintf("%s%d", r, n))
	}
	sort.Strings(names)
	f.structure = strings.Join(names, "+")
	sort.Strings(geo)
	f.sig = fmt.Sprintf("%s|%s|%s", l.SlideLayoutType, f.structure, hash8(strings.Join(geo, ";")))

	f.stem, f.extras, f.count = stemOf(l.Name)
	f.tone = toneOf(l)
	f.image = imageOf(l)
	return f
}

func hash8(s string) string {
	var h uint32 = 2166136261
	for i := 0; i < len(s); i++ {
		h ^= uint32(s[i])
		h *= 16777619
	}
	return fmt.Sprintf("%08x", h)
}

func round2(f float64) float64 { return float64(int(f*100+0.5)) / 100 }

func normName(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), " ")) }

func wordTone(token string) (string, bool) {
	v := layoutvocab.Default()
	for _, tone := range []struct{ role, name string }{{layoutvocab.RoleDark, "dark"}, {layoutvocab.RoleLight, "light"}} {
		if slices.Contains(v.Words(tone.role), token) {
			return tone.name, true
		}
	}
	return "", false
}

// decorationWords are removed from a name to reach its stem: tone and colour
// words and version markers.
var decorationWords = map[string]bool{
	"alt": true, "alternate": true, "alternative": true, "v1": true, "v2": true, "v3": true,
	"copy": true, "variant": true, "version": true,
	"blue": true, "green": true, "red": true, "yellow": true, "orange": true, "purple": true, "teal": true,
	"grey": true, "gray": true, "navy": true, "coral": true, "pink": true,
}

// stemOf reduces a display name to its family stem and counts the removed
// tokens. A trailing number is returned as the variant count.
func stemOf(name string) (stem string, extras, count int) {
	toks := strings.FieldsFunc(layoutvocab.Fold(name), func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9')
	})
	var keep []string
	for i, t := range toks {
		if n, err := strconv.Atoi(t); err == nil {
			extras++
			if i == len(toks)-1 && n > 0 && n <= 20 {
				count = n
			}
			continue
		}
		if _, ok := wordTone(t); ok || decorationWords[t] || slices.Contains(layoutvocab.Default().Words(layoutvocab.RoleVariant), t) {
			extras++
			continue
		}
		keep = append(keep, t)
	}
	return strings.Join(keep, "-"), extras, count
}

func toneOf(l *types.LayoutMetadata) string {
	for _, t := range strings.Fields(layoutvocab.Fold(l.Name)) {
		if tone, ok := wordTone(t); ok {
			return tone
		}
	}
	if l.BackgroundHex == "" || l.BackgroundUnknown {
		return ""
	}
	if lum, ok := luminance(l.BackgroundHex); ok {
		switch {
		case lum < 0.3:
			return "dark"
		case lum > 0.7:
			return "light"
		}
	}
	return ""
}

func luminance(hex string) (float64, bool) {
	hex = strings.TrimPrefix(strings.TrimSpace(hex), "#")
	if len(hex) != 6 {
		return 0, false
	}
	v, err := strconv.ParseUint(hex, 16, 32)
	if err != nil {
		return 0, false
	}
	r, g, b := float64(v>>16&0xff)/255, float64(v>>8&0xff)/255, float64(v&0xff)/255
	return 0.2126*r + 0.7152*g + 0.0722*b, true
}

func imageOf(l *types.LayoutMetadata) string {
	switch {
	case slices.Contains(l.Tags, "image-left"):
		return "left"
	case slices.Contains(l.Tags, "image-right"):
		return "right"
	case slices.Contains(l.Tags, "full-image"):
		return "full"
	}
	for _, ph := range l.Placeholders {
		if ph.Type == types.PlaceholderImage {
			return ""
		}
	}
	return "none"
}

// ---- matching against what already exists -----------------------------------

// existingHints merges the template's embedded hints with the previous
// sidecar's: a reviewed sidecar entry wins, otherwise the embedded one.
func existingHints(in Input) map[string]types.LayoutHint {
	out := map[string]types.LayoutHint{}
	if in.Embedded != nil {
		for k, h := range in.Embedded.LayoutHints {
			out[k] = h
		}
	}
	if in.Previous != nil {
		for k, h := range in.Previous.LayoutHints {
			if _, has := out[k]; !has || h.Reviewed {
				out[k] = h
			}
		}
	}
	return out
}

// addresses reports whether a hint key names the layout.
func addresses(key string, f *info) bool {
	return key == f.l.ID || (f.norm != "" && normName(key) == f.norm)
}

// matchExisting pairs each layout with the entry already declared for it and
// reports drift. Matching is by name and signature, so reordering or
// renumbering layouts neither loses an entry nor reports drift.
func matchExisting(infos []*info, in Input, existing map[string]types.LayoutHint) Drift {
	var drift Drift
	hasHistory := in.Previous != nil && len(in.Previous.Entries) > 0
	consumed := map[string]bool{}

	if hasHistory {
		matchPreviousRecords(infos, in.Previous.Entries, existing, consumed, &drift)
	}
	matchAddressedHints(infos, in, existing, consumed, hasHistory, &drift)
	if hasHistory || len(existing) > 0 {
		for _, f := range infos {
			if f.existing == nil {
				drift.Added = append(drift.Added, driftLabel(f.l.Name, f.l.ID))
			}
		}
	}
	sort.Strings(drift.Added)
	sort.Strings(drift.Removed)
	sort.Strings(drift.Changed)
	return drift
}

func driftLabel(name, id string) string { return fmt.Sprintf("%s (%s)", name, id) }

// matchPreviousRecords is pass 1 of matchExisting: the previous sidecar's
// records, most exact match first so that a fallback never steals a layout
// another record matches exactly.
func matchPreviousRecords(infos []*info, recs []Entry, existing map[string]types.LayoutHint, consumed map[string]bool, drift *Drift) {
	used := map[*info]bool{}
	matched := make([]*info, len(recs))
	exactly := make([]bool, len(recs))
	for level := 0; level < 3; level++ {
		for i, rec := range recs {
			if matched[i] != nil {
				continue
			}
			if f := matchRecord(rec, infos, used, level); f != nil {
				matched[i], exactly[i] = f, level == 0
				used[f] = true
			}
		}
	}
	for i, rec := range recs {
		consumed[rec.Key] = true
		f := matched[i]
		if f == nil {
			drift.Removed = append(drift.Removed, driftLabel(rec.Name, rec.LayoutID))
			continue
		}
		if h, ok := existing[rec.Key]; ok {
			hc := h
			f.existing, f.prevKey, f.reviewed = &hc, rec.Key, h.Reviewed
		}
		if !exactly[i] {
			drift.Changed = append(drift.Changed, driftLabel(f.l.Name, f.l.ID))
		}
	}
}

// matchAddressedHints is pass 2 of matchExisting: hints that address a layout
// by id or display name.
func matchAddressedHints(infos []*info, in Input, existing map[string]types.LayoutHint, consumed map[string]bool, hasHistory bool, drift *Drift) {
	keys := make([]string, 0, len(existing))
	for k := range existing {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if consumed[k] {
			continue
		}
		var hit *info
		for _, f := range infos {
			if f.existing == nil && addresses(k, f) {
				hit = f
				break
			}
		}
		if hit == nil {
			if !hasHistory || in.Previous.LayoutHints[k].Reviewed || in.Embedded != nil {
				drift.Removed = append(drift.Removed, k+" (no such layout)")
			}
			continue
		}
		h := existing[k]
		hit.existing, hit.prevKey, hit.reviewed = &h, k, h.Reviewed
	}
}

// matchRecord finds the current layout for a previous record at one level of
// strictness: 0 same name and signature, 1 same name, 2 a unique same-signature
// layout.
func matchRecord(rec Entry, infos []*info, used map[*info]bool, level int) *info {
	norm := normName(rec.Name)
	var hit *info
	for _, c := range infos {
		if used[c] {
			continue
		}
		switch {
		case level == 0 && c.norm == norm && c.sig == rec.Signature:
			return c
		case level == 1 && c.norm == norm:
			return c
		case level == 2 && c.sig == rec.Signature:
			if hit != nil {
				return nil
			}
			hit = c
		}
	}
	return hit
}

// assignKeys picks each layout's hint key: the one it already has when it still
// addresses the layout, else its display name when that is unique, else its id.
func assignKeys(infos []*info) {
	nameCount := map[string]int{}
	for _, f := range infos {
		nameCount[f.norm]++
	}
	for _, f := range infos {
		switch {
		case f.prevKey != "" && addresses(f.prevKey, f):
			f.key = f.prevKey
		case f.norm != "" && nameCount[f.norm] == 1 && !strings.HasPrefix(f.norm, "slidelayout"):
			f.key = strings.Join(strings.Fields(f.l.Name), " ")
		default:
			f.key = f.l.ID
		}
	}
}

// overlay returns base with every field the existing entry declares.
func overlay(base, ex types.LayoutHint) types.LayoutHint {
	if len(ex.PreferredFor) > 0 {
		base.PreferredFor = ex.PreferredFor
	}
	if ex.MaxBullets > 0 {
		base.MaxBullets = ex.MaxBullets
	}
	if ex.MaxChars > 0 {
		base.MaxChars = ex.MaxChars
	}
	if ex.Deprecated {
		base.Deprecated = true
	}
	if len(ex.Aliases) > 0 {
		base.Aliases = ex.Aliases
	}
	if ex.Kind != "" {
		base.Kind = ex.Kind
	}
	if ex.IntendedUse != "" {
		base.IntendedUse = ex.IntendedUse
	}
	if len(ex.Slots) > 0 {
		slots := map[string]types.LayoutSlotHint{}
		idx := map[int]bool{}
		for n, s := range ex.Slots {
			slots[n] = s
			idx[s.Idx] = true
		}
		for n, s := range base.Slots {
			if _, dup := slots[n]; !dup && !idx[s.Idx] {
				slots[n] = s
			}
		}
		base.Slots = slots
	}
	if ex.Family != "" {
		base.Family = ex.Family
	}
	if ex.VariantOf != "" {
		base.VariantOf = ex.VariantOf
	}
	if ex.Variant != nil {
		base.Variant = ex.Variant
	}
	if ex.Selection != "" {
		base.Selection = ex.Selection
	}
	return base
}

// ---- proposing one entry -----------------------------------------------------

// kindByTag proposes a semantic kind from a classifier tag. A kind that equals
// a canonical layout id would outrank every other candidate for it, so only
// non-canonical words are proposed, with one exception: `quote` is proposed for
// a layout the classifier itself tagged `quote`, a layout that is already a
// candidate for the canonical id, so its claim changes no selection. A kind
// that needs a frame under a title (table, chart) is not proposed for a layout
// whose title is a display title beside the content, and `stat` only for the
// few-frame layouts its slots (value, label, context) fit.
var kindByTag = []struct {
	tag, kind string
	fits      func(*info) bool
}{
	{"image-grid", "gallery", nil},
	{"quote", "quote", nil},
	{"big-number", "stat", func(f *info) bool { return contentFrames(f.l) <= 3 }},
	{"big-number", "big-number", nil},
	{"team", "team", nil},
	{"mockup", "mockup", nil},
	{"statement", "statement", nil},
	{"timeline-capable", "timeline", nil},
	{"icon-grid", "icon-grid", nil},
	{"image-left", "image-text", nil},
	{"image-right", "image-text", nil},
	{"chart-capable", "chart", func(f *info) bool { return !titleBesideBody(f.l) }},
	{"table-capable", "table", func(f *info) bool { return !titleBesideBody(f.l) }},
}

func kindOf(f *info) string {
	for _, k := range kindByTag {
		if !slices.Contains(f.tags, k.tag) || (k.fits != nil && !k.fits(f)) {
			continue
		}
		if layout.IsCanonicalName(k.kind) && k.kind != k.tag {
			continue
		}
		return k.kind
	}
	for _, t := range f.tags {
		if strings.HasPrefix(t, "columns-") && !layout.IsCanonicalName("columns") {
			return "columns"
		}
	}
	return ""
}

func propose(f *info, authored []string, taken map[string]bool) (types.LayoutHint, []string, []ReviewItem) {
	var h types.LayoutHint
	var why []string
	var items []ReviewItem
	add := func(format string, a ...any) { why = append(why, fmt.Sprintf(format, a...)) }
	flag := func(format string, a ...any) {
		items = append(items, ReviewItem{LayoutID: f.l.ID, Name: f.l.Name, Reason: fmt.Sprintf(format, a...)})
	}

	if f.role != "" {
		add("canonical role %s (%.2f)", f.role, f.conf)
	} else {
		add("no canonical role")
	}
	if genericName(f.l.Name) {
		f.conf = max(f.conf-0.15, 0)
		add("generic display name")
	}

	// Alias from the display name.
	if a, ok := aliasFor(f.l.Name); ok {
		if taken[a] {
			flag("alias %q is already used by another layout; none proposed", a)
		} else {
			h.Aliases = []string{a}
			taken[a] = true
		}
	}

	h.Kind = kindOf(f)
	h.IntendedUse = intendedUse(f)
	h.Slots, items = slots(f, authored, items)
	if typed := kindSlots(f, h.Kind, h.Slots); typed != nil {
		h.Slots = typed
		add("slots named for kind %s", h.Kind)
	}
	return h, why, items
}

func genericName(name string) bool {
	n := normName(name)
	if n == "" {
		return true
	}
	for _, g := range []string{"custom layout", "layout", "untitled", "slide"} {
		if n == g || strings.HasPrefix(n, g+" ") && isNumber(strings.TrimPrefix(n, g+" ")) {
			return true
		}
	}
	return false
}

func isNumber(s string) bool { _, err := strconv.Atoi(strings.TrimSpace(s)); return err == nil }

// aliasFor turns a display name into a portable alias, or reports that it
// cannot (it collides with a canonical id, a portable alias or a slideLayoutN).
func aliasFor(name string) (string, bool) {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(name) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
			dash = false
		} else if !dash && b.Len() > 0 {
			b.WriteByte('-')
			dash = true
		}
	}
	a := strings.Trim(b.String(), "-")
	switch {
	case a == "" || len(a) > maxAliasLen || strings.HasPrefix(a, "slidelayout"):
		return "", false
	case layout.IsCanonicalName(a), layout.IsGeneratedLayout(a), roleSlugs[a]:
		return "", false
	}
	if _, ok := layout.LayoutAliases[a]; ok {
		return "", false
	}
	return a, true
}

// roleSlugs are the canonical layout role names. An alias equal to one would
// make layout_id resolve where it does not today, so none is proposed.
var roleSlugs = map[string]bool{
	"title-slide": true, "one-content": true, "two-content": true, "section-divider": true,
	"blank": true, "blank-title": true, "closing": true, "qa-closing": true,
}

func intendedUse(f *info) string {
	var parts []string
	counts := map[string]int{}
	var order []string
	for _, ph := range f.l.Placeholders {
		if isChrome(ph) {
			continue
		}
		r := string(ph.Role)
		if r == "" {
			r = string(ph.Type)
		}
		if counts[r] == 0 {
			order = append(order, r)
		}
		counts[r]++
	}
	for _, r := range order {
		if counts[r] == 1 {
			parts = append(parts, r)
		} else {
			parts = append(parts, fmt.Sprintf("%d x %s", counts[r], r))
		}
	}
	lead := f.l.Name
	if f.role != "" {
		lead = f.role
	}
	if len(parts) == 0 {
		return lead + " layout with no content placeholders"
	}
	return fmt.Sprintf("%s layout: %s", lead, strings.Join(parts, ", "))
}

// slots names the layout's content placeholders from their authored shape
// names, falling back to the placeholder id.
func slots(f *info, authored []string, items []ReviewItem) (map[string]types.LayoutSlotHint, []ReviewItem) {
	phs := f.l.Placeholders
	useAuthored := len(authored) == len(phs)
	ids := map[string]bool{}
	for _, ph := range phs {
		ids[strings.ToLower(ph.ID)] = true
	}
	out := map[string]types.LayoutSlotHint{}
	seenIdx := map[int]bool{}
	for i, ph := range phs {
		if isChrome(ph) {
			continue
		}
		if seenIdx[ph.Index] {
			items = append(items, ReviewItem{LayoutID: f.l.ID, Name: f.l.Name,
				Reason: fmt.Sprintf("two placeholders share idx %d; only the first is labelled", ph.Index)})
			continue
		}
		seenIdx[ph.Index] = true
		name := ph.ID
		if useAuthored {
			if n := slotSlug(authored[i]); n != "" && !genericShape(authored[i]) {
				// A name that is another placeholder's id would shadow it.
				if n == strings.ToLower(ph.ID) || !ids[n] {
					name = n
				}
			}
		}
		if name == "" {
			name = fmt.Sprintf("slot-%d", ph.Index)
		}
		base, k := name, 2
		for _, dup := out[name]; dup; _, dup = out[name] {
			name = fmt.Sprintf("%s_%d", base, k)
			k++
		}
		s := types.LayoutSlotHint{Idx: ph.Index, Role: string(ph.Role)}
		if s.Role == "" {
			s.Role = string(ph.Type)
		}
		if ph.MaxChars > 0 && (ph.Type == types.PlaceholderBody || ph.Type == types.PlaceholderContent || ph.Type == types.PlaceholderTitle) {
			s.MaxChars = ph.MaxChars
		}
		out[name] = s
	}
	if len(out) == 0 {
		return nil, items
	}
	return out, items
}

func slotSlug(s string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(strings.TrimSpace(s)) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '.' {
			b.WriteRune(r)
			dash = false
		} else if !dash && b.Len() > 0 {
			b.WriteByte('_')
			dash = true
		}
	}
	return strings.Trim(b.String(), "_")
}

// genericShape reports an authoring-tool default name ("Content Placeholder 3",
// "Text Placeholder 7", "Title 1") that says nothing about the slot.
func genericShape(name string) bool {
	n := normName(name)
	for _, g := range []string{"placeholder", "title ", "text ", "content ", "picture ", "object ", "rectangle", "textbox", "text box"} {
		if strings.Contains(n, g) && lastTokenNumeric(n) || strings.Contains(n, "placeholder") {
			return true
		}
	}
	return lastTokenNumeric(n) && len(strings.Fields(n)) <= 2
}

func lastTokenNumeric(n string) bool {
	f := strings.Fields(n)
	return len(f) > 0 && isNumber(f[len(f)-1])
}
