// Package stencil implements stencil libraries: a companion .pptx next to a
// template whose slides are hand-built native-shape diagrams ("graphic
// element" slides) with named text slots. A generated slide references a
// stencil by id and supplies slot values; the generator clones the stencil's
// shapes into the slide and fills the slots.
//
// The package owns the file format (loading, validation, the slot model) and
// the shape cloning (Render). It has no dependency on the generator; the
// generator only places the rendered shapes and carries their media.
// See docs/STENCILS.md.
package stencil

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"os"
	"path"
	"sort"
	"strings"

	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/utils"
)

// PackSuffix is appended to a template's base name to find its stencil pack:
// templates/acme.pptx -> templates/acme.stencils.pptx.
const PackSuffix = ".stencils.pptx"

// Severity ranks an Issue.
type Severity string

// Issue severities.
const (
	SeverityError   Severity = "error"
	SeverityWarning Severity = "warning"
)

// Issue codes reported by validation.
const (
	CodePackUnreadable    = "STENCIL_PACK_UNREADABLE"
	CodePackEmpty         = "STENCIL_PACK_EMPTY"
	CodeIDMissing         = "STENCIL_ID_MISSING"
	CodeIDInvalid         = "STENCIL_ID_INVALID"
	CodeIDDuplicate       = "STENCIL_ID_DUPLICATE"
	CodeSlotDuplicate     = "STENCIL_SLOT_DUPLICATE"
	CodeSlotPathInvalid   = "STENCIL_SLOT_PATH_INVALID"
	CodeSlotNotText       = "STENCIL_SLOT_NOT_TEXT_SHAPE"
	CodeNoSlots           = "STENCIL_NO_SLOTS"
	CodeItemDuplicate     = "STENCIL_ITEM_DUPLICATE"
	CodeItemInvalid       = "STENCIL_ITEM_INVALID"
	CodeItemGap           = "STENCIL_ITEM_GAP"
	CodeItemSlotOutside   = "STENCIL_ITEM_SLOT_OUTSIDE_GROUP"
	CodeItemFieldsDiffer  = "STENCIL_ITEM_FIELDS_DIFFER"
	CodeDroppableUnknown  = "STENCIL_DROPPABLE_UNKNOWN"
	CodeSRGBColor         = "STENCIL_SRGB_COLOR"
	CodeShapeIDDuplicate  = "STENCIL_SHAPE_ID_DUPLICATE"
	CodeRelMissing        = "STENCIL_REL_MISSING"
	CodeRelTargetMissing  = "STENCIL_REL_TARGET_MISSING"
	CodeRelUnsupported    = "STENCIL_REL_UNSUPPORTED"
	CodeMediaUnsupported  = "STENCIL_MEDIA_UNSUPPORTED"
	CodeHyperlinkDropped  = "STENCIL_HYPERLINK_DROPPED"
	CodeSlideUnparseable  = "STENCIL_SLIDE_UNPARSEABLE"
	CodeUnsupportedShapes = "STENCIL_UNSUPPORTED_SHAPE"
)

// Issue is one validation finding.
type Issue struct {
	Severity Severity `json:"severity"`
	Code     string   `json:"code"`
	Stencil  string   `json:"stencil,omitempty"` // stencil id (or slide part when it has none)
	Shape    string   `json:"shape,omitempty"`   // shape name the finding is about
	Message  string   `json:"message"`
}

func (i Issue) String() string {
	loc := i.Stencil
	if i.Shape != "" {
		loc += " / " + i.Shape
	}
	if loc != "" {
		loc += ": "
	}
	return fmt.Sprintf("%s %s: %s%s", i.Severity, i.Code, loc, i.Message)
}

// HasErrors reports whether any issue is an error.
func HasErrors(issues []Issue) bool {
	for _, i := range issues {
		if i.Severity == SeverityError {
			return true
		}
	}
	return false
}

// Slot is one named text slot of a stencil.
type Slot struct {
	Path   string `json:"path"`             // "steps[2].heading"
	Shape  string `json:"shape"`            // shape name, "slot:steps[2].heading"
	Item   string `json:"item,omitempty"`   // item group it belongs to, "steps[2]"
	Sample string `json:"sample,omitempty"` // text the stencil slide carries (shows capacity)

	segs []segment
	node *node
}

// Collection is a repeated group of slots ("steps") addressed by index.
type Collection struct {
	Name      string   `json:"name"`
	Count     int      `json:"count"`     // items the stencil holds
	Droppable bool     `json:"droppable"` // fewer items may be supplied
	Fields    []string `json:"fields,omitempty"`
	Grouped   bool     `json:"grouped"` // every item has an item:<name>[i] group
}

// Stencil is one slide of a pack.
type Stencil struct {
	ID          string
	Description string
	Kind        string
	Slots       []Slot
	Collections []Collection
	Issues      []Issue // findings about this stencil only

	part   string
	name   string // cSld name
	data   []byte // slide XML
	root   *node
	nsDecl map[string]string // root xmlns declarations
	spTree *node
	shapes []*node // top-level cloneable children of spTree
	groups map[string]*node
	rels   map[string]pptx.RelationshipXML
	pack   *Pack
}

// Info describes a stencil for listing and for agents.
type Info struct {
	ID          string       `json:"id"`
	Description string       `json:"description,omitempty"`
	Kind        string       `json:"kind,omitempty"`
	Slots       []Slot       `json:"slots"`
	Collections []Collection `json:"collections,omitempty"`
	Valid       bool         `json:"valid"`
}

// Describe returns the stencil's id, metadata, slots and item collections.
func (s *Stencil) Describe() Info {
	return Info{
		ID: s.ID, Description: s.Description, Kind: s.Kind,
		Slots: s.Slots, Collections: s.Collections, Valid: !HasErrors(s.Issues),
	}
}

// Pack is a loaded stencil library.
type Pack struct {
	Path     string
	Stencils []*Stencil
	// Issues holds every finding of the pack: pack-level ones and those of each stencil.
	Issues []Issue

	zr  *zip.Reader
	idx utils.ZipIndex
}

// PackPathFor returns where a template's stencil pack lives.
func PackPathFor(templatePath string) string {
	return strings.TrimSuffix(templatePath, path.Ext(templatePath)) + PackSuffix
}

// Exists reports whether the template has a stencil pack next to it.
func Exists(templatePath string) bool {
	st, err := os.Stat(PackPathFor(templatePath))
	return err == nil && !st.IsDir()
}

// Get returns the stencil with the given id.
func (p *Pack) Get(id string) (*Stencil, bool) {
	for _, s := range p.Stencils {
		if s.ID == id {
			return s, true
		}
	}
	return nil, false
}

// IDs lists the stencil ids in pack order.
func (p *Pack) IDs() []string {
	ids := make([]string, 0, len(p.Stencils))
	for _, s := range p.Stencils {
		ids = append(ids, s.ID)
	}
	return ids
}

// List describes every stencil of the pack.
func (p *Pack) List() []Info {
	out := make([]Info, 0, len(p.Stencils))
	for _, s := range p.Stencils {
		out = append(out, s.Describe())
	}
	return out
}

// LoadPackFile loads the pack at path. A pack with invalid stencils still
// loads: the findings are in Pack.Issues and Stencil.Issues, and rendering a
// stencil that has errors is refused.
func LoadPackFile(path string) (*Pack, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read stencil pack: %w", err)
	}
	p, err := LoadPack(data)
	if p != nil {
		p.Path = path
	}
	return p, err
}

// LoadTemplatePack loads the pack next to a template. It returns (nil, nil)
// when the template has none.
func LoadTemplatePack(templatePath string) (*Pack, error) {
	if !Exists(templatePath) {
		return nil, nil
	}
	return LoadPackFile(PackPathFor(templatePath))
}

type presentationXML struct {
	SldIDs []struct {
		RID string `xml:"http://schemas.openxmlformats.org/officeDocument/2006/relationships id,attr"`
	} `xml:"sldIdLst>sldId"`
}

// LoadPack loads a pack from the bytes of a .pptx.
func LoadPack(data []byte) (*Pack, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("open stencil pack: %w", err)
	}
	if err := utils.CheckZipLimits(zr.File); err != nil {
		return nil, fmt.Errorf("open stencil pack: %w", err)
	}
	p := &Pack{zr: zr, idx: utils.BuildZipIndex(zr)}

	presData, err := utils.ReadFileFromZipIndex(p.idx, "ppt/presentation.xml")
	if err != nil {
		return nil, fmt.Errorf("stencil pack has no presentation.xml: %w", err)
	}
	var pres presentationXML
	if err := xml.Unmarshal(presData, &pres); err != nil {
		return nil, fmt.Errorf("parse presentation.xml: %w", err)
	}
	presRels := p.readRels("ppt/presentation.xml")
	slideTarget := map[string]string{}
	for _, r := range presRels {
		if pptx.NormalizeRelType(r.Type) == pptx.RelTypeSlide {
			slideTarget[r.ID] = resolveTarget("ppt/presentation.xml", r)
		}
	}
	for _, sid := range pres.SldIDs {
		part := slideTarget[sid.RID]
		if part == "" {
			p.add(Issue{Severity: SeverityError, Code: CodePackUnreadable, Message: fmt.Sprintf("presentation.xml slide %s has no slide relationship", sid.RID)})
			continue
		}
		p.loadSlide(part)
	}
	if len(pres.SldIDs) == 0 {
		p.add(Issue{Severity: SeverityError, Code: CodePackEmpty, Message: "stencil pack has no slides"})
	}

	seen := map[string]string{}
	for _, s := range p.Stencils {
		if prev, dup := seen[s.ID]; dup {
			p.add(Issue{Severity: SeverityError, Code: CodeIDDuplicate, Stencil: s.ID,
				Message: fmt.Sprintf("stencil id %q is used by both %s and %s", s.ID, prev, s.part)})
			s.Issues = append(s.Issues, p.Issues[len(p.Issues)-1])
			continue
		}
		seen[s.ID] = s.part
	}
	return p, nil
}

func (p *Pack) add(i Issue) { p.Issues = append(p.Issues, i) }

// readRels parses the relationships of a part ("" is the package root).
func (p *Pack) readRels(part string) []pptx.RelationshipXML {
	dir, file := path.Split(part)
	data, err := utils.ReadFileFromZipIndex(p.idx, dir+"_rels/"+file+".rels")
	if err != nil {
		return nil
	}
	var rels pptx.RelationshipsXML
	if xml.Unmarshal(data, &rels) != nil {
		return nil
	}
	return rels.Relationships
}

// resolveTarget resolves a relationship target against the owning part.
// External targets resolve to "".
func resolveTarget(owner string, r pptx.RelationshipXML) string {
	if strings.EqualFold(r.TargetMode, "External") {
		return ""
	}
	if strings.HasPrefix(r.Target, "/") {
		return strings.TrimPrefix(path.Clean(r.Target), "/")
	}
	return path.Clean(path.Join(path.Dir(owner), r.Target))
}

// notesText returns the speaker-notes body text of a slide part, one line per paragraph.
func (p *Pack) notesText(rels []pptx.RelationshipXML, slidePart string) string {
	for _, r := range rels {
		if r.Type != pptx.RelTypeNotesSlide {
			continue
		}
		notesPart := resolveTarget(slidePart, r)
		data, err := utils.ReadFileFromZipIndex(p.idx, notesPart)
		if err != nil {
			return ""
		}
		root, _, err := parseTree(data)
		if err != nil {
			return ""
		}
		var lines []string
		root.walk(func(n *node) {
			if n.Local != "sp" || n.Prefix != "p" || len(n.Children) == 0 {
				return
			}
			nvPr := n.Children[0].child("nvPr")
			if nvPr == nil {
				return
			}
			ph := nvPr.child("ph")
			if ph == nil || ph.attr("type") != "body" {
				return
			}
			lines = append(lines, n.paragraphsText()...)
		})
		return strings.Join(lines, "\n")
	}
	return ""
}

// parseMetadata reads "key: value" lines from a stencil's notes.
func parseMetadata(notes string) map[string]string {
	out := map[string]string{}
	for _, line := range strings.Split(notes, "\n") {
		k, v, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		k = strings.ToLower(strings.TrimSpace(k))
		v = strings.TrimSpace(v)
		switch k {
		case "stencil", "id", "description", "kind", "droppable":
			if _, dup := out[k]; !dup {
				out[k] = v
			}
		}
	}
	return out
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
