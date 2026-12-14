package main

import (
	"fmt"
	"strings"

	"github.com/sebahrens/json2pptx/internal/userdirs"
	"github.com/sebahrens/json2pptx/svggen/icons"
)

// iconSetRoots lists the directories holding installed extra icon sets, each
// <root>/<set>/<name>.svg: JSON2PPTX_ICONS first, then the per-OS data
// directory's icons folder, then the legacy ~/.json2pptx/icons.
func iconSetRoots() []string {
	var roots []string
	for _, c := range userdirs.Dirs(userdirs.KindData, "icons", "JSON2PPTX_ICONS") {
		roots = append(roots, c.Path)
	}
	return roots
}

// The registry in svggen/icons scans these roots lazily, once, the first time a
// "<set>:<name>" icon is resolved, so every icon site (shape_grid, panels,
// diagram icons, fit findings, icons list) sees installed sets.
func init() { icons.SetRootsFunc(iconSetRoots) }

// installedIconSetsNote is the list_icons description sentence naming installed
// extra sets, built when the tool is registered; empty when none are installed,
// so a default install adds no bytes.
func installedIconSetsNote() string {
	extra := icons.InstalledSets()
	if len(extra) == 0 {
		return ""
	}
	parts := make([]string, len(extra))
	for i, e := range extra {
		parts[i] = fmt.Sprintf("%s (%d)", e.Name, e.Count)
	}
	return "\n\nInstalled sets, also listed by default: " + strings.Join(parts, ", ") + `; use "<set>:<name>".`
}

// installedIconSets is the list_assets icon_sets block: nil when none installed.
func installedIconSets() []icons.SetInfo {
	return icons.InstalledSets()
}
