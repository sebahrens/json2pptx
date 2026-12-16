package svggen

import (
	"strings"
	"testing"
)

func bracketReq(extra ...any) *RequestEnvelope {
	return highlightReq([]any{"2023", "2024", "2025"}, []any{10.0, 14.0, 24.0},
		map[string]any{"sort": "none", "annotations": extra}, true)
}

// go-slide-creator-a9jid: a bracket with a multiplier joins two bars.
func TestBracketBetweenTwoBars(t *testing.T) {
	b := map[string]any{"kind": "bracket", "from": "2023", "to": "2025", "label": "2.4x"}
	out := string(mustRender(t, bracketReq(b)).Content)
	if !strings.Contains(out, ">2.4x<") {
		t.Fatal("bracket label missing")
	}
	// Three rules: the span and a tick at each end.
	plain := string(mustRender(t, bracketReq()).Content)
	if got, base := strings.Count(out, "<path"), strings.Count(plain, "<path"); got < base+3 {
		t.Errorf("bracket drew %d new paths, want at least 3", got-base)
	}
	bad := map[string]any{"kind": "bracket", "from": "1999", "to": "2025", "label": "x"}
	if _, err := Render(bracketReq(bad)); err == nil {
		t.Error("a bracket edge naming no category must be refused")
	}
	// Horizontal bars report it rather than drawing it somewhere wrong.
	h := bracketReq(b)
	h.Data["orientation"] = "horizontal"
	if _, err := Render(h); err != nil {
		t.Fatalf("horizontal: %v", err)
	}
}
