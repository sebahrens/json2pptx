package patterns

import (
	"strings"
	"testing"
)

func TestStrategyHousePostExpandWarningsReportsEveryLimit(t *testing.T) {
	p := &strategyHouse{}
	v := validStrategyHouseValues()
	v.Objective = strings.Repeat("O", strategyHouseBandBudget+1)
	v.Pillars[0].Body = []string{strings.Repeat("B", 200), strings.Repeat("C", 200), strings.Repeat("D", 200)}
	ctx := ExpandContext{LayoutBounds: LayoutBounds{Width: 9000000, Height: 1500000}}
	got := p.PostExpandWarnings(ctx, v, nil)
	joined := strings.Join(got, "\n")
	if len(got) < 3 || !strings.Contains(joined, "strategy-house objective") || !strings.Contains(joined, "pillars.body") || !strings.Contains(joined, "of height") && !strings.Contains(joined, "roof") {
		t.Fatalf("band, bullet and height limits must be reported together: %v", got)
	}
}
