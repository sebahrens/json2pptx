package semantic

import (
	"encoding/json"
	"testing"

	"github.com/sebahrens/json2pptx/internal/deckinput"
)

// Only a one-row quote cluster is a statement that leaves the deck's drawn page
// alone (go-slide-creator-kfmgb).
func TestIsQuoteRowSlide(t *testing.T) {
	slide := func(name, values string) *deckinput.SlideInput {
		return &deckinput.SlideInput{Pattern: &deckinput.PatternInput{Name: name, Values: json.RawMessage(values)}}
	}
	if !isQuoteRowSlide(slide("quote-cluster", `{"quotes":[{},{}]}`)) {
		t.Error("paired quotes are not a quote row")
	}
	if isQuoteRowSlide(slide("quote-cluster", `{"quotes":[{},{},{},{}]}`)) || isQuoteRowSlide(slide("kpi-3up", `{}`)) || isQuoteRowSlide(&deckinput.SlideInput{}) {
		t.Error("an exhibit reads as a quote row")
	}
}
