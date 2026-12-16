package generator

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"path"
	"regexp"
	"strings"

	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/utils"
)

// PatchSpeakerNotes writes speaker notes into a generated deck without
// generating it again (go-slide-creator-ubbkl). Notes reach the file only as
// notesSlide parts, so a revision that changes nothing but notes needs no
// layout, fit or exhibit work: the kept deck takes the new text.
//
// notes maps a 0-based slide position to its new, non-empty text. A slide that
// already has a notes part gets it rewritten; one that has none gets a part, a
// relationship and a content-type override, on the deck's existing notes
// master. ok is false (and the deck untouched) when the deck cannot take the
// patch: no notes master for a new notes part, a position past the last slide,
// an empty text (removing notes), or a package layout this does not read; the
// caller then generates the deck. The parts are written the way generation
// writes them, so the patched deck reads the same as a regenerated one.
func PatchSpeakerNotes(deck []byte, notes map[int]string) (patched []byte, ok bool, err error) {
	if len(notes) == 0 {
		return deck, true, nil
	}
	zr, err := zip.NewReader(bytes.NewReader(deck), int64(len(deck)))
	if err != nil {
		return nil, false, fmt.Errorf("read deck: %w", err)
	}
	pkg := &notesPackage{index: map[string]int{}}
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			return nil, false, err
		}
		data, err := utils.ReadZipEntryLimited(rc, f.Name)
		_ = rc.Close()
		if err != nil {
			return nil, false, err
		}
		pkg.index[f.Name] = len(pkg.names)
		pkg.names = append(pkg.names, f.Name)
		pkg.data = append(pkg.data, data)
	}
	if ok := pkg.patch(notes); !ok {
		return nil, false, nil
	}
	var out bytes.Buffer
	zw := zip.NewWriter(&out)
	for i, name := range pkg.names {
		w, err := utils.ZipCreateDeterministic(zw, name)
		if err != nil {
			return nil, false, err
		}
		if _, err := w.Write(pkg.data[i]); err != nil {
			return nil, false, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, false, err
	}
	return out.Bytes(), true, nil
}

// notesPackage is a deck's parts in file order.
type notesPackage struct {
	names []string
	data  [][]byte
	index map[string]int
}

func (p *notesPackage) get(name string) ([]byte, bool) {
	i, ok := p.index[name]
	if !ok {
		return nil, false
	}
	return p.data[i], true
}

func (p *notesPackage) set(name string, data []byte) {
	if i, ok := p.index[name]; ok {
		p.data[i] = data
		return
	}
	p.index[name] = len(p.names)
	p.names = append(p.names, name)
	p.data = append(p.data, data)
}

var (
	sldIDRe       = regexp.MustCompile(`<p:sldId\b[^>]*\br:id="([^"]+)"`)
	slideTargetRe = regexp.MustCompile(`(?:^|/)slide(\d+)\.xml$`)
	langAttrRe    = regexp.MustCompile(`\blang="([A-Za-z]{2,3}(?:-[A-Za-z0-9]+)*)"`)
	rIDRe         = regexp.MustCompile(`Id="rId(\d+)"`)
)

func relsByID(data []byte) (map[string]pptx.RelationshipXML, []pptx.RelationshipXML, bool) {
	var rels pptx.RelationshipsXML
	if xml.Unmarshal(data, &rels) != nil {
		return nil, nil, false
	}
	byID := make(map[string]pptx.RelationshipXML, len(rels.Relationships))
	for _, r := range rels.Relationships {
		byID[r.ID] = r
	}
	return byID, rels.Relationships, true
}

// slideOrder returns the slide part number of each slide, in presentation order.
func (p *notesPackage) slideOrder() ([]int, string, bool) {
	pres, ok1 := p.get("ppt/presentation.xml")
	relData, ok2 := p.get("ppt/_rels/presentation.xml.rels")
	if !ok1 || !ok2 {
		return nil, "", false
	}
	byID, all, ok := relsByID(relData)
	if !ok {
		return nil, "", false
	}
	master := ""
	for _, r := range all {
		if r.Type == pptx.RelTypeNotesMaster {
			master = path.Clean(path.Join("ppt", r.Target))
		}
	}
	var nums []int
	for _, m := range sldIDRe.FindAllSubmatch(pres, -1) {
		r, found := byID[string(m[1])]
		if !found {
			return nil, "", false
		}
		sm := slideTargetRe.FindStringSubmatch(r.Target)
		if sm == nil {
			return nil, "", false
		}
		var n int
		if _, err := fmt.Sscanf(sm[1], "%d", &n); err != nil {
			return nil, "", false
		}
		nums = append(nums, n)
	}
	return nums, master, len(nums) > 0
}

func (p *notesPackage) deckLang() string {
	for _, name := range []string{"ppt/slides/slide1.xml"} {
		if data, ok := p.get(name); ok {
			if m := langAttrRe.FindSubmatch(data); m != nil {
				return string(m[1])
			}
		}
	}
	return ""
}

func (p *notesPackage) patch(notes map[int]string) bool {
	order, master, ok := p.slideOrder()
	if !ok {
		return false
	}
	lang := p.deckLang()
	added := map[int]string{}
	for idx, text := range notes {
		if idx < 0 || idx >= len(order) || strings.TrimSpace(text) == "" {
			return false
		}
		if !p.patchSlide(order[idx], text, master, lang, added) {
			return false
		}
	}
	if len(added) > 0 {
		ct, found := p.get("[Content_Types].xml")
		if !found {
			return false
		}
		withNotes, err := addNotesSlideContentTypes(ct, added)
		if err != nil {
			return false
		}
		p.set("[Content_Types].xml", withNotes)
	}
	return true
}

// patchSlide writes the notes part of slide part number num.
func (p *notesPackage) patchSlide(num int, text, master, lang string, added map[int]string) bool {
	relsPath := fmt.Sprintf("ppt/slides/_rels/slide%d.xml.rels", num)
	relData, found := p.get(relsPath)
	if !found {
		return false
	}
	_, all, ok := relsByID(relData)
	if !ok {
		return false
	}
	body := localizeLang(generateNotesSlideXML(text), lang)
	for _, r := range all {
		if r.Type == pptx.RelTypeNotesSlide {
			notesPath := path.Clean(path.Join("ppt/slides", r.Target))
			if _, has := p.get(notesPath); !has {
				return false
			}
			p.set(notesPath, body)
			return true
		}
	}
	// No notes part yet: add one on the deck's own notes master.
	notesPath := NotesSlideXMLPath(num)
	if master == "" {
		return false
	}
	if _, has := p.get(master); !has {
		return false
	}
	if _, has := p.get(notesPath); has {
		return false
	}
	next := 1
	for _, m := range rIDRe.FindAllSubmatch(relData, -1) {
		var n int
		if _, err := fmt.Sscanf(string(m[1]), "%d", &n); err == nil && n >= next {
			next = n + 1
		}
	}
	rel := fmt.Sprintf(`<Relationship Id="rId%d" Type="%s" Target="../notesSlides/notesSlide%d.xml"></Relationship>`, next, pptx.RelTypeNotesSlide, num)
	closing := []byte("</Relationships>")
	i := bytes.LastIndex(relData, closing)
	if i < 0 {
		return false
	}
	withRel := append(append(append([]byte(nil), relData[:i]...), rel...), relData[i:]...)
	masterTarget, err := relativeTarget("ppt/notesSlides", master)
	if err != nil {
		return false
	}
	notesRels, err := generateNotesSlideRels(num, masterTarget)
	if err != nil {
		return false
	}
	p.set(relsPath, withRel)
	p.set(notesPath, body)
	p.set(NotesSlideRelsPath(num), notesRels)
	added[num] = text
	return true
}

// relativeTarget is the relationship target of part from the folder dir.
func relativeTarget(dir, part string) (string, error) {
	dirParts := strings.Split(dir, "/")
	partParts := strings.Split(part, "/")
	i := 0
	for i < len(dirParts) && i < len(partParts)-1 && dirParts[i] == partParts[i] {
		i++
	}
	if i == 0 {
		return "", io.ErrUnexpectedEOF
	}
	up := strings.Repeat("../", len(dirParts)-i)
	return up + strings.Join(partParts[i:], "/"), nil
}
