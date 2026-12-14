package main

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/sebahrens/json2pptx/svggen/fontcache"
)

// go-slide-creator-syp2x: two tool calls on templates with different font_map
// entries, in flight at once in one process, each measure with their own
// template's layer. Without the gate the second call's SetTemplateAliases lands
// between the first call's install and its lookup.
func TestMCPToolCallsKeepTheirTemplateFontMapApart(t *testing.T) {
	resetFontLayers(t)
	layers := map[string]string{"alpha": "Liberation Sans", "beta": "Carlito"}
	var wg sync.WaitGroup
	errs := make(chan string, 16)
	run := withTemplateFontGate(func(_ context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		name, _ := req.GetArguments()["template"].(string)
		fontcache.SetTemplateAliases(map[string]fontcache.Alias{"brand face": {Family: layers[name], Exact: true}})
		for i := 0; i < 5; i++ {
			time.Sleep(2 * time.Millisecond) // the other call gets every chance to interleave
			if a, ok := fontcache.LookupAlias("Brand Face"); !ok || a.Family != layers[name] {
				errs <- name + " measured with " + a.Family
				break
			}
		}
		return mcp.NewToolResultText(name), nil
	})
	for i := 0; i < 8; i++ {
		name := []string{"alpha", "beta"}[i%2]
		wg.Add(1)
		go func() {
			defer wg.Done()
			var req mcp.CallToolRequest
			req.Params.Arguments = map[string]any{"template": name}
			if _, err := run(context.Background(), req); err != nil {
				errs <- err.Error()
			}
		}()
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		t.Errorf("template layers leaked between concurrent calls: %s", e)
	}
}
