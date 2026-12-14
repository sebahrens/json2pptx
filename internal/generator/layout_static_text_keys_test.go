package generator

import (
	"sort"
	"strings"
	"testing"
)

// go-slide-creator-seerq: a not-found message offers slots, not chrome.
func TestResolverKeysDoNotOfferChromePlaceholders(t *testing.T) {
	shape := func(name, typ string) shapeXML {
		return shapeXML{NonVisualProperties: nonVisualPropertiesXML{
			ConnectionNonVisual: connectionNonVisualXML{Name: name},
			NvPr:                nvPrXML{Placeholder: &placeholderXML{Type: typ}},
		}}
	}
	r := newPlaceholderResolver([]shapeXML{shape("title", "title"), shape("body", "body"), shape("Footer Placeholder 4", "ftr"), shape("Slide Number Placeholder 13", "sldNum")})
	keys := r.Keys()
	sort.Strings(keys)
	if got := strings.Join(keys, ","); got != "body,title" {
		t.Errorf("Keys() = %q, want body,title", got)
	}
}
