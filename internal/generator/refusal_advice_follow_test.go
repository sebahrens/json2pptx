package generator

import (
	"context"
	"errors"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/testutil"
)

// adviceBullets are the nine-sentence bullets of the reviewer's repro
// (go-slide-creator-avsad), in the two-column layout of studio-rail.
var adviceBullets = []string{
	"Revenue in the northern region grew by nine percent while the southern region stayed flat for the third quarter in a row",
	"Customer churn fell to four percent after the loyalty programme relaunch in March across all eleven markets we serve",
	"Operating costs rose by six percent because of energy prices and two unplanned maintenance shutdowns at the main plant",
	"The new pricing model lifted average order value by twelve percent but reduced order frequency among small accounts",
	"Hiring is behind plan by forty roles, mostly engineers, which delays the platform migration by about one quarter",
	"Working capital improved after supplier terms were renegotiated, releasing eighteen million in cash this year",
	"Three of the five strategic initiatives are on track and two need a decision from the board before the summer",
	"Regulatory approval for the second site is expected in autumn, later than planned, with limited impact on volume",
	"Customer satisfaction scores improved in every segment except enterprise, where onboarding still takes too long",
}

func generateAdviceDeck(t *testing.T, bullets []string) error {
	t.Helper()
	_, err := Generate(context.Background(), GenerationRequest{
		TemplatePath:          filepath.Join(testutil.TemplatesDir(), "studio-rail.pptx"),
		OutputPath:            filepath.Join(t.TempDir(), "deck.pptx"),
		ExcludeTemplateSlides: true,
		Slides: []SlideSpec{{LayoutID: "slideLayout3", Content: []ContentItem{
			{PlaceholderID: "title", Type: ContentText, Value: "Year in review shows growth with rising costs"},
			{PlaceholderID: "body", Type: ContentBullets, Value: bullets},
			{PlaceholderID: "body_2", Type: ContentBullets, Value: []string{"Short one", "Short two"}},
		}}},
	})
	return err
}

// shortenTrailing keeps the first n characters of the bullets, dropping the
// bullets after the cut.
func shortenTrailing(bullets []string, n int) []string {
	var out []string
	for _, b := range bullets {
		if n <= 0 {
			break
		}
		r := []rune(b)
		if len(r) > n {
			r = r[:n]
		}
		n -= len(r)
		out = append(out, strings.TrimSpace(string(r)))
	}
	return out
}

// shortenEvenly cuts every bullet to the same share of n over the total.
func shortenEvenly(bullets []string, n int) []string {
	total := 0
	for _, b := range bullets {
		total += len([]rune(b))
	}
	out := make([]string, len(bullets))
	for i, b := range bullets {
		r := []rune(b)
		out[i] = strings.TrimSpace(string(r[:len(r)*n/total]))
	}
	return out
}

// TestRefusalAdviceBudgetHoldsWhenFollowed covers go-slide-creator-avsad: the
// character budget in a refusal is measured with the paragraphs, spacing and
// indents of the fit that refused, so a text cut to it, by either route, is
// not refused, and the box it names is never smaller than the one refused.
func TestRefusalAdviceBudgetHoldsWhenFollowed(t *testing.T) {
	budget := regexp.MustCompile(`at most (\d+) characters`)
	box := regexp.MustCompile(`\[box ([0-9.]+) x ([0-9.]+)in`)
	bigger := regexp.MustCompile(`text box at least ([0-9.]+) x ([0-9.]+)in`)
	total := 0
	for _, b := range adviceBullets {
		total += len([]rune(b))
	}
	// The refused deck and a borderline one: the same nine bullets cut by a
	// tenth, still too long for the narrow column.
	for _, n := range []int{100, 90} { // percent of the text kept
		bullets := adviceBullets
		if n < 100 {
			bullets = shortenEvenly(adviceBullets, total*n/100)
		}
		err := generateAdviceDeck(t, bullets)
		var refusal *ReadabilityRefusal
		if !errors.As(err, &refusal) {
			t.Fatalf("%d%% of the text: want a refusal, got %v", n, err)
		}
		msg := refusal.Loss.Message
		m := budget.FindStringSubmatch(msg)
		if m == nil {
			t.Fatalf("%d%% of the text: no character budget in %q", n, msg)
		}
		fits, _ := strconv.Atoi(m[1])
		for name, cut := range map[string][]string{"trailing": shortenTrailing(bullets, fits), "evenly": shortenEvenly(bullets, fits)} {
			if err := generateAdviceDeck(t, cut); err != nil {
				t.Errorf("%d%% of the text cut %s to the advised %d characters is still refused: %v", n, name, fits, err)
			}
		}
		if b, c := box.FindStringSubmatch(msg), bigger.FindStringSubmatch(msg); b != nil && c != nil {
			bw, _ := strconv.ParseFloat(b[1], 64)
			bh, _ := strconv.ParseFloat(b[2], 64)
			cw, _ := strconv.ParseFloat(c[1], 64)
			ch, _ := strconv.ParseFloat(c[2], 64)
			if cw < bw || ch <= bh {
				t.Errorf("%d%% of the text: advises a box %.1f x %.1f, not larger than the refused %.2f x %.2f", n, cw, ch, bw, bh)
			}
		}
	}
}
