package semantic

import (
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/semantic/slides"
	"github.com/sebahrens/json2pptx/internal/types"
)

func hostsFixture() *types.TemplateAnalysis {
	a := contentFixture()
	for i := range a.Layouts {
		for j := range a.Layouts[i].Placeholders {
			if ph := &a.Layouts[i].Placeholders[j]; ph.Type == types.PlaceholderBody {
				ph.Bounds.Height = 430 * emu
			}
		}
	}
	return a
}

func tableSpec(extra map[string]any) map[string]any {
	spec := map[string]any{"title": "Sites", "headers": []any{"Site", "Cost"}, "rows": []any{[]any{"Lyon", "1.08"}, []any{"Zurich", "0.97"}}}
	for k, v := range extra {
		spec[k] = v
	}
	return spec
}

// A slide on a layout's own boxes is named by that layout alone; a slide the
// binder left drawn says why and which layouts to name instead
// (go-slide-creator-esqnl).
func TestLayoutHostsNameTheLayoutOrWhyNone(t *testing.T) {
	a := hostsFixture()
	input, result := compileOne(t, KindTable, tableSpec(nil))
	BindKindLayouts(result, input, ImplicitKindCatalog(a))
	NoteLayoutHosts(result, input, a)
	if got := result.LayoutHostLines(); len(got) != 1 || got[0] != "1 table: Text on white" {
		t.Fatalf("hosted table lines = %q, want the layout it sits on", got)
	}

	input, result = compileOne(t, KindTable, tableSpec(map[string]any{"takeaway": "Lyon is cheapest"}))
	BindKindLayouts(result, input, ImplicitKindCatalog(a))
	NoteLayoutHosts(result, input, a)
	lines := result.LayoutHostLines()
	if len(lines) != 1 || !strings.Contains(lines[0], "drawn on") || !strings.Contains(lines[0], "takeaway_placement: band") {
		t.Fatalf("drawn table lines = %q, want drawn plus the field that hosts it natively", lines)
	}
	if h := result.Hosts[0]; !h.Drawn || h.Slide != 1 || h.Kind != "table" {
		t.Errorf("host = %+v", h)
	}
}

// The layouts a drawn slide is pointed at are ones `layout` takes: none is
// the layout it already sits on, and none is a colour twin of another.
func TestLayoutHostsOfferDistinctLayoutsTheSlideCanTake(t *testing.T) {
	a := hostsFixture()
	input, result := compileOne(t, KindTable, tableSpec(map[string]any{"takeaway": "Lyon is cheapest"}))
	BindKindLayouts(result, input, ImplicitKindCatalog(a))
	NoteLayoutHosts(result, input, a)
	h := result.Hosts[0]
	seen := map[string]bool{}
	for _, name := range h.Hosts {
		lm := templateLayoutNamed(a, name)
		if lm == nil {
			t.Fatalf("host %q is no layout of the template", name)
		}
		if name == h.Layout || seen[layoutSignature(lm)] {
			t.Errorf("host %q repeats the slide's own layout or a twin of another host: %v", name, h.Hosts)
		}
		seen[layoutSignature(lm)] = true
	}
}

func TestUnmappedReasonNamesTheLeverWhereThereIsOne(t *testing.T) {
	cases := map[string]string{
		"table":     "takeaway_placement: band",
		"checklist": "items without state",
		"agenda":    "no `current`",
	}
	for kind, want := range cases {
		body := map[string]any{"takeaway": "x"}
		if got := slides.UnmappedReason(kind, body); !strings.Contains(got, want) {
			t.Errorf("%s reason = %q, want it to name %q", kind, got, want)
		}
	}
}
