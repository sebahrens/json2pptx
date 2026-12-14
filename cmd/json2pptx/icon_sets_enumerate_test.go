package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/svggen/icons"
)

// installTestIconSet installs <root>/acme/{logo,mark}.svg through
// JSON2PPTX_ICONS and re-arms the lazy scan.
func installTestIconSet(t *testing.T) {
	t.Helper()
	icons.ResetSets()
	t.Cleanup(icons.ResetSets)
	icons.SetRootsFunc(iconSetRoots)
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "acme"), 0o755); err != nil {
		t.Fatal(err)
	}
	svg := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><circle cx="12" cy="12" r="10"/></svg>`
	for _, n := range []string{"logo", "mark"} {
		if err := os.WriteFile(filepath.Join(root, "acme", n+".svg"), []byte(svg), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("JSON2PPTX_ICONS", root)
}

// Installed icon sets are enumerated by every discovery surface: list_icons
// (default scope, set argument, enum, description), icons search, and list_assets.
func TestInstalledIconSetsAreEnumerated(t *testing.T) {
	installTestIconSet(t)

	tool := mcpListIconsTool()
	enum := tool.InputSchema.Properties["set"].(map[string]any)["enum"]
	if b, _ := json.Marshal(enum); !strings.Contains(string(b), `"acme"`) {
		t.Errorf("list_icons set enum = %s, want acme in it", b)
	}
	if !strings.Contains(tool.Description, "acme (2)") {
		t.Errorf("list_icons description does not name the installed set")
	}

	res, err := handleListIcons(t.Context(), mcpRequestWithArgs(map[string]any{"set": "acme"}))
	if err != nil || res.IsError {
		t.Fatalf("list_icons set=acme: %v %v", err, res)
	}
	var resp listIconsResponse
	if err := json.Unmarshal([]byte(cliResultText(res)), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.TotalCount != 2 || len(resp.Sets) != 1 || resp.Sets[0].Set != "acme" {
		t.Errorf("list_icons set=acme = %+v", resp)
	}

	// A filter reaches the installed set when no set is named.
	res, _ = handleListIcons(t.Context(), mcpRequestWithArgs(map[string]any{"filter": "logo"}))
	if !strings.Contains(cliResultText(res), `"acme"`) {
		t.Errorf("filter=logo did not search the installed set: %s", cliResultText(res))
	}

	la, err := listAssets("", nil, "")
	if err != nil || len(la.IconSets) != 1 || la.IconSets[0].Name != "acme" || la.IconSets[0].Count != 2 {
		t.Errorf("list_assets icon_sets = %+v, %v", la, err)
	}

	if err := checkIconSet("acme"); err != nil {
		t.Errorf("checkIconSet(acme): %v", err)
	}
	if err := checkIconSet("nope"); err == nil || !strings.Contains(err.Error(), "acme") {
		t.Errorf("checkIconSet(nope) = %v, want an error naming the available sets", err)
	}
}

// With no extra set installed the descriptions and the response carry nothing new.
func TestNoInstalledIconSetsAddsNothing(t *testing.T) {
	icons.ResetSets()
	t.Cleanup(icons.ResetSets)
	t.Setenv("JSON2PPTX_ICONS", t.TempDir())
	if installedIconSetsNote() != "" {
		t.Error("installedIconSetsNote should be empty without installed sets")
	}
	la, _ := listAssets("", nil, "")
	if la.IconSets != nil {
		t.Errorf("icon_sets = %+v, want none", la.IconSets)
	}
}
