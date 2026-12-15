package main

import (
	"encoding/json"
	"github.com/sebahrens/json2pptx/internal/patterns"
	"os"
	"path/filepath"
	"testing"
)

func TestConsultingExemplarsUseContentArea(t *testing.T) {
	for _, tpl := range []string{"midnight-blue", "warm-coral", "studio-rail", "atlas-multimaster", "harbor-artwork", "p-style"} {
		t.Run(tpl, func(t *testing.T) {
			if _, err := os.Stat(filepath.Join("..", "..", "templates", tpl+".pptx")); err != nil {
				t.Skipf("template not installed: %v", err)
			}
			a := loadTemplateAnalysis(t, tpl)
			deck := PresentationInput{}
			for _, name := range []string{"checklist", "progress-list", "prose-2col", "raci-matrix", "status-board", "sources-list", "timeline-vertical"} {
				p, _ := patterns.Default().Get(name)
				raw, _ := json.Marshal(p.(patterns.Exemplar).ExemplarValues())
				deck.Slides = append(deck.Slides, titledPatternSlide(name, raw))
			}
			collectGeometry(&deck, a.Layouts, a.SlideWidth, a.SlideHeight, &a.Theme, func(u slideUsage) {
				t.Logf("%s coverage %.1f%% lower %.1f%%", u.Pattern, u.Frac*100, u.LowerBand*100)
				if u.Frac < u.Threshold+exemplarUnderusedMargin {
					t.Errorf("%s coverage %.1f%% below threshold+margin %.1f%%", u.Pattern, u.Frac*100, (u.Threshold+exemplarUnderusedMargin)*100)
				}
				if u.LowerBand > slideLowerBandMaxFrac-exemplarLowerBandMargin {
					t.Errorf("%s lower band %.1f%%", u.Pattern, u.LowerBand*100)
				}
			})
		})
	}
}
