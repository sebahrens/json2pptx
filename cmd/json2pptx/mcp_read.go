package main

import (
	"context"
	"fmt"
	"os"

	"github.com/mark3labs/mcp-go/mcp"

	"github.com/sebahrens/json2pptx/internal/api"
	"github.com/sebahrens/json2pptx/internal/pptxread"
)

func mcpReadPresentationTool() mcp.Tool {
	return mcp.NewTool("read_presentation",
		mcp.WithDescription(`Read a PPTX file and return its content as structured JSON. Best-effort extraction of placeholders, shapes (including connectors and shapes inside groups), pictures (photos and the SVG charts, diagrams and icons the engine embeds), tables, and speaker notes — entirely deterministic, no LibreOffice dependency. Text includes field runs (slide numbers, dates) and the rendition of mc:AlternateContent a reader shows; hyperlink targets are reported per placeholder / shape / picture.

Use this tool to introspect what generate_presentation actually produced: verify text placement, check which placeholders were populated, detect silent trimming, and confirm idempotency.

Response shape: {slide_count, slides: [{index, layout_id, placeholders: [{id, type, text, hyperlinks, bounds}], shapes: [{name, geometry, connector, text, hyperlinks, bounds}], pictures: [{name, alt_text, media, content_type, svg_media, hyperlinks, bounds}], tables: [{name, rows, cols, headers, data, bounds}], speaker_notes}]}`),
		mcp.WithString("pptx_path",
			mcp.Description("Path to the PPTX file to read."),
			mcp.Required(),
		),
		mcp.WithNumber("slide_index",
			mcp.Description("Extract a single slide by 0-based index. Omit to read all slides."),
		),
		mcp.WithRawOutputSchema(withErrorEnvelope(outputSchemaReadPresentation)),
	)
}

func handleReadPresentation(_ context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	pptxPath, err := request.RequireString("pptx_path")
	if err != nil {
		return argRequired(request, "read_presentation", "pptx_path", "string", "/tmp/out/deck.pptx", nil), nil
	}

	if err := api.ValidatePptxPath(pptxPath); err != nil {
		return argInvalidValue("read_presentation", "INVALID_PATH", "pptx_path", err.Error(), "string", "/tmp/out/deck.pptx", nil), nil
	}

	if _, err := os.Stat(pptxPath); os.IsNotExist(err) {
		return mcpFileNotFoundError("read_presentation", "pptx_path", pptxPath), nil
	}

	pres, err := pptxread.ReadFile(pptxPath)
	if err != nil {
		return mcpReadFailedError(pptxPath, err), nil
	}

	// Filter to a single slide if requested.
	if v, ok := request.GetArguments()["slide_index"].(float64); ok {
		idx := int(v)
		if idx < 0 || idx >= len(pres.Slides) {
			return mcpInvalidSlideIndexError(idx, len(pres.Slides)), nil
		}
		pres.Slides = []pptxread.Slide{pres.Slides[idx]}
	}

	ctx := context.Background()
	return mcpOK(ctx, pres)
}

// mcpOK marshals v as a successful tool result. A marshal failure is reported
// as an INTERNAL tool error (never a protocol error): the tail every handler
// without a retry hint used to spell out itself.
func mcpOK(ctx context.Context, v any) (*mcp.CallToolResult, error) {
	res, err := api.MCPSuccessResult(ctx, v)
	if err != nil {
		return api.MCPSimpleError("INTERNAL", fmt.Sprintf("failed to marshal response: %v", err)), nil
	}
	return res, nil
}
