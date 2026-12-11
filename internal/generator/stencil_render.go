package generator

import (
	"fmt"
	"strings"

	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/stencil"
)

// StencilInsert asks for a stencil of the template's stencil pack
// (<template>.stencils.pptx, see docs/STENCILS.md) to be cloned onto a
// slide. The slide's own layout still supplies title, footer and every other
// placeholder; the stencil contributes the native shapes.
type StencilInsert struct {
	// ID names the stencil in the pack.
	ID string
	// Values fills the stencil's slots: decoded JSON, objects as
	// map[string]any and arrays as []any, addressed by slot path
	// ("steps[2].heading" is Values["steps"][2]["heading"]).
	Values map[string]any
}

// stencilState is the per-generation state of stencil rendering.
type stencilState struct {
	pack       *stencil.Pack
	packLoaded bool
	slides     map[int]*stencilSlide
}

// stencilSlide is a rendered stencil waiting to be placed on a slide.
type stencilSlide struct {
	id       string
	rendered *stencil.Rendered
	// mediaFiles maps a picture's content hash to the media file name it was
	// registered under for this slide.
	mediaFiles map[string]string
}

// stencilPack loads the template's stencil pack once per generation.
func (ctx *singlePassContext) stencilPack() (*stencil.Pack, error) {
	if ctx.stencils.packLoaded {
		return ctx.stencils.pack, nil
	}
	pack, err := stencil.LoadTemplatePack(ctx.templatePath)
	if err != nil {
		return nil, err
	}
	ctx.stencils.pack, ctx.stencils.packLoaded = pack, true
	return pack, nil
}

// prepareStencil renders the slide's stencil and registers the pictures it
// carries as media relationships of the slide. The shapes themselves are
// placed by insertStencilShapes once relationship ids are known.
func (ctx *singlePassContext) prepareStencil(slideNum int, ins *StencilInsert) error {
	pack, err := ctx.stencilPack()
	if err != nil {
		return fmt.Errorf("stencil %q: %w", ins.ID, err)
	}
	if pack == nil {
		return fmt.Errorf("stencil %q: template has no stencil pack (expected %s)", ins.ID, stencil.PackPathFor(ctx.templatePath))
	}
	st, ok := pack.Get(ins.ID)
	if !ok {
		return fmt.Errorf("stencil %q is not in the template's stencil pack (available: %s)", ins.ID, strings.Join(pack.IDs(), ", "))
	}
	rendered, err := st.Render(ins.Values)
	if err != nil {
		return err
	}
	slide := &stencilSlide{id: ins.ID, rendered: rendered, mediaFiles: map[string]string{}}
	for _, m := range rendered.Media {
		if _, done := slide.mediaFiles[m.Hash]; done {
			continue
		}
		mediaPath := ctx.media.Allocate(m.Ext, "stencil:"+m.Hash)
		name := pptx.MediaFilename(mediaPath)
		ctx.usedExtensions[m.Ext] = true
		slide.mediaFiles[m.Hash] = name
		// Zero extents: the relationship and the media part are written, but
		// no p:pic is generated; the cloned p:pic shapes reference the rId.
		ctx.slideRelUpdates[slideNum] = append(ctx.slideRelUpdates[slideNum], mediaRel{
			mediaFileName:  name,
			data:           m.Data,
			placeholderIdx: -1,
		})
	}
	if ctx.stencils.slides == nil {
		ctx.stencils.slides = map[int]*stencilSlide{}
	}
	ctx.stencils.slides[slideNum] = slide
	return nil
}

// insertStencilShapes places a slide's rendered stencil shapes into its
// spTree with fresh shape ids and the slide's relationship ids. Slides
// without a stencil are returned unchanged.
func (ctx *singlePassContext) insertStencilShapes(slideNum int, slideData []byte) ([]byte, error) {
	slide, ok := ctx.stencils.slides[slideNum]
	if !ok {
		return slideData, nil
	}
	first := findMaxShapeID(slideData) + 1
	if first < 100 {
		first = 100
	}
	var relErr error
	shapes := slide.rendered.Instantiate(first, func(m stencil.Media) string {
		name := slide.mediaFiles[m.Hash]
		for _, mr := range ctx.slideRelUpdates[slideNum] {
			if mr.mediaFileName == name && mr.relID != "" {
				return mr.relID
			}
		}
		relErr = fmt.Errorf("stencil %q: no relationship allocated for picture %s", slide.id, m.RelID)
		return m.RelID
	})
	if relErr != nil {
		return nil, relErr
	}
	return insertRawShapes(slideData, shapes)
}
