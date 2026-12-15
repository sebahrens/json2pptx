package template_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/testutil"
	"github.com/sebahrens/json2pptx/internal/types"
	"github.com/sebahrens/json2pptx/svggen"
)

// requiredSchemeColors is the canonical set of 12 OOXML theme scheme color
// slots. Every shipped template MUST define all 12 so that engine code can
// resolve any semantic color reference without falling back to defaults.
var requiredSchemeColors = []string{
	"dk1", "dk2", "lt1", "lt2",
	"accent1", "accent2", "accent3", "accent4", "accent5", "accent6",
	"hlink", "folHlink",
}

// surfaceTintRoles lists the 4 surface tint roles the engine expects.
// See internal/patterns/overrides.go ValidSurfaceTintRoles and
// docs/TEMPLATE_SPEC.md.
var surfaceTintRoles = []string{"subtle", "paper", "elevated", "inverse"}

// validSchemeColorTargets is the set of scheme color names that
// SurfaceTints and DataPalette entries are allowed to reference. It is a
// superset of requiredSchemeColors because the OOXML spec also recognises
// the bg1/bg2/tx1/tx2 aliases.
var validSchemeColorTargets = map[string]bool{
	"dk1": true, "dk2": true, "lt1": true, "lt2": true,
	"bg1": true, "bg2": true, "tx1": true, "tx2": true,
	"accent1": true, "accent2": true, "accent3": true,
	"accent4": true, "accent5": true, "accent6": true,
	"hlink": true, "folHlink": true,
}

// schemeAliasToTheme normalises OOXML scheme color aliases (bg1/bg2/tx1/tx2)
// to the theme color slots actually present in the parsed ThemeInfo
// (dk1/dk2/lt1/lt2). Used when resolving a placeholder font color or
// background reference to a hex value.
var schemeAliasToTheme = map[string]string{
	"bg1": "lt1",
	"bg2": "lt2",
	"tx1": "dk1",
	"tx2": "dk2",
}

// themeCorpusAllowlistPath holds the (template, gate) pairs that are scheduled
// for repair, keyed by the template's sha256 like the conformance allow-list
// (go-slide-creator-x0zg8). Each entry logs its failures (so they remain
// visible in CI output) without failing the test. Repairing the template
// changes its sha256 and drops the entry; an entry whose gate now passes
// produces a "stale" error pointing at it, and
// TestThemeCorpus_AllowlistEntriesPointAtRealTemplates catches one that
// matches no template.
//
// The check names MUST match the category passed to reportTemplateFailures so
// a template can be exempt from one gate without silencing the others.
const themeCorpusAllowlistPath = "testdata/theme_corpus_allowlist.json"

// The nine embedded templates promise authored palette intent. Local custom
// templates (including the ignored p-style test fixture) may omit metadata.
// The existing corpus gates below validate each declared role and scheme slot.
func TestShippedTemplatesDeclarePaletteMetadata(t *testing.T) {
	for _, path := range testutil.BuiltinTemplatePaths() {
		t.Run(filepath.Base(path), func(t *testing.T) {
			reader, err := template.OpenTemplate(path)
			if err != nil {
				t.Fatal(err)
			}
			defer reader.Close()
			metadata, err := template.ParseMetadata(reader)
			if err != nil {
				t.Fatal(err)
			}
			if metadata == nil || len(metadata.SemanticAccents) != 3 || len(metadata.SurfaceTints) != 4 || len(metadata.DataPalette) != 6 {
				t.Fatalf("shipped template has incomplete palette metadata: %+v", metadata)
			}
			colors := buildColorMap(template.ParseTheme(reader))
			for _, role := range []string{"positive", "negative", "neutral"} {
				slot := metadata.SemanticAccents[role]
				if len(slot) != len("accent1") || !strings.HasPrefix(slot, "accent") || slot[6] < '1' || slot[6] > '6' || !resolvesToTheme(slot, colors) {
					t.Errorf("semantic_accents[%s]=%q must resolve to an accent in the template theme", role, slot)
				}
			}
		})
	}
}

// themeCorpusAllowlist is the on-disk schema of themeCorpusAllowlistPath.
type themeCorpusAllowlist struct {
	Exceptions []themeCorpusEntry `json:"exceptions"`
}

// themeCorpusEntry waives the named gates for the template with this sha256.
type themeCorpusEntry struct {
	Template      string   `json:"template"`
	SHA256        string   `json:"sha256"`
	TrackingIssue string   `json:"tracking_issue"`
	Reason        string   `json:"reason"`
	Checks        []string `json:"checks"`
}

func loadThemeCorpusAllowlist(t testing.TB) []themeCorpusEntry {
	t.Helper()
	data, err := os.ReadFile(themeCorpusAllowlistPath)
	if err != nil {
		t.Fatalf("read allow-list %s: %v", themeCorpusAllowlistPath, err)
	}
	var al themeCorpusAllowlist
	if err := json.Unmarshal(data, &al); err != nil {
		t.Fatalf("parse allow-list %s: %v", themeCorpusAllowlistPath, err)
	}
	return testutil.WithExtraAllowlist(t, testutil.AllowlistThemeCorpus, al.Exceptions)
}

// lookupException returns the tracking issue for a known-broken
// (template, category) pair, or empty string if the pair is not on the
// allow-list. The template is matched by the sha256 of its file.
func lookupException(t testing.TB, name, category string) string {
	t.Helper()
	entries := loadThemeCorpusAllowlist(t)
	if len(entries) == 0 {
		return ""
	}
	sum := strings.ToLower(testutil.FileSHA256(t, testutil.TemplatePath(strings.TrimSuffix(name, ".pptx"))))
	for _, e := range entries {
		if strings.ToLower(e.SHA256) == sum && slices.Contains(e.Checks, category) {
			return e.TrackingIssue
		}
	}
	return ""
}

// TestThemeCorpus_AllowlistEntriesPointAtRealTemplates makes sure every
// theme-corpus allow-list entry is complete and matches a current template by
// sha256: a stale entry (template repaired or removed) means the list is lying
// about what is currently broken.
func TestThemeCorpus_AllowlistEntriesPointAtRealTemplates(t *testing.T) {
	hashes := map[string]string{}
	for _, f := range shippedTemplates(t) {
		hashes[strings.ToLower(testutil.FileSHA256(t, f))] = filepath.Base(f)
	}
	for _, e := range loadThemeCorpusAllowlist(t) {
		if e.SHA256 == "" || e.TrackingIssue == "" || len(e.Checks) == 0 {
			t.Errorf("allow-list entry for %s needs sha256, tracking_issue and checks: %+v", e.Template, e)
			continue
		}
		got, ok := hashes[strings.ToLower(e.SHA256)]
		switch {
		case !ok:
			t.Errorf("stale allow-list entry: %s (sha256 %s) does not match any current template; remove it from %s", e.Template, e.SHA256, themeCorpusAllowlistPath)
		case got != e.Template:
			t.Errorf("allow-list entry names %s but sha256 %s now belongs to %s; update %s", e.Template, e.SHA256, got, themeCorpusAllowlistPath)
		}
	}
}

// TestThemeCorpus_AllSchemeColorsResolveWithCorrectPolarity asserts that
// every shipped template defines all 12 scheme color slots, that each
// resolves to a valid #RRGGBB hex value, and that the dark slots
// (dk1, dk2) carry luminance below 50% while the light slots (lt1, lt2)
// carry luminance above 50%. A polarity inversion (e.g. dk1=#FFFFFF) makes
// the template unusable because every contrast-fix path picks the wrong
// extreme.
//
// Acceptance criteria source: bd go-slide-creator-cla4.
func TestThemeCorpus_AllSchemeColorsResolveWithCorrectPolarity(t *testing.T) {
	forEachTemplate(t, func(t *testing.T, name string, reader *template.Reader) {
		theme := template.ParseTheme(reader)
		colorMap := buildColorMap(theme)

		var failures []string

		for _, slot := range requiredSchemeColors {
			rgb, ok := colorMap[slot]
			if !ok {
				failures = append(failures,
					"missing scheme color "+slot+" (expected #RRGGBB hex value in theme1.xml)")
				continue
			}
			if !isValidHexRGB(rgb) {
				failures = append(failures,
					"scheme color "+slot+"="+rgb+" is not a valid #RRGGBB hex value")
				continue
			}
			if expectsDark(slot) {
				lum := relativeLuminance(rgb)
				if lum >= 0.5 {
					failures = append(failures,
						polarityFailure(slot, rgb, lum, "dark", "< 50%"))
				}
			}
			if expectsLight(slot) {
				lum := relativeLuminance(rgb)
				if lum < 0.5 {
					failures = append(failures,
						polarityFailure(slot, rgb, lum, "light", "> 50%"))
				}
			}
		}

		reportTemplateFailures(t, name, "scheme colors", failures)
	})
}

// TestThemeCorpus_SurfaceTintsReferenceValidSchemeColors asserts that, for
// every template carrying TemplateMetadata.SurfaceTints, each declared role
// (subtle, paper, elevated, inverse) points at a recognised scheme color
// name. Templates without metadata are skipped — runtime fallback defaults
// are intrinsically valid.
//
// Acceptance criteria source: bd go-slide-creator-cla4.
func TestThemeCorpus_SurfaceTintsReferenceValidSchemeColors(t *testing.T) {
	forEachTemplate(t, func(t *testing.T, name string, reader *template.Reader) {
		metadata, err := template.ParseMetadata(reader)
		if err != nil {
			t.Fatalf("%s: ParseMetadata: %v", name, err)
		}
		if metadata == nil || len(metadata.SurfaceTints) == 0 {
			t.Skipf("%s: no surface_tints declared in metadata", name)
		}

		theme := template.ParseTheme(reader)
		colorMap := buildColorMap(theme)

		var failures []string

		// Every declared role MUST point at a recognised scheme color name
		// that exists in the theme.
		for role, schemeName := range metadata.SurfaceTints {
			if !knownSurfaceTintRole(role) {
				failures = append(failures,
					"surface_tint role "+role+" is not one of subtle/paper/elevated/inverse")
				continue
			}
			if !validSchemeColorTargets[schemeName] {
				failures = append(failures,
					"surface_tint["+role+"]="+schemeName+" is not a recognised scheme color name")
				continue
			}
			if !resolvesToTheme(schemeName, colorMap) {
				failures = append(failures,
					"surface_tint["+role+"]="+schemeName+" does not resolve to any scheme color present in the theme")
			}
		}

		// All 4 expected roles SHOULD be declared so every pattern path has
		// a template-provided tint rather than a generic fallback.
		for _, role := range surfaceTintRoles {
			if _, ok := metadata.SurfaceTints[role]; !ok {
				failures = append(failures,
					"surface_tint role "+role+" is missing from metadata (expected one of the 4 roles)")
			}
		}

		reportTemplateFailures(t, name, "surface tints", failures)
	})
}

// TestThemeCorpus_DataPaletteHasSixValidSchemeColors asserts that, for every
// template carrying TemplateMetadata.DataPalette, the palette contains
// exactly 6 entries (one per accent slot) and every entry resolves to a
// recognised scheme color present in the theme. svggen chart series rely on
// this ordering — a missing or invalid name silently substitutes a
// fallback palette color and breaks the template's visual identity.
//
// Acceptance criteria source: bd go-slide-creator-cla4.
func TestThemeCorpus_DataPaletteHasSixValidSchemeColors(t *testing.T) {
	forEachTemplate(t, func(t *testing.T, name string, reader *template.Reader) {
		metadata, err := template.ParseMetadata(reader)
		if err != nil {
			t.Fatalf("%s: ParseMetadata: %v", name, err)
		}
		if metadata == nil || len(metadata.DataPalette) == 0 {
			t.Skipf("%s: no data_palette declared in metadata", name)
		}

		theme := template.ParseTheme(reader)
		colorMap := buildColorMap(theme)

		var failures []string

		if len(metadata.DataPalette) != 6 {
			failures = append(failures,
				"data_palette has "+itoa(len(metadata.DataPalette))+" entries (expected 6 — one per accent slot)")
		}

		seen := make(map[string]bool, len(metadata.DataPalette))
		for i, schemeName := range metadata.DataPalette {
			pos := "data_palette[" + itoa(i) + "]"
			if !validSchemeColorTargets[schemeName] {
				failures = append(failures,
					pos+"="+schemeName+" is not a recognised scheme color name")
				continue
			}
			if !resolvesToTheme(schemeName, colorMap) {
				failures = append(failures,
					pos+"="+schemeName+" does not resolve to any scheme color present in the theme")
			}
			if seen[schemeName] {
				failures = append(failures,
					pos+"="+schemeName+" is duplicated earlier in the palette")
			}
			seen[schemeName] = true
		}

		reportTemplateFailures(t, name, "data palette", failures)
	})
}

// TestThemeCorpus_LayoutContrastMeetsWCAGAALarge asserts that, for every
// layout that authors an explicit background AND resolves a title/body
// placeholder foreground color, the contrast ratio meets WCAG AA Large
// (3.0:1). The renderer's contrast pass auto-fixes failures at render
// time, but a template whose static colors already pass needs no fixing —
// catching breakage here keeps the auto-fixer for genuine edge cases.
//
// Layouts that inherit background from the master, and placeholders whose
// font color is inherited (empty string from the font resolver), are
// skipped — there is no static fact to assert.
//
// Acceptance criteria source: bd go-slide-creator-cla4.
func TestThemeCorpus_LayoutContrastMeetsWCAGAALarge(t *testing.T) {
	forEachTemplate(t, func(t *testing.T, name string, reader *template.Reader) {
		theme := template.ParseTheme(reader)
		colorMap := buildColorMap(theme)

		layouts, err := template.ParseLayouts(reader)
		if err != nil {
			t.Fatalf("%s: ParseLayouts: %v", name, err)
		}

		layoutFiles, err := reader.ListFiles("ppt/slideLayouts/slideLayout*.xml")
		if err != nil {
			t.Fatalf("%s: list layouts: %v", name, err)
		}
		// Numeric order, not lexical: slideLayout10 sorts before slideLayout2
		// as a string, which paired layouts with the wrong file once a
		// template carried ten or more.
		sort.Slice(layoutFiles, func(a, b int) bool { return layoutNumber(layoutFiles[a]) < layoutNumber(layoutFiles[b]) })
		if len(layoutFiles) != len(layouts) {
			t.Fatalf("%s: layout count mismatch — files=%d layouts=%d", name, len(layoutFiles), len(layouts))
		}

		var failures []string
		checked := 0

		for i, l := range layouts {
			bgHex := extractLayoutBackground(reader, layoutFiles[i], colorMap)
			if bgHex == "" {
				continue
			}

			for _, p := range l.Placeholders {
				if p.Type != types.PlaceholderTitle && p.Type != types.PlaceholderBody {
					continue
				}
				if p.FontColor == "" {
					continue
				}
				fgHex := resolveFontColor(p.FontColor, colorMap)
				if fgHex == "" {
					continue
				}
				checked++

				ratio, ok := contrastRatio(fgHex, bgHex)
				if !ok {
					continue
				}
				if ratio < svggen.WCAGAALarge {
					failures = append(failures,
						"layout "+l.Name+" placeholder "+p.ID+
							" ("+string(p.Type)+"): "+fgHex+" on "+bgHex+
							" has contrast "+ratioStr(ratio)+
							" (< WCAG AA Large 3.0:1)")
				}
			}
		}

		t.Logf("%s: checked %d title/body placeholder pairs across %d layouts", name, checked, len(layouts))
		reportTemplateFailures(t, name, "layout contrast", failures)
	})
}

// =============================================================================
// Test helpers
// =============================================================================

// forEachTemplate iterates every templates/*.pptx file, opens it as a Reader,
// and calls fn under a subtest named after the file basename.
func forEachTemplate(t *testing.T, fn func(t *testing.T, name string, reader *template.Reader)) {
	t.Helper()
	files := shippedTemplates(t)
	for _, f := range files {
		f := f
		name := filepath.Base(f)
		t.Run(name, func(t *testing.T) {
			reader, err := template.OpenTemplate(f)
			if err != nil {
				t.Fatalf("OpenTemplate(%s): %v", name, err)
			}
			defer func() { _ = reader.Close() }()
			fn(t, name, reader)
		})
	}
}

// reportTemplateFailures emits the collected per-template failure messages.
// A (template, category) pair listed in the theme-corpus allow-list logs its
// failures (so they stay visible in CI output) without failing the test;
// repair causes removal from the list, which re-enables enforcement. A
// pair that no longer fails but is still allow-listed produces a stale-
// entry error pointing at the entry to delete.
func reportTemplateFailures(t *testing.T, name, category string, failures []string) {
	t.Helper()
	tracking := lookupException(t, name, category)
	if tracking == "" {
		// A template's own <name>.test-exceptions.json (internal/testutil) lists
		// the gates it is known to fail, so downstream templates need no edit here.
		ex := testutil.TemplateExceptionsFor(t, strings.TrimSuffix(name, ".pptx"))
		for _, kb := range ex.KnownBroken {
			if kb.Category == category {
				tracking = kb.Tracking
			}
		}
	}
	if tracking != "" {
		if len(failures) == 0 {
			t.Errorf("%s is on the theme-corpus allow-list for %s (tracking %s) but now passes — remove the matching entry from testdata/theme_corpus_allowlist.json",
				name, category, tracking)
			return
		}
		t.Logf("%s allow-listed for %s under %s — %d failures (logged, not failed):\n%s",
			name, category, tracking, len(failures), formatFailures(failures))
		return
	}
	if len(failures) == 0 {
		return
	}
	t.Errorf("%s failed %s gate with %d issue(s):\n%s",
		name, category, len(failures), formatFailures(failures))
}

func formatFailures(failures []string) string {
	var b strings.Builder
	for _, f := range failures {
		b.WriteString("  - ")
		b.WriteString(f)
		b.WriteString("\n")
	}
	return b.String()
}

// buildColorMap converts ThemeInfo.Colors into a name→hex lookup map.
func buildColorMap(theme types.ThemeInfo) map[string]string {
	m := make(map[string]string, len(theme.Colors))
	for _, c := range theme.Colors {
		m[c.Name] = c.RGB
	}
	return m
}

// resolvesToTheme returns true if schemeName (or its alias) maps to a slot
// present in colorMap.
func resolvesToTheme(schemeName string, colorMap map[string]string) bool {
	canonical := schemeName
	if alias, ok := schemeAliasToTheme[schemeName]; ok {
		canonical = alias
	}
	_, ok := colorMap[canonical]
	return ok
}

// resolveFontColor turns a placeholder font color reference (scheme name like
// "tx1" or a #RRGGBB hex) into a normalised #RRGGBB hex string, or empty if
// it cannot be resolved.
func resolveFontColor(ref string, colorMap map[string]string) string {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return ""
	}
	if strings.HasPrefix(ref, "#") && isValidHexRGB(ref) {
		return strings.ToUpper(ref)
	}
	canonical := ref
	if alias, ok := schemeAliasToTheme[ref]; ok {
		canonical = alias
	}
	if hex, ok := colorMap[canonical]; ok {
		return strings.ToUpper(hex)
	}
	return ""
}

var (
	layoutBgSrgbRegexp = regexp.MustCompile(
		`<p:bg\b[^>]*>` +
			`\s*<p:bgPr\b[^>]*>` +
			`\s*<a:solidFill\b[^>]*>` +
			`\s*<a:srgbClr\s+val="([0-9A-Fa-f]{6})"`,
	)
	layoutBgSchemeRegexp = regexp.MustCompile(
		`<p:bg\b[^>]*>` +
			`\s*<p:bgPr\b[^>]*>` +
			`\s*<a:solidFill\b[^>]*>` +
			`\s*<a:schemeClr\s+val="([^"]+)"`,
	)
)

// extractLayoutBackground returns the layout's explicit background color as
// a #RRGGBB hex string, or empty if the layout has no <p:bg>/<p:bgPr>
// solid fill (i.e. background is inherited from the master). The regex
// patterns mirror internal/generator/text_contrast.go to stay consistent
// with how the contrast-fix pass detects layout backgrounds.
func extractLayoutBackground(reader *template.Reader, layoutPath string, colorMap map[string]string) string {
	data, err := reader.ReadFile(layoutPath)
	if err != nil {
		return ""
	}
	xmlStr := string(data)
	if m := layoutBgSrgbRegexp.FindStringSubmatch(xmlStr); len(m) >= 2 {
		return "#" + strings.ToUpper(m[1])
	}
	if m := layoutBgSchemeRegexp.FindStringSubmatch(xmlStr); len(m) >= 2 {
		return resolveFontColor(m[1], colorMap)
	}
	return ""
}

// contrastRatio returns the WCAG relative contrast ratio between two
// #RRGGBB hex colors, and a boolean indicating success.
func contrastRatio(fgHex, bgHex string) (float64, bool) {
	fg, err := svggen.ParseColor(fgHex)
	if err != nil {
		return 0, false
	}
	bg, err := svggen.ParseColor(bgHex)
	if err != nil {
		return 0, false
	}
	return fg.ContrastWith(bg), true
}

// relativeLuminance returns the WCAG relative luminance of a #RRGGBB hex
// color, in the 0..1 range.
func relativeLuminance(hex string) float64 {
	c, err := svggen.ParseColor(hex)
	if err != nil {
		return 0
	}
	return c.Luminance()
}

func isValidHexRGB(s string) bool {
	if len(s) != 7 || s[0] != '#' {
		return false
	}
	for _, ch := range s[1:] {
		switch {
		case ch >= '0' && ch <= '9':
		case ch >= 'a' && ch <= 'f':
		case ch >= 'A' && ch <= 'F':
		default:
			return false
		}
	}
	return true
}

func expectsDark(slot string) bool  { return slot == "dk1" || slot == "dk2" }
func expectsLight(slot string) bool { return slot == "lt1" || slot == "lt2" }

func knownSurfaceTintRole(role string) bool {
	for _, r := range surfaceTintRoles {
		if r == role {
			return true
		}
	}
	return false
}

func polarityFailure(slot, rgb string, lum float64, polarity, expectation string) string {
	return "scheme color " + slot + "=" + rgb +
		" has luminance " + percentStr(lum) +
		" — expected " + polarity + " (" + expectation + ")"
}

func percentStr(v float64) string {
	// Two decimal places without pulling in strconv.FormatFloat formatting flags.
	scaled := int(v*10000 + 0.5)
	whole := scaled / 100
	frac := scaled % 100
	return itoa(whole) + "." + pad2(frac) + "%"
}

func ratioStr(v float64) string {
	scaled := int(v*100 + 0.5)
	whole := scaled / 100
	frac := scaled % 100
	return itoa(whole) + "." + pad2(frac)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := false
	if n < 0 {
		neg = true
		n = -n
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

func pad2(n int) string {
	if n < 10 {
		return "0" + itoa(n)
	}
	return itoa(n)
}

// layoutNumber returns N of ".../slideLayoutN.xml" (0 when there is none).
func layoutNumber(path string) int {
	base := strings.TrimSuffix(filepath.Base(path), ".xml")
	n, _ := strconv.Atoi(strings.TrimPrefix(base, "slideLayout"))
	return n
}
