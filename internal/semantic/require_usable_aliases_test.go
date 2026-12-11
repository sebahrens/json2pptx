package semantic

import (
	"strings"
	"testing"
)

// requireUsableContent reads its alias list from the kind registry, so a
// blank list supplied under any registered alias is reported at that key
// (go-slide-creator-cihux).
func TestRequireUsableContentReadsRegistryAliases(t *testing.T) {
	for kind, info := range slideKindRegistry {
		for field, aliases := range info.RequiredAliases {
			for _, alias := range aliases {
				s := &semDiags{}
				body := map[string]any{alias: []any{map[string]any{}}}
				if s.requireUsableContent("p", kind, field, body, 0) {
					t.Errorf("%s.%s via %q: reported usable", kind, field, alias)
				}
				if len(s.out) != 1 || !strings.HasSuffix(s.out[0].Path, "."+alias) {
					t.Errorf("%s.%s via %q: want one error at the alias path, got %+v", kind, field, alias, s.out)
				}
			}
		}
	}
}
