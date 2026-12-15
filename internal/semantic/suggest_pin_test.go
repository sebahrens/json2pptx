package semantic

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

// suggestPinInputs mixes ASCII typos, case changes, near-misses at the limit
// and non-ASCII keys, so a change of the shared edit distance shows up here.
var suggestPinInputs = []string{
	"", "t", "tilte", "titel", "Title", "SLIDES", "slidez", "slds", "meta", "mëta",
	"títle", "slídes", "templte", "template_id", "metadata", "accent_strategy", "accent_stratgy",
	"snapshot", "kpi_snapshot", "kpisnapshot", "kpi_snapsht", "bullets", "bulets", "stages",
	"日本語", "titl€", "chart", "tabel", "colour", "colum", "summary", "sumary", "xyzzy",
}

// TestSuggestPinned pins every call site's suggestion for a table of typos so
// the shared textdist helper keeps the did-you-mean output identical.
func TestSuggestPinned(t *testing.T) {
	known := []string{"title", "slides", "template", "bullets", "items", "steps", "summary", "columns", "chart_type"}
	var got strings.Builder
	for _, in := range suggestPinInputs {
		fmt.Fprintf(&got, "%q top=%q meta=%q key=%q suggest=%q kind=%q\n", in,
			suggestTopLevel(in), suggestMeta(in), closestKey(in, known), suggestKey(in, known), nearestKind(in))
	}
	if p := os.Getenv("PIN_DUMP"); p != "" {
		_ = os.WriteFile(p, []byte(got.String()), 0o644)
	}
	if got.String() != suggestPinWant {
		t.Fatalf("suggestions drifted:\n%s", got.String())
	}
}

const suggestPinWant = `"" top="" meta="" key="" suggest="" kind=""
"t" top="" meta="" key="" suggest="" kind=""
"tilte" top="" meta="title" key="title" suggest="title" kind="title"
"titel" top="" meta="title" key="title" suggest="title" kind="title"
"Title" top="meta.title" meta="title" key="title" suggest="title" kind="title"
"SLIDES" top="slides" meta="" key="" suggest="" kind=""
"slidez" top="slides" meta="" key="slides" suggest="slides" kind=""
"slds" top="slides" meta="" key="slides" suggest="slides" kind=""
"meta" top="meta" meta="" key="" suggest="" kind=""
"mëta" top="meta" meta="" key="" suggest="" kind=""
"títle" top="" meta="title" key="title" suggest="title" kind="title"
"slídes" top="slides" meta="" key="slides" suggest="slides" kind=""
"templte" top="" meta="template" key="template" suggest="template" kind=""
"template_id" top="" meta="" key="template" suggest="template" kind=""
"metadata" top="" meta="" key="" suggest="" kind=""
"accent_strategy" top="" meta="accent_strategy" key="" suggest="" kind=""
"accent_stratgy" top="" meta="accent_strategy" key="" suggest="" kind=""
"snapshot" top="" meta="" key="" suggest="" kind="kpi_snapshot"
"kpi_snapshot" top="" meta="" key="" suggest="" kind="kpi_snapshot"
"kpisnapshot" top="" meta="" key="" suggest="" kind="kpi_snapshot"
"kpi_snapsht" top="" meta="" key="" suggest="" kind="kpi_snapshot"
"bullets" top="" meta="" key="bullets" suggest="bullets" kind=""
"bulets" top="" meta="" key="bullets" suggest="bullets" kind=""
"stages" top="" meta="" key="" suggest="steps" kind="maturity_stages"
"日本語" top="" meta="" key="" suggest="" kind="org"
"titl€" top="" meta="title" key="title" suggest="title" kind="title"
"chart" top="" meta="" key="" suggest="" kind=""
"tabel" top="" meta="" key="" suggest="" kind="table"
"colour" top="" meta="" key="" suggest="" kind=""
"colum" top="" meta="" key="columns" suggest="columns" kind=""
"summary" top="" meta="" key="summary" suggest="summary" kind="executive_summary"
"sumary" top="" meta="" key="summary" suggest="summary" kind=""
"xyzzy" top="" meta="" key="" suggest="" kind=""
`
