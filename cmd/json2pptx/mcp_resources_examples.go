package main

import (
	"context"
	"encoding/base64"
	"fmt"
	"io/fs"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"

	json2pptx "github.com/sebahrens/json2pptx"
)

// Worked example decks (go-slide-creator-hmjpp). Agents were given a call
// sequence and no picture of a good deck: they stretched a one-page memo over a
// slide per paragraph. Two complete DeckSpecs, one from a memo with numbers and
// one from a conceptual memo, ship as resources: the spec to copy and a contact
// sheet of its rendered slides. get_started names them; they cost nothing in
// tools/list because a resource is not a tool.
const exampleURIScheme = "json2pptx://example/"

// workedExample is one shipped example deck.
type workedExample struct {
	name, file, sheet, description string
}

var workedExamples = []workedExample{
	{"numbers", "examples/semantic/worked_numbers_market_case.yaml", "examples/semantic/worked_numbers_market_case.sheet.png",
		"Worked example deck from a memo with numbers (market and performance case): 8 slides, an exhibit beside a what-it-means panel, KPIs, a bridge, a decision. Read the YAML to copy it; read the .png for the rendered contact sheet."},
	{"concepts", "examples/semantic/worked_concepts_operating_model.yaml", "examples/semantic/worked_concepts_operating_model.sheet.png",
		"Worked example deck from a conceptual memo (operating model and governance): 9 slides, pillars, org chart, RACI, heatmap beside its meaning, roadmap, decisions. Read the YAML to copy it; read the .png for the rendered contact sheet."},
}

func registerWorkedExampleResources(s *server.MCPServer) {
	for _, ex := range workedExamples {
		ex := ex
		s.AddResource(
			mcp.NewResource(exampleURIScheme+ex.name, "Worked example: "+ex.name,
				mcp.WithResourceDescription(ex.description),
				mcp.WithMIMEType("application/yaml"),
			),
			func(ctx context.Context, _ mcp.ReadResourceRequest) ([]mcp.ResourceContents, error) {
				c, err := serveExample(ctx, ex.name)
				return []mcp.ResourceContents{c}, err
			},
		)
		s.AddResource(
			mcp.NewResource(exampleURIScheme+ex.name+".png", "Worked example sheet: "+ex.name,
				mcp.WithResourceDescription("Contact sheet (PNG) of the rendered slides of the "+ex.name+" worked example on midnight-blue."),
				mcp.WithMIMEType("image/png"),
			),
			func(ctx context.Context, _ mcp.ReadResourceRequest) ([]mcp.ResourceContents, error) {
				c, err := serveExampleSheet(ctx, ex.name)
				return []mcp.ResourceContents{c}, err
			},
		)
	}
}

func exampleNamed(name string) (workedExample, error) {
	for _, ex := range workedExamples {
		if ex.name == name {
			return ex, nil
		}
	}
	return workedExample{}, fmt.Errorf("no worked example %q", name)
}

// serveExample returns the example's DeckSpec YAML.
func serveExample(_ context.Context, name string) (mcp.ResourceContents, error) {
	ex, err := exampleNamed(name)
	if err != nil {
		return nil, err
	}
	data, err := fs.ReadFile(json2pptx.SkillReferences(), ex.file)
	if err != nil {
		return nil, fmt.Errorf("worked example %q: %w", name, err)
	}
	return mcp.TextResourceContents{URI: exampleURIScheme + name, MIMEType: "application/yaml", Text: string(data)}, nil
}

// serveExampleSheet returns the example's contact sheet as a PNG blob.
func serveExampleSheet(_ context.Context, name string) (mcp.ResourceContents, error) {
	ex, err := exampleNamed(name)
	if err != nil {
		return nil, err
	}
	data, err := fs.ReadFile(json2pptx.SkillReferences(), ex.sheet)
	if err != nil {
		return nil, fmt.Errorf("worked example sheet %q: %w", name, err)
	}
	return mcp.BlobResourceContents{URI: exampleURIScheme + name + ".png", MIMEType: "image/png", Blob: base64.StdEncoding.EncodeToString(data)}, nil
}
