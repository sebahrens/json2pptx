package patterns

import "encoding/json"

// IsQuoteRow reports a quote-cluster of one row (up to three quotes): a
// statement set in the middle of its page rather than an exhibit that fills
// it, so it keeps the title where the deck's content titles sit
// (go-slide-creator-kfmgb).
func IsQuoteRow(pattern string, values json.RawMessage) bool {
	if pattern != "quote-cluster" {
		return false
	}
	var v struct {
		Quotes []json.RawMessage `json:"quotes"`
	}
	return json.Unmarshal(values, &v) == nil && len(v.Quotes) > 0 && len(v.Quotes) <= quoteClusterColumns
}
