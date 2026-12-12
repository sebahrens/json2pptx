package main

import (
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/patterns"
)

// An explicit pattern text size that is off the type scale is written on a
// step, and the finding says so instead of letting header_size 20 / body_size
// 16 turn into 18 / 14 unannounced (go-slide-creator-jbugk).
func TestSnappedSizeWarningsNameTheWrittenSize(t *testing.T) {
	got := snappedSizeWarnings(map[string]any{"header_size": 20.0, "body_size": 16.0, "big_size": 44.0, "label_size": 14.0, "accent": "accent1"})
	if len(got) != 2 {
		t.Fatalf("want warnings for header_size and body_size only, got %v", got)
	}
	for _, w := range got {
		if !strings.HasPrefix(w, patterns.ErrCodeTextSizeOffTarget+": ") {
			t.Errorf("warning is not a coded finding: %s", w)
		}
	}
	if !strings.Contains(got[1], "header_size 20pt") || !strings.Contains(got[1], "written at 18pt") {
		t.Errorf("header_size warning: %s", got[1])
	}
	if !strings.Contains(got[0], "body_size 16pt") || !strings.Contains(got[0], "written at 14pt") {
		t.Errorf("body_size warning: %s", got[0])
	}
	if snappedSizeWarnings(nil) != nil || snappedSizeWarnings(map[string]any{"header_size": 18.0, "body_size": 11.0, "kpi_size": 28.0}) != nil {
		t.Error("sizes on the scale (and the display step) draw no warning")
	}
}
