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
)

// list_assets / `json2pptx list-assets`: browse the installed image packs
// ("<pack>:<name>" references, see internal/imagepack) so an author can pick a
// reference instead of guessing one.

func mcpListAssetsTool() mcp.Tool {
	return mcp.NewTool("list_assets",
		mcp.WithDescription(`List installed image packs, or one pack's images. Use a result's ref ("pack:name") wherever an image path goes. Without pack: {packs[], hint?}. With pack: {pack, count, images[{ref, name, tags, aspect, description, focal_point}]}, optionally filtered to images carrying every tag.`),
		mcp.WithRawOutputSchema(withErrorEnvelope(outputSchemaListAssets)),
		mcp.WithString("pack", mcp.Description("Pack name. Omit to list the installed packs.")),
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
}

// listAssetsResponse answers both shapes: packs when no pack was named,
// pack/count/images when one was.
type listAssetsResponse struct {
	Packs  *[]string         `json:"packs,omitempty"`
	Hint   string            `json:"hint,omitempty"`
	Pack   string            `json:"pack,omitempty"`
	Count  *int              `json:"count,omitempty"`
	Images []listAssetsImage `json:"images,omitempty"`
}

// listAssets is the shared core of the MCP tool and the CLI.
func listAssets(pack string, tags []string) (*listAssetsResponse, error) {
	roots := imagepack.Roots()
	if pack == "" {
		packs := imagepack.Packs(roots)
		if packs == nil {
			packs = []string{}
		}
		resp := &listAssetsResponse{Packs: &packs}
		if len(packs) == 0 {
			resp.Hint = "no image packs installed: put <pack>/manifest.json under a root listed in " + imagepack.EnvAssets + " (default " + defaultAssetsRoot(roots) + ")"
		}
		resp.Hint = joinHint(resp.Hint, skippedPackHints(imagepack.Skipped(roots)))
		return resp, nil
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
	resp, err := listAssets(strings.TrimSpace(pack), tags)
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
	fs.Var(&tags, "tag", "Only images carrying this tag (repeatable: every tag must match)")
	fs.Usage = func() {
		fmt.Fprintf(os.Stderr, "Usage: json2pptx list-assets [<pack>] [--tag <tag>]...\n\n")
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
	if len(tags) > 0 {
		args["tags"] = []string(tags)
	}
	result, err := handleListAssets(context.Background(), mcpRequestWithArgs(args))
	if err != nil {
		return fmt.Errorf("list-assets: %w", err)
	}
	return printMCPResultJSON(result)
}
