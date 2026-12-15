package generator

import (
	"log/slog"

	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/utils"
)

// getFirstBulletLevelForLayout returns the first bullet level for a given layout.
// This is determined by parsing the slide master's bodyStyle to find the first
// level that doesn't have buNone (bullets disabled).
// Returns 0 as the default if no master bullet info can be found.
func (ctx *singlePassContext) getFirstBulletLevelForLayout(layoutID string) int {
	// Handle nil template reader (e.g., in tests)
	if ctx.templateReader == nil {
		slog.Debug("getFirstBulletLevelForLayout: nil templateReader, returning 0", slog.String("layout_id", layoutID))
		return 0
	}

	// Find the master path for this layout (synthetic layouts resolve through
	// their synthetic rels).
	masterPath := ctx.masterPathForLayout(layoutID)
	if masterPath == "" {
		slog.Debug("getFirstBulletLevelForLayout: no master path found, returning 0",
			slog.String("layout_id", layoutID))
		return 0 // Default to level 0
	}

	// Check cache
	if level, ok := ctx.masterBulletLevelCache[masterPath]; ok {
		slog.Debug("getFirstBulletLevelForLayout: cached level",
			slog.String("layout_id", layoutID),
			slog.String("master_path", masterPath),
			slog.Int("level", level))
		return level
	}

	// Load and parse the master
	masterData, err := utils.ReadFileFromZipIndex(ctx.templateIndex, masterPath)
	if err != nil {
		slog.Debug("getFirstBulletLevelForLayout: failed to read master, returning 0",
			slog.String("layout_id", layoutID),
			slog.String("master_path", masterPath),
			slog.String("error", err.Error()))
		ctx.masterBulletLevelCache[masterPath] = 0
		return 0
	}

	bulletLevel := template.FirstBulletLevel(masterData)
	slog.Debug("getFirstBulletLevelForLayout: found bullet level from master",
		slog.String("layout_id", layoutID),
		slog.String("master_path", masterPath),
		slog.Int("bullet_level", bulletLevel))
	if bulletLevel < 0 {
		bulletLevel = 0 // Default to level 0 if no bullet level found
	}

	ctx.masterBulletLevelCache[masterPath] = bulletLevel
	return bulletLevel
}

// masterBulletsForLayout returns the bullet-drawing bodyStyle levels of the
// layout's slide master, or nil when the master cannot be read.
func (ctx *singlePassContext) masterBulletsForLayout(layoutID string) map[int]template.MasterBulletLevel {
	if ctx.templateReader == nil {
		return nil
	}
	masterPath := ctx.masterPathForLayout(layoutID)
	if masterPath == "" {
		return nil
	}
	if levels, ok := ctx.masterBulletsCache[masterPath]; ok {
		return levels
	}
	masterData, err := utils.ReadFileFromZipIndex(ctx.templateIndex, masterPath)
	if err != nil {
		ctx.masterBulletsCache[masterPath] = nil
		return nil
	}
	levels := template.MasterBulletLevels(masterData)
	if levels == nil {
		levels = map[int]template.MasterBulletLevel{}
	}
	ctx.masterBulletsCache[masterPath] = levels
	return levels
}
