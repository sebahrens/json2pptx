package config

import (
	"encoding/json"
	"log/slog"
	"os"

	"github.com/sebahrens/json2pptx/internal/types"
	"github.com/sebahrens/json2pptx/svggen/fontcache"
)

// EnvFontMap is a JSON object (family -> font_map entry) that replaces the
// config file's font_map.
const EnvFontMap = "JSON2PPTX_FONT_MAP"

// installFontMap applies the JSON2PPTX_FONT_MAP override to cfg and hands the
// resulting font_map to the text measurer's alias table.
func installFontMap(cfg *Config) {
	if raw := os.Getenv(EnvFontMap); raw != "" {
		var m map[string]types.FontAlias
		if err := json.Unmarshal([]byte(raw), &m); err != nil {
			slog.Warn("config: ignoring unparseable "+EnvFontMap, "error", err)
		} else {
			cfg.FontMap = m
		}
	}
	fontcache.SetConfigAliases(FontAliases(cfg.FontMap))
}

// FontAliases converts font_map entries (config or template metadata) to the
// measurer's alias type.
func FontAliases(m map[string]types.FontAlias) map[string]fontcache.Alias {
	if len(m) == 0 {
		return nil
	}
	out := make(map[string]fontcache.Alias, len(m))
	for k, v := range m {
		out[k] = fontcache.Alias{Family: v.Family, Exact: v.Exact, Class: v.Class, MarginPct: v.MarginPct}
	}
	return out
}
