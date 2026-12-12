package fitfindings

import (
	"encoding/json"
	"math"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/pptx"
)

// imageTextSplitMaxImagePct is the widest picture column the image-text-split
// pattern accepts (overrides.image_width_pct is 30-60).
const imageTextSplitMaxImagePct = 60

// withImageWidthFix gives an EXHIBIT_TOO_SMALL on an image-text-split slide
// the edit that enlarges the picture: set_image_width_pct, sized from the
// measured frame. The advisory (review_layout) stays when no column width can
// reach the share, the picture column is already at its widest, or the slide
// is not an image-text-split pattern (go-slide-creator-v3rqf).
func withImageWidthFix(findings []patterns.FitFinding, slide *SlideInput, safe pptx.RectEmu, acc *GeomAccumulator) {
	if slide == nil || slide.Pattern == nil || slide.Pattern.Name != "image-text-split" || safe.CX <= 0 || safe.CY <= 0 || acc == nil {
		return
	}
	var frame pptx.RectEmu
	n := 0
	for _, v := range acc.reviewVisuals {
		if !v.portrait {
			frame = v.frame
			n++
		}
	}
	if n != 1 {
		return
	}
	box := intersectRect(frame, safe)
	share := float64(box.CX) * float64(box.CY) / (float64(safe.CX) * float64(safe.CY))
	if share <= 0 {
		return
	}
	// The picture is a 4:3 frame at the column width, so its area grows with
	// the square of the width (measured: 30% -> 0.15, 45% -> 0.31, 50% -> 0.37).
	current := float64(box.CX) / float64(safe.CX) * 100
	if len(slide.Pattern.Overrides) > 0 {
		var ovr struct {
			ImageWidthPct float64 `json:"image_width_pct"`
		}
		if json.Unmarshal(slide.Pattern.Overrides, &ovr) == nil && ovr.ImageWidthPct > 0 {
			current = ovr.ImageWidthPct
		}
	}
	target := math.Ceil(current*math.Sqrt(0.35/share)*1.05/5) * 5
	if target <= current {
		target = math.Ceil((current+1)/5) * 5
	}
	if target > imageTextSplitMaxImagePct || current >= imageTextSplitMaxImagePct {
		return
	}
	for i := range findings {
		f := &findings[i]
		if f.Code != patterns.ErrCodeExhibitTooSmall || f.Fix == nil || f.Fix.Kind != "review_layout" {
			continue
		}
		f.Fix.Kind = "set_image_width_pct"
		f.Fix.Params["pct"] = target
	}
}
