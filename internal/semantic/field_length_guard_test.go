package semantic

import (
	"strings"
	"testing"
	"time"
)

// go-slide-creator-kwkdz: a runaway text field other than the title is refused
// by length too, with its field path; a data URI and notes within the cap pass.
func TestOverlongBodyFieldsAreRefusedByLength(t *testing.T) {
	long := strings.Repeat("word ", 40000)
	doc := `{"meta":{"title":"T"},"slides":[{"kind":"executive_summary","title":"ok","items":[{"lead":"` + long + `"}],"notes":"` + strings.Repeat("n", 15000) + `"},{"kind":"image_hero","title":"ok","image":"data:image/png;base64,` + strings.Repeat("A", 30000) + `"}]}`
	start := time.Now()
	spec, ds := ParseJSON([]byte(doc))
	if time.Since(start) > 2*time.Second {
		t.Errorf("parse took %v", time.Since(start))
	}
	if len(ds) != 1 || ds[0].Path != "slides[0].items[0].lead" {
		t.Fatalf("diagnostics = %+v, want one error at slides[0].items[0].lead", ds)
	}
	items := spec.Slides[0].Body["items"].([]any)
	if got := items[0].(map[string]any)["lead"].(string); len([]rune(got)) != maxBodyTextRunes {
		t.Errorf("kept lead has %d runes, want %d", len([]rune(got)), maxBodyTextRunes)
	}
}
