package main

import (
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"strings"
	"sync"
)

// exampleFiles holds one examples/<type>.json per diagram type:
// {"description": ..., "minimal": ..., "realistic": ...}.
//
//go:embed examples/*.json
var exampleFiles embed.FS

var (
	exampleSchemas     map[string]diagramSchema
	exampleSchemasOnce sync.Once
)

// loadExampleSchemas parses the embedded example files once.
func loadExampleSchemas() map[string]diagramSchema {
	exampleSchemasOnce.Do(func() {
		exampleSchemas = map[string]diagramSchema{}
		entries, err := fs.ReadDir(exampleFiles, "examples")
		if err != nil {
			panic(err)
		}
		for _, e := range entries {
			data, err := exampleFiles.ReadFile("examples/" + e.Name())
			if err != nil {
				panic(err)
			}
			var f struct {
				Description string `json:"description"`
				Minimal     any    `json:"minimal"`
				Realistic   any    `json:"realistic"`
			}
			if err := json.Unmarshal(data, &f); err != nil {
				panic(fmt.Sprintf("examples/%s: %v", e.Name(), err))
			}
			exampleSchemas[strings.TrimSuffix(e.Name(), ".json")] = diagramSchema{
				description: f.Description,
				minimal:     f.Minimal,
				realistic:   f.Realistic,
			}
		}
	})
	return exampleSchemas
}

// getSchemaForType returns a human-readable schema with example for known types.
func getSchemaForType(typ string) diagramSchema {
	if s, ok := loadExampleSchemas()[typ]; ok {
		return s
	}
	return diagramSchema{
		description: fmt.Sprintf("Diagram type %q. Use validate_diagram to check your data format.", typ),
	}
}
