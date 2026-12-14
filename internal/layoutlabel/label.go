// Package layoutlabel decides which template layouts are unlabelled, describes
// them from measured facts, validates the descriptions an agent writes after
// looking at them, and names a layout for every agent-facing surface
// (go-slide-creator-dgxkb).
//
// A layout name is improper when it says nothing an agent can choose by: a
// number ("83"), a numbered generic ("Layout 12", "1_Title Slide"), a name the
// template repeats, or a name the measured page contradicts ("(White)" on a navy
// page, "Photo" on a layout with no picture). Such a layout is described by
// ground and purpose ("dark ground, picture, title + body"): first from what the
// engine measured, then, when an agent has looked at the layout and said so, in
// the agent's own words. The description replaces the name on every surface.
package layoutlabel

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/sebahrens/json2pptx/internal/types"
)

// Description sources, stored in LayoutHint.UseSource.
const (
	// SourceMeasured marks a description the engine generated from measured
	// facts; any other description replaces it.
	SourceMeasured = "measured"
	// SourceVision marks a description an agent wrote after looking at the
	// layout; it replaces the measured one and is stored for the next agent.
	SourceVision = "vision"
)

// MaxDescriptionRunes is the length cap of one description.
const MaxDescriptionRunes = 60

// Ground classes of Facts.Ground.
const (
	GroundDark   = "dark"
	GroundLight  = "light"
	GroundMid    = "mid-tone"
	GroundVaried = "varied"
)

const (
	darkMaxLuminance  = 0.35
	lightMinLuminance = 0.6
)

// Facts are the measured properties of a layout a description must agree with.
type Facts struct {
	// Ground is dark, light, mid-tone or varied (a photo or gradient page whose
	// tones span both).
	Ground string
	// GroundHex is the solid page colour when there is one.
	GroundHex string
	// Image is true when the page is a picture or gradient rather than a colour.
	Image bool
	// PicturePlaceholder is true when the layout has an image slot.
	PicturePlaceholder bool
	// Artwork is true when the layout draws a picture of its own (cut-outs,
	// photo panels, a busy background), beyond a logo-sized mark.
	Artwork bool
	// Structure lists the placeholders a slide fills, e.g. "title", "body".
	Structure string
}

// HasPicture reports a layout that carries a photo or picture by slot or art.
func (f Facts) HasPicture() bool { return f.PicturePlaceholder || f.Artwork || f.Image }

// Measure reads the facts of a layout from its analysis.
func Measure(lm *types.LayoutMetadata) Facts {
	f := Facts{Structure: structure(lm)}
	for _, ph := range lm.Placeholders {
		if ph.Type == types.PlaceholderImage {
			f.PicturePlaceholder = true
		}
	}
	f.Artwork = lm.BusyBackground || lm.ArtShare >= 0.12 || bigPicture(lm)
	f.Image = lm.BackgroundUnknown
	switch {
	case lm.BackgroundUnknown || lm.BusyBackground:
		f.Ground = bandGround(lm.BackgroundBands)
	default:
		if l, ok := luminance(lm.BackgroundHex); ok {
			f.GroundHex = strings.ToUpper(strings.TrimPrefix(lm.BackgroundHex, "#"))
			f.Ground = classify(l)
		}
	}
	return f
}

// bigPicture reports a picture region larger than a logo-sized mark.
func bigPicture(lm *types.LayoutMetadata) bool {
	var slideArea float64 = 12192000 * 6858000
	if lm.SlideWidth > 0 && lm.SlideHeight > 0 {
		slideArea = float64(lm.SlideWidth) * float64(lm.SlideHeight)
	}
	for _, r := range lm.PictureRegions {
		if float64(r.Width)*float64(r.Height) >= 0.06*slideArea {
			return true
		}
	}
	return false
}

func classify(l float64) string {
	switch {
	case l < darkMaxLuminance:
		return GroundDark
	case l >= lightMinLuminance:
		return GroundLight
	}
	return GroundMid
}

// bandGround classifies a photo or gradient page by the tones its bands span.
func bandGround(bands []types.BackgroundBand) string {
	if len(bands) == 0 {
		return ""
	}
	dark, light := false, false
	for _, b := range bands {
		if l, ok := luminance(b.Light); ok && l >= lightMinLuminance {
			light = true
		}
		if l, ok := luminance(b.Dark); ok && l < darkMaxLuminance {
			dark = true
		}
	}
	allDark, allLight := true, true
	for _, b := range bands {
		if l, ok := luminance(b.Light); !ok || l >= darkMaxLuminance {
			allDark = false
		}
		if l, ok := luminance(b.Dark); !ok || l < lightMinLuminance {
			allLight = false
		}
	}
	switch {
	case allDark:
		return GroundDark
	case allLight:
		return GroundLight
	case dark && light:
		return GroundVaried
	}
	return GroundMid
}

func luminance(hex string) (float64, bool) {
	hex = strings.TrimPrefix(strings.TrimSpace(hex), "#")
	v, err := strconv.ParseUint(hex, 16, 32)
	if err != nil || len(hex) != 6 {
		return 0, false
	}
	r, g, b := float64(v>>16&0xff)/255, float64(v>>8&0xff)/255, float64(v&0xff)/255
	return 0.2126*r + 0.7152*g + 0.0722*b, true
}

// structure names what a slide on the layout fills: "title + body + picture".
func structure(lm *types.LayoutMetadata) string {
	counts := map[types.PlaceholderType]int{}
	for _, ph := range lm.Placeholders {
		if ph.Type == types.PlaceholderOther || types.IsAutoFilledPlaceholder(ph.ID) {
			continue
		}
		counts[ph.Type]++
	}
	if len(counts) == 0 {
		return "blank"
	}
	var parts []string
	if lm.IsVerticalText() {
		parts = append(parts, "vertical text")
	}
	add := func(t types.PlaceholderType, word string) {
		switch n := counts[t]; {
		case n == 1:
			parts = append(parts, word)
		case n > 1:
			parts = append(parts, fmt.Sprintf("%d %s", n, word))
		}
	}
	add(types.PlaceholderTitle, "title")
	add(types.PlaceholderSubtitle, "subtitle")
	counts[types.PlaceholderBody] += counts[types.PlaceholderContent]
	add(types.PlaceholderBody, "body")
	add(types.PlaceholderChart, "chart")
	add(types.PlaceholderTable, "table")
	add(types.PlaceholderImage, "picture")
	if len(parts) == 1 && parts[0] == "title" {
		return "title only"
	}
	return strings.Join(parts, " + ")
}

// Describe is the measured description of a layout: "dark ground, picture,
// title + body". It stays within MaxDescriptionRunes.
func (f Facts) Describe() string {
	var parts []string
	switch {
	case f.Ground == "":
		parts = append(parts, "ground unknown")
	case f.Image:
		parts = append(parts, f.Ground+" image ground")
	default:
		parts = append(parts, f.Ground+" ground")
	}
	if f.Artwork {
		parts = append(parts, "artwork")
	}
	parts = append(parts, f.Structure)
	return clip(strings.Join(parts, ", "))
}

func clip(s string) string {
	r := []rune(s)
	if len(r) <= MaxDescriptionRunes {
		return s
	}
	return strings.TrimSpace(string(r[:MaxDescriptionRunes]))
}

var (
	leadingIndex    = regexp.MustCompile(`^\d+[\s._-]*`)
	underscoreIndex = regexp.MustCompile(`^\d+_`)
	trailingIndex   = regexp.MustCompile(`[\s._-]*\d+$`)
	nonWord         = regexp.MustCompile(`[^a-z0-9]+`)
)

// genericStems are layout names that carry no meaning even without a number.
var genericStems = map[string]bool{
	"": true, "layout": true, "custom layout": true, "custom slide": true, "slide layout": true,
	"slide": true, "untitled": true, "new layout": true, "custom": true, "default": true,
}

func normalName(name string) string {
	return strings.ToLower(strings.Join(strings.Fields(name), " "))
}

// officeStems are the stock layout names PowerPoint numbers when it duplicates
// a layout ("1_Title Slide"); the bare names are proper, the numbered ones are
// not.
var officeStems = map[string]bool{
	"title slide": true, "title and content": true, "title only": true, "blank": true,
	"two content": true, "section header": true, "comparison": true, "content with caption": true,
	"picture with caption": true, "title and vertical text": true, "vertical title and text": true,
}

// genericName reports a number or a numbered-generic name: "83", "Layout 12",
// "Custom Layout", "1_Title Slide".
func genericName(name string) bool {
	n := normalName(name)
	stem := strings.TrimSpace(trailingIndex.ReplaceAllString(leadingIndex.ReplaceAllString(n, ""), ""))
	if genericStems[stem] {
		return true
	}
	return underscoreIndex.MatchString(n) && officeStems[stem]
}

var (
	lightWord = regexp.MustCompile(`\b(white|light|pale|bright|cream)\b`)
	darkWord  = regexp.MustCompile(`\b(dark|black|navy|night)\b`)
	// inkPhrase is a colour word that names text or marks, not the page.
	inkPhrase   = regexp.MustCompile(`\b(white|light|pale|bright|cream|dark|black|navy)\s+(text|title|type|font|ink|heading|logo|lettering|letters|caption|subtitle|labels?|numbers?|icons?|lines?|rules?)\b|\b(white|light|dark|black)\s+(on|over)\b|\b(in|with)\s+(white|light|dark|black)\b`)
	pictureWord = regexp.MustCompile(`\b(photo|photos|photograph|photographic|picture|pictures|image|images|imagery)\b`)
	negation    = regexp.MustCompile(`\b(no|without|not|non|zero)\s+(\w+\s+){0,2}$`)
)

// Contradiction says what an agent-facing name or description claims that the
// measured facts refute, or "" when they agree.
func Contradiction(text string, f Facts) string {
	n := inkPhrase.ReplaceAllString(normalName(text), " ")
	if f.Ground == GroundDark && lightWord.MatchString(n) {
		return fmt.Sprintf("it says %q but the page is measured dark%s", lightWord.FindString(n), groundHexNote(f))
	}
	if f.Ground == GroundLight && darkWord.MatchString(n) {
		return fmt.Sprintf("it says %q but the page is measured light%s", darkWord.FindString(n), groundHexNote(f))
	}
	if !f.HasPicture() {
		for _, loc := range pictureWord.FindAllStringIndex(n, -1) {
			if !negation.MatchString(n[:loc[0]]) {
				return fmt.Sprintf("it says %q but the layout has no picture slot or picture artwork", n[loc[0]:loc[1]])
			}
		}
	}
	return ""
}

func groundHexNote(f Facts) string {
	if f.GroundHex == "" {
		return ""
	}
	return " (#" + f.GroundHex + ")"
}

// Why classes of an improper name.
const (
	// WhyGeneric: a number or a generic name, which says nothing.
	WhyGeneric = "generic"
	// WhyRepeated: a name that says something but several layouts carry it.
	WhyRepeated = "repeated"
	// WhyContradicted: a name the measured page refutes; it misleads.
	WhyContradicted = "contradicted"
)

// Improper says why a layout's name cannot label it: "" when the name is
// proper. repeated is the set of normalised names the template uses more than
// once (see RepeatedNames).
func Improper(lm *types.LayoutMetadata, repeated map[string]bool) string {
	text, _ := ImproperKind(lm, repeated)
	return text
}

// ImproperKind is Improper with the class of the defect (a Why constant).
func ImproperKind(lm *types.LayoutMetadata, repeated map[string]bool) (text, kind string) {
	name := strings.TrimSpace(lm.Name)
	switch {
	case name == "":
		return "no name", WhyGeneric
	case genericName(name):
		return "a number or generic name", WhyGeneric
	}
	if why := Contradiction(name, Measure(lm)); why != "" {
		return "the name is contradicted: " + why, WhyContradicted
	}
	if repeated[normalName(name)] {
		return "the name is used by several layouts", WhyRepeated
	}
	return "", ""
}

// RepeatedNames returns the normalised names more than one layout carries.
func RepeatedNames(layouts []types.LayoutMetadata) map[string]bool {
	count := map[string]int{}
	for i := range layouts {
		if n := normalName(layouts[i].Name); n != "" {
			count[n]++
		}
	}
	out := map[string]bool{}
	for n, c := range count {
		if c > 1 {
			out[n] = true
		}
	}
	return out
}

// Unlabelled is a layout whose name is improper.
type Unlabelled struct {
	Layout *types.LayoutMetadata
	Reason string
	// Kind is a Why constant: generic, repeated or contradicted.
	Kind  string
	Facts Facts
	// Primary marks a layout of the deck's own master family, the ones a deck
	// routes onto.
	Primary bool
}

// kindRank orders the defects: a name that misleads before one that says
// nothing before one that only repeats.
var kindRank = map[string]int{WhyContradicted: 0, WhyGeneric: 1, WhyRepeated: 2}

// Detect lists the layouts still awaiting a description: unlabelled, not
// synthesized, not deprecated or barred from selection, with a title or a
// content slot, and not yet described by an agent. The deck's own master
// family comes first, then the others; within each, names that mislead come
// before names that say nothing before names that only repeat.
func Detect(layouts []types.LayoutMetadata) []Unlabelled {
	repeated := RepeatedNames(layouts)
	onPrimary := types.DeckPrimaryTest(layouts)
	var primary, rest []Unlabelled
	for i := range layouts {
		lm := &layouts[i]
		if lm.Synthesized || !usable(lm) || (lm.Hint != nil && lm.Hint.UseSource == SourceVision) {
			continue
		}
		if why, kind := ImproperKind(lm, repeated); why != "" {
			u := Unlabelled{Layout: lm, Reason: why, Kind: kind, Facts: Measure(lm), Primary: onPrimary(*lm)}
			if u.Primary {
				primary = append(primary, u)
			} else {
				rest = append(rest, u)
			}
		}
	}
	byKind := func(a, b Unlabelled) int { return kindRank[a.Kind] - kindRank[b.Kind] }
	slices.SortStableFunc(primary, byKind)
	slices.SortStableFunc(rest, byKind)
	return append(primary, rest...)
}

func usable(lm *types.LayoutMetadata) bool {
	if lm.Hint != nil && (lm.Hint.Deprecated || lm.Hint.Selection == types.LayoutSelectionNever) {
		return false
	}
	for _, ph := range lm.Placeholders {
		switch ph.Type {
		case types.PlaceholderTitle, types.PlaceholderBody, types.PlaceholderContent,
			types.PlaceholderImage, types.PlaceholderChart, types.PlaceholderTable:
			return true
		}
	}
	return false
}

// Apply gives every layout with an improper name a description: the stored
// vision description when its hint carries one, else the measured one. A layout
// whose hint states an authored intended_use keeps it. The description lands in
// the layout's hint (intended_use, intended_use_source and a readable alias),
// so every surface that reads a hint shows it and `layout` resolves the alias.
func Apply(layouts []types.LayoutMetadata) {
	repeated := RepeatedNames(layouts)
	texts := measuredTexts(layouts, repeated)
	used := map[string]bool{}
	for i := range layouts {
		used[normalName(layouts[i].ID)], used[normalName(layouts[i].Name)] = true, true
		if h := layouts[i].Hint; h != nil {
			for _, a := range h.Aliases {
				used[normalName(a)] = true
			}
		}
	}
	for i := range layouts {
		lm := &layouts[i]
		if lm.Synthesized {
			continue
		}
		h := types.LayoutHint{}
		if lm.Hint != nil {
			h = *lm.Hint
		}
		if h.IntendedUse != "" && h.UseSource == "" {
			continue // authored
		}
		_, kind := ImproperKind(lm, repeated)
		if h.UseSource != SourceVision && kind == "" {
			continue
		}
		if h.UseSource != SourceVision || h.IntendedUse == "" {
			text, ok := texts[lm.ID]
			if !ok {
				text = measuredText(lm, kind)
			}
			h.IntendedUse, h.UseSource = text, SourceMeasured
		}
		if len(h.Aliases) == 0 {
			if a := Slug(h.IntendedUse, lm.ID, used); a != "" {
				h.Aliases = []string{a}
				used[a] = true
			}
		}
		lm.Hint = &h
	}
}

// measuredText is the engine's description of a layout: the measured facts,
// led by the layout's own name when the name says something true that only the
// template's repetition spoils ("Chart Slide, dark ground, title + chart").
func measuredText(lm *types.LayoutMetadata, kind string) string {
	facts := Measure(lm).Describe()
	if name := strings.TrimSpace(lm.Name); kind == WhyRepeated && name != "" {
		return name + ", " + facts
	}
	return facts
}

// Slug is a readable alias for a description: lowercase words joined by
// hyphens, suffixed with the layout number when the bare slug is taken.
func Slug(desc, layoutID string, used map[string]bool) string {
	s := strings.Trim(nonWord.ReplaceAllString(strings.ToLower(desc), "-"), "-")
	if len(s) > 40 {
		s = s[:40]
		if i := strings.LastIndex(s, "-"); i > 12 {
			s = s[:i] // cut on a word, not inside one
		}
		s = strings.TrimRight(s, "-")
	}
	if s == "" {
		return ""
	}
	if !used[s] {
		return s
	}
	num := strings.TrimPrefix(strings.ToLower(layoutID), "slidelayout")
	if cand := s + "-" + num; num != "" && !used[cand] {
		return cand
	}
	return ""
}

// Label is how an agent-facing surface names a layout: "description (id)" for a
// layout that carries a measured or vision description, else its name, else its
// id.
func Label(lm *types.LayoutMetadata) string {
	if lm == nil {
		return ""
	}
	if h := lm.Hint; h != nil && h.UseSource != "" && strings.TrimSpace(h.IntendedUse) != "" {
		return strings.TrimSpace(h.IntendedUse) + " (" + lm.ID + ")"
	}
	if name := strings.TrimSpace(lm.Name); name != "" {
		return name
	}
	return lm.ID
}

// Described reports a layout whose agent-facing name is a description.
func Described(lm *types.LayoutMetadata) bool {
	return lm != nil && lm.Hint != nil && lm.Hint.UseSource != "" && strings.TrimSpace(lm.Hint.IntendedUse) != ""
}

// Check validates an agent's description of a layout against its measured
// facts and returns the cleaned description, or an error saying what to fix.
func Check(desc string, f Facts) (string, error) {
	d := strings.Join(strings.Fields(strings.TrimFunc(desc, func(r rune) bool { return unicode.IsSpace(r) || r == '"' })), " ")
	switch n := len([]rune(d)); {
	case n == 0:
		return "", fmt.Errorf("the description is empty")
	case n > MaxDescriptionRunes:
		return "", fmt.Errorf("the description is %d characters; keep it to %d (ground, imagery, purpose)", n, MaxDescriptionRunes)
	}
	if why := Contradiction(d, f); why != "" {
		return "", fmt.Errorf("the description is contradicted by the measured layout: %s; look again and describe what is there", why)
	}
	return d, nil
}
