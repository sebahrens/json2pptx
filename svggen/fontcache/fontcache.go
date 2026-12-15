// Package fontcache provides a shared, thread-safe cache for loaded font families.
//
// Font loading is expensive (parses TrueType files, ~5-20ms per font), so this
// package provides a singleton cache used by both the SVG builder and the text
// fitting engine. The cache is bounded to 50 entries with LRU eviction to prevent
// unbounded memory growth.
package fontcache

import (
	"container/list"
	"fmt"
	"sync"

	"github.com/sebahrens/json2pptx/svggen/fonts"
	"github.com/tdewolff/canvas"
)

// maxEntries is the maximum number of font families kept in the cache.
// When exceeded, the least-recently-used entry is evicted.
const maxEntries = 50

// entry is a single cache entry pairing a name with its loaded font family.
type entry struct {
	key         string
	font        *canvas.FontFamily
	resolved    string
	substituted bool
}

// cache is the package-level singleton font cache.
var cache = &fontCache{
	items: make(map[string]*list.Element),
	order: list.New(),
}

// fontCache is a bounded LRU cache of loaded canvas.FontFamily instances.
type fontCache struct {
	mu    sync.Mutex
	items map[string]*list.Element
	order *list.List // front = most recently used
}

// Get returns a cached font family for the given name, loading it if necessary.
// fallbackName is an optional font to try when name is not found (pass ""
// to skip). The font loading strategy is:
//
//  1. Resolve Lora to the embedded original faces, and Arial to embedded
//     Liberation Sans for cross-platform metric stability.
//  2. Try loading name as a system font, then its alias (Calibri -> Carlito,
//     Cambria -> Caladea, Times New Roman -> Liberation Serif, ...; see
//     Alias, SetConfigAliases and SetTemplateAliases); only an exact metric
//     twin is not reported as substituted.
//  3. If that fails and fallbackName is non-empty, try the fallback (using the
//     embedded face when that fallback is Lora or Arial).
//  4. If that fails, cycle through common system fallbacks (Arial, Helvetica, DejaVu Sans).
//  5. If no system font is available, load the embedded Liberation Sans (metric-compatible
//     with Arial, works in headless/Docker environments).
//  6. If all attempts fail, return nil.
//
// Results (including nil) are cached so that repeated lookups for the same name
// are fast. The cache key is the requested name; the fallback name does not
// affect the key.
func Get(name string, fallbackName string) *canvas.FontFamily {
	font, _, _ := Resolve(name, fallbackName)
	return font
}

// Resolve returns the loaded family, its effective name, and whether the
// requested family was substituted.
func Resolve(name string, fallbackName string) (*canvas.FontFamily, string, bool) {
	cache.mu.Lock()
	defer cache.mu.Unlock()

	// Fast path: already cached.
	if elem, ok := cache.items[name]; ok {
		cache.order.MoveToFront(elem)
		e, ok := elem.Value.(*entry)
		if !ok {
			return nil, "", false
		}
		return e.font, e.resolved, e.substituted
	}

	// Slow path: load the font.
	ff, resolved, substituted := loadFont(name, fallbackName)

	// Store in cache and evict if over capacity.
	e := &entry{key: name, font: ff, resolved: resolved, substituted: substituted}
	elem := cache.order.PushFront(e)
	cache.items[name] = elem

	if cache.order.Len() > maxEntries {
		cache.evictOldest()
	}

	return ff, resolved, substituted
}

// loadFont attempts to load a font family using the cascade described in Get.
func loadFont(name string, fallbackName string) (*canvas.FontFamily, string, bool) {
	ff := canvas.NewFontFamily(name)

	if name == "Poppins Light" {
		if err := loadEmbeddedPoppinsLight(ff); err != nil {
			return nil, "", false
		}
		return ff, "Poppins Light", false
	}

	if name == "Poppins" {
		if err := loadEmbeddedPoppins(ff); err != nil {
			return nil, "", false
		}
		return ff, "Poppins", false
	}

	// Resolve the native title family from the exact embedded original faces,
	// so measurement never depends on host font installation or substitution.
	if name == "Lora" {
		if err := loadEmbeddedLora(ff); err != nil {
			return nil, "", false
		}
		return ff, "Lora", false
	}

	// Keep the default presentation font deterministic across hosts. On Linux,
	// fontconfig may report a successful "Arial" lookup while silently returning
	// DejaVu Sans, which changes text metrics and therefore chart geometry. The
	// embedded Liberation Sans face is metrically compatible with Arial and is
	// available in every build, so Arial is its own exact face.
	if pinnedEmbedded(name) {
		if err := loadEmbeddedLiberation(ff); err == nil {
			return ff, "Liberation Sans", false
		}
	}

	// 1. Try loading the requested system font (scanning the configured font
	// directories first, once; see SetSearchPath).
	ensureIndex()
	if err := ff.LoadSystemFont(name, canvas.FontRegular); err == nil {
		_ = ff.LoadSystemFont(name, canvas.FontBold) // best-effort bold
		return ff, name, false
	}

	// 1b. The family's alias (Calibri -> Carlito, Cambria -> Caladea, Times New
	// Roman -> Liberation Serif, ...): a metric twin has the original's advance
	// widths, so it measures exactly as the original renders and is not
	// reported as a substitution; a near match is (go-slide-creator-x5oj9).
	if resolved, subst, ok := loadAlias(ff, name); ok {
		return ff, resolved, subst
	}

	// 1c. A serif or monospace family with no twin installed is measured with
	// a face of its own kind, never silently with a sans.
	if resolved, ok := loadClassFallback(ff, name); ok {
		return ff, resolved, true
	}

	// 2. Try the explicit fallback name.
	if fallbackName != "" && fallbackName != name {
		if fallbackName == "Poppins Light" || fallbackName == "Poppins" || fallbackName == "Lora" {
			if err := loadEmbeddedNativeFallback(ff, fallbackName); err != nil {
				return nil, "", false
			}
			return ff, fallbackName, true
		}
		if fallbackName == "Arial" {
			if err := loadEmbeddedLiberation(ff); err == nil {
				return ff, "Liberation Sans", true
			}
		}
		if err := ff.LoadSystemFont(fallbackName, canvas.FontRegular); err == nil {
			_ = ff.LoadSystemFont(fallbackName, canvas.FontBold) // best-effort bold
			return ff, fallbackName, true
		}
	}

	// 3. Try common system fallbacks.
	if resolved, ok := loadCommonFallback(ff, name, fallbackName); ok {
		return ff, resolved, true
	}

	// 4. Load embedded Liberation Sans (always available, metric-compatible with Arial).
	if err := loadEmbeddedLiberation(ff); err == nil {
		return ff, "Liberation Sans", true
	}

	// 5. Nothing worked.
	return nil, "", false
}

func loadEmbeddedNativeFallback(ff *canvas.FontFamily, name string) error {
	switch name {
	case "Poppins Light":
		return loadEmbeddedPoppinsLight(ff)
	case "Poppins":
		return loadEmbeddedPoppins(ff)
	}
	return loadEmbeddedLora(ff)
}

func loadEmbeddedPoppinsLight(ff *canvas.FontFamily) error {
	// Legacy family metadata identifies Poppins Light Regular and Italic.
	// Family slots do not change the original weight300 font bytes. Bold uses
	// synthetic styling, matching native Light-family rendering semantics.
	if err := ff.LoadFont(fonts.PoppinsLight, 0, canvas.FontRegular); err != nil {
		return fmt.Errorf("load embedded original Poppins Light Regular: %w", err)
	}
	if err := ff.LoadFont(fonts.PoppinsLightItalic, 0, canvas.FontItalic); err != nil {
		return fmt.Errorf("load embedded original Poppins Light Italic: %w", err)
	}
	return nil
}

func loadEmbeddedPoppins(ff *canvas.FontFamily) error {
	if err := ff.LoadFont(fonts.PoppinsRegular, 0, canvas.FontRegular); err != nil {
		return fmt.Errorf("load embedded Poppins Regular: %w", err)
	}
	if err := ff.LoadFont(fonts.PoppinsBold, 0, canvas.FontBold); err != nil {
		return fmt.Errorf("load embedded Poppins Bold: %w", err)
	}
	if err := ff.LoadFont(fonts.PoppinsItalic, 0, canvas.FontItalic); err != nil {
		return fmt.Errorf("load embedded Poppins Italic: %w", err)
	}
	return nil
}

func loadEmbeddedLora(ff *canvas.FontFamily) error {
	if err := ff.LoadFont(fonts.LoraRegular, 0, canvas.FontRegular); err != nil {
		return fmt.Errorf("load embedded original Lora Regular: %w", err)
	}
	if err := ff.LoadFont(fonts.LoraBold, 0, canvas.FontBold); err != nil {
		return fmt.Errorf("load embedded original Lora Bold: %w", err)
	}
	return nil
}

func loadEmbeddedLiberation(ff *canvas.FontFamily) error {
	if err := ff.LoadFont(fonts.LiberationSansRegular, 0, canvas.FontRegular); err != nil {
		return err
	}
	_ = ff.LoadFont(fonts.LiberationSansBold, 0, canvas.FontBold)
	return nil
}

// evictOldest removes the least-recently-used entry. Caller must hold mu.
func (c *fontCache) evictOldest() {
	oldest := c.order.Back()
	if oldest == nil {
		return
	}
	c.order.Remove(oldest)
	if e, ok := oldest.Value.(*entry); ok {
		delete(c.items, e.key)
	}
}

// Verify probes the font subsystem by loading a baseline font (the embedded
// Liberation Sans). Returns an error if no font can be resolved — this
// indicates a broken build or a stripped binary where even the embedded
// fallback is missing.
func Verify() error {
	ff := Get("Liberation Sans", "")
	if ff == nil {
		return fmt.Errorf("fontcache: unable to load any font (even embedded Liberation Sans) — binary may be corrupt or fonts were stripped at build time")
	}
	return nil
}

// Len returns the number of entries currently in the cache. Useful for testing.
func Len() int {
	cache.mu.Lock()
	defer cache.mu.Unlock()
	return cache.order.Len()
}

// Reset clears the cache. Intended for testing only.
func Reset() {
	cache.mu.Lock()
	defer cache.mu.Unlock()
	cache.items = make(map[string]*list.Element)
	cache.order.Init()
}

// loadCommonFallback loads the first available common fallback face into ff,
// skipping the names already tried. A Linux "Arial" lookup can silently return
// DejaVu Sans, so a substituted face (e.g. "Segoe UI") would measure ~15%
// wider there than on macOS; substitutes are measured with the embedded
// Arial-compatible face on every host instead.
func loadCommonFallback(ff *canvas.FontFamily, name, fallbackName string) (string, bool) {
	for _, fb := range []string{"Arial", "Helvetica", "DejaVu Sans"} {
		if fb == name || fb == fallbackName {
			continue
		}
		if fb == "Arial" {
			if err := loadEmbeddedLiberation(ff); err == nil {
				return "Liberation Sans", true
			}
		}
		if err := ff.LoadSystemFont(fb, canvas.FontRegular); err == nil {
			_ = ff.LoadSystemFont(fb, canvas.FontBold) // best-effort bold
			return fb, true
		}
	}
	return "", false
}
