package fontcache

import (
	"path/filepath"
	"reflect"
	"strings"
	"sync"

	"github.com/sebahrens/json2pptx/svggen/fonts"
	"github.com/tdewolff/canvas"
)

// Font classes: what a family looks like, so a family with no installed twin
// is measured with a face of its own kind rather than silently with a sans.
const (
	ClassSans  = "sans"
	ClassSerif = "serif"
	ClassMono  = "mono"
)

// Default width reserve (percent of the available width) a substituted face
// keeps, by the class of the face that is missing: a monospace face is far
// wider than the sans stand-in, so it reserves more.
const (
	defaultMarginPct = 10
	monoMarginPct    = 25
)

// Alias says which open face stands for a family the host may not have.
type Alias struct {
	// Family is the face to measure with: an embedded face (Carlito, Liberation
	// Sans) or a family looked up on the host (Liberation Serif, Gelasio, ...).
	Family string `json:"family" yaml:"family"`
	// Exact marks Family as a real metric twin (identical advance widths): the
	// family is then not reported as substituted. A near match stays false.
	Exact bool `json:"exact,omitempty" yaml:"exact,omitempty"`
	// Class is "sans", "serif" or "mono"; it picks a face of the same kind
	// when Family is not installed, and the default margin. Optional.
	Class string `json:"class,omitempty" yaml:"class,omitempty"`
	// MarginPct overrides the width reserve (percent, 1-50) kept when the
	// family is measured with a stand-in; 0 keeps the class default.
	MarginPct int `json:"margin_pct,omitempty" yaml:"margin_pct,omitempty"`
}

// builtinAliases is the default alias table, keyed by lower-case family. The
// embedded twins (Carlito, Liberation Sans) measure identically on every host;
// the others are looked up on the host and fall back to a face of the same
// class (go-slide-creator-x5oj9).
var builtinAliases = map[string]Alias{
	"calibri":         {Family: "Carlito", Exact: true, Class: ClassSans},
	"calibri light":   {Family: "Carlito", Class: ClassSans},
	"cambria":         {Family: "Caladea", Exact: true, Class: ClassSerif},
	"times new roman": {Family: "Liberation Serif", Exact: true, Class: ClassSerif},
	"courier new":     {Family: "Liberation Mono", Exact: true, Class: ClassMono},
	"georgia":         {Family: "Gelasio", Class: ClassSerif},
	"arial":           {Family: "Liberation Sans", Exact: true, Class: ClassSans},
	"helvetica":       {Family: "Liberation Sans", Exact: true, Class: ClassSans},
	"arimo":           {Family: "Liberation Sans", Exact: true, Class: ClassSans},
	"liberation sans": {Family: "Liberation Sans", Exact: true, Class: ClassSans},
}

var (
	aliasMu       sync.RWMutex
	configAliases map[string]Alias // deployment config (font_map)
	templAliases  map[string]Alias // the template being measured (metadata font_map)
)

func aliasKey(name string) string { return strings.ToLower(strings.TrimSpace(name)) }

func normalizeAliases(in map[string]Alias) map[string]Alias {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]Alias, len(in))
	for k, v := range in {
		if k = aliasKey(k); k != "" && strings.TrimSpace(v.Family) != "" {
			v.Family = strings.TrimSpace(v.Family)
			v.Class = strings.ToLower(strings.TrimSpace(v.Class))
			out[k] = v
		}
	}
	return out
}

func setAliasLayer(layer *map[string]Alias, in map[string]Alias) {
	n := normalizeAliases(in)
	aliasMu.Lock()
	changed := !reflect.DeepEqual(*layer, n)
	*layer = n
	aliasMu.Unlock()
	if changed {
		Reset() // cached entries were resolved under the old table
	}
}

// SetConfigAliases installs the deployment config's font_map over the built-in
// table. A changed map drops cached fonts.
func SetConfigAliases(m map[string]Alias) { setAliasLayer(&configAliases, m) }

// SetTemplateAliases installs the template metadata's font_map, which wins over
// the config and the built-ins. Call it with nil for a template with none: the
// table is process-wide, so a server measuring several templates sets it per
// render.
func SetTemplateAliases(m map[string]Alias) { setAliasLayer(&templAliases, m) }

// LookupAlias returns the alias for name (case- and whitespace-insensitive):
// the template's, else the config's, else the built-in one.
func LookupAlias(name string) (Alias, bool) {
	k := aliasKey(name)
	aliasMu.RLock()
	defer aliasMu.RUnlock()
	if a, ok := templAliases[k]; ok {
		return a, true
	}
	if a, ok := configAliases[k]; ok {
		return a, true
	}
	a, ok := builtinAliases[k]
	return a, ok
}

// MetricClone returns the metric twin family for name, or "" when name has no
// alias or the alias is only a near match.
func MetricClone(name string) string {
	if a, ok := LookupAlias(name); ok && a.Exact {
		return a.Family
	}
	return ""
}

// HostIndependent reports whether name measures the same on every host that
// ships the same files: an embedded original (Lora, Poppins Light), a family
// whose exact metric twin is embedded (Calibri -> Carlito, Arial -> Liberation
// Sans), or a family whose face (its own, or its exact font_map twin) resolves
// from a file under a pinned font directory (JSON2PPTX_FONT_DIRS, fonts.dirs,
// the data fonts directory; see SetPinnedDirs). A face resolved from the OS
// font directories is host-dependent: whatever the host has installed answers.
// A measurement whose result is written into the file (the autofit shrink a
// writer stores) may only use a host-independent face
// (go-slide-creator-ohhb2, go-slide-creator-26hrr).
func HostIndependent(name string) bool {
	switch strings.TrimSpace(name) {
	case "Lora", "Poppins Light", "Poppins":
		return true
	}
	a, ok := LookupAlias(name)
	if ok && a.Exact && embeddedFamily(a.Family) {
		return true
	}
	return pinnedFace(name, a, ok)
}

// pinnedFace reports whether the face Resolve would measure name with is a file
// under a pinned directory: name itself when the index has it, else the exact
// alias family. A near-match alias is a stand-in and never qualifies.
func pinnedFace(name string, a Alias, hasAlias bool) bool {
	dirs := PinnedDirs()
	if len(dirs) == 0 || strings.TrimSpace(name) == "" {
		return false
	}
	ensureIndex()
	if file, found := canvas.FindSystemFont(strings.TrimSpace(name), canvas.FontRegular); found {
		return underAny(file, dirs)
	}
	if hasAlias && a.Exact && !embeddedFamily(a.Family) {
		if file, found := canvas.FindSystemFont(a.Family, canvas.FontRegular); found {
			return underAny(file, dirs)
		}
	}
	return false
}

func embeddedFamily(family string) bool {
	switch family {
	case "Carlito", "Liberation Sans", "Lora", "Poppins Light", "Poppins":
		return true
	}
	return false
}

// underAny reports whether file lies inside one of dirs.
func underAny(file string, dirs []string) bool {
	file = filepath.Clean(file)
	for _, d := range dirs {
		if rel, err := filepath.Rel(filepath.Clean(d), file); err == nil && rel != "." && !strings.HasPrefix(rel, "..") {
			return true
		}
	}
	return false
}

// Exact reports whether name is measured with its own face or a real metric
// twin rather than a stand-in. Case- and whitespace-insensitive; an
// unresolvable name is not exact (go-slide-creator-98hz8).
func Exact(name string) bool {
	if strings.TrimSpace(name) == "" {
		return false
	}
	ff, _, substituted := Resolve(name, "")
	return ff != nil && !substituted
}

// MarginPct is the share (percent of the available width) a measurement of
// name must keep in reserve because the face it is measured with is a stand-in
// for it: 0 for an exact face, the family's margin_pct when the alias sets one,
// else the class default (go-slide-creator-a5aoi).
func MarginPct(name string) int {
	if Exact(name) {
		return 0
	}
	return StandInMarginPct(name)
}

// StandInMarginPct is the width reserve name keeps when it is measured with a
// stand-in, whether or not this host happens to have the face: the family's
// margin_pct, else the class default.
func StandInMarginPct(name string) int {
	if a, ok := LookupAlias(name); ok {
		if a.MarginPct > 0 && a.MarginPct <= 50 {
			return a.MarginPct
		}
		if a.Class == ClassMono {
			return monoMarginPct
		}
	}
	return defaultMarginPct
}

// loadFamily loads family into ff: the embedded face of that name, else the
// host's. Reports whether a regular face loaded.
func loadFamily(ff *canvas.FontFamily, family string) bool {
	switch family {
	case "Carlito":
		if ff.LoadFont(fonts.CarlitoRegular, 0, canvas.FontRegular) != nil {
			return false
		}
		_ = ff.LoadFont(fonts.CarlitoBold, 0, canvas.FontBold) // best-effort bold
		return true
	case "Liberation Sans":
		return loadEmbeddedLiberation(ff) == nil
	case "Lora":
		return loadEmbeddedLora(ff) == nil
	case "Poppins Light":
		return loadEmbeddedPoppinsLight(ff) == nil
	case "Poppins":
		return loadEmbeddedPoppins(ff) == nil
	}
	if ff.LoadSystemFont(family, canvas.FontRegular) != nil {
		return false
	}
	_ = ff.LoadSystemFont(family, canvas.FontBold) // best-effort bold
	return true
}

// loadAlias loads name's alias face into ff, so measurement is identical on
// every host for an embedded twin whether or not LibreOffice or crosextra
// fonts are installed (a host-dependent lookup would let CI jobs with and
// without them disagree on text metrics and therefore on generated bytes).
// Reports the face's family and whether it is a stand-in for name.
func loadAlias(ff *canvas.FontFamily, name string) (resolved string, substituted, ok bool) {
	a, found := LookupAlias(name)
	if !found || !loadFamily(ff, a.Family) {
		return "", false, false
	}
	return a.Family, !a.Exact, true
}

// classFallbackFamilies are the host faces tried, in order, for a family of the
// given class that has no installed twin, so a serif is never measured with a
// sans when a serif exists.
var classFallbackFamilies = map[string][]string{
	ClassSerif: {"Liberation Serif", "Times New Roman", "DejaVu Serif"},
	ClassMono:  {"Liberation Mono", "Courier New", "DejaVu Sans Mono"},
}

// loadClassFallback loads a host face of name's class (serif, mono).
func loadClassFallback(ff *canvas.FontFamily, name string) (string, bool) {
	a, found := LookupAlias(name)
	if !found {
		return "", false
	}
	for _, fam := range classFallbackFamilies[a.Class] {
		if loadFamily(ff, fam) {
			return fam, true
		}
	}
	return "", false
}

// pinnedEmbedded reports whether name (Arial) must resolve to the embedded
// Liberation Sans before any host lookup (Liberation Sans itself is looked up
// first, so a configured font directory can supply it): a host may answer "Arial" with DejaVu Sans,
// which changes text metrics and chart geometry.
func pinnedEmbedded(name string) bool {
	k := aliasKey(name)
	return k == "arial"
}
