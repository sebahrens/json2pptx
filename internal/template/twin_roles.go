package template

import (
	"regexp"
	"strings"

	"github.com/sebahrens/json2pptx/internal/types"
)

// Colour twins share a role (go-slide-creator-efyk9).
//
// A designer template repeats a cover, divider or closing layout per colour
// family and per tone ("Purple - Photo Intro Dark", "Blue - Photo Intro
// Light"). The structural classifier gives the twin that has a title
// placeholder its role, and the one drawn as artwork alone (no placeholder)
// "Blank". InheritTwinRoles gives the placeholder-less twin its twins' role,
// by the layout name once the colour family and the tone are left out.

var (
	twinFamilyRE = regexp.MustCompile(`^[^-]*-\s*`)
	twinToneRE   = regexp.MustCompile(`\b(dark|light)\b`)
)

// TwinKey is a layout's name without its family prefix ("Purple - ") and its
// tone word: "" when nothing is left.
func TwinKey(name string) string {
	n := strings.ToLower(name)
	if rest := twinFamilyRE.ReplaceAllString(n, ""); strings.TrimSpace(rest) != "" {
		n = rest
	}
	return strings.Join(strings.Fields(twinToneRE.ReplaceAllString(n, " ")), " ")
}

// InheritTwinRoles sets the canonical role of each layout the classifier read
// as Blank (a layout with no placeholder) to the framing role (title slide,
// section divider, closing) of another layout with the same twin key, when
// those twins agree on one role. Layouts whose own name says they are blank
// keep their role.
func InheritTwinRoles(layouts []types.LayoutMetadata) {
	roles := map[string]types.CanonicalLayoutType{}
	conflict := map[string]bool{}
	for i := range layouts {
		lm := &layouts[i]
		switch lm.CanonicalType {
		case types.CanonicalLayoutTitleSlide, types.CanonicalLayoutSectionDivider, types.CanonicalLayoutClosing:
		default:
			continue
		}
		key := TwinKey(lm.Name)
		if key == "" {
			continue
		}
		if prev, ok := roles[key]; ok && prev != lm.CanonicalType {
			conflict[key] = true
		}
		roles[key] = lm.CanonicalType
	}
	for i := range layouts {
		lm := &layouts[i]
		key := TwinKey(lm.Name)
		if lm.CanonicalType != types.CanonicalLayoutBlank || len(lm.Placeholders) != 0 || key == "" || conflict[key] || isBlankByName(lm) {
			continue
		}
		if role, ok := roles[key]; ok {
			lm.CanonicalType, lm.CanonicalConfidence = role, 0.8
		}
	}
}
