package slides

import (
	"fmt"

	"github.com/sebahrens/json2pptx/internal/deckinput"
)

// CompileStencil compiles a stencil payload ({stencil: id, values: {...}})
// onto a slide carrying the stencil's native shapes under the slide title.
// The slot schema lives in the template's stencil pack, which the compiler
// cannot see: generation and the fit report check the values against it and
// name the slot (docs/STENCILS.md).
func CompileStencil(in Input) (*deckinput.SlideInput, []SourceLink, error) {
	id := strField(in.Body, "stencil")
	if id == "" {
		return nil, nil, fmt.Errorf("stencil slide is missing its %q id", "stencil")
	}
	slide := &deckinput.SlideInput{SlideType: "content", LayoutID: "blank-title"}
	links := titleLink(slide, in)
	st := &deckinput.StencilInput{ID: id}
	if v, ok := in.Body["values"].(map[string]any); ok {
		st.Values = v
	}
	slide.Stencil = st
	links = append(links,
		SourceLink{RawPath: in.rawSlide() + ".stencil.id", SemanticPath: in.semSlide() + ".stencil"},
		SourceLink{RawPath: in.rawSlide() + ".stencil.values", SemanticPath: in.semSlide() + ".values"},
	)
	links = append(links, applyTakeaway(slide, in)...)
	return slide, links, nil
}
