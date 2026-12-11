package generator

import (
	"fmt"
)

// TableCellOverflowWarning describes a single table cell whose measured text
// height exceeds the declared row height.
type TableCellOverflowWarning struct {
	SlideIndex  int   // 0-based slide index
	Row         int   // 0-based row index (0 = header)
	Col         int   // 0-based column index
	DeclaredEMU int64 // Row height in EMU
	MeasuredEMU int64 // Required text height in EMU
}

// WarnStyleCollision returns a warning message when both header_background and
// style_id are explicitly set on the same table. The two properties have
// overlapping scope — style_id controls the header row appearance via
// firstRow banding, but an explicit header_background overrides it. Authors
// who set both likely expect one to take precedence, which leads to surprises.
//
// headerBGExplicit and styleIDExplicit indicate whether each field was present
// in the authored JSON (not just defaulted). slideIdx is 0-based.
func WarnStyleCollision(slideIdx int, headerBGExplicit, styleIDExplicit bool) string {
	if headerBGExplicit && styleIDExplicit {
		return fmt.Sprintf("slide %d: table has both header_background and style_id explicitly set; "+
			"header_background overrides the table style's header row appearance",
			slideIdx+1)
	}
	return ""
}
