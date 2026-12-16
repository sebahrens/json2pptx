package template

import (
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/sebahrens/json2pptx/internal/types"
)

// BrandRisk is text or a logo a template draws on slides whatever the deck says:
// a company name, a copyright line or a logo picture on a master or layout. An
// agent cannot edit it away, so it is reported up front: the owner of the deck
// decides whether it is theirs (go-slide-creator-5fap4).
type BrandRisk struct {
	// Kind is "static_text" or "logo".
	Kind string `json:"kind"`
	// Text is the drawn text, or the logo picture's shape name.
	Text string `json:"text"`
	// Where is "master" (drawn behind every layout of the deck's family),
	// "layouts" (drawn by some of them) or "unused_master" (on a master no
	// layout of the deck's family sits on: it draws nothing on slides, but the
	// file carries third-party text or a logo the owner may not want to ship).
	Where string `json:"where"`
	// Layouts is how many of the family's layouts show it; Of is the family's
	// size.
	Layouts int `json:"layouts"`
	Of      int `json:"of"`
	// Role is "template_mark" for text or a logo drawn by the template's own
	// master: the template's brand mark, carried on every slide, nothing for
	// the deck's owner to decide. Empty for text or a logo only some layouts
	// draw, which can be a name that is not the owner's.
	Role string `json:"role,omitempty"`
}

// maxBrandRisks is how many risks BrandRisks lists, most widespread first.
const maxBrandRisks = 8

var (
	picElementRe = regexp.MustCompile(`(?s)<p:pic>.*?</p:pic>`)
	picNameRe    = regexp.MustCompile(`<p:cNvPr[^>]*\sname="([^"]*)"`)
	logoNameRe   = regexp.MustCompile(`(?i)logo|wordmark|crest|\bseal\b|brand`)
	picExtRe     = regexp.MustCompile(`<a:ext\s+cx="(\d+)"\s+cy="(\d+)"`)
)

// BrandRisks lists the static text and logo pictures the deck's layout family
// draws on every slide, most widespread first (capped at maxBrandRisks), and
// how many more were left out. The family is the master the engine keeps a deck
// on (types.DeckPrimaryTest); layouts the engine synthesized are not counted.
func BrandRisks(reader *Reader, layouts []types.LayoutMetadata) (risks []BrandRisk, more int, err error) {
	onFamily := types.DeckPrimaryTest(layouts)
	var family []types.LayoutMetadata
	for _, lm := range layouts {
		if onFamily(lm) && !lm.Synthesized {
			family = append(family, lm)
		}
	}
	if len(family) == 0 {
		return nil, 0, nil
	}
	layoutText, err := StaticTextByPart(reader, "ppt/slideLayouts/slideLayout*.xml")
	if err != nil {
		return nil, 0, err
	}
	masterText, err := StaticTextByPart(reader, "ppt/slideMasters/slideMaster*.xml")
	if err != nil {
		return nil, 0, err
	}
	seen := map[string]*BrandRisk{}
	var order []string
	note := func(kind, text, where string, n int) {
		key := kind + "\x00" + where + "\x00" + text
		if r, ok := seen[key]; ok {
			r.Layouts += n
			return
		}
		seen[key] = &BrandRisk{Kind: kind, Text: text, Where: where, Layouts: n, Of: len(family)}
		order = append(order, key)
	}
	masterPart := familyMasterPart(family)
	for _, sh := range masterText[masterPart] {
		if hasLetterOrDigit(sh.Text) {
			note("static_text", sh.Text, "master", len(family))
		}
	}
	for _, name := range pictureLogoNames(reader, masterPart) {
		note("logo", name, "master", len(family))
	}
	for _, lm := range family {
		part := "ppt/slideLayouts/" + lm.ID + ".xml"
		for _, sh := range layoutText[part] {
			if hasLetterOrDigit(sh.Text) {
				note("static_text", sh.Text, "layouts", 1)
			}
		}
		for _, name := range pictureLogoNames(reader, part) {
			note("logo", name, "layouts", 1)
		}
	}
	// Masters the family does not sit on draw nothing on a slide, yet their
	// text and logos ship in the file (go-slide-creator-uczkh).
	noteUnusedMasters(reader, masterText, masterPart, note)
	for _, k := range order {
		if r := seen[k]; r.Where == "master" {
			r.Role = "template_mark"
		}
		risks = append(risks, *seen[k])
	}
	sort.SliceStable(risks, func(i, j int) bool { return risks[i].Layouts > risks[j].Layouts })
	if len(risks) > maxBrandRisks {
		more = len(risks) - maxBrandRisks
		risks = risks[:maxBrandRisks]
	}
	return risks, more, nil
}

// noteUnusedMasters notes the text and logos of every master other than the
// family's: they draw nothing on a slide, yet ship in the file.
func noteUnusedMasters(reader *Reader, masterText map[string][]StaticTextShape, masterPart string, note func(kind, text, where string, n int)) {
	var unused []string
	for part := range masterText {
		if part != masterPart {
			unused = append(unused, part)
		}
	}
	sort.Strings(unused)
	for _, part := range unused {
		for _, sh := range masterText[part] {
			if hasLetterOrDigit(sh.Text) {
				note("static_text", sh.Text, "unused_master", 0)
			}
		}
		for _, name := range pictureLogoNames(reader, part) {
			note("logo", name, "unused_master", 0)
		}
	}
}

// familyMasterPart is the part path of the master the family's layouts sit on.
// Analysis leaves MasterPath empty on the first master's layouts, so the empty
// path stands for slideMaster1.
func familyMasterPart(family []types.LayoutMetadata) string {
	for _, lm := range family {
		if lm.MasterPath != "" {
			return lm.MasterPath
		}
	}
	return "ppt/slideMasters/slideMaster1.xml"
}

// pictureLogoNames are the names of the non-placeholder pictures of a part
// whose name reads as a logo.
func pictureLogoNames(reader *Reader, part string) []string {
	data, err := reader.ReadFile(part)
	if err != nil {
		return nil
	}
	var names []string
	for _, pic := range picElementRe.FindAllString(string(data), -1) {
		if strings.Contains(pic, "<p:ph") {
			continue
		}
		if m := picNameRe.FindStringSubmatch(pic); m != nil && (logoNameRe.MatchString(m[1]) || smallPicture(pic)) && !slices.Contains(names, m[1]) {
			names = append(names, m[1])
		}
	}
	return names
}

// maxLogoAreaEMU2 is the largest picture area, in square EMU, that a picture
// with no logo-like name still reads as a mark: under 5% of a 16:9 slide.
// Larger pictures are artwork.
const maxLogoAreaEMU2 = 12192000 * 6858000 / 20

// smallPicture reports whether a picture element is small enough to be a
// corner mark: a foreign logo is often named "Picture 7".
func smallPicture(pic string) bool {
	m := picExtRe.FindStringSubmatch(pic)
	if m == nil {
		return false
	}
	cx, errX := strconv.ParseFloat(m[1], 64)
	cy, errY := strconv.ParseFloat(m[2], 64)
	return errX == nil && errY == nil && cx > 0 && cy > 0 && cx*cy < maxLogoAreaEMU2
}

func hasLetterOrDigit(s string) bool {
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return true
		}
	}
	return false
}

// String spells a risk the way a one-line note does.
func (r BrandRisk) String() string {
	where := fmt.Sprintf("%d of %d layouts", r.Layouts, r.Of)
	if r.Where == "master" {
		where = "every layout"
	}
	if r.Where == "unused_master" {
		where = "a master no layout of the deck uses"
	}
	if r.Kind == "logo" {
		return fmt.Sprintf("logo picture %q on %s", r.Text, where)
	}
	return fmt.Sprintf("text %q on %s", r.Text, where)
}
