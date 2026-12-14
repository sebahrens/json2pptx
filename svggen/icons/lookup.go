package icons

import (
	"fmt"
	"io/fs"
	"sort"
	"strings"

	"github.com/sebahrens/json2pptx/svggen/internal/textdist"
)

// DefaultSet is the icon set used when no prefix is specified.
const DefaultSet = "outline"

// Lookup retrieves SVG bytes for a bundled icon by name.
//
// Name formats:
//   - "chart-pie"         → outline/chart-pie.svg
//   - "outline:chart-pie" → outline/chart-pie.svg
//   - "filled:chart-pie"  → filled/chart-pie.svg
//
// Returns the raw SVG content or an error if the icon is not found.
func Lookup(name string) ([]byte, error) {
	set, base := parseName(name)
	if x, ok := extraSet(set); ok {
		data, err := readExtra(x, base)
		if err != nil {
			return nil, fmt.Errorf("icon %q not found in set %q: %w", name, set, err)
		}
		return data, nil
	}
	path := set + "/" + base + ".svg"
	data, err := fs.ReadFile(FS, path)
	if err != nil {
		return nil, fmt.Errorf("icon %q not found (tried %s): %w", name, path, err)
	}
	return data, nil
}

// Exists reports whether a bundled icon with the given name exists.
func Exists(name string) bool {
	set, base := parseName(name)
	if x, ok := extraSet(set); ok {
		_, err := readExtra(x, base)
		return err == nil
	}
	path := set + "/" + base + ".svg"
	_, err := fs.Stat(FS, path)
	return err == nil
}

// List returns all icon names in the given set ("filled" or "outline").
// Names are returned without the set prefix or .svg extension.
func List(set string) ([]string, error) {
	var entries []fs.DirEntry
	var err error
	if x, ok := extraSet(set); ok {
		entries, err = fs.ReadDir(x, ".")
	} else {
		entries, err = fs.ReadDir(FS, set)
	}
	if err != nil {
		return nil, fmt.Errorf("listing icon set %q: %w", set, err)
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		n := e.Name()
		if strings.HasSuffix(n, ".svg") {
			names = append(names, strings.TrimSuffix(n, ".svg"))
		}
	}
	return names, nil
}

// parseName splits "set:name" into (set, name).
// If no prefix is present, DefaultSet is used.
func parseName(name string) (set, base string) {
	name = strings.TrimSpace(name)
	if i := strings.IndexByte(name, ':'); i >= 0 {
		return name[:i], name[i+1:]
	}
	return DefaultSet, name
}

// Suggest returns up to maxResults bundled icon names ranked by Levenshtein
// distance to the provided name. Suggestions are formatted to match the
// caller's input style: bare when the input was bare, qualified
// ("filled:chart-pie") when the input was qualified or when the bare base
// name exists only in a non-default set. Returns nil if no candidate falls
// within an edit distance of 4.
func Suggest(name string, maxResults int) []string {
	if maxResults <= 0 {
		return nil
	}
	name = strings.TrimSpace(name)
	ensureLoaded()
	set, base := parseName(name)
	isQualified := strings.IndexByte(name, ':') >= 0

	// A business concept is not a misspelling: edit distance over 5,000 glyph
	// names turned "strategy" into "karate" and "revenue" into "venus". When the
	// name reads as a concept, suggest what it MEANS (go-slide-creator-3ojy).
	if out := conceptSuggestions(base, set, isQualified, maxResults); len(out) > 0 {
		return out
	}

	outline, _ := List("outline")
	filled, _ := List("filled")

	type cand struct {
		full string
		dist int
	}
	var cands []cand

	addSet := func(setName string, names []string, qualify bool) {
		for _, n := range names {
			d := textdist.Distance(base, n)
			full := n
			if qualify {
				full = setName + ":" + n
			}
			cands = append(cands, cand{full: full, dist: d})
		}
	}

	switch {
	case !isQualified:
		addSet("outline", outline, false)
		// Cross-set hint: the bare base name resolves only in the non-default
		// set — promote the qualified form as a distance-0 candidate so it
		// outranks Levenshtein matches.
		if !Exists(DefaultSet+":"+base) && Exists("filled:"+base) {
			cands = append(cands, cand{full: "filled:" + base, dist: 0})
		}
		addSet("filled", filled, true)
		// Installed extra sets: a bare name that exists only there resolves to
		// nothing, so its qualified form ranks (distance 0) like the filled hint.
		for _, s := range Sets()[2:] {
			names, _ := List(s)
			addSet(s, names, true)
		}
	case set == "outline":
		addSet("outline", outline, true)
	case set == "filled":
		addSet("filled", filled, true)
	case hasSet(set):
		names, _ := List(set)
		addSet(set, names, true)
	default:
		// Unknown set prefix — search every set, always qualified.
		addSet("outline", outline, true)
		addSet("filled", filled, true)
		for _, s := range Sets()[2:] {
			names, _ := List(s)
			addSet(s, names, true)
		}
	}

	sort.SliceStable(cands, func(i, j int) bool {
		if cands[i].dist != cands[j].dist {
			return cands[i].dist < cands[j].dist
		}
		return cands[i].full < cands[j].full
	})

	out := make([]string, 0, maxResults)
	seen := make(map[string]struct{})
	for _, c := range cands {
		if c.dist > 4 {
			continue
		}
		if _, ok := seen[c.full]; ok {
			continue
		}
		seen[c.full] = struct{}{}
		out = append(out, c.full)
		if len(out) >= maxResults {
			break
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// conceptSuggestions returns the icons a business concept maps to, filtered to
// those that actually exist in the relevant set and capped at maxResults.
// It returns nil when the name is not a known concept.
func conceptSuggestions(base, set string, isQualified bool, maxResults int) []string {
	concepts := ConceptNames(base)
	if len(concepts) == 0 {
		return nil
	}
	out := make([]string, 0, maxResults)
	for _, c := range concepts {
		candidate := c
		if isQualified {
			candidate = set + ":" + c
		}
		if !Exists(candidate) {
			continue
		}
		out = append(out, candidate)
		if len(out) == maxResults {
			break
		}
	}
	return out
}
