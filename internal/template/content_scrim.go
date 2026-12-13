package template

import (
	"slices"

	"github.com/sebahrens/json2pptx/internal/types"
)

// A busy layout (artwork or a photograph spread over the page) whose content
// frame cannot be carved to a rectangle the art leaves free gets what a
// designer gives such a page: a panel in the page colour behind the content, so
// the text and exhibits sit on a plain ground instead of on the art
// (go-slide-creator-hnp68).

// ContentScrimAlpha is the opacity of the panel, in 0..1: the art stays faintly
// visible around and through it.
const ContentScrimAlpha = 0.88

// contentScrimPadEMU is the margin of the panel around what it covers: 0.1in.
const contentScrimPadEMU int64 = 91440

// ContentScrim is the panels drawn behind a slide's content, in the order they
// are drawn, with the page colour they carry.
type ContentScrim struct {
	// Panels are the rectangles: one over the body (the content frame, the
	// takeaway band and the source line, plus a pad), and the title box when
	// art lies under its text.
	Panels []ChromeRect
	// Hex is the fill, "#RRGGBB": the colour of the page the layout draws.
	Hex string
	// Body is true when a panel sits under the body: exhibit inks then resolve
	// against Hex. False when only the title (or the bands under a carved
	// frame) got one.
	Body bool
}

// BusyContentLayout reports a layout content slides land on: a blank-title or
// title-only layout (a synthesized "Blank + Title" also carries the base
// layout's title-slide tag), or a content layout that is not a cover, divider
// or closing.
func BusyContentLayout(tags []string) bool {
	if slices.Contains(tags, "blank-title") || slices.Contains(tags, "title-only") {
		return true
	}
	return slices.Contains(tags, "content") && !slices.Contains(tags, "title-slide") &&
		!slices.Contains(tags, "section-header") && !slices.Contains(tags, "closing")
}

// ResolveContentScrim is the scrim a content slide on layout gets, and whether
// it gets one: the layout is busy and a content layout (cover, section and
// closing layouts are exempt), and art lies under what the engine draws. The
// body panel covers the content frame, the takeaway band and the source line
// when the frame holds no carve to a free rectangle; under a carved frame only
// the bands, when art crosses them. A title that art crosses gets a panel of its
// own either way.
func ResolveContentScrim(layout *types.LayoutMetadata, frame ChromeFrame, slideWidth, slideHeight int64) (ContentScrim, bool) {
	if layout == nil || !layout.BusyBackground || !BusyContentLayout(layout.Tags) || slideWidth <= 0 || slideHeight <= 0 {
		return ContentScrim{}, false
	}
	hex := ScrimPageHex(layout)
	if hex == "" {
		return ContentScrim{}, false
	}
	scrim := ContentScrim{Hex: hex}
	bands := bandsUnion(frame)
	switch {
	case !frame.ArtFree && frame.Content.CX > 0 && frame.Content.CY > 0 && artUnder(layout.ArtRegions, frame.Content):
		scrim.Panels = append(scrim.Panels, padRect(unionRect(frame.Content, bands), slideWidth, slideHeight))
		scrim.Body = true
	case !bands.IsZero() && artUnder(layout.ArtRegions, bands):
		scrim.Panels = append(scrim.Panels, padRect(bands, slideWidth, slideHeight))
	}
	if title, ok := titleOverArt(layout); ok {
		scrim.Panels = append(scrim.Panels, padRect(title, slideWidth, slideHeight))
	}
	return scrim, len(scrim.Panels) > 0
}

// bandsUnion is the takeaway band and the source line of a frame that fits, as
// one rectangle (zero when the slide carries neither). A takeaway beside the
// exhibit sits inside the content frame, so only the source line counts then.
func bandsUnion(f ChromeFrame) ChromeRect {
	if !f.Fits {
		return ChromeRect{}
	}
	if f.TakeawayBeside {
		return f.Source
	}
	return unionRect(f.Takeaway, f.Source)
}

// unionRect is the smallest rectangle holding a and b; a zero one is ignored.
func unionRect(a, b ChromeRect) ChromeRect {
	if a.IsZero() {
		return b
	}
	if b.IsZero() {
		return a
	}
	x0, y0 := min(a.X, b.X), min(a.Y, b.Y)
	x1, y1 := max(a.X+a.CX, b.X+b.CX), max(a.Bottom(), b.Bottom())
	return ChromeRect{X: x0, Y: y0, CX: x1 - x0, CY: y1 - y0}
}

// artUnder reports whether any art region overlaps r.
func artUnder(art []types.DecorRegion, r ChromeRect) bool {
	for _, a := range art {
		if overlapArea(r, a) > 0 {
			return true
		}
	}
	return false
}

// padRect grows r by the panel pad, kept inside the slide.
func padRect(r ChromeRect, w, h int64) ChromeRect {
	x0, y0 := max(r.X-contentScrimPadEMU, 0), max(r.Y-contentScrimPadEMU, 0)
	x1, y1 := min(r.X+r.CX+contentScrimPadEMU, w), min(r.Y+r.CY+contentScrimPadEMU, h)
	return ChromeRect{X: x0, Y: y0, CX: x1 - x0, CY: y1 - y0}
}

// titleOverArt is the layout's title box when art crosses it: any art region
// whose overlap with the box is at least the pad wide and high. A title's text
// sits on the first line or two of a wide box, so a share of the box would miss
// a small figure under the text. A picture-filled freeform counts by its
// bounding box, as every art region does.
func titleOverArt(layout *types.LayoutMetadata) (ChromeRect, bool) {
	for _, ph := range layout.Placeholders {
		if ph.Type != types.PlaceholderTitle || ph.Bounds.Width <= 0 || ph.Bounds.Height <= 0 {
			continue
		}
		box := ChromeRect{X: ph.Bounds.X, Y: ph.Bounds.Y, CX: ph.Bounds.Width, CY: ph.Bounds.Height}
		for _, a := range layout.ArtRegions {
			w := min(box.X+box.CX, a.X+a.Width) - max(box.X, a.X)
			h := min(box.Y+box.CY, a.Y+a.Height) - max(box.Y, a.Y)
			if w >= contentScrimPadEMU && h >= contentScrimPadEMU {
				return box, true
			}
		}
		return ChromeRect{}, false
	}
	return ChromeRect{}, false
}

func overlapArea(box ChromeRect, a types.DecorRegion) int64 {
	w := min(box.X+box.CX, a.X+a.Width) - max(box.X, a.X)
	h := min(box.Y+box.CY, a.Y+a.Height) - max(box.Y, a.Y)
	if w <= 0 || h <= 0 {
		return 0
	}
	return w * h
}

// ScrimPageHex is the colour of the page a busy layout draws, "#RRGGBB": its
// solid background when it has one, else the tone that decides the ink on a
// measured gradient or picture page (the darkest tone of a dark page, the
// lightest of a light one), else the theme's page colour (bg1). "" when none of
// them resolves.
func ScrimPageHex(layout *types.LayoutMetadata) string {
	if layout == nil {
		return ""
	}
	if !layout.BackgroundUnknown && layout.BackgroundHex != "" {
		return normaliseHex(layout.BackgroundHex)
	}
	if hex := bandsPageHex(layout.BackgroundBands); hex != "" {
		return hex
	}
	if hex, ok := types.ThemeColorHex("bg1", layout.Theme.Colors, layout.Theme.ColorMap); ok {
		return hex
	}
	return ""
}

// bandsPageHex picks the page colour from measured tones: the darkest dark tone
// when the average tone is dark, the lightest light tone otherwise.
func bandsPageHex(bands []types.BackgroundBand) string {
	if len(bands) == 0 {
		return ""
	}
	var sum float64
	darkest, lightest := "", ""
	for _, b := range bands {
		sum += (hexLuminance(b.Light) + hexLuminance(b.Dark)) / 2
		if darkest == "" || hexLuminance(b.Dark) < hexLuminance(darkest) {
			darkest = b.Dark
		}
		if lightest == "" || hexLuminance(b.Light) > hexLuminance(lightest) {
			lightest = b.Light
		}
	}
	if sum/float64(len(bands)) < 0.5 {
		return normaliseHex(darkest)
	}
	return normaliseHex(lightest)
}

func normaliseHex(hex string) string {
	if hex == "" {
		return ""
	}
	if hex[0] != '#' {
		return "#" + hex
	}
	return hex
}

// WithoutArtCarve is a copy of layout that carries no art regions, so its chrome
// frame is the full frame: the fallback for a slide that does not fit the
// carved one.
func WithoutArtCarve(layout *types.LayoutMetadata) *types.LayoutMetadata {
	if layout == nil || len(layout.ArtRegions) == 0 {
		return layout
	}
	c := *layout
	c.ArtRegions = nil
	return &c
}
