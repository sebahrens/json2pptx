package semantic

import (
	"strings"
	"testing"
)

// go-slide-creator-0jjmw: layout_page's `layout` names the template page, so
// its compact item schema keeps that description instead of the generic
// "layout override" one every other kind carries.
func TestCompactItemSchemaKeepsLayoutPageLayoutDescription(t *testing.T) {
	desc := func(k SlideKind) string {
		props, _ := KindItemSchemaCompact(k)["properties"].(map[string]any)
		layout, _ := props["layout"].(map[string]any)
		d, _ := layout["description"].(string)
		return d
	}
	if d := desc(KindLayoutPage); !strings.Contains(d, "examine_template") || strings.Contains(d, "override") {
		t.Errorf("layout_page layout = %q, want the template-page description", d)
	}
	if d := desc(KindImageCase); !strings.Contains(d, "Layout override") {
		t.Errorf("image_case layout = %q, want the shared override description", d)
	}
}
