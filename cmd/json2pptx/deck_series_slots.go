package main

import (
	"encoding/json"

	"github.com/sebahrens/json2pptx/internal/generator"
	"github.com/sebahrens/json2pptx/internal/types"
)

// deckSeriesSlots reads the series names of every chart the deck authors
// (placeholder charts, shape-grid cells and pattern parameters alike) and pins
// each name that recurs to one palette slot (go-slide-creator-th1xq). nil when
// no series name recurs.
func deckSeriesSlots(slides []SlideInput) *generator.DeckSeriesSlots {
	var charts [][]string
	for i := range slides {
		raw, err := json.Marshal(slides[i])
		if err != nil {
			continue
		}
		var decoded any
		if json.Unmarshal(raw, &decoded) != nil {
			continue
		}
		generator.CollectSeriesNames(decoded, &charts)
	}
	return generator.NewDeckSeriesSlots(charts)
}

// applyDeckSeriesSlots sets the deck slots on the slide's placeholder charts.
func applyDeckSeriesSlots(spec *generator.SlideSpec, slots *generator.DeckSeriesSlots) {
	if slots == nil {
		return
	}
	for i := range spec.Content {
		if diagram, ok := spec.Content[i].Value.(*types.DiagramSpec); ok {
			spec.Content[i].Value = slots.Apply(diagram)
		}
	}
}
