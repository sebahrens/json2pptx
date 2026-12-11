package deckplan

// StencilHint names a stencil of the planned template's pack whose kind hint
// matches the brief or a planned slide (docs/STENCILS.md). A plan carries it
// only when plan_deck is given a template with a stencil pack; the agent
// reads the slot schema with show_stencil and authors a stencil slide.
type StencilHint struct {
	ID          string `json:"id"`
	Kind        string `json:"kind"`
	Description string `json:"description,omitempty"`
	// Slides are the 0-based planned slides whose pattern or kind matches.
	Slides []int `json:"slides,omitempty"`
}
