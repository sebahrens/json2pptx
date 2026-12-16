package slides

import (
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/patterns"
)

type pillarItem struct {
	Title string   `json:"title"`
	Body  []string `json:"body,omitempty"`
	// Image is the pillar's own picture (go-slide-creator-gusih); no pattern
	// takes it, so it never rides in the values.
	Image *imageCaseImage `json:"-"`
	// Icon is a bundled icon name drawn when there is no Image.
	Icon string `json:"-"`
}

// strategyHouseValues is the strategy-house pattern's values. Foundation is a
// string (one band) or a list of levels, each a string or a list of cells —
// the shape the DeckSpec carries, passed through as authored.
type strategyHouseValues struct {
	Objective  string       `json:"objective"`
	Beam       string       `json:"beam,omitempty"`
	Pillars    []pillarItem `json:"pillars"`
	Foundation any          `json:"foundation"`
	RoofBadges []string     `json:"roof_badges,omitempty"`
}

type pillarsResolution struct {
	pattern       string
	items         []pillarItem
	badges        []string
	foundation    any        // string, or []any of string / []string levels
	layers        [][]string // the foundation as levels of cells
	listed        bool       // foundation was authored as a list
	beam          string
	path, problem string
	hard          bool
}

// House limits, mirroring the strategy-house pattern's validation.
const (
	houseMaxLayers    = 3
	houseMaxCells     = patterns.HouseMaxLevelCells
	houseBandMaxChars = 140
	houseCellMaxChars = 40
)

// pillarsMaxPanels is the most pillars panels and the strategy house hold; six
// to twelve draw as cards.
const pillarsMaxPanels = 5

// pillarsCarryHouseFrame reports whether the payload carries any part of the
// strategy house's frame, which holds three to six pillars.
func pillarsCarryHouseFrame(body map[string]any) bool {
	for _, key := range []string{"objective", "foundation", "beam", "roof_badges"} {
		switch v := body[key].(type) {
		case nil:
		case string:
			if strings.TrimSpace(v) != "" {
				return true
			}
		case []any:
			if len(v) > 0 {
				return true
			}
		default:
			return true
		}
	}
	return false
}

// pillarCardBudget checks one pillar against card-grid's several-row budget:
// the title is the header and the body items join into one short line.
func pillarCardBudget(item pillarItem, i int) (string, string) {
	base := fmt.Sprintf("pillars[%d]", i)
	if utf8.RuneCountInString(item.Title) > comparisonHeaderMax {
		return base + ".title", fmt.Sprintf("pillar title exceeds %d characters", comparisonHeaderMax)
	}
	if n := utf8.RuneCountInString(strings.Join(item.Body, comparisonCardItemJoin)); n > comparisonGridCardBodyMax {
		return base + ".body", fmt.Sprintf("with more than five pillars each body line holds %d characters, this one has %d", comparisonGridCardBodyMax, n)
	}
	return "", ""
}

// parseFoundation reads foundation as a string or a list of levels, each a
// string (a full-width band) or a list of short strings (a row of cells).
func parseFoundation(v any) (pillarsResolution, pillarsResolution) {
	var r pillarsResolution
	switch f := v.(type) {
	case string:
		if s := strings.TrimSpace(f); s != "" {
			r.foundation, r.layers = s, [][]string{{s}}
		}
		return r, pillarsResolution{}
	case []any:
		r.listed = true
		levels := make([]any, 0, len(f))
		for i, level := range f {
			path := fmt.Sprintf("foundation[%d]", i)
			switch l := level.(type) {
			case string:
				if strings.TrimSpace(l) == "" {
					return r, pillarsResolution{path: path, problem: "foundation level must be a non-empty string or a list of strings", hard: true}
				}
				levels = append(levels, strings.TrimSpace(l))
				r.layers = append(r.layers, []string{strings.TrimSpace(l)})
			case []any:
				cells := make([]string, 0, len(l))
				for j, cell := range l {
					c, ok := cell.(string)
					if !ok || strings.TrimSpace(c) == "" {
						return r, pillarsResolution{path: fmt.Sprintf("%s[%d]", path, j), problem: "foundation cell must be a non-empty string", hard: true}
					}
					cells = append(cells, strings.TrimSpace(c))
				}
				if len(cells) == 0 {
					return r, pillarsResolution{path: path, problem: "foundation level must be a non-empty string or a list of strings", hard: true}
				}
				levels = append(levels, cells)
				r.layers = append(r.layers, cells)
			default:
				return r, pillarsResolution{path: path, problem: "foundation level must be a string or a list of strings", hard: true}
			}
		}
		if len(levels) > 0 {
			r.foundation = levels
		}
		return r, pillarsResolution{}
	}
	return r, pillarsResolution{path: "foundation", problem: "foundation must be a string or a list of levels", hard: true}
}

// readHouseLevels reads the foundation and the beam into r.
func (r *pillarsResolution) readHouseLevels(body map[string]any) pillarsResolution {
	if v, present := body["foundation"]; present {
		f, issue := parseFoundation(v)
		if issue.problem != "" {
			return issue
		}
		r.foundation, r.layers, r.listed = f.foundation, f.layers, f.listed
	}
	if v, present := body["beam"]; present {
		beam, ok := v.(string)
		if !ok {
			return pillarsResolution{path: "beam", problem: "beam must be a string", hard: true}
		}
		r.beam = strings.TrimSpace(beam)
	}
	return pillarsResolution{}
}

// houseBudget checks the house's levels against the pattern's limits.
func houseBudget(r pillarsResolution) (string, string) {
	if utf8.RuneCountInString(r.beam) > houseBandMaxChars {
		return "beam", fmt.Sprintf("beam exceeds %d characters", houseBandMaxChars)
	}
	if len(r.layers) > houseMaxLayers {
		return "foundation", fmt.Sprintf("%d foundation levels exceed the %d a house keeps readable", len(r.layers), houseMaxLayers)
	}
	counts := []int{len(r.items)}
	for i, layer := range r.layers {
		path := "foundation"
		if r.listed {
			path = fmt.Sprintf("foundation[%d]", i)
		}
		if len(layer) > houseMaxCells {
			return path, fmt.Sprintf("%d cells in one foundation level exceed %d", len(layer), houseMaxCells)
		}
		counts = append(counts, len(layer))
		limit, what := houseBandMaxChars, "foundation"
		if len(layer) > 1 {
			limit, what = houseCellMaxChars, "foundation cell"
		}
		for j, cell := range layer {
			if utf8.RuneCountInString(cell) > limit {
				if len(layer) > 1 {
					path = fmt.Sprintf("foundation[%d][%d]", i, j)
				}
				return path, fmt.Sprintf("%s exceeds %d characters", what, limit)
			}
		}
	}
	if !patterns.HouseColumnsFit(counts...) {
		return "foundation", fmt.Sprintf("%d pillars and the foundation levels' cell counts cannot share one column grid", len(r.items))
	}
	return "", ""
}

// resolvePillars shares the visual decision among plan, validation, and compile.
func resolvePillars(body map[string]any) pillarsResolution {
	raw, ok := body["pillars"].([]any)
	if !ok {
		return pillarsResolution{path: "pillars", problem: "pillars must be an array", hard: true}
	}
	if len(raw) == 0 {
		return pillarsResolution{path: "pillars", problem: "provide at least one named pillar", hard: true}
	}
	r := pillarsResolution{}
	for i, entry := range raw {
		item, path, problem, hard := parsePillar(entry, i)
		if problem != "" {
			return pillarsResolution{path: path, problem: problem, hard: hard}
		}
		r.items = append(r.items, item)
	}
	if (len(r.items) > pillarsMaxPanels || r.anyBodiless()) && len(r.items) >= 3 && len(r.items) <= comparisonMaxCards && !pillarsCarryHouseFrame(body) {
		// Six to twelve named elements with a line each, or any named list
		// without bodies: card-grid arranges them from their count and
		// draws a bare name as a tile (go-slide-creator-5mnma, g8i1d).
		if issue := r.cardBudgetIssue(); issue.problem != "" {
			return issue
		}
		r.pattern = "card-grid"
		return r
	}
	if len(r.items) > pillarsWideColumns && !pillarsCarryHouseFrame(body) && r.longHeadings() && r.cardBudgetIssue().problem == "" {
		// Five columns are about 2.3in each: a heading past a couple of short
		// words wraps into fragments (TEXT_WRAPS_NARROW). Two rows of cards
		// give each pillar the width of three columns (go-slide-creator-7aa56).
		r.pattern = "card-grid"
		return r
	}
	if len(r.items) < 3 || len(r.items) > pillarsMaxPanels && !(len(r.items) == patterns.HouseMaxPillars && pillarsCarryHouseFrame(body)) {
		return pillarsResolution{path: "pillars", problem: fmt.Sprintf("%d pillars exceed the 3–5 visual range (3–6 with a house frame; 6–%d draw as cards without one)", len(r.items), comparisonMaxCards)}
	}
	house, objective, issue := r.resolveHouse(body)
	if issue.problem != "" {
		return issue
	}
	if issue := r.panelBudgetIssue(house, objective); issue.problem != "" {
		return issue
	}
	r.pattern = "stylish-panels"
	if house {
		r.pattern = "strategy-house"
	}
	return r
}

// resolveHouse reads the strategy-house fields of body into r and reports
// whether the pillars sit under a house frame, with its objective, or the
// first problem with those fields.
func (r *pillarsResolution) resolveHouse(body map[string]any) (bool, string, pillarsResolution) {
	objective, objectivePresent := body["objective"].(string)
	if _, present := body["objective"]; present && !objectivePresent {
		return false, "", pillarsResolution{path: "objective", problem: "objective must be a string", hard: true}
	}
	if issue := r.readHouseLevels(body); issue.problem != "" {
		return false, "", issue
	}
	objective = strings.TrimSpace(objective)
	house := objective != "" && r.foundation != nil
	if (objective != "") != (r.foundation != nil) {
		return false, "", pillarsResolution{path: "objective", problem: "objective and foundation must be supplied together for a strategy house"}
	}
	if v, present := body["roof_badges"]; present {
		badges, badgeIssue := parseRoofBadges(v)
		if badgeIssue.problem != "" {
			return false, "", badgeIssue
		}
		r.badges = badges
	}
	if !house && len(r.badges) > 0 {
		return false, "", pillarsResolution{path: "roof_badges", problem: "roof badges need both objective and foundation"}
	}
	if !house && r.beam != "" {
		return false, "", pillarsResolution{path: "beam", problem: "a beam needs both objective and foundation"}
	}
	return house, objective, pillarsResolution{}
}

// anyBodiless reports whether any pillar is a bare name.
func (r pillarsResolution) anyBodiless() bool {
	for _, item := range r.items {
		if len(item.Body) == 0 {
			return true
		}
	}
	return false
}

// cardBudgetIssue is the first card that exceeds the card-grid budget.
func (r pillarsResolution) cardBudgetIssue() pillarsResolution {
	for i, item := range r.items {
		if field, problem := pillarCardBudget(item, i); problem != "" {
			return pillarsResolution{path: field, problem: problem}
		}
	}
	return pillarsResolution{}
}

// panelBudgetIssue reports every budget a house or panel layout exceeds in one
// issue, so an author fixes them in one round instead of one per validate
// (go-slide-creator-uczkh). The path is the first offender's; the problem lists
// each.
func (r pillarsResolution) panelBudgetIssue(house bool, objective string) pillarsResolution {
	var paths, problems []string
	add := func(path, problem string) {
		paths = append(paths, path)
		problems = append(problems, problem)
	}
	if house {
		if utf8.RuneCountInString(objective) > houseBandMaxChars {
			add("objective", "objective exceeds 140 characters")
		}
		if field, problem := houseBudget(r); problem != "" {
			add(field, problem)
		}
	}
	titleMax, bodyMax, bulletMax := pillarPanelTitleMax, pillarPanelBodyMax, pillarPanelBulletMax
	if house {
		titleMax, bodyMax, bulletMax = pillarHouseTitleMax, pillarHouseBodyMax, 120
	}
	for i, item := range r.items {
		if field, problem := pillarBudget(item, i, titleMax, bodyMax, bulletMax, !house); problem != "" {
			add(field, problem)
		}
	}
	switch len(problems) {
	case 0:
		return pillarsResolution{}
	case 1:
		return pillarsResolution{path: paths[0], problem: problems[0]}
	}
	parts := make([]string, len(problems))
	for i := range problems {
		parts[i] = paths[i] + ": " + problems[i]
	}
	return pillarsResolution{path: paths[0], problem: fmt.Sprintf("%d limits exceeded: %s", len(problems), strings.Join(parts, "; "))}
}

func parseRoofBadges(v any) ([]string, pillarsResolution) {
	raw, ok := v.([]any)
	if !ok {
		return nil, pillarsResolution{path: "roof_badges", problem: "roof_badges must be an array", hard: true}
	}
	if len(raw) > 3 {
		return nil, pillarsResolution{path: "roof_badges", problem: "roof_badges exceed 3 items"}
	}
	var badges []string
	for i, entry := range raw {
		s, ok := entry.(string)
		if !ok || strings.TrimSpace(s) == "" {
			return nil, pillarsResolution{path: fmt.Sprintf("roof_badges[%d]", i), problem: "badge must be a non-empty string", hard: true}
		}
		if utf8.RuneCountInString(s) > 24 {
			return nil, pillarsResolution{path: fmt.Sprintf("roof_badges[%d]", i), problem: "badge exceeds 24 characters"}
		}
		badges = append(badges, strings.TrimSpace(s))
	}
	return badges, pillarsResolution{}
}

func parsePillar(entry any, i int) (pillarItem, string, string, bool) {
	path := fmt.Sprintf("pillars[%d]", i)
	obj, ok := entry.(map[string]any)
	if !ok {
		return pillarItem{}, path, "pillar must be an object", true
	}
	title, ok := obj["title"].(string)
	if !ok || strings.TrimSpace(title) == "" {
		return pillarItem{}, path + ".title", "title must be a non-empty string", true
	}
	item := pillarItem{Title: strings.TrimSpace(title), Image: imageCaseImageFrom(obj), Icon: itemIconFrom(obj)}
	if v, present := obj["body"]; present {
		raw, ok := v.([]any)
		if !ok {
			return pillarItem{}, path + ".body", "body must be an array", true
		}
		for j, entry := range raw {
			s, ok := entry.(string)
			if !ok || strings.TrimSpace(s) == "" {
				return pillarItem{}, fmt.Sprintf("%s.body[%d]", path, j), "body item must be a non-empty string", true
			}
			item.Body = append(item.Body, strings.TrimSpace(s))
		}
	}
	return item, "", "", false
}

func pillarBudget(item pillarItem, i, titleMax, bodyMax, bulletMax int, bodyRequired bool) (string, string) {
	base := fmt.Sprintf("pillars[%d]", i)
	if utf8.RuneCountInString(item.Title) > titleMax {
		return base + ".title", fmt.Sprintf("pillar title exceeds %d characters", titleMax)
	}
	if bodyRequired && len(item.Body) == 0 {
		return base + ".body", "panel pillar needs at least one body item"
	}
	if len(item.Body) > bodyMax {
		return base + ".body", fmt.Sprintf("pillar body exceeds %d items", bodyMax)
	}
	for j, s := range item.Body {
		if utf8.RuneCountInString(s) > bulletMax {
			return fmt.Sprintf("%s.body[%d]", base, j), fmt.Sprintf("pillar body item exceeds %d characters", bulletMax)
		}
	}
	return "", ""
}

func PillarsPattern(body map[string]any) string { return resolvePillars(body).pattern }

// PillarsWantedPattern is the visual a pillars payload asks for whether or not
// it fits one: the strategy house when it carries any part of the house's
// frame (objective, foundation, beam, roof badges), the panels otherwise. A
// degraded slide names it as the pattern whose budget it missed
// (go-slide-creator-vag44).
func PillarsWantedPattern(body map[string]any) string {
	if p := resolvePillars(body).pattern; p != "" {
		return p
	}
	for _, key := range []string{"objective", "foundation", "beam", "roof_badges"} {
		switch v := body[key].(type) {
		case nil:
		case string:
			if strings.TrimSpace(v) != "" {
				return "strategy-house"
			}
		case []any:
			if len(v) > 0 {
				return "strategy-house"
			}
		default:
			return "strategy-house"
		}
	}
	return "stylish-panels"
}
func PillarsIssue(body map[string]any) (string, string, bool) {
	r := resolvePillars(body)
	return r.path, r.problem, r.hard
}

func CompilePillars(in Input) (*deckinput.SlideInput, []SourceLink, error) {
	if in.Layout == "content" {
		return compilePillarsFallback(in)
	}
	if row := pillarsIconRow(in.Body); row != nil && in.Override.Pattern == "" {
		return compileIconRow(in, row, "pillars", "pillars")
	}
	r := resolvePillars(in.Body)
	if r.pattern == "" {
		return compilePillarsFallback(in)
	}
	var values any = r.items
	if r.pattern == "card-grid" {
		cells := make([]cardGridCell, 0, len(r.items))
		for _, item := range r.items {
			cells = append(cells, cardGridCell{Header: item.Title, Body: strings.Join(item.Body, comparisonCardItemJoin)})
		}
		values = cardGridValues{Cells: cells}
	}
	if r.pattern == "strategy-house" {
		values = strategyHouseValues{Objective: strField(in.Body, "objective"), Beam: r.beam, Pillars: r.items, Foundation: r.foundation, RoofBadges: r.badges}
	}
	encoded, err := json.Marshal(values)
	if err != nil {
		return nil, nil, fmt.Errorf("marshal %s values: %w", r.pattern, err)
	}
	slide, links := patternSlide(in, r.pattern, encoded)
	links = append(links, SourceLink{RawPath: in.rawSlide() + ".pattern.values.pillars", SemanticPath: in.semSlide() + ".pillars"})
	if r.pattern == "stylish-panels" {
		links[len(links)-1].RawPath = in.rawSlide() + ".pattern.values"
		// Pillars stand tall on the content area (go-slide-creator-itzg1).
		slide.Pattern.Overrides = json.RawMessage(`{"fill":true}`)
	}
	if r.pattern == "card-grid" {
		links[len(links)-1].RawPath = in.rawSlide() + ".pattern.values.cells"
	}
	for _, field := range []string{"objective", "beam", "foundation", "roof_badges"} {
		links = append(links, SourceLink{RawPath: in.rawSlide() + ".pattern.values." + field, SemanticPath: in.semSlide() + "." + field})
	}
	// A listed foundation maps level by level and cell by cell, so a finding
	// on one enabler box names that box in the DeckSpec.
	if r.pattern == "strategy-house" && r.listed {
		for i, layer := range r.layers {
			level := fmt.Sprintf(".foundation[%d]", i)
			links = append(links, SourceLink{RawPath: in.rawSlide() + ".pattern.values" + level, SemanticPath: in.semSlide() + level})
			if len(layer) < 2 {
				continue
			}
			for j := range layer {
				cell := fmt.Sprintf("%s[%d]", level, j)
				links = append(links, SourceLink{RawPath: in.rawSlide() + ".pattern.values" + cell, SemanticPath: in.semSlide() + cell})
			}
		}
	}
	links = append(links, applyTakeaway(slide, in)...)
	return slide, links, nil
}

func compilePillarsFallback(in Input) (*deckinput.SlideInput, []SourceLink, error) {
	bullets := []string{}
	if v, ok := in.Body["objective"]; ok {
		bullets = append(bullets, "Objective: "+fmt.Sprint(v))
	}
	if badges, ok := in.Body["roof_badges"]; ok {
		bullets = append(bullets, "Roof badges: "+fmt.Sprint(badges))
	}
	if raw, ok := in.Body["pillars"].([]any); ok {
		for _, entry := range raw {
			if obj, ok := entry.(map[string]any); ok {
				line := fmt.Sprint(obj["title"])
				if body, ok := obj["body"].([]any); ok {
					for _, b := range body {
						line += " — " + fmt.Sprint(b)
					}
				} else if body, present := obj["body"]; present {
					line += " — " + fmt.Sprint(body)
				}
				bullets = append(bullets, line)
			} else {
				bullets = append(bullets, fmt.Sprint(entry))
			}
		}
	} else if raw, present := in.Body["pillars"]; present {
		bullets = append(bullets, fmt.Sprint(raw))
	}
	if v, ok := in.Body["beam"]; ok {
		bullets = append(bullets, "Across the pillars: "+fmt.Sprint(v))
	}
	if v, ok := in.Body["foundation"]; ok {
		bullets = append(bullets, foundationBullets(v)...)
	}
	if len(bullets) == 0 {
		return CompileFallback(in)
	}
	return bulletFallback(in, "pillars", bullets)
}

// foundationBullets writes the foundation as bullets, one per level, so a
// house that falls back to a bullet slide keeps every enabler.
func foundationBullets(v any) []string {
	levels, ok := v.([]any)
	if !ok {
		return []string{"Foundation: " + fmt.Sprint(v)}
	}
	out := make([]string, 0, len(levels))
	for _, level := range levels {
		if cells, ok := level.([]any); ok {
			parts := make([]string, len(cells))
			for i, c := range cells {
				parts[i] = fmt.Sprint(c)
			}
			out = append(out, "Foundation: "+strings.Join(parts, " · "))
			continue
		}
		out = append(out, "Foundation: "+fmt.Sprint(level))
	}
	return out
}

// pillarsWideColumns is the column count above which the pillars' headings
// must stay short to fit their column; pillarsHeadingColumnChars is how many
// characters a heading may hold there before it wraps into fragments.
const (
	pillarsWideColumns        = 4
	pillarsHeadingColumnChars = 24
)

// longHeadings reports whether any pillar's heading is longer than a wide
// column holds on one or two short lines.
func (r pillarsResolution) longHeadings() bool {
	for _, it := range r.items {
		if runeLen(it.Title) > pillarsHeadingColumnChars {
			return true
		}
	}
	return false
}
