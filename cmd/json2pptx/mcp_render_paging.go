package main

import (
	"fmt"

	"github.com/mark3labs/mcp-go/mcp"

	"github.com/sebahrens/json2pptx/internal/api"
	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/render"
)

// Hosts take about 8 images and 7 MiB from one tool result and replace every
// image with "[image omitted]" past that, so an agent that renders a long deck
// in one call sees none of it (go-slide-creator-r2g5g). A result therefore
// holds at most thumbnailPageImages image blocks and thumbnailPageBytes of
// image data (raw bytes; base64 adds a third, which the budget leaves room
// for); the slides left over are listed in "remaining" and reachable through
// next_tool_call with slide_indices. A caller that sets max_slides chose its
// own size and gets no image-count cap.
const (
	thumbnailPageImages = 8
	thumbnailPageBytes  = 5 << 20
)

// thumbnailPage tracks one render_deck_thumbnails result against the page limit.
type thumbnailPage struct {
	maxImages int // 0: the caller set max_slides, so no cap on the image count
	images    int
	bytes     int
	left      []int // slides of this result the page did not deliver
	deck      *render.DeckResult
	explicit  bool // the caller set max_slides
	density   any  // the caller's density, carried to the next page
}

func newThumbnailPage(request mcp.CallToolRequest, deck *render.DeckResult) *thumbnailPage {
	args := request.GetArguments()
	_, explicit := args["max_slides"]
	p := &thumbnailPage{deck: deck, explicit: explicit, density: args["density"]}
	if !explicit {
		p.maxImages = thumbnailPageImages
	}
	return p
}

// full reports whether another image block would pass the page limit.
func (p *thumbnailPage) full() bool {
	return (p.maxImages > 0 && p.images >= p.maxImages) || p.bytes >= thumbnailPageBytes
}

// add counts one delivered image block.
func (p *thumbnailPage) add(img api.MCPImage) {
	p.images++
	p.bytes += len(img.Data)
}

// defer_ records a slide the page leaves for the next call.
func (p *thumbnailPage) defer_(index int) { p.left = append(p.left, index) }

// remaining is every slide the caller asked for and this result did not carry:
// the ones the page deferred, plus those the render itself cut off (the 50-slide
// default prefix) when the caller did not choose that cut with max_slides.
func (p *thumbnailPage) remaining() []int {
	out := append([]int(nil), p.left...)
	if p.explicit || p.deck == nil || len(p.deck.Selected) > 0 {
		return out
	}
	// A full-deck render: every slide past the ones the render held.
	for i := len(p.deck.Slides); i < p.deck.SlideCount; i++ {
		out = append(out, i)
	}
	return out
}

// finish records the page's leftovers on the response.
func (p *thumbnailPage) finish(resp *renderedDeckThumbnailsResponse) {
	if rest := p.remaining(); len(rest) > 0 {
		resp.Remaining = rest
		resp.Truncated = true
		resp.PageNote = fmt.Sprintf("This result carries %d of %d requested slides; slide_indices %v (0-based) were omitted. Call next_tool_call to fetch them.", len(resp.Slides), len(resp.Slides)+len(rest), rest)
	}
}

// nextPage points next_tool_call at the next page of remaining slides, in place
// of the review step, which waits until every slide has been looked at.
func (p *thumbnailPage) nextPage(resp *renderedDeckThumbnailsResponse, pptxPath string) {
	if len(resp.Remaining) == 0 {
		return
	}
	// Every remaining slide, not one page of them: a call with slide_indices
	// selects exactly those slides, so the page after the next is reachable only
	// when this call's list still names it (go-slide-creator-u72z5). The next
	// call delivers its first page and defers the rest again.
	args := map[string]any{"pptx_path": pptxPath, "slide_indices": resp.Remaining}
	if p.density != nil {
		args["density"] = p.density
	}
	resp.NextToolCall = &patterns.ToolCallSuggestion{Tool: "render_deck_thumbnails", ArgsTemplate: args}
}
