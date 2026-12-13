package template

import (
	"strings"

	"github.com/sebahrens/json2pptx/internal/types"
)

// layoutPictureRegions returns the pictures and picture-filled shapes a layout
// draws, plus its master's when the layout shows them: the artwork a drawn
// pattern must not land on, whether or not the layout reads as busy
// (go-slide-creator-wqlq5).
func layoutPictureRegions(reader *Reader, layoutID string, layoutData []byte, showMasterShapes string) []types.DecorRegion {
	art, err := parseArtRegions(layoutData, "layout")
	if err != nil {
		return nil
	}
	if showMasterShapes == "0" || strings.EqualFold(showMasterShapes, "false") {
		return art
	}
	masterPath, _, relErr := resolveLayoutRelationships(reader, layoutID)
	if relErr != nil || masterPath == "" {
		return art
	}
	masterData, readErr := reader.ReadFile(masterPath)
	if readErr != nil {
		return art
	}
	if m, merr := parseArtRegions(masterData, "master"); merr == nil {
		art = append(art, m...)
	}
	return art
}
