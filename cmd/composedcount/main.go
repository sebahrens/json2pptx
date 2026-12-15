// Command composedcount prints, per DeckSpec file, how many slides are
// composed (regions, a chart with a side panel, a takeaway beside its
// exhibit, an exhibit paired with a text panel) and their share of the deck.
//
//	composedcount runs/*/final-spec.json
//
// Output is one JSON object per file, then a total line. A file may wrap the
// spec as {"spec": {...}}.
package main

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/sebahrens/json2pptx/internal/semantic"
)

type fileReport struct {
	File string `json:"file"`
	semantic.ComposedReport
	Error string `json:"error,omitempty"`
}

func main() {
	var total semantic.ComposedReport
	enc := json.NewEncoder(os.Stdout)
	for _, path := range os.Args[1:] {
		rep := fileReport{File: path}
		data, err := os.ReadFile(path) //nolint:gosec // the caller names the spec files to count
		if err == nil {
			data = unwrapSpec(data)
			spec, diags := semantic.Parse(path, data)
			if spec == nil {
				err = fmt.Errorf("parse: %v", diags)
			} else {
				rep.ComposedReport = semantic.CountComposed(spec)
			}
		}
		if err != nil {
			rep.Error = err.Error()
		}
		total.Slides += rep.Slides
		total.Composed += rep.Composed
		_ = enc.Encode(rep)
	}
	if total.Slides > 0 {
		total.Share = float64(total.Composed) / float64(total.Slides)
	}
	_ = enc.Encode(map[string]any{"file": "TOTAL", "slides": total.Slides, "composed": total.Composed, "share": total.Share})
}

// unwrapSpec returns the DeckSpec inside a {"spec": {...}} wrapper, else the
// input unchanged.
func unwrapSpec(data []byte) []byte {
	var wrapped struct {
		Spec json.RawMessage `json:"spec"`
	}
	if json.Unmarshal(data, &wrapped) == nil && len(wrapped.Spec) > 0 {
		return wrapped.Spec
	}
	return data
}
