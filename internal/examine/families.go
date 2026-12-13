package examine

import (
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/sebahrens/json2pptx/internal/semantic"
	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/types"
)

// LayoutFamilyReport groups a template's layouts by the master they sit on and
// the colour word their names show (kent-126's six families, glasgow-39's dark
// and pink pages), and says which DeckSpec kinds a slide's `layout` can take on
// them (go-slide-creator-0asdh). It is reported only when a template has more
// than one group, since one family says nothing a layout list does not.
type LayoutFamilyReport struct {
	// Name is the colour word the layout names share ("White", "Dark"), or the
	// master's number when the names show none.
	Name string `json:"name"`
	// Master is the OOXML slide master the layouts inherit from.
	Master string `json:"master,omitempty"`
	// Layouts are the ids of the family's layouts.
	Layouts []string `json:"layouts"`
	// Kinds are the DeckSpec kinds a slide takes on a layout of this family,
	// by name; TitleOnly says whether a pattern-drawn slide of any kind can
	// sit on one (the family holds a title-only layout).
	Kinds     []string `json:"kinds,omitempty"`
	TitleOnly bool     `json:"title_only,omitempty"`
}

// colourWords are the words a layout name uses to name its colour family.
var colourWords = map[string]string{
	"white": "White", "black": "Black", "dark": "Dark", "light": "Light", "grey": "Grey", "gray": "Grey",
	"blue": "Blue", "navy": "Navy", "pink": "Pink", "red": "Red", "green": "Green", "yellow": "Yellow",
	"orange": "Orange", "purple": "Purple", "teal": "Teal", "gold": "Gold", "brown": "Brown",
}

// colourFamilyOf is the colour word a layout name shows, or "".
func colourFamilyOf(name string) string {
	for _, w := range strings.FieldsFunc(strings.ToLower(name), func(r rune) bool {
		return r == '-' || r == ' ' || r == '_' || r == '/' || r == '+' || r == '.'
	}) {
		if c, ok := colourWords[w]; ok {
			return c
		}
	}
	return ""
}

// buildLayoutFamilies groups layouts by slide master when the template has
// several, else by the page background colour. A family is named by the
// colour word most of its layout names show, else by its master's number. It
// returns nil for a template with a single group. profile supplies each
// layout's master and background, which parsing alone leaves empty.
func buildLayoutFamilies(layouts []types.LayoutMetadata, profile *template.TemplateProfile, theme types.ThemeInfo, slideW, slideH int64) []LayoutFamilyReport {
	analysis := &types.TemplateAnalysis{Layouts: withProfile(layouts, profile), Theme: theme, SlideWidth: slideW, SlideHeight: slideH}
	menu := semantic.TemplateLayoutsFor(analysis)
	_, titleOnly := menuIndexes(menu)
	// The kinds are read from each layout's own placeholders, so every family
	// lists what it takes, not only the deck's own master family.
	kindsOfID := semantic.LayoutKinds(analysis)

	master := map[string]string{}
	background := map[string]string{}
	if profile != nil {
		for i := range profile.Layouts {
			master[profile.Layouts[i].ID] = profile.Layouts[i].MasterPath
			background[profile.Layouts[i].ID] = strings.ToUpper(profile.Layouts[i].BackgroundHex)
		}
	}
	masterNumber := map[string]int{}
	for i := range layouts {
		m := master[layouts[i].ID]
		if _, ok := masterNumber[m]; !ok {
			masterNumber[m] = len(masterNumber) + 1
		}
	}
	byMaster := len(masterNumber) > 1

	type key struct{ master, background string }
	type group struct {
		report  LayoutFamilyReport
		colours map[string]int
	}
	groups := map[key]*group{}
	var order []key
	for i := range layouts {
		lm := &layouts[i]
		k := key{master: master[lm.ID]}
		if !byMaster {
			k = key{background: background[lm.ID]}
		}
		g := groups[k]
		if g == nil {
			g = &group{report: LayoutFamilyReport{Master: master[lm.ID]}, colours: map[string]int{}}
			groups[k] = g
			order = append(order, k)
		}
		g.report.Layouts = append(g.report.Layouts, lm.ID)
		if c := colourFamilyOf(lm.Name); c != "" {
			g.colours[c]++
		}
		for _, kind := range kindsOfID[lm.ID] {
			if !slices.Contains(g.report.Kinds, kind) {
				g.report.Kinds = append(g.report.Kinds, kind)
			}
		}
		g.report.TitleOnly = g.report.TitleOnly || titleOnly[strings.TrimSpace(lm.Name)]
	}
	if len(order) < 2 {
		return nil
	}
	out := make([]LayoutFamilyReport, 0, len(order))
	for _, k := range order {
		g := groups[k]
		best, n := "", 0
		for c, count := range g.colours {
			if count > n || (count == n && c < best) {
				best, n = c, count
			}
		}
		switch {
		case best != "" && !byMaster && k.background != "":
			g.report.Name = best + " (#" + k.background + ")"
		case best != "":
			g.report.Name = best
		case byMaster:
			g.report.Name = "Master " + strconv.Itoa(masterNumber[k.master])
		default:
			g.report.Name = "Background #" + k.background
		}
		sort.Strings(g.report.Kinds)
		out = append(out, g.report)
	}
	return out
}

// menuIndexes inverts the template-layout menu: the kinds each layout name
// takes and the set of title-only layout names.
func menuIndexes(menu semantic.TemplateLayoutMenu) (map[string][]string, map[string]bool) {
	kindsOfName := map[string][]string{}
	for kind, names := range menu.ByKind {
		for _, n := range names {
			kindsOfName[n] = append(kindsOfName[n], kind)
		}
	}
	titleOnly := map[string]bool{}
	for _, n := range menu.TitleOnly {
		titleOnly[n] = true
	}
	return kindsOfName, titleOnly
}

// withProfile returns the layouts with the master, theme and background the
// profile resolved, which parsing alone leaves empty.
func withProfile(layouts []types.LayoutMetadata, profile *template.TemplateProfile) []types.LayoutMetadata {
	out := slices.Clone(layouts)
	if profile == nil {
		return out
	}
	byID := make(map[string]*types.LayoutMetadata, len(profile.Layouts))
	for i := range profile.Layouts {
		byID[profile.Layouts[i].ID] = &profile.Layouts[i]
	}
	for i := range out {
		p := byID[out[i].ID]
		if p == nil {
			continue
		}
		out[i].MasterPath, out[i].ThemePath, out[i].Theme = p.MasterPath, p.ThemePath, p.Theme
		out[i].ColorMap, out[i].HasColorMap = p.ColorMap, p.HasColorMap
		out[i].BackgroundHex, out[i].BackgroundRef, out[i].BackgroundUnknown = p.BackgroundHex, p.BackgroundRef, p.BackgroundUnknown
	}
	return out
}
