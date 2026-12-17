package main

import (
	"fmt"
	"strings"
	"testing"
)

func TestFindKeepsFormattedNumbersWhole(t *testing.T) {
	for _, tc := range []struct {
		name, text, query, want string
	}{
		{"comma group", "10,000 users and 10 sites", "10", "10,000 users and 12 sites"},
		{"decimal comma", "Rates are 1,10% and 10%", "10", "Rates are 1,10% and 12%"},
		{"curly apostrophe", "10’000 users and 10 sites", "10", "10’000 users and 12 sites"},
		{"plain apostrophe", "10'000 users and 10 sites", "10", "10'000 users and 12 sites"},
		{"grouped decimals", "10.000,25 EUR and 10 USD", "10", "10.000,25 EUR and 12 USD"},
		{"ordinary space", "10 000 users and 10 sites", "10", "10 000 users and 12 sites"},
		{"thin space", "10 000 users and 10 sites", "10", "10 000 users and 12 sites"},
		{"no-break space", "10 000 users and 10 sites", "10", "10 000 users and 12 sites"},
		{"narrow no-break space", "10 000 users and 10 sites", "10", "10 000 users and 12 sites"},
		{"last group", "1 010 users and 010 accounts", "010", "1 010 users and 12 accounts"},
		{"complete formatted number", "110,000 and 10,000 users", "10,000", "110,000 and 12 users"},
		{"complete decimal comma", "1,10 and 11,10", "1,10", "12 and 11,10"},
		{"partial formatted number", "Total 10,000.25 USD", "10,000", "Total 10,000.25 USD"},
		{"punctuation list", "Weeks: 10, 20;10 / 20. 10.", "10", "Weeks: 12, 20;12 / 20. 12."},
		{"two standalone numbers", "10 20", "10", "12 20"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := replaceSpans(tc.text, findSpans(tc.text, tc.query), len(tc.query), "12"); got != tc.want {
				t.Errorf("replacement = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestDeckFindStoredGroupedFigure(t *testing.T) {
	mc := newTestMC(t, withDeckHandles())
	const spec = `{"meta":{"title":"Site growth","template":"midnight-blue"},"slides":[{"kind":"title","title":"Ten sites serve 10,000 users","subtitle":"10 sites have opened"}]}`
	opened := deckSpecEnvelope(t, mustCall(t, mc.handleValidateDeckSpec, map[string]any{"spec": spec}))
	edits := deckSpecEnvelope(t, mustCall(t, mc.handleValidateDeckSpec, map[string]any{"deck_id": opened.DeckID, "find": "10", "replace": "12"}))
	if !edits.Stored || edits.HitCount == nil || *edits.HitCount != 1 || edits.Hits == nil || (*edits.Hits)[0].Path != "/slides/0/subtitle" {
		t.Fatalf("replacement must touch only the subtitle: %+v", edits)
	}
	stored := deckSpecEnvelope(t, mustCall(t, mc.handleValidateDeckSpec, map[string]any{"deck_id": opened.DeckID, "read": "spec"}))
	for _, text := range []string{"Ten sites serve 10,000 users", "12 sites have opened"} {
		if !strings.Contains(string(stored.Spec), text) {
			t.Errorf("stored spec missed %q: %s", text, stored.Spec)
		}
	}
}

func TestDeckFindRawPatternValues(t *testing.T) {
	const quote = `{"name":"pull-quote","values":{"quote":"We will not move the date. Everything else is negotiable.","attribution":"Amara Okafor","role":"Chair, settlement steering committee"}}`
	for _, tc := range []struct {
		name, selector, patternPath, placement string
	}{
		{"slide pattern", "blank-title", "/pattern", `"pattern":` + quote},
		{"compose segment", "horizontal", "/compose/segments/0/pattern", `"compose":{"direction":"horizontal","segments":[{"size_pct":60,"pattern":` + quote + `},{"size_pct":40,"text":{"body":"The next steering meeting will confirm delivery milestones."}}]}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mc := newTestMC(t, withDeckHandles())
			spec := fmt.Sprintf(`{"meta":{"title":"Committee review","template":"midnight-blue"},
"slides":[{"id":"committee","kind":"raw_json2pptx","slide":{
  "slide_type":"content", "layout_id":"blank-title",
  "content":[{"placeholder_id":"title","type":"text","text_value":"The committee will not move the go-live date"}],
  %s
}}]}`, tc.placement)
			opened := deckSpecEnvelope(t, mustCall(t, mc.handleValidateDeckSpec, map[string]any{"spec": spec}))
			if !opened.Stored {
				t.Fatalf("raw deck did not store: %+v", opened)
			}
			for _, selector := range []string{"pull-quote", "blank-title", "horizontal", "raw_json2pptx", "content"} {
				found := deckSpecEnvelope(t, mustCall(t, mc.handleValidateDeckSpec, map[string]any{"deck_id": opened.DeckID, "find": selector}))
				if found.HitCount == nil || *found.HitCount != 0 {
					t.Errorf("found selector %q among text: %+v", selector, found.Hits)
				}
			}
			find := map[string]any{"deck_id": opened.DeckID, "find": "Okafor"}
			found := deckSpecEnvelope(t, mustCall(t, mc.handleValidateDeckSpec, find))
			wantPath := "/slides/0/slide" + tc.patternPath + "/values/attribution"
			if found.HitCount == nil || *found.HitCount != 1 || found.Hits == nil || (*found.Hits)[0].Path != wantPath || (*found.Hits)[0].SlideID != "committee" {
				t.Fatalf("find should report %s on the committee slide: %+v", wantPath, found)
			}
			find["replace"] = "Jones"
			edited := deckSpecEnvelope(t, mustCall(t, mc.handleValidateDeckSpec, find))
			if !edited.Stored || edited.HitCount == nil || *edited.HitCount != 1 {
				t.Fatalf("replacement did not store: %+v", edited)
			}
			stored := deckSpecEnvelope(t, mustCall(t, mc.handleValidateDeckSpec, map[string]any{"deck_id": opened.DeckID, "read": "spec"}))
			for _, value := range []string{`"name":"pull-quote"`, `"layout_id":"blank-title"`, `"attribution":"Amara Jones"`, `"` + tc.selector + `"`} {
				if !strings.Contains(string(stored.Spec), value) {
					t.Errorf("stored raw slide missed %s: %s", value, stored.Spec)
				}
			}
			rendered := renderDeckSpec(t, mc, map[string]any{"deck_id": opened.DeckID})
			slideXML := readZipText(t, rendered.PptxPath, "ppt/slides/slide")
			if !strings.Contains(slideXML, "Amara Jones") || strings.Contains(slideXML, "Amara Okafor") {
				t.Error("rendered slide does not show the new attribution")
			}
		})
	}
}
