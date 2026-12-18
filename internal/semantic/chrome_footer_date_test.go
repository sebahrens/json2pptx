package semantic

import (
	"fmt"
	"testing"
)

// footer_date: false is the off-switch for the footer date, in JSON and YAML
// (go-slide-creator-39384). A string still sets it; absent keeps meta.date.
func TestChromeFooterDateAcceptsFalse(t *testing.T) {
	const jsonDeck = `{"meta":{"title":"T","template":"midnight-blue","date":"October 2026","chrome":{"footer_date":%s,"client_name":"Acme"}},
		"slides":[{"kind":"title","title":"T"},{"kind":"executive_summary","title":"Why now","points":[{"lead":"A","support":"b"},{"lead":"C","support":"d"}]}]}`
	const yamlDeck = "meta:\n  title: T\n  template: midnight-blue\n  date: October 2026\n  chrome:\n    footer_date: %s\n    client_name: Acme\nslides:\n  - kind: title\n    title: T\n"
	cases := []struct {
		name, value, want string
	}{
		{"false", "false", ""},
		{"string", `"Q3 2026"`, "Q3 2026"},
		{"absent", "null", "October 2026"},
	}
	for _, tc := range cases {
		for _, format := range []string{"json", "yaml"} {
			t.Run(tc.name+"/"+format, func(t *testing.T) {
				var spec *DeckSpec
				var ds Diagnostics
				if format == "json" {
					spec, ds = ParseJSON([]byte(fmt.Sprintf(jsonDeck, tc.value)))
				} else {
					v := tc.value
					if v == `"Q3 2026"` {
						v = "Q3 2026"
					}
					spec, ds = ParseYAML([]byte(fmt.Sprintf(yamlDeck, v)))
				}
				if ds.HasErrors() || spec == nil {
					t.Fatalf("parse: %+v", ds)
				}
				input, _, err := Compile(spec, CompileOptions{Strict: StrictnessWarn})
				if err != nil {
					t.Fatalf("compile: %v", err)
				}
				if got := input.Chrome.FooterDate; got != tc.want {
					t.Errorf("footer date = %q, want %q", got, tc.want)
				}
				if input.Chrome.ClientName != "Acme" {
					t.Errorf("the rest of the chrome block was lost: %+v", input.Chrome)
				}
			})
		}
	}
}
