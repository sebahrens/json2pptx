package generator

import (
	"github.com/sebahrens/json2pptx/internal/types"
)

// PhotoScrim describes a picture that fills the page behind a slide's native
// text, and the scrim band already drawn over part of it.
type PhotoScrim struct {
	Picture types.BoundingBox // the picture's frame
	Band    types.BoundingBox // the part of it already under the dark band
}

// The scrim text is set on: black at this opacity reads at 15:1 or better
// against white ink even over a white picture pixel, so the proof does not
// depend on what the photo shows (go-slide-creator-wco0r).
const (
	photoScrimColor = "#000000"
	photoScrimAlpha = 0.85
	photoScrimInk   = `<a:solidFill><a:srgbClr val="FFFFFF"/></a:solidFill>`
	photoScrimPad   = int64(91440)
)

// inkTextOnHeroPhoto sets every populated placeholder that lies on the slide's
// full-page picture in white on the scrim: inside the band the picture already
// carries, else on a panel of the same black drawn under it. The template's own
// ink was chosen against its page, not the photo. The shapes join excluded, so
// the canvas contrast passes leave them alone.
func (ctx *singlePassContext) inkTextOnHeroPhoto(slide *slideXML, spec SlideSpec, slideIndex int, excluded map[int]bool) {
	hero := spec.PhotoScrim
	if hero == nil {
		return
	}
	shapes := slide.CommonSlideData.ShapeTree.Shapes
	resolver := newPlaceholderResolver(shapes, spec.LayoutID)
	for _, item := range spec.Content {
		if item.Type == ContentImage || item.Type == ContentDiagram || item.Type == ContentTable || !contentItemHasText(item) {
			continue
		}
		index, _, found := resolver.ResolveWithFallback(item.PlaceholderID)
		if !found || !shapeHasText(&shapes[index]) || excluded[index] {
			continue
		}
		frame := getPlaceholderBounds(&shapes[index], nil)
		if !boxesOverlap(frame, hero.Picture) {
			continue
		}
		setShapeRunFill(&shapes[index], photoScrimInk)
		excluded[index] = true
		if panel, ok := hero.panelUnder(frame); ok {
			ctx.addTextScrim(slideIndex+ctx.calculateStartingSlideNum(), textScrim{bounds: panel, hex: photoScrimColor, alpha: photoScrimAlpha})
		}
	}
}

// panelUnder is the black panel a text frame needs outside the band: the
// frame's rows across the picture (from the picture's top edge when the frame
// sits near it), stopping where the band begins so the two never double up. ok
// is false when the band already holds the whole frame.
func (s PhotoScrim) panelUnder(frame types.BoundingBox) (types.BoundingBox, bool) {
	b, p := s.Band, s.Picture
	if frame.X >= b.X && frame.Y >= b.Y && frame.X+frame.Width <= b.X+b.Width && frame.Y+frame.Height <= b.Y+b.Height {
		return types.BoundingBox{}, false
	}
	x0, x1 := p.X, p.X+p.Width
	y0, y1 := max(frame.Y-photoScrimPad, p.Y), min(frame.Y+frame.Height+photoScrimPad, p.Y+p.Height)
	if frame.Y-p.Y < p.Height/5 {
		y0 = p.Y
	}
	switch {
	case b.Width < p.Width: // a side band: the panel starts where it ends
		if b.Y < y1 && y0 < b.Y+b.Height {
			x0 = max(x0, b.X+b.Width)
		}
	case b.Y <= p.Y: // a top band
		y0 = max(y0, b.Y+b.Height)
	default: // a bottom band
		y1 = min(y1, b.Y)
	}
	if x1 <= x0 || y1 <= y0 {
		return types.BoundingBox{}, false
	}
	return types.BoundingBox{X: x0, Y: y0, Width: x1 - x0, Height: y1 - y0}, true
}

// setShapeRunFill gives every run of the shape the fill.
func setShapeRunFill(shape *shapeXML, fill string) {
	if shape.TextBody == nil {
		return
	}
	for i := range shape.TextBody.Paragraphs {
		para := &shape.TextBody.Paragraphs[i]
		for j := range para.Runs {
			run := &para.Runs[j]
			if run.RunProperties == nil {
				run.RunProperties = &runPropertiesXML{}
			}
			run.RunProperties.Inner = withRunFill(run.RunProperties.Inner, fill)
		}
	}
}
