package slides

import "math"

// Side by side, a region's width follows what its content needs
// (go-slide-creator-2kee4): a text the width of its longest line, a table its
// columns on one line, a KPI row a tile each, a stat its figure; a chart, image
// or diagram needs nothing and takes what the others leave. The needs are
// estimates from character counts, not font metrics (this package has none);
// regionWeight stays the fallback for the shares of every other arrangement
// and for a group with fewer than two unset regions.
const (
	// regionTableCharPt and regionTableCellPt are the glyph width (0.56 of the
	// 14pt a grown table is set in) and the margins of one table column.
	regionTableCharPt = 0.56 * 14
	regionTableCellPt = 16.0
	// regionKPITilePt is the width one KPI tile holds its figure in.
	regionKPITilePt = 130.0
	// regionStatPt is the width a stat's figure and label hold in.
	regionStatPt = 220.0
	// regionColumnMinShare is the least share of the width a content region
	// takes; regionColumnElasticMin the least the elastic regions keep between
	// them.
	regionColumnMinShare   = 0.18
	regionColumnElasticMin = 0.35
)

// regionColumnNeedPt is the width in points a region holds its content in, or
// 0 for a region that takes whatever width it is given (a chart, an image).
func regionColumnNeedPt(r map[string]any) float64 {
	switch strField(r, "kind") {
	case RegionText:
		longest := regionTextLongestLine(r)
		if longest <= 0 {
			return 0.4 * regionColumnsWidthPt
		}
		return math.Max(float64(min(longest, regionTextWrapChars))*regionTextCharPt+regionTextPadPt, regionTextMinShare*regionColumnsWidthPt)
	case RegionTable:
		return regionTableWidthPt(r)
	case RegionKPIs:
		return float64(RegionKPICount(r)) * regionKPITilePt
	case RegionStat:
		return regionStatPt
	}
	return 0
}

// regionTableWidthPt is the width a table region holds every cell on one line.
func regionTableWidthPt(r map[string]any) float64 {
	headers, _ := r["headers"].([]any)
	longest := make([]int, len(headers))
	for c, h := range headers {
		t, _ := scalarText(h)
		longest[c] = len([]rune(t))
	}
	rows, _ := r["rows"].([]any)
	for _, row := range rows {
		cells, _ := row.([]any)
		for c, cell := range cells {
			if c < len(longest) {
				t, _ := scalarText(cell)
				longest[c] = max(longest[c], len([]rune(t)))
			}
		}
	}
	total := 0.0
	for _, n := range longest {
		total += float64(n)*regionTableCharPt + regionTableCellPt
	}
	return total
}

// regionColumnShares fills the unset shares of a columns arrangement by
// measured need: content regions take their need (a squeeze scales them
// together), the elastic regions share the rest equally, and without an
// elastic region the slack is shared in proportion to need. It returns nil
// when fewer than two shares are unset, so the caller keeps the weights.
func regionColumnShares(regions []map[string]any, shares []float64) []float64 {
	unset, rest := 0, 100.0
	for _, s := range shares {
		if s > 0 {
			rest -= s
		} else {
			unset++
		}
	}
	if unset < 2 || rest <= 0 {
		return nil
	}
	need := make([]float64, len(regions))
	elastic, sum := 0, 0.0
	for i, r := range regions {
		if shares[i] > 0 {
			continue
		}
		pt := regionColumnNeedPt(r)
		if pt <= 0 {
			elastic++
			continue
		}
		need[i] = math.Max(pt/regionColumnsWidthPt*100, regionColumnMinShare*100)
		sum += need[i]
	}
	out := append([]float64(nil), shares...)
	if elastic == 0 {
		for i := range need {
			if need[i] > 0 {
				out[i] = math.Round(rest*need[i]/sum*100) / 100
			}
		}
		return out
	}
	if sum == 0 {
		return nil
	}
	if room := rest * (1 - regionColumnElasticMin); sum > room {
		for i := range need {
			need[i] *= room / sum
		}
		sum = room
	}
	for i := range out {
		switch {
		case need[i] > 0:
			out[i] = math.Round(need[i]*100) / 100
		case shares[i] <= 0:
			out[i] = math.Round((rest-sum)/float64(elastic)*100) / 100
		}
	}
	return out
}
