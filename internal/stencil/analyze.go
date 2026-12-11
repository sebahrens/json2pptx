package stencil

import (
	"fmt"
	"path"
	"regexp"
	"strconv"
	"strings"

	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/utils"
)

// relAttrRe matches a relationship reference in slide XML.
var relAttrRe = regexp.MustCompile(`\br:(embed|link|id|pict|dm|lo|qs|cs)="(rId[0-9]+)"`)

var srgbRe = regexp.MustCompile(`<a:srgbClr\s+val="([0-9A-Fa-f]{6})"`)

// supportedMedia lists the image extensions a stencil may carry.
var supportedMedia = map[string]bool{
	"png": true, "jpg": true, "jpeg": true, "gif": true, "bmp": true,
	"tif": true, "tiff": true, "webp": true, "svg": true, "emf": true,
}

// loadSlide analyses one slide part into a Stencil and appends it to the pack.
func (p *Pack) loadSlide(part string) {
	s := &Stencil{part: part, pack: p, groups: map[string]*node{}, rels: map[string]pptx.RelationshipXML{}}
	label := part
	fail := func(code, msg string) {
		is := Issue{Severity: SeverityError, Code: code, Stencil: label, Message: msg}
		p.add(is)
	}

	data, err := utils.ReadFileFromZipIndex(p.idx, part)
	if err != nil {
		fail(CodeSlideUnparseable, err.Error())
		return
	}
	s.data = data
	root, ns, err := parseTree(data)
	if err != nil {
		fail(CodeSlideUnparseable, err.Error())
		return
	}
	s.root, s.nsDecl = root, ns
	cSld := root.child("cSld")
	if cSld == nil || cSld.child("spTree") == nil {
		fail(CodeSlideUnparseable, "slide has no shape tree")
		return
	}
	s.name = cSld.attr("name")
	s.spTree = cSld.child("spTree")

	rels := p.readRels(part)
	for _, r := range rels {
		s.rels[r.ID] = r
	}

	meta := parseMetadata(p.notesText(rels, part))
	s.ID = firstNonEmpty(meta["stencil"], meta["id"], s.name)
	s.Description = meta["description"]
	s.Kind = meta["kind"]
	if s.ID == "" {
		fail(CodeIDMissing, "slide has no stencil id: add a 'stencil: <id>' line to the speaker notes (or name the slide)")
		return
	}
	label = s.ID
	add := func(sev Severity, code, shape, msg string) {
		is := Issue{Severity: sev, Code: code, Stencil: s.ID, Shape: shape, Message: msg}
		s.Issues = append(s.Issues, is)
		p.add(is)
	}
	if !idRe.MatchString(s.ID) {
		add(SeverityError, CodeIDInvalid, "", fmt.Sprintf("stencil id %q must be lowercase letters, digits and hyphens", s.ID))
	}

	for _, c := range s.spTree.Children {
		switch {
		case c.isShape():
			if c.isPlaceholder() {
				continue // layout placeholders are filled by the slide's own layout
			}
			s.shapes = append(s.shapes, c)
		case c.Local == "AlternateContent":
			s.shapes = append(s.shapes, c)
		}
	}

	s.collectSlots(add)
	s.checkIDsAndColors(add)
	s.checkRels(add)
	droppable := map[string]bool{}
	for _, name := range strings.Split(meta["droppable"], ",") {
		if name = strings.TrimSpace(name); name != "" {
			droppable[name] = true
		}
	}
	s.buildCollections(droppable, add)

	p.Stencils = append(p.Stencils, s)
}

func firstNonEmpty(vs ...string) string {
	for _, v := range vs {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

type addFn func(sev Severity, code, shape, msg string)

// collectSlots finds slot and item-group shapes anywhere in the shape tree.
func (s *Stencil) collectSlots(add addFn) {
	seen := map[string]bool{}
	itemDup := map[string]bool{}
	var visit func(n *node)
	visit = func(n *node) {
		for _, c := range n.Children {
			if !c.isShape() {
				continue
			}
			name, _ := c.nvProps()
			name = strings.TrimSpace(name)
			switch {
			case strings.HasPrefix(name, SlotPrefix):
				s.addSlot(c, name, seen, add)
			case strings.HasPrefix(name, ItemPrefix):
				m := itemRe.FindStringSubmatch(strings.TrimPrefix(name, ItemPrefix))
				if m == nil {
					add(SeverityError, CodeItemInvalid, name, "item group name must be item:<collection>[<index>], e.g. item:steps[0]")
					break
				}
				idx, _ := strconv.Atoi(m[2])
				key := itemKey(m[1], idx)
				if _, dup := s.groups[key]; dup {
					if !itemDup[key] {
						add(SeverityError, CodeItemDuplicate, name, fmt.Sprintf("item group %s appears more than once", key))
						itemDup[key] = true
					}
					break
				}
				s.groups[key] = c
			}
			if c.Local == "grpSp" {
				visit(c)
			}
		}
	}
	visit(s.spTree)
	if len(s.Slots) == 0 {
		add(SeverityWarning, CodeNoSlots, "", "stencil has no slot:<path> shapes; it renders as a fixed graphic")
	}
}

func (s *Stencil) addSlot(c *node, name string, seen map[string]bool, add addFn) {
	slotPath := strings.TrimPrefix(name, SlotPrefix)
	segs, err := parsePath(slotPath)
	if err != nil {
		add(SeverityError, CodeSlotPathInvalid, name, err.Error())
		return
	}
	if seen[slotPath] {
		add(SeverityError, CodeSlotDuplicate, name, fmt.Sprintf("slot path %q is used by more than one shape", slotPath))
		return
	}
	seen[slotPath] = true
	if c.Local != "sp" {
		add(SeverityError, CodeSlotNotText, name, fmt.Sprintf("slot shapes must be text shapes (p:sp), not p:%s", c.Local))
		return
	}
	slot := Slot{Path: slotPath, Shape: name, segs: segs, node: c}
	if coll, i, ok := itemOf(segs); ok {
		slot.Item = itemKey(coll, i)
	}
	if tb := c.child("txBody"); tb != nil {
		slot.Sample = strings.Join(tb.paragraphsText(), "\n")
	}
	s.Slots = append(s.Slots, slot)
}

// collAcc accumulates what the slots and item groups say about one collection.
type collAcc struct {
	slotIdx  map[int]map[string]bool // item index -> field names
	groupIdx map[int]bool
}

// buildCollections derives the item collections and checks their consistency.
func (s *Stencil) buildCollections(droppable map[string]bool, add addFn) {
	colls := s.gatherCollections(add)
	for _, name := range sortedKeys(colls) {
		s.checkCollection(name, colls[name], droppable, add)
	}
	for _, name := range sortedKeys(droppable) {
		c, ok := colls[name]
		if !ok || len(c.groupIdx) == 0 {
			add(SeverityError, CodeDroppableUnknown, "", fmt.Sprintf("droppable collection %q has no item:%s[i] groups", name, name))
		}
	}
}

// gatherCollections groups the slots and item groups by collection name and
// flags slots that sit outside their item group.
func (s *Stencil) gatherCollections(add addFn) map[string]*collAcc {
	colls := map[string]*collAcc{}
	get := func(name string) *collAcc {
		c := colls[name]
		if c == nil {
			c = &collAcc{slotIdx: map[int]map[string]bool{}, groupIdx: map[int]bool{}}
			colls[name] = c
		}
		return c
	}
	for _, sl := range s.Slots {
		name, idx, ok := itemOf(sl.segs)
		if !ok {
			continue
		}
		c := get(name)
		if c.slotIdx[idx] == nil {
			c.slotIdx[idx] = map[string]bool{}
		}
		c.slotIdx[idx][fieldPath(sl.segs)] = true
		if g, grouped := s.groups[itemKey(name, idx)]; grouped {
			if sl.node.Start < g.Start || sl.node.End > g.End {
				add(SeverityError, CodeItemSlotOutside, sl.Shape,
					fmt.Sprintf("slot belongs to %s but is not inside its item:%s group", itemKey(name, idx), itemKey(name, idx)))
			}
		}
	}
	for key := range s.groups {
		m := itemRe.FindStringSubmatch(key)
		idx, _ := strconv.Atoi(m[2])
		get(m[1]).groupIdx[idx] = true
	}
	return colls
}

// checkCollection checks one collection's indices and fields and records it.
func (s *Stencil) checkCollection(name string, c *collAcc, droppable map[string]bool, add addFn) {
	max := -1
	for i := range c.slotIdx {
		if i > max {
			max = i
		}
	}
	for i := range c.groupIdx {
		if i > max {
			max = i
		}
	}
	grouped := len(c.groupIdx) > 0
	for i := 0; i <= max; i++ {
		_, hasSlots := c.slotIdx[i]
		if !hasSlots && !c.groupIdx[i] {
			add(SeverityError, CodeItemGap, "", fmt.Sprintf("collection %q has item %d missing between 0 and %d; indices must be contiguous from 0", name, i, max))
		} else if grouped && !c.groupIdx[i] {
			add(SeverityError, CodeItemInvalid, "", fmt.Sprintf("collection %q: item %d has slots but no item:%s group while other items do", name, i, itemKey(name, i)))
		}
	}
	fields := map[string]bool{}
	for _, fs := range c.slotIdx {
		for f := range fs {
			fields[f] = true
		}
	}
	for i := 0; i <= max; i++ {
		for f := range fields {
			if fs, ok := c.slotIdx[i]; ok && !fs[f] {
				add(SeverityWarning, CodeItemFieldsDiffer, "", fmt.Sprintf("collection %q: item %d has no %q slot while other items do", name, i, f))
			}
		}
	}
	fl := sortedKeys(fields)
	s.Collections = append(s.Collections, Collection{
		Name: name, Count: max + 1, Droppable: droppable[name] && grouped, Fields: fl, Grouped: grouped,
	})
}

// fieldPath is the slot path without the collection index: steps[2].heading -> heading.
func fieldPath(segs []segment) string {
	var parts []string
	after := false
	for _, sg := range segs {
		if after {
			parts = append(parts, sg.Key)
		}
		if sg.Index >= 0 && !after {
			after = true
		}
	}
	return strings.Join(parts, ".")
}

// checkIDsAndColors flags duplicate shape ids and hard-coded colours.
func (s *Stencil) checkIDsAndColors(add addFn) {
	ids := map[string]string{}
	reported := map[string]bool{}
	for _, top := range s.shapes {
		top.walk(func(n *node) {
			if !n.isShape() {
				return
			}
			name, id := n.nvProps()
			if id == "" {
				return
			}
			if prev, dup := ids[id]; dup && !reported[id] {
				reported[id] = true
				add(SeverityWarning, CodeShapeIDDuplicate, name, fmt.Sprintf("shape id %s is also used by %q; connector links to it are ambiguous", id, prev))
				return
			}
			ids[id] = name
		})
	}
	counts := map[string]int{}
	total := 0
	for _, top := range s.shapes {
		for _, m := range srgbRe.FindAllSubmatch(s.data[top.Start:top.End], -1) {
			counts["#"+strings.ToUpper(string(m[1]))]++
			total++
		}
	}
	if total > 0 {
		var parts []string
		for _, k := range sortedKeys(counts) {
			parts = append(parts, fmt.Sprintf("%s x%d", k, counts[k]))
		}
		add(SeverityWarning, CodeSRGBColor, "", fmt.Sprintf("%d hard-coded srgbClr colour(s) (%s); use theme (schemeClr) colours so the stencil follows the template", total, strings.Join(parts, ", ")))
	}
}

// checkRels verifies that every relationship the shapes use resolves, and
// that the media they point at can be carried into a generated deck.
func (s *Stencil) checkRels(add addFn) {
	for _, r := range s.rels {
		if t := resolveTarget(s.part, r); t != "" {
			if _, ok := s.pack.idx[t]; !ok {
				add(SeverityError, CodeRelTargetMissing, "", fmt.Sprintf("relationship %s points at %s which is not in the pack", r.ID, t))
			}
		}
	}
	reported := map[string]bool{}
	for _, top := range s.shapes {
		frag := s.data[top.Start:top.End]
		name, _ := top.nvProps()
		for _, m := range relAttrRe.FindAllSubmatch(frag, -1) {
			id := string(m[2])
			if reported[id] {
				continue
			}
			reported[id] = true
			r, ok := s.rels[id]
			if !ok {
				add(SeverityError, CodeRelMissing, name, fmt.Sprintf("shape references %s which has no relationship in the stencil slide", id))
				continue
			}
			if err := s.checkCarryable(r); err != "" {
				code := CodeRelUnsupported
				sev := SeverityError
				if strings.HasPrefix(err, "!hyperlink") {
					code, sev, err = CodeHyperlinkDropped, SeverityWarning, strings.TrimPrefix(err, "!hyperlink ")
				} else if strings.HasPrefix(err, "!media") {
					code, err = CodeMediaUnsupported, strings.TrimPrefix(err, "!media ")
				}
				add(sev, code, name, err)
			}
		}
	}
}

// checkCarryable returns a non-empty reason when a relationship cannot be
// carried into a generated slide.
func (s *Stencil) checkCarryable(r pptx.RelationshipXML) string {
	switch r.Type {
	case pptx.RelTypeImage:
		ext := strings.ToLower(strings.TrimPrefix(path.Ext(r.Target), "."))
		if strings.EqualFold(r.TargetMode, "External") {
			return fmt.Sprintf("!media %s links an external picture; embed it instead", r.ID)
		}
		if !supportedMedia[ext] {
			return fmt.Sprintf("!media %s targets .%s media; supported: png, jpg, gif, bmp, tif, webp, svg, emf", r.ID, ext)
		}
		return ""
	case pptx.RelTypeHyperlink:
		return fmt.Sprintf("!hyperlink %s is a hyperlink; it is dropped when the stencil is rendered", r.ID)
	default:
		kind := r.Type[strings.LastIndex(r.Type, "/")+1:]
		return fmt.Sprintf("%s is a %q relationship (charts, diagrams, OLE objects and the like are not supported in stencils yet)", r.ID, kind)
	}
}
