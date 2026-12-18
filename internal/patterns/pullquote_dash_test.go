package patterns

import (
	"encoding/json"
	"strings"
	"testing"
)

// go-slide-creator-jy4s9: an attribution the author wrote with a leading dash
// run ("-- Ada", "----", an em dash) is drawn with the pattern's own single
// em dash, never a row of ASCII hyphens.
func TestPullQuoteAttributionDashes(t *testing.T) {
	p := &pullQuote{}
	for _, attribution := range []string{"-- Ada Lovelace", "---- Ada Lovelace", "— Ada Lovelace", "Ada Lovelace"} {
		grid, err := p.Expand(ExpandContext{}, &PullQuoteValues{Quote: "Simple is hard.", Attribution: attribution}, &PullQuoteOverrides{}, nil)
		if err != nil {
			t.Fatalf("%q: expand: %v", attribution, err)
		}
		raw, _ := json.Marshal(grid)
		text := string(raw)
		if strings.Contains(text, "--") {
			t.Errorf("%q: attribution keeps ASCII dashes: %s", attribution, text)
		}
		if !strings.Contains(text, "\\u2014 Ada Lovelace") && !strings.Contains(text, "— Ada Lovelace") {
			t.Errorf("%q: want one em dash before the name in %s", attribution, text)
		}
	}
}
