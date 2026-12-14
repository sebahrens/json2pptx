package main

import (
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/sebahrens/json2pptx/internal/imagepack"
)

// `json2pptx assets build`: the producer side of image packs. list-assets and
// the "<pack>:<name>" references only consume a pack; this extracts the
// pictures of a deck into one (go-slide-creator-d26lv).

func runAssets() error {
	if len(os.Args) < 2 {
		printAssetsUsage()
		return nil
	}
	subcmd := os.Args[1]
	os.Args = append([]string{os.Args[0]}, os.Args[2:]...)
	switch subcmd {
	case "build":
		return runAssetsBuild()
	case "help", "-h", "--help":
		printAssetsUsage()
		return nil
	default:
		printAssetsUsage()
		return cliInvalidArg("unknown assets subcommand %q", subcmd)
	}
}

func printAssetsUsage() {
	fmt.Fprintf(os.Stderr, `Usage: json2pptx assets <command> [options]

Commands:
  build <deck.pptx> --pack <name>   Extract a deck's pictures into an image pack

Run 'json2pptx assets <command> -h' for command-specific help.
`)
}

func runAssetsBuild() error {
	fs := flag.NewFlagSet("assets build", flag.ContinueOnError)
	source := fs.String("source", "", "The .pptx whose pictures become the pack")
	pack := fs.String("pack", "", "Pack name to write (lower case letters, digits, '-' and '_'; at least 2 characters)")
	meta := fs.String("meta", "", "Optional sidecar JSON keyed by the sha256 of each source picture: {\"<sha256>\": {\"name\", \"tags\", \"focal_point\", \"description\"}}")
	out := fs.String("out", "", "Asset root to write <root>/<pack>/ into (default: the first root of "+imagepack.EnvAssets+")")
	longEdge := fs.Int("long-edge", imagepack.DefaultLongEdge, "Long edge in pixels of each written JPEG (pictures are never enlarged)")
	quality := fs.Int("quality", imagepack.DefaultQuality, "JPEG quality, 1 to 100")
	skipUnlisted := fs.Bool("skip-unlisted", false, "With --meta: skip pictures the sidecar does not name instead of giving them a generated name")
	jsonOut := fs.Bool("json", false, "Output as JSON")
	fs.Usage = cliDefaultUsage(fs, "assets build <deck.pptx> --pack <name> [--meta meta.json] [--out ROOT]",
		"Takes the first raster picture of every slide, applies its crop (a:srcRect), resizes it to --long-edge,\n"+
			"writes it as JPEG and a manifest.json (name, file, tags, focal_point, aspect \"W:H\") that list-assets reads.\n"+
			"Names, tags and focal points come from --meta; an unlisted picture is named img-<first 8 hex of its sha256>.\n"+
			"The deck is untrusted input: only named archive members are read, each under a size cap.")
	if err := cliParse(fs, os.Args[1:]); err != nil {
		return err
	}
	if *source == "" {
		return cliInvalidArg("assets build: --source (or the deck as the first argument) is required")
	}
	root := *out
	if root == "" {
		if roots := imagepack.Roots(); len(roots) > 0 {
			root = roots[0]
		}
	}
	res, err := imagepack.Build(imagepack.BuildOptions{
		Source: *source, Pack: strings.ToLower(strings.TrimSpace(*pack)), Meta: *meta, OutRoot: root,
		LongEdge: *longEdge, Quality: *quality, SkipUnlisted: *skipUnlisted,
	})
	if err != nil {
		return fmt.Errorf("assets build: %w", err)
	}
	if *jsonOut {
		return cliPrintJSON(res)
	}
	fmt.Printf("wrote %d image(s) to %s\n", len(res.Images), res.Dir)
	for _, im := range res.Images {
		fmt.Printf("  %s:%s  slide %d  %dx%d  %s\n", res.Pack, im.Name, im.Slide, im.Width, im.Height, im.Aspect)
	}
	for _, w := range res.Warnings {
		fmt.Fprintf(os.Stderr, "warning: %s\n", w)
	}
	return nil
}
