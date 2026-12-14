package layoutpreview

import (
	"fmt"

	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/types"
)

// ParseLayouts reads a template's layouts the way the generator resolves them:
// placeholders carry their portable ids (title, body, body_2, ...) instead of
// the designer's raw shape names. SampleContent addresses placeholders by the
// id it finds here, and the generator looks that id up in the normalised
// layout, so a preview built from raw names misses every slot ("placeholder
// not found in layout") and renders titles only (go-slide-creator-oll2b).
func ParseLayouts(reader *template.Reader) ([]types.LayoutMetadata, error) {
	layouts, err := template.ParseLayouts(reader)
	if err != nil {
		return nil, err
	}
	if _, err := template.NormalizeLayoutFiles(reader, layouts); err != nil {
		return nil, fmt.Errorf("normalize layouts: %w", err)
	}
	return layouts, nil
}
