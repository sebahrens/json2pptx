package semantic

import (
	"fmt"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
	"github.com/sebahrens/json2pptx/internal/types"
)

// Named-layout edge cases (go-slide-creator-zxf5a): a slide that bound emits no
// degrade warning, and a named layout the slide did not land on says where it
// went.
func TestBoundTeamEmitsNoDegradeWarning(t *testing.T) {
	phs := []types.PlaceholderInfo{sigTitle()}
	for c := range 3 {
		x := int64(32 + 300*c)
		phs = append(phs,
			sigPH(fmt.Sprintf("pic%d", c+1), types.PlaceholderImage, 10+3*c, x, 120, 280, 200, 0),
			sizedPH(fmt.Sprintf("name%d", c+1), types.PlaceholderBody, 11+3*c, x, 330, 280, 30, 24, 2000),
			sizedPH(fmt.Sprintf("bio%d", c+1), types.PlaceholderBody, 12+3*c, x, 365, 280, 100, 100, 1400))
	}
	a := layoutOf("slideLayout12", "Three people", phs...)
	members := []any{}
	for i := range 3 {
		members = append(members, map[string]any{"name": fmt.Sprintf("Person %c", 'A'+i), "bio": "Ran the migration.",
			"photo": map[string]any{"path": fmt.Sprintf("p%d.png", i+1), "alt": "headshot"}})
	}
	input, result := compileOne(t, KindTeam, map[string]any{"title": "The team", "members": members, "layout": "Three people"})
	// Validation, which runs before the template is known, warns that the
	// drawn team would degrade to bullets.
	result.Diagnostics = append(result.Diagnostics, diagnostics.Diagnostic{Code: string(diagnostics.CodeSemanticPatternDegraded),
		Path: "slides[0].members", Severity: diagnostics.SeverityWarning, Message: "team member 1 (Person A) has no role"})
	if BindKindLayoutsOn(result, input, KindLayoutCatalogFor(a), a) != 1 {
		t.Fatalf("not bound: %+v", routeFinding(result))
	}
	if got := findingsWithCode(result.Diagnostics, diagnostics.CodeSemanticPatternDegraded); len(got) != 0 {
		t.Errorf("a slide that bound still carries %+v", got)
	}
}

func TestNamedLayoutNotUsedSaysWhereTheSlideWent(t *testing.T) {
	plain := layoutOf("slideLayout9", "Plain text", sigTitle(), sigPH("body", types.PlaceholderBody, 1, 32, 100, 896, 380, 600))
	a := &types.TemplateAnalysis{Layouts: []types.LayoutMetadata{purdueStat(3), plain.Layouts[0]}}
	body := kpiBody(3, true)
	body["layout"] = "Plain text"
	input, result := compileOne(t, KindKPISnapshot, body)
	if BindKindLayoutsOn(result, input, KindLayoutCatalogFor(a), a) != 1 {
		t.Fatalf("not bound: %+v", routeFinding(result))
	}
	d := routeFinding(result)
	if d == nil || d.Severity != diagnostics.SeverityWarning {
		t.Fatalf("no route warning for a named layout the slide did not land on: %+v", result.Diagnostics)
	}
	if !strings.Contains(d.Message, "BodySlide-3Column-Stat") || !strings.Contains(d.Message, "Plain text") {
		t.Errorf("message %q must name the requested layout and where the slide went", d.Message)
	}
}
