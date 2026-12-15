package main

import (
	"encoding/json"
	"fmt"
	"math"
)

// relLuminance is the WCAG relative luminance of an RRGGBB colour.
func relLuminance(hex string) float64 {
	ch := func(s string) float64 {
		var v int
		_, _ = fmt.Sscanf(s, "%x", &v)
		c := float64(v) / 255
		if c <= 0.03928 {
			return c / 12.92
		}
		return math.Pow((c+0.055)/1.055, 2.4)
	}
	return 0.2126*ch(hex[0:2]) + 0.7152*ch(hex[2:4]) + 0.0722*ch(hex[4:6])
}

func contrastOf(a, b string) float64 {
	la, lb := relLuminance(a), relLuminance(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

// designerMetadataJSON is the embedded metadata part: the shared fields plus an
// authored accent_usage_guide whose contrast figures are measured here.
func designerMetadataJSON(def templateDef) string {
	var meta map[string]any
	_ = json.Unmarshal([]byte(templateMetadataJSON(def)), &meta)
	hexes := []string{def.Accent1, def.Accent2, def.Accent3, def.Accent4, def.Accent5, def.Accent6}
	roles := []string{
		"primary emphasis: headers, bands, key figures; first chart series",
		"semantic negative and the strongest contrast accent",
		"supporting accent for a third category",
		"semantic positive",
		"secondary emphasis: a second category or comparison side; semantic neutral",
		"supporting accent for a sixth category",
	}
	guide := map[string]string{}
	for i, h := range hexes {
		name := fmt.Sprintf("accent%d", i+1)
		white := contrastOf(h, def.Light1)
		ink := contrastOf(h, def.Dark1)
		var carry string
		switch {
		case white >= 4.5:
			carry = fmt.Sprintf("carries white text (%.1f:1)", white)
		case ink >= 4.5:
			carry = fmt.Sprintf("fails white text (%.1f:1): use dk1 ink on fills (%.1f:1)", white, ink)
		default:
			carry = fmt.Sprintf("carries neither white (%.1f:1) nor dk1 (%.1f:1) body text: large type only", white, ink)
		}
		guide[name] = fmt.Sprintf("#%s %s; %s", h, roles[i], carry)
	}
	meta["accent_usage_guide"] = guide
	data, _ := json.MarshalIndent(meta, "", "  ")
	return string(data)
}
