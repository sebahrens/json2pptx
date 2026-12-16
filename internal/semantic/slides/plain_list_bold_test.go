package slides

import (
	"strings"
	"testing"
)

// A **bold** lead in plain bullets or in a list lead is written as bold runs,
// never as literal asterisks (go-slide-creator-w780u).
func TestPlainListInlineBoldIsNotLiteral(t *testing.T) {
	plain, _, _ := CompilePlainList(Input{Body: map[string]any{"title": "T", "items": []any{"**Lead** one", "two", "three"}}})
	if got := (*plain.Content[0].BulletsValue)[0]; got != "<b>Lead</b> one" {
		t.Fatalf("bullet = %q, want inline bold tags", got)
	}
	var many []any
	for i := 0; i < 7; i++ {
		many = append(many, map[string]any{"lead": "**L**", "support": "a **b**" + strings.Repeat(" more", 30)})
	}
	slide, _, _ := CompilePlainList(Input{Body: map[string]any{"title": "T", "items": many}})
	g := slide.Content[0].BulletGroupsValue.Groups[0]
	if g.Header != "<b>L</b>" || !strings.HasPrefix(g.Body, "a <b>b</b> more") {
		t.Fatalf("group = %+v, want inline bold tags", g)
	}
}
