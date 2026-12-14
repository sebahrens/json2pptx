package imagepack

import (
	"sort"
	"strconv"
	"strings"

	"github.com/sebahrens/json2pptx/internal/utils"
)

// Fit is one pack image ranked against a picture slot: DiscardPct is the share
// of the picture a cover fit throws away to fill the slot (0 = none).
type Fit struct {
	Pack       string
	Entry      Entry
	DiscardPct int
}

// Ref is the "<pack>:<name>" reference of the image.
func (f Fit) Ref() string { return f.Pack + ":" + f.Entry.Name }

// ParseAspect reads a slot aspect given as "W:H" ("16:9") or a plain
// width/height number ("1.78"). ok is false for anything else or a
// non-positive value.
func ParseAspect(s string) (float64, bool) {
	s = strings.TrimSpace(s)
	if w, h, found := strings.Cut(s, ":"); found {
		wf, e1 := strconv.ParseFloat(strings.TrimSpace(w), 64)
		hf, e2 := strconv.ParseFloat(strings.TrimSpace(h), 64)
		if e1 != nil || e2 != nil || wf <= 0 || hf <= 0 {
			return 0, false
		}
		return wf / hf, true
	}
	v, err := strconv.ParseFloat(s, 64)
	return v, err == nil && v > 0
}

// aspectBox turns an aspect into an integer frame for utils.CoverCrop.
func aspectBox(aspect float64) (w, h int64) {
	const unit = 1_000_000
	return int64(aspect * unit), unit
}

// discardOf returns the cover discard fraction of an image of known pixel size
// or aspect string, trusting the file when it decodes (EXIF orientation
// included) and the manifest's aspect otherwise (SVG, WebP).
func discardOf(filePath, manifestAspect string, boxAspect float64) (float64, bool) {
	bw, bh := aspectBox(boxAspect)
	crop, ok := utils.CoverCropForFile(filePath, bw, bh)
	if !ok {
		a, parsed := ParseAspect(manifestAspect)
		if !parsed {
			return 0, false
		}
		crop = utils.CoverCrop(int(a*1_000_000), 1_000_000, bw, bh)
	}
	h := float64(crop.L+crop.R) / 100000
	v := float64(crop.T+crop.B) / 100000
	return max(h, v), true
}

// RankFor lists the usable images of pack (carrying every tag in tags) with
// their cover discard against a slot of boxAspect, least discarded first. An
// image whose aspect is unknown (no manifest aspect, file not decodable) sorts
// last with DiscardPct -1. The second result carries the manifest issues of
// ListWithIssues.
func RankFor(pack string, tags []string, boxAspect float64, roots []string) ([]Fit, []string, error) {
	_, dir, err := Load(pack, roots)
	if err != nil {
		return nil, nil, err
	}
	entries, issues, err := ListWithIssues(pack, tags, roots)
	if err != nil {
		return nil, nil, err
	}
	out := make([]Fit, 0, len(entries))
	for _, e := range entries {
		f := Fit{Pack: strings.ToLower(pack), Entry: e, DiscardPct: -1}
		if path, cerr := confine(dir, e.File); cerr == nil {
			if d, ok := discardOf(path, e.Aspect, boxAspect); ok {
				f.DiscardPct = int(d*100 + 0.5)
			}
		}
		out = append(out, f)
	}
	sortFits(out)
	return out, issues, nil
}

func sortFits(fits []Fit) {
	sort.SliceStable(fits, func(i, j int) bool {
		a, b := fits[i].DiscardPct, fits[j].DiscardPct
		if (a < 0) != (b < 0) {
			return b < 0
		}
		if a != b {
			return a < b
		}
		return fits[i].Ref() < fits[j].Ref()
	})
}

// BestFor returns the n usable images across every installed pack that a
// cover fit crops least for a slot of boxAspect. Images of unknown aspect are
// never suggested.
func BestFor(boxAspect float64, n int, roots []string) []Fit {
	var all []Fit
	for _, pack := range Packs(roots) {
		fits, _, err := RankFor(pack, nil, boxAspect, roots)
		if err != nil {
			continue
		}
		for _, f := range fits {
			if f.DiscardPct >= 0 {
				all = append(all, f)
			}
		}
	}
	sortFits(all)
	if n >= 0 && len(all) > n {
		all = all[:n]
	}
	return all
}
