package semantic

import "testing"

func TestClaimBidFeeBounds(t *testing.T) {
	const deck = `
slides:
  - kind: table
    title: Evaluation of bids for network renewal
    headers: [Bid, Fee, Duration, Key Risk]
    rows:
      - [A, "$1,200,000", "8 weeks", Outage]
      - [B, "$980,000", "12 weeks", Delay]
      - ["C (Recommended)", "$1,050,000", "10 weeks", Migration]
  - kind: next_steps
    title: Recommendation and implementation actions
    actions:
      - {action: Authorize Bid C selection, owner: Investment Committee, date: Immediate}
      - {action: Confirm the migration plan, owner: Priya, date: 9 June}
    takeaway: `
	for _, tc := range []struct {
		name     string
		takeaway string
		mismatch string
	}{
		{"captured maximum", "Bid C satisfies all project limits (max 10 weeks and max $1.1m fee) and is recommended for selection.", ""},
		{"suffix cap", "The $1.1m fee cap applies to all bids.", ""},
		{"unabbreviated cap", "The $1,100,000 fee cap applies to all bids.", ""},
		{"stated quote", "Bid A quoted a $1.1m fee.", "$1.1m"},
		{"quote and bound", "The max $1.1m fee applies to all bidders. Bid A quoted a $1.1m fee.", "$1.1m"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := claimFindings(t, deck+tc.takeaway+"\n")
			if tc.mismatch == "" {
				if len(got) != 0 {
					t.Fatalf("a fee limit is not a quoted fee: %v", got)
				}
				return
			}
			if len(got) != 1 || got[0].Path != "slides[1].takeaway" ||
				got[0].Details["claim"] != tc.mismatch || got[0].Details["evidence_value"] != "$1,200,000" {
				t.Fatalf("expected the quoted fee to be checked against the bid table: %v", got)
			}
		})
	}
}
