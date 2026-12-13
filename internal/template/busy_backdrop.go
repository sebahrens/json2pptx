package template

import (
	"regexp"
	"strconv"
	"strings"
)

var (
	backdropGroupRe = regexp.MustCompile(`(?s)<p:grpSp>.*?</p:grpSp>`)
	backdropPicRe   = regexp.MustCompile(`(?s)<p:pic>.*?</p:pic>`)
	backdropBlipRe  = regexp.MustCompile(`<a:blip[^>]*?r:embed="([^"]+)"`)
	backdropXfrmRe  = regexp.MustCompile(`<a:off x="(-?\d+)" y="(-?\d+)"\s*/>\s*<a:ext cx="(\d+)" cy="(\d+)"`)
)

// backdropPictureMedia returns the package paths of the pictures a part draws
// across most of the slide (a photograph behind the whole page, drawn as a
// picture shape rather than as the background fill): a layout whose artwork is
// one soft photograph has no cut-out edges for the edge measure to find
// (go-slide-creator-ral9v).
func (r *Reader) backdropPictureMedia(part string, data []byte, slideW, slideH int64) []string {
	if slideW <= 0 || slideH <= 0 || part == "" {
		return nil
	}
	var out []string
	for _, pic := range backdropPicRe.FindAllString(backdropGroupRe.ReplaceAllString(string(data), ""), -1) {
		if strings.Contains(pic, "<p:ph") {
			continue
		}
		xf := backdropXfrmRe.FindStringSubmatch(pic)
		blip := backdropBlipRe.FindStringSubmatch(pic)
		if xf == nil || blip == nil {
			continue
		}
		v := [4]int64{}
		for i := range v {
			v[i], _ = strconv.ParseInt(xf[i+1], 10, 64)
		}
		cx := min(v[0]+v[2], slideW) - max(v[0], 0)
		cy := min(v[1]+v[3], slideH) - max(v[1], 0)
		if cx <= 0 || cy <= 0 || cx*cy*100 < slideW*slideH*backdropPicturePercent {
			continue
		}
		if media, ok := r.relationshipTarget(part, blip[1]); ok {
			out = append(out, media)
		}
	}
	return out
}
