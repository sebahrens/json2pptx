package template

import (
	"bytes"
	"fmt"
	"regexp"

	"github.com/sebahrens/json2pptx/internal/types"
)

// A title placed low on the page (a LibreOffice theme's title under its
// header artwork) leaves a strip too short for any exhibit: a title starting
// below lowTitleTopPct of the slide height and ending below
// lowTitleBottomPct moves to liftedTitleTopPct on the synthesized
// Blank + Title, which exists only to carry engine-drawn content.
const (
	lowTitleTopPct    = 15
	lowTitleBottomPct = 35
	liftedTitleTopPct = 5
)

// liftedTitleBounds is where the title of a canvas synthesized from
// baseLayoutID goes, and false when the base title leaves room as it is.
func liftedTitleBounds(title types.BoundingBox, layouts []types.LayoutMetadata, baseLayoutID string) (types.BoundingBox, bool) {
	for i := range layouts {
		if layouts[i].ID != baseLayoutID {
			continue
		}
		sh := layouts[i].SlideHeight
		if sh <= 0 || title.Height <= 0 ||
			title.Y*100 <= sh*lowTitleTopPct || (title.Y+title.Height)*100 <= sh*lowTitleBottomPct {
			return title, false
		}
		title.Y = sh * liftedTitleTopPct / 100
		return title, true
	}
	return title, false
}

var (
	titlePhRE = regexp.MustCompile(`<p:ph\b[^>]*\btype="(?:title|ctrTitle)"`)
	offRE     = regexp.MustCompile(`<a:off\b[^>]*/>`)
)

// moveTitle rewrites the offset of the layout XML's title shape to bounds. It
// reports false when the title has no transform of its own.
func moveTitle(raw []byte, bounds types.BoundingBox) ([]byte, bool) {
	ph := titlePhRE.FindIndex(raw)
	if ph == nil {
		return raw, false
	}
	end := bytes.Index(raw[ph[1]:], []byte("</p:sp>"))
	if end < 0 {
		return raw, false
	}
	off := offRE.FindIndex(raw[ph[1] : ph[1]+end])
	if off == nil {
		return raw, false
	}
	var out bytes.Buffer
	out.Write(raw[:ph[1]+off[0]])
	fmt.Fprintf(&out, `<a:off x="%d" y="%d"/>`, bounds.X, bounds.Y)
	out.Write(raw[ph[1]+off[1]:])
	return out.Bytes(), true
}
