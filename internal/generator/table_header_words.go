package generator

import (
	"strings"

	"github.com/sebahrens/json2pptx/internal/textfit"
)

// headerWordFloor is the smallest header size, in hundredths of a point, a
// header is stepped down to so that its words stay whole.
const headerWordFloor = 800

// headerWordCapFor returns the header size at which no header word is wider
// than its column's text area, or 0 when the header already fits at the size
// it is drawn in. A word is never allowed to break across lines: the column
// widths are fixed by now (authored, content-sized or grown), so the header
// type steps down instead (go-slide-creator-fasjy).
func headerWordCapFor(headers []string, colWidths []int64, config TableRenderConfig) int {
	drawn := headerFontSize(config, config.DefaultSize)
	font := tableMeasureFont([]string{config.DefaultFont})
	fits := func(size int) bool {
		for i, h := range headers {
			if i >= len(colWidths) {
				break
			}
			for _, word := range strings.Fields(h) {
				w, err := textfit.MeasureStyledLineWidth(word, font, float64(size)/100, true)
				if err != nil {
					return true
				}
				if w*103/100 > colWidths[i]-2*tableCellSideInset {
					return false
				}
			}
		}
		return true
	}
	size := drawn
	for size > headerWordFloor && !fits(size) {
		size -= 100
	}
	if size >= drawn {
		return 0
	}
	return size
}
