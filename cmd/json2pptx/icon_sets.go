package main

import (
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
