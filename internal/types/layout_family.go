package types

import (
	"regexp"
	"strconv"
	"strings"
)

// The deck's layout family (go-slide-creator-5fap4). A deck stays on one slide
// master so its title, section and content pages do not alternate between
// differently styled grounds. The family is the template's primary master,
// unless that master has no plain page of text (every title-and-body layout of
// it sits on a photograph, a gradient or sample artwork): then it is the
// master that does.

var slideMasterNumberRe = regexp.MustCompile(`slideMaster(\d+)\.xml$`)

// MasterNumber is N of the layout's slideMasterN.xml, or -1 when unknown.
func (l *LayoutMetadata) MasterNumber() int {
	m := slideMasterNumberRe.FindStringSubmatch(l.MasterPath)
	if m == nil {
		return -1
	}
	n, err := strconv.Atoi(m[1])
	if err != nil {
		return -1
	}
	return n
}

// plainTextPage reports a layout that reads as a plain page of text: one the
// engine may pick, with a title and a body or content placeholder and no
// picture, chart or table placeholder, whose canvas carries at most artwork
// beside the text (no photograph, sample chart or busy ground).
func (l *LayoutMetadata) plainTextPage() bool {
	if l.Synthesized || !l.AutoSelectable() || l.CanvasUnfitness() >= CanvasUnfit {
		return false
	}
	title, body := false, false
	for _, ph := range l.Placeholders {
		switch ph.Type {
		case PlaceholderTitle:
			title = true
		case PlaceholderBody, PlaceholderContent:
			body = true
		case PlaceholderImage, PlaceholderChart, PlaceholderTable:
			return false
		}
	}
	return title && body
}

// DeckPrimaryTest returns a predicate for the layouts on the deck's master
// family; it is always true when the layouts do not span several masters.
// Template analysis leaves MasterPath empty on the first master's layouts, so
// an empty path is that master. It is the first master unless the first has no
// plain page of text and another has: then the other with the plainest, then
// the lightest ground (ties: the lowest number).
func DeckPrimaryTest(all []LayoutMetadata) func(LayoutMetadata) bool {
	primary := -1 // master number, or -1 for "MasterPath is empty"
	anyEmpty, anyNamed := false, false
	for i := range all {
		if all[i].MasterPath == "" {
			anyEmpty = true
			continue
		}
		anyNamed = true
		if n := all[i].MasterNumber(); n >= 0 && (primary < 0 || n < primary) {
			primary = n
		}
	}
	if !anyNamed {
		return func(LayoutMetadata) bool { return true }
	}
	if anyEmpty {
		primary = -1
	}
	if better, ok := plainerMaster(all, primary); ok {
		primary = better
	}
	return func(l LayoutMetadata) bool {
		if primary < 0 {
			return l.MasterPath == ""
		}
		return l.MasterNumber() == primary
	}
}

// masterScore ranks the masters that host a plain page of text: the plainest
// canvas, a known ground over an inherited one, the lightest ground, the
// lowest master number.
type masterScore struct{ tier, unknown, light, n int }

func (a masterScore) less(b masterScore) bool {
	if a.tier != b.tier {
		return a.tier < b.tier
	}
	if a.unknown != b.unknown {
		return a.unknown < b.unknown
	}
	if a.light != b.light {
		return a.light < b.light
	}
	return a.n < b.n
}

// plainerMaster is the master to use instead of the first (number first, -1 for
// the unnamed one) when the first hosts no plain page of text and another does.
func plainerMaster(all []LayoutMetadata, first int) (int, bool) {
	type score = masterScore
	best := map[int]score{}
	onFirst := false
	for i := range all {
		if !all[i].plainTextPage() {
			continue
		}
		n := all[i].MasterNumber()
		if (first < 0 && all[i].MasterPath == "") || (first >= 0 && n == first) {
			onFirst = true
			continue
		}
		if n < 0 {
			continue
		}
		unknown := 0
		if all[i].BackgroundUnknown {
			unknown = 1
		}
		s := score{all[i].CanvasUnfitness(), unknown, -backgroundLightness(all[i].BackgroundHex), n}
		if cur, seen := best[n]; !seen || s.less(cur) {
			best[n] = s
		}
	}
	if onFirst || len(best) == 0 {
		return 0, false
	}
	pick, picked := score{}, false
	for _, s := range best {
		if !picked || s.less(pick) {
			pick, picked = s, true
		}
	}
	return pick.n, picked
}

// backgroundLightness is the 0-255 brightness of a #RRGGBB colour (0 when it
// does not parse), the Rec. 601 weights.
func backgroundLightness(hex string) int {
	hex = strings.TrimPrefix(strings.TrimSpace(hex), "#")
	if len(hex) != 6 {
		return 0
	}
	v, err := strconv.ParseUint(hex, 16, 32)
	if err != nil {
		return 0
	}
	r, g, b := int(v>>16&0xff), int(v>>8&0xff), int(v&0xff)
	return (299*r + 587*g + 114*b) / 1000
}
