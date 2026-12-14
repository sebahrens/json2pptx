package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/mark3labs/mcp-go/mcp"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
	"github.com/sebahrens/json2pptx/internal/imagepack"
	"github.com/sebahrens/json2pptx/internal/types"
	"github.com/sebahrens/json2pptx/svggen/icons"
)

// list_assets / `json2pptx list-assets`: browse the installed image packs
// ("<pack>:<name>" references, see internal/imagepack) so an author can pick a
// reference instead of guessing one.

func mcpListAssetsTool() mcp.Tool {
	return mcp.NewTool("list_assets",
		mcp.WithDescription(`List installed image packs, or one pack's images. Use a ref ("pack:name") wherever an image path goes. No pack: {packs[], hint?}. With pack: {pack, count, images[{ref, name, tags, aspect, description, focal_point}]}, filtered by tags; with aspect, least-cropped first plus discard_pct.`),
		mcp.WithRawOutputSchema(withErrorEnvelope(outputSchemaListAssets)),
		mcp.WithString("pack", mcp.Description("Pack name. Omit to list the installed packs.")),
		mcp.WithString("aspect", mcp.Description("Slot W:H or ratio.")),
		mcp.WithArray("tags", mcp.Description("Only images carrying every tag (case-insensitive)."), mcp.WithStringItems()),
	)
}

// listAssetsImage is one image of a pack. File stays server-side.
type listAssetsImage struct {
	Ref         string                 `json:"ref"`
	Name        string                 `json:"name"`
	Tags        []string               `json:"tags,omitempty"`
	Aspect      string                 `json:"aspect,omitempty"`
	Description string                 `json:"description,omitempty"`
	FocalPoint  *types.ImageFocalPoint `json:"focal_point,omitempty"`
	DiscardPct  *int                   `json:"discard_pct,omitempty"`
}

// listAssetsResponse answers both shapes: packs when no pack was named,
// pack/count/images when one was.
type listAssetsResponse struct {
	Packs  *[]string         `json:"packs,omitempty"`
	Hint   string            `json:"hint,omitempty"`
	Pack   string            `json:"pack,omitempty"`
	Count  *int              `json:"count,omitempty"`
	Images []listAssetsImage `json:"images,omitempty"`
	// IconSets lists installed extra icon sets (JSON2PPTX_ICONS), present only
	// without a pack and only when one is installed.
	IconSets []icons.SetInfo `json:"icon_sets,omitempty"`
}

// listAssets is the shared core of the MCP tool and the CLI.
func listAssets(pack string, tags []string, aspect string) (*listAssetsResponse, error) {
	roots := imagepack.Roots()
	if pack == "" {
		packs := imagepack.Packs(roots)
		if packs == nil {
			packs = []string{}
		}
		resp := &listAssetsResponse{Packs: &packs, IconSets: installedIconSets()}
		if len(packs) == 0 {
			resp.Hint = "no image packs installed: put <pack>/manifest.json under a root listed in " + imagepack.EnvAssets + " (default " + defaultAssetsRoot(roots) + ")"
		}
		resp.Hint = joinHint(resp.Hint, skippedPackHints(imagepack.Skipped(roots)))
		return resp, nil
	}
	if aspect != "" {
		return listAssetsForSlot(pack, tags, aspect, roots)
	}
	entries, issues, err := imagepack.ListWithIssues(pack, tags, roots)
	if err != nil {
		return nil, err
	}
	n := len(entries)
	resp := &listAssetsResponse{Pack: pack, Count: &n, Images: make([]listAssetsImage, n), Hint: joinHint("", issues)}
	for i, e := range entries {
		resp.Images[i] = listAssetsImage{
			Ref: pack + ":" + e.Name, Name: e.Name, Tags: e.Tags,
			Aspect: e.Aspect, Description: e.Description, FocalPoint: e.FocalPoint,
		}
	}
	return resp, nil
}

// listAssetsForSlot answers "which image fits this picture slot": the pack's
// images ordered by how little a cover fit crops them for a slot of the given
// aspect ("W:H" or width/height), each with discard_pct (-1 when the image's
// aspect is unknown, listed last).
func listAssetsForSlot(pack string, tags []string, aspect string, roots []string) (*listAssetsResponse, error) {
	box, ok := imagepack.ParseAspect(aspect)
	if !ok {
		return nil, fmt.Errorf("aspect %q must be \"W:H\" (16:9) or a width/height number (1.78)", aspect)
	}
	fits, issues, err := imagepack.RankFor(pack, tags, box, roots)
	if err != nil {
		return nil, err
	}
	n := len(fits)
	resp := &listAssetsResponse{Pack: pack, Count: &n, Images: make([]listAssetsImage, n), Hint: joinHint("", issues)}
	for i, f := range fits {
		e, d := f.Entry, f.DiscardPct
		resp.Images[i] = listAssetsImage{
			Ref: f.Ref(), Name: e.Name, Tags: e.Tags, Aspect: e.Aspect,
			Description: e.Description, FocalPoint: e.FocalPoint, DiscardPct: &d,
		}
	}
	return resp, nil
}

// skippedPackHints names directories that hold a manifest but cannot be packs.
func skippedPackHints(skipped []imagepack.SkippedDir) []string {
	out := make([]string, 0, len(skipped))
	for _, d := range skipped {
		out = append(out, fmt.Sprintf("directory %q skipped: %s", d.Dir, d.Reason))
	}
	return out
}

// maxHintIssues bounds how many manifest problems one hint spells out.
const maxHintIssues = 8

// joinHint appends issues to a hint, naming how many were left out.
func joinHint(hint string, issues []string) string {
	if len(issues) > maxHintIssues {
		issues = append(issues[:maxHintIssues:maxHintIssues], fmt.Sprintf("and %d more", len(issues)-maxHintIssues))
	}
	for _, is := range issues {
		if hint != "" {
			hint += "; "
		}
		hint += is
	}
	return hint
}

func handleListAssets(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	pack, _ := request.GetArguments()["pack"].(string)
	var tags []string
	if res := decodeOptionalArg(request, "list_assets", "tags", &tags, "array of strings", []string{"photo"}); res != nil {
		return res, nil
	}
	aspect, _ := request.GetArguments()["aspect"].(string)
	resp, err := listAssets(strings.TrimSpace(pack), tags, strings.TrimSpace(aspect))
	if err != nil {
		return argInvalidValue("list_assets", string(diagnostics.CodeInvalidParameter), "pack", err.Error(), "string", "photos", nil), nil
	}
	return mcpOK(ctx, resp)
}

// stringListFlag collects a repeatable string flag.
type stringListFlag []string

func (s *stringListFlag) String() string     { return strings.Join(*s, ",") }
func (s *stringListFlag) Set(v string) error { *s = append(*s, v); return nil }

// defaultAssetsRoot names the first resolved pack root for help text, so the
// message prints the real per-OS path instead of a literal.
func defaultAssetsRoot(roots []string) string {
	if len(roots) == 0 {
		return "none resolvable"
	}
	return roots[0]
}

// runListAssets implements the "list-assets" CLI subcommand, the counterpart
// to the list_assets MCP tool.
func runListAssets() error {
	fs := flag.NewFlagSet("list-assets", flag.ContinueOnError)
	var tags stringListFlag
	aspect := fs.String("aspect", "", "Slot aspect \"W:H\" or width/height: sort by cover crop and show discard_pct")
	fs.Var(&tags, "tag", "Only images carrying this tag (repeatable: every tag must match)")
	fs.Usage = func() {
		fmt.Fprintf(os.Stderr, "Usage: json2pptx list-assets [<pack>] [--tag <tag>]... [--aspect W:H]\n\n")
		fmt.Fprintf(os.Stderr, "Lists the installed image packs, or one pack's images with their\n")
		fmt.Fprintf(os.Stderr, "\"<pack>:<name>\" references. Packs live under the roots in\n")
		fmt.Fprintf(os.Stderr, "%s, or assets.roots of the config file (default %s).\n\n", imagepack.EnvAssets, defaultAssetsRoot(imagepack.Roots()))
		printDoubleDashUsage(fs)
	}
	if err := cliParse(fs, os.Args[1:]); err != nil {
		return err
	}
	args := map[string]any{}
	if fs.NArg() > 0 {
		args["pack"] = fs.Arg(0)
	}
	if *aspect != "" {
		args["aspect"] = *aspect
	}
	if len(tags) > 0 {
		args["tags"] = []string(tags)
	}
	result, err := handleListAssets(context.Background(), mcpRequestWithArgs(args))
	if err != nil {
		return fmt.Errorf("list-assets: %w", err)
	}
	return printMCPResultJSON(result)
}
