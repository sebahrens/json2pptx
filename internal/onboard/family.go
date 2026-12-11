package onboard

import (
	"fmt"
	"sort"
	"strings"

	"github.com/sebahrens/json2pptx/internal/types"
)

// refPrefix marks a proposed variant_of that still names a layout id; it is
// translated to the base's alias once the final aliases are known.
const refPrefix = "\x00id:"

// groupFamilies groups layouts into families by name stem and proposes a base
// and variants. Layouts whose stem is unique stay ungrouped, which is why a
// template with one layout per role is left exactly as it is.
func groupFamilies(infos []*info, proposals map[*info]types.LayoutHint, reasons map[*info][]string) ([]Family, []ReviewItem) {
	groups := map[string][]*info{}
	for _, f := range infos {
		if f.stem != "" {
			groups[f.stem] = append(groups[f.stem], f)
		}
	}
	stems := make([]string, 0, len(groups))
	for s, ms := range groups {
		if len(ms) >= 2 {
			stems = append(stems, s)
		}
	}
	sort.Slice(stems, func(a, b int) bool { return groups[stems[a]][0].num < groups[stems[b]][0].num })

	var fams []Family
	var items []ReviewItem
	for _, stem := range stems {
		ms := groups[stem]
		base := pickBase(ms)
		name := stem
		if base.existing != nil && base.reviewed && base.existing.Family != "" {
			name = base.existing.Family
		}
		fam := Family{Name: name, Base: base.l.ID}
		for _, m := range ms {
			fam.Members = append(fam.Members, m.l.ID)
			h := proposals[m]
			h.Family = name
			if m == base {
				proposals[m] = h
				continue
			}
			h.VariantOf = refPrefix + base.l.ID
			h.Selection = types.LayoutSelectionExplicitOnly
			v := types.LayoutVariant{Tone: m.tone, Count: m.count}
			if m.image != "" {
				v.Image = m.image
			}
			if v != (types.LayoutVariant{}) {
				h.Variant = &v
			}
			proposals[m] = h
			reasons[m] = append(reasons[m], fmt.Sprintf("variant of %q by name stem %q", base.l.Name, stem))
			if m.role != base.role {
				m.conf = max(m.conf-0.2, 0)
				items = append(items, ReviewItem{LayoutID: m.l.ID, Name: m.l.Name,
					Reason: fmt.Sprintf("grouped with %q by name but its role differs (%q vs %q): confirm it is a variant, not its own layout", base.l.Name, m.role, base.role)})
			}
			if m.sig == base.sig {
				items = append(items, ReviewItem{LayoutID: m.l.ID, Name: m.l.Name,
					Reason: fmt.Sprintf("same structure and geometry as base %q: tell the two apart by hand or deprecate one", base.l.Name)})
			}
		}
		fams = append(fams, fam)
	}
	return fams, items
}

// pickBase chooses the family's base: a reviewed base layout, else the plainest
// member (fewest decoration words, light tone, no photo, lowest layout number).
func pickBase(ms []*info) *info {
	cost := func(f *info) [4]int {
		c := [4]int{f.extras, 0, 0, f.num}
		if f.tone == "dark" {
			c[1] = 1
		}
		if f.image != "none" {
			c[2] = 1
		}
		// A base declared on an earlier run stays the base, so renumbering the
		// layouts (which changes the lowest-number tie-break) never moves it.
		if f.existing != nil && f.existing.VariantOf == "" && f.existing.Family != "" {
			c[0] = -1
			if f.reviewed {
				c[0] = -2
			}
		}
		return c
	}
	best := ms[0]
	for _, m := range ms[1:] {
		a, b := cost(m), cost(best)
		for i := range a {
			if a[i] != b[i] {
				if a[i] < b[i] {
					best = m
				}
				break
			}
		}
	}
	return best
}

// remapStaleRefs rewrites a variant_of an earlier run wrote against a hint key
// that has since changed (a layout that is only addressable by its slideLayoutN
// id gets a new key when the file is renumbered): the reference follows the
// layout it named. Other references, aliases and display names included, are
// left as they are.
func remapStaleRefs(infos []*info, hints map[string]types.LayoutHint) {
	moved := map[string]*info{}
	for _, f := range infos {
		if f.prevKey != "" && f.prevKey != f.key {
			moved[f.prevKey] = f
		}
	}
	if len(moved) == 0 {
		return
	}
	for _, f := range infos {
		if f.existing == nil {
			continue
		}
		h := hints[f.key]
		if to, ok := moved[h.VariantOf]; ok && h.VariantOf != "" {
			h.VariantOf = displayRef(to, hints)
			hints[f.key] = h
		}
	}
}

// resolveVariantRefs turns the id markers of proposed variant_of values into
// the base's alias (stable across renumbering), else its key.
func resolveVariantRefs(infos []*info, hints map[string]types.LayoutHint) {
	for _, f := range infos {
		h := hints[f.key]
		if !strings.HasPrefix(h.VariantOf, refPrefix) {
			continue
		}
		base := findInfo(infos, strings.TrimPrefix(h.VariantOf, refPrefix))
		h.VariantOf = displayRef(base, hints)
		hints[f.key] = h
	}
}
