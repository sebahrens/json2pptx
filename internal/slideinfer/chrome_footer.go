package slideinfer

import (
	"strconv"
	"strings"

	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/generator"
	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/types"
)

// ChromeToFooterConfig converts a deckinput.ChromeInput into a generator.FooterConfig.
// It composes the left footer text from the chrome fields and sets up page
// number formatting.
//
// slides are the expanded deck slides, needed only for chrome.section_crumb:
// each slide carries the section it came from, and the crumb is appended to
// that slide's own footer line (go-slide-creator-ynfv).
func ChromeToFooterConfig(chrome *deckinput.ChromeInput, totalSlides int, slides []deckinput.SlideInput) *generator.FooterConfig {
	base := ComposeChromeLine(chrome)
	cfg := &generator.FooterConfig{
		Enabled:       true,
		LeftText:      base,
		DateText:      chrome.FooterDate,
		TotalSlides:   totalSlides,
		LeftFallbacks: chromeLineFallbacks(chrome, ""),
		LeftTextPath:  "/chrome",
	}
	if chrome.SectionCrumb {
		cfg.LeftTextBySlide = sectionCrumbFooterLines(base, slides)
		for i := range cfg.LeftFallbacks {
			cfg.LeftFallbacks[i].LeftTextBySlide = sectionCrumbFooterLines(cfg.LeftFallbacks[i].LeftText, slides)
		}
	}
	if chrome.PageNumbers != nil {
		if chrome.PageNumbers.Enabled != nil && !*chrome.PageNumbers.Enabled {
			// Page numbers explicitly disabled — keep footer but no slide number.
			// An empty format means "plain slide number", so it cannot carry
			// the switch (go-slide-creator-1iy0x).
			cfg.HidePageNumber = true
		} else if chrome.PageNumbers.Format != "" {
			cfg.PageNumberFormat = chrome.PageNumbers.Format
		}
	}
	return cfg
}

// FooterConfigForInput merges the legacy footer line with chrome instead of
// discarding it whenever chrome configures an unrelated feature (such as page
// numbering). Chrome's structured line is retained, with distinct legacy text
// appended; section crumbs are then derived from the final merged line.
func FooterConfigForInput(input *deckinput.PresentationInput, totalSlides int) *generator.FooterConfig {
	if input == nil {
		return nil
	}
	legacyText := ""
	legacyEnabled := input.Footer != nil && input.Footer.Enabled
	if legacyEnabled {
		legacyText = input.Footer.LeftText
	}
	if input.Chrome == nil {
		if !legacyEnabled {
			return nil
		}
		return &generator.FooterConfig{Enabled: true, LeftText: legacyText}
	}
	cfg := ChromeToFooterConfig(input.Chrome, totalSlides, input.Slides)
	if legacyText != "" && legacyText != cfg.LeftText && !chromeContainsFooterText(input.Chrome, legacyText) {
		if cfg.LeftText == "" {
			cfg.LeftText = legacyText
		} else {
			cfg.LeftText += " | " + legacyText
		}
		cfg.LeftFallbacks = chromeLineFallbacks(input.Chrome, legacyText)
		if input.Chrome.SectionCrumb {
			cfg.LeftTextBySlide = sectionCrumbFooterLines(cfg.LeftText, input.Slides)
			for i := range cfg.LeftFallbacks {
				cfg.LeftFallbacks[i].LeftTextBySlide = sectionCrumbFooterLines(cfg.LeftFallbacks[i].LeftText, input.Slides)
			}
		}
	}
	return cfg
}

// chromeDropOrder is the order the footer line gives up chrome fields when it
// does not fit the template's footer slot: the project code first (the title
// slide carries it), then the date. The confidentiality marking and the client
// name are never dropped (go-slide-creator-m2tlt).
var chromeDropOrder = []string{"project_code", "footer_date"}

// chromeLineFallbacks builds the footer line's fallbacks for
// generator.FooterConfig.LeftFallbacks: the line without project_code, then
// without project_code and footer_date. legacyText is the footer.left_text the
// full line carries appended, if any. A field the chrome does not set yields no
// fallback, and the line is never dropped to nothing.
func chromeLineFallbacks(chrome *deckinput.ChromeInput, legacyText string) []generator.FooterFallback {
	var out []generator.FooterFallback
	reduced := *chrome
	var dropped []string
	for _, field := range chromeDropOrder {
		switch field {
		case "project_code":
			if reduced.ProjectCode == "" {
				continue
			}
			reduced.ProjectCode = ""
		case "footer_date":
			if reduced.FooterDate == "" {
				continue
			}
			reduced.FooterDate = ""
		}
		line := ComposeChromeLine(&reduced)
		if legacyText != "" {
			if line == "" {
				line = legacyText
			} else {
				line += " | " + legacyText
			}
		}
		if line == "" {
			break
		}
		dropped = append(dropped, field)
		out = append(out, generator.FooterFallback{Dropped: append([]string(nil), dropped...), LeftText: line})
	}
	return out
}

func chromeContainsFooterText(chrome *deckinput.ChromeInput, text string) bool {
	return text == chrome.Confidentiality || text == chrome.ClientName ||
		text == chrome.FooterDate || (chrome.ProjectCode != "" && text == ChromeProjectLabel(chrome.ProjectCode))
}

// ChromeProjectLabel renders chrome.project_code as "Project <code>", unless
// the author already wrote the word ("Project Lighthouse"), which would
// otherwise render "Project Project Lighthouse".
func ChromeProjectLabel(code string) string {
	if len(code) >= 7 && strings.EqualFold(code[:7], "project") &&
		(len(code) == 7 || code[7] == ' ') {
		return code
	}
	return "Project " + code
}

// ComposeChromeLine builds the left footer text from chrome fields.
// Non-empty fields are joined with " | " separators.
// Example: "Strictly confidential — Project Aurora | Acme Corp | May 2026"
func ComposeChromeLine(chrome *deckinput.ChromeInput) string {
	var parts []string
	if chrome.Confidentiality != "" {
		parts = append(parts, chrome.Confidentiality)
	}
	if chrome.ProjectCode != "" {
		parts = append(parts, ChromeProjectLabel(chrome.ProjectCode))
	}
	if chrome.ClientName != "" {
		parts = append(parts, chrome.ClientName)
	}
	if chrome.FooterDate != "" {
		parts = append(parts, chrome.FooterDate)
	}
	if len(parts) == 0 {
		return ""
	}
	// Use " — " between confidentiality and the rest, " | " within.
	if chrome.Confidentiality != "" && len(parts) > 1 {
		return parts[0] + " — " + strings.Join(parts[1:], " | ")
	}
	return strings.Join(parts, " | ")
}

// sectionCrumbFooterLines builds the per-slide footer text for
// chrome.section_crumb: the deck-wide chrome line with the running section
// title appended. Slides outside a section (cover, agenda, dividers, closing)
// get an empty entry and fall back to the deck-wide line.
//
// Returns nil when no slide carries a section_title. This is the
// layout-free first pass; the render paths then call
// ApplyChromeSectionCrumb, which also covers flat decks from their section
// dividers (go-slide-creator-gl5bh).
func sectionCrumbFooterLines(base string, slides []deckinput.SlideInput) []string {
	lines := make([]string, len(slides))
	any := false
	for i := range slides {
		sec := strings.TrimSpace(slides[i].SectionTitle)
		if sec == "" {
			continue
		}
		any = true
		if base == "" {
			lines[i] = sec
			continue
		}
		lines[i] = base + " | " + sec
	}
	if !any {
		return nil
	}
	return lines
}

// ApplyChromeSkip sets SkipFooter=true on slides whose layout should not carry
// page-number / footer chrome. The default skip set is ["title", "closing"]
// when page_numbers is unset or has no explicit skip list.
//
// The two well-known skip names route through the canonical layout taxonomy
// (template.EffectiveCanonicalType) rather than the raw structural tags:
// "title" matches the canonical Title Slide and "closing" the canonical
// Closing. This is the single source of truth shared with generation and
// preflight, and it deliberately fixes a long-standing divergence — a
// title-only Section Divider carries the structural "title-slide" tag and used
// to be skipped, but it classifies canonically as Section Divider and is now
// kept in the numbered body flow, matching the documented "title and closing"
// default. Any other (caller-supplied, arbitrary) skip value still matches the
// layout's structural tags, so e.g. ["section-header"] can opt section dividers
// back out.
func ApplyChromeSkip(specs []generator.SlideSpec, chrome *deckinput.ChromeInput, layouts []types.LayoutMetadata) {
	// Canonical layout types to skip (well-known names), and arbitrary tags to
	// skip (caller-supplied values that aren't well-known names).
	skipCanonical := map[types.CanonicalLayoutType]bool{
		types.CanonicalLayoutTitleSlide: true,
		types.CanonicalLayoutClosing:    true,
	}
	skipTags := map[string]bool{}
	skipSlides := map[int]bool{}     // 1-based slide numbers
	skipLayouts := map[string]bool{} // lower-cased layout names and IDs
	if chrome.PageNumbers != nil && chrome.PageNumbers.Skip != nil {
		skipCanonical = map[types.CanonicalLayoutType]bool{}
		for _, name := range chrome.PageNumbers.Skip {
			switch name {
			case "title":
				skipCanonical[types.CanonicalLayoutTitleSlide] = true
			case "closing":
				skipCanonical[types.CanonicalLayoutClosing] = true
			default:
				// A slide number (1-based), a layout name or ID, else an
				// arbitrary structural tag (e.g. "section-header", "blank").
				// An entry may match several of these (go-slide-creator-qoirm).
				if n, err := strconv.Atoi(strings.TrimSpace(name)); err == nil {
					skipSlides[n] = true
				}
				skipLayouts[strings.ToLower(strings.TrimSpace(name))] = true
				skipTags[name] = true
			}
		}
	}

	// Build layout ID → layout lookup so we can read both canonical type and tags.
	layoutByID := make(map[string]*types.LayoutMetadata, len(layouts))
	for i := range layouts {
		layoutByID[layouts[i].ID] = &layouts[i]
	}

	for i := range specs {
		l := layoutByID[specs[i].LayoutID]
		if skipSlides[i+1] {
			specs[i].SkipFooter = true
			continue
		}
		if l == nil {
			continue
		}
		if skipLayouts[strings.ToLower(l.ID)] || skipLayouts[strings.ToLower(strings.TrimSpace(l.Name))] {
			specs[i].SkipFooter = true
			continue
		}
		if len(skipCanonical) > 0 && skipCanonical[template.EffectiveCanonicalType(l)] {
			specs[i].SkipFooter = true
			continue
		}
		for _, tag := range l.Tags {
			if skipTags[tag] {
				specs[i].SkipFooter = true
				break
			}
		}
	}
}

// ApplyChromeTracker sets each content slide's section tracker for
// chrome.tracker (go-slide-creator-r3gsw). The running section is the slide's
// own section_title (set when structure.sections expands) or, on a flat deck,
// the title of the most recent section-divider slide. Title, section-divider
// and closing slides carry no tracker, and a slide's authored eyebrow wins
// because both occupy the band above the title.
func ApplyChromeTracker(specs []generator.SlideSpec, chrome *deckinput.ChromeInput, slides []deckinput.SlideInput, layouts []types.LayoutMetadata) {
	if chrome != nil {
		for i := range specs {
			if specs[i].Sticker == "" {
				specs[i].Sticker = chrome.Sticker
			}
		}
	}
	if chrome == nil || !chrome.Tracker {
		return
	}
	sections := runningSectionTitles(specs, slides, layouts)
	for i := range sections {
		if sections[i] == "" || strings.TrimSpace(slides[i].Eyebrow) != "" {
			continue
		}
		specs[i].Tracker = sections[i]
	}
}

// ApplyChromeSectionCrumb rebuilds chrome.section_crumb's per-slide footer
// lines from the same running section the tracker uses, so a flat deck with
// section-divider slides gets its crumb too (go-slide-creator-gl5bh). It
// replaces the structure-only lines ChromeToFooterConfig derived from
// section_title, which on a flat deck were silently empty.
func ApplyChromeSectionCrumb(footer *generator.FooterConfig, specs []generator.SlideSpec, chrome *deckinput.ChromeInput, slides []deckinput.SlideInput, layouts []types.LayoutMetadata) {
	if footer == nil || chrome == nil || !chrome.SectionCrumb {
		return
	}
	sections := runningSectionTitles(specs, slides, layouts)
	crumbLines := func(base string) []string {
		lines := make([]string, len(sections))
		any := false
		for i, sec := range sections {
			if sec == "" {
				continue
			}
			any = true
			if base == "" {
				lines[i] = sec
			} else {
				lines[i] = base + " | " + sec
			}
		}
		if !any {
			return nil
		}
		return lines
	}
	footer.LeftTextBySlide = crumbLines(footer.LeftText)
	// The fallbacks the fitter may switch the deck to carry the same crumb.
	for i := range footer.LeftFallbacks {
		footer.LeftFallbacks[i].LeftTextBySlide = crumbLines(footer.LeftFallbacks[i].LeftText)
	}
}

// runningSectionTitles is the per-slide running section shared by
// chrome.tracker and chrome.section_crumb: the slide's own section_title (set
// when structure.sections expands) or, on a flat deck, the title of the most
// recent section-divider slide. Title, section-divider, closing and agenda
// slides get "".
func runningSectionTitles(specs []generator.SlideSpec, slides []deckinput.SlideInput, layouts []types.LayoutMetadata) []string {
	out := make([]string, len(specs))
	layoutByID := make(map[string]*types.LayoutMetadata, len(layouts))
	for i := range layouts {
		layoutByID[layouts[i].ID] = &layouts[i]
	}
	// A structure-expanded deck names every in-section slide's section itself;
	// the running divider title is only the flat-deck fallback, so a closing
	// content slide after the last section carries no tracker.
	structured := false
	for i := range slides {
		if strings.TrimSpace(slides[i].SectionTitle) != "" {
			structured = true
			break
		}
	}
	running := ""
	for i := range specs {
		if i >= len(slides) {
			break
		}
		slide := slides[i]
		canonical := types.CanonicalLayoutUnknown
		if l := layoutByID[specs[i].LayoutID]; l != nil {
			canonical = template.EffectiveCanonicalType(l)
		}
		if IsSectionSlideInput(slide, layouts) || canonical == types.CanonicalLayoutSectionDivider {
			_, running = ExtractTitleText(slide)
			continue
		}
		if canonical == types.CanonicalLayoutTitleSlide || canonical == types.CanonicalLayoutClosing ||
			types.SlideType(slide.SlideType) == types.SlideTypeTitle {
			continue
		}
		// An agenda is the deck's own navigation: it needs no tracker above it.
		if slide.Pattern != nil && strings.HasPrefix(slide.Pattern.Name, "agenda") {
			continue
		}
		section := strings.TrimSpace(slide.SectionTitle)
		if section == "" && !structured {
			section = running
		}
		out[i] = section
	}
	return out
}
