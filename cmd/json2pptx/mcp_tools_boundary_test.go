package main

import (
	"context"
	"strings"
	"testing"

	"github.com/mark3labs/mcp-go/mcp"
)

// go-slide-creator-vkl9u / go-slide-creator-yg9p9: tool-boundary answers name
// what is wrong with an argument instead of replacing or mislabelling it.
func TestToolBoundaryArgumentAnswers(t *testing.T) {
	ctx := context.Background()
	mc := &mcpConfig{templatesDir: "../../templates"}
	brief := "Board update on growth. Revenue grew 12%. Churn fell to 2%. We need approval for the hiring plan."
	cases := []struct {
		name     string
		handler  func(context.Context, mcp.CallToolRequest) (*mcp.CallToolResult, error)
		args     map[string]any
		wantPath string
		wantMsg  string
	}{
		{"budget 1", mc.handlePlanDeck, map[string]any{"brief": brief, "slide_budget": 1.0}, "slide_budget", "from 3 to 30"},
		{"budget 0", mc.handlePlanDeck, map[string]any{"brief": brief, "slide_budget": 0.0}, "slide_budget", "from 3 to 30"},
		{"budget -3", mc.handlePlanDeck, map[string]any{"brief": brief, "slide_budget": -3.0}, "slide_budget", "from 3 to 30"},
		{"budget 2.5", mc.handlePlanDeck, map[string]any{"brief": brief, "slide_budget": 2.5}, "slide_budget", "whole number"},
		{"budget 500", mc.handlePlanDeck, map[string]any{"brief": brief, "slide_budget": 500.0}, "slide_budget", "from 3 to 30"},
		{"empty brief", mc.handlePlanDeck, map[string]any{"brief": "   \n\t "}, "brief", ""},
		{"empty code", handleDescribeFinding, map[string]any{"code": ""}, "code", "must not be empty"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res, err := tc.handler(ctx, makeRequest(tc.args))
			if err != nil {
				t.Fatal(err)
			}
			fe := parseMCPFindingEnvelope(t, res)
			if len(fe.Findings) == 0 {
				t.Fatal("no finding")
			}
			f := fe.Findings[0]
			if path, _ := f.Evidence["path"].(string); path != tc.wantPath {
				t.Errorf("path = %q, want %q", path, tc.wantPath)
			}
			if !strings.Contains(f.Message, tc.wantMsg) {
				t.Errorf("message %q lacks %q", f.Message, tc.wantMsg)
			}
		})
	}
	// A budget in range is still planned.
	res, err := mc.handlePlanDeck(ctx, makeRequest(map[string]any{"brief": brief, "slide_budget": 3.0, "format": "deckspec"}))
	if err != nil || res.IsError {
		t.Fatalf("in-range budget refused: %v %v", err, res)
	}
}
