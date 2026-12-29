package slides

import (
	"encoding/json"
	"strings"
	"testing"
)

// go-slide-creator-6o1r. The DeckSpec path compiled to 5 of 43 patterns, and the
// options × criteria evaluation matrix — the slide a recommendation is actually
// argued on — was not one of them. Three reviewers independently reached for it
// and had to drop to kind raw_json2pptx with a hand-written pattern block.

func compiledMatrix(t *testing.T, body map[string]any) (*optionMatrixValues, bool) {
	t.Helper()
	slide, _, err := CompileOptionMatrix(Input{Title: "Options", Body: body})
	if err != nil {
		t.Fatalf("CompileOptionMatrix: %v", err)
	}
	if slide.Pattern == nil {
		return nil, false
	}
	if slide.Pattern.Name != "table-highlight" {
		t.Fatalf("pattern = %q, want table-highlight", slide.Pattern.Name)
	}
	var values optionMatrixValues
	if err := json.Unmarshal(slide.Pattern.Values, &values); err != nil {
		t.Fatalf("unmarshal pattern values: %v", err)
	}
	return &values, true
}

func harveyMatrix(overlay map[string]any) map[string]any {
	body := map[string]any{
		"criteria": []any{"Capex", "Payback", "Risk"},
		"options": []any{
			map[string]any{"name": "Automate", "detail": "Three largest hubs", "scores": []any{1, 1, 3}},
			map[string]any{"name": "Consolidate", "scores": []any{2, 4, 3}},
			map[string]any{"name": "Partner", "scores": []any{4, 4, 1}},
		},
	}
	for k, v := range overlay {
		body[k] = v
	}
	return body
}

// go-slide-creator-n83ml: a recommendation the matrix itself scores below
// another option argues against its own ask.
func TestOptionMatrixOutscored(t *testing.T) {
	cases := []struct {
		name        string
		overlay     map[string]any
		found       bool
		rec, leader string
	}{
		{"no recommendation", nil, false, "", ""},
		{"leader recommended", map[string]any{"recommended": "Consolidate"}, false, "", ""},
		{"tie is not outscored", map[string]any{"recommended": "Partner"}, false, "", ""},
		{"outscored", map[string]any{"recommended": "Automate"}, true, "Automate", "Consolidate"},
		{"wins the decisive criterion", map[string]any{"recommended": "Automate", "decisive_criterion": "Risk"}, false, "", ""},
		{"loses the decisive criterion", map[string]any{"recommended": "Automate", "decisive_criterion": "Payback"}, true, "Automate", "Consolidate"},
		{"text scale not compared", map[string]any{"recommended": "Automate", "scale": "text"}, false, "", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rec, leader, found := OptionMatrixOutscored(harveyMatrix(c.overlay))
			if found != c.found || rec != c.rec || leader != c.leader {
				t.Errorf("got (%q, %q, %v), want (%q, %q, %v)", rec, leader, found, c.rec, c.leader, c.found)
			}
		})
	}
	rag := map[string]any{
		"criteria": []any{"Cost", "Speed"}, "scale": "rag", "recommended": "A",
		"options": []any{
			map[string]any{"name": "A", "scores": []any{"red", "amber"}},
			map[string]any{"name": "B", "scores": []any{"green", "green"}},
		},
	}
	if _, leader, found := OptionMatrixOutscored(rag); !found || leader != "B" {
		t.Errorf("RAG matrix: leader %q found %v, want B true", leader, found)
	}
}

// go-slide-creator-3hcw6: recommended takes a list. Every named row is
// highlighted, the band names them when no takeaway was authored, and a single
// value emits exactly what it always has.
func TestOptionMatrixRecommendedList(t *testing.T) {
	body := harveyMatrix(map[string]any{"recommended": []any{"consolidate", float64(2), "Consolidate"}, "highlight_label": "Recommended"})
	values, ok := compiledMatrix(t, body)
	if !ok {
		t.Fatal("matrix did not reach table-highlight")
	}
	if values.HighlightRow == nil || *values.HighlightRow != 1 || len(values.HighlightRows) != 1 || values.HighlightRows[0] != 2 {
		t.Errorf("highlight_row = %v, highlight_rows = %v; want 1 and [2]", values.HighlightRow, values.HighlightRows)
	}
	slide, links, err := CompileOptionMatrix(Input{Title: "Options", Body: body})
	if err != nil {
		t.Fatal(err)
	}
	if slide.Takeaway != "Recommended: Consolidate and Partner" {
		t.Errorf("band = %q, want it to name both options", slide.Takeaway)
	}
	if got := semanticFor(links, "slides[0].takeaway"); got != "slides[0].recommended" {
		t.Errorf("band maps to %q, want slides[0].recommended", got)
	}
	if unresolved := OptionMatrixUnresolvedReferences(harveyMatrix(map[string]any{"recommended": []any{"Consolidate", "Merge"}})); len(unresolved) != 1 || unresolved[0] != "recommended[1]" {
		t.Errorf("unresolved = %v, want [recommended[1]]", unresolved)
	}

	authored, _, err := CompileOptionMatrix(Input{Title: "Options", Takeaway: "Do both", Body: body})
	if err != nil {
		t.Fatal(err)
	}
	if authored.Takeaway != "Do both" {
		t.Errorf("an authored takeaway must be kept, got %q", authored.Takeaway)
	}

	single, _, err := CompileOptionMatrix(Input{Title: "Options", Body: harveyMatrix(map[string]any{"recommended": "Consolidate"})})
	if err != nil {
		t.Fatal(err)
	}
	if single.Takeaway != "" || strings.Contains(string(single.Pattern.Values), "highlight_rows") || !strings.Contains(string(single.Pattern.Values), `"highlight_row":1`) {
		t.Errorf("a single recommendation changed: takeaway %q, values %s", single.Takeaway, single.Pattern.Values)
	}
}

func TestOptionMatrixCompilesToTableHighlight(t *testing.T) {
	values, ok := compiledMatrix(t, harveyMatrix(nil))
	if !ok {
		t.Fatal("a 3×3 matrix did not reach table-highlight")
	}
	if len(values.Criteria) != 3 || values.Criteria[1].Label != "Payback" {
		t.Errorf("criteria = %+v", values.Criteria)
	}
	if len(values.Options) != 3 || values.Options[0].Name != "Automate" || values.Options[0].Detail != "Three largest hubs" {
		t.Errorf("options = %+v", values.Options)
	}
	// Scores keep the author's own literal so the pattern reads them on its scale.
	if got := string(values.Options[1].Scores[1]); got != "4" {
		t.Errorf("scores[1][1] = %s, want 4", got)
	}
}

func TestOptionMatrixLongDetailKeepsSparseMatrix(t *testing.T) {
	body := harveyMatrix(nil)
	options := body["options"].([]any)
	options[0].(map[string]any)["detail"] = strings.Repeat("D", 62)
	values, ok := compiledMatrix(t, body)
	if !ok || values.Options[0].Detail != strings.Repeat("D", 62) {
		t.Fatalf("62-character descriptor was lost or degraded: %+v, %v", values, ok)
	}
	if _, _, _, _, exceeded := OptionMatrixDetailBudgetIssue(body); exceeded {
		t.Error("sparse 3×3 matrix should not exceed its detail budget")
	}

	options[0].(map[string]any)["detail"] = strings.Repeat("D", 81)
	if _, ok := compiledMatrix(t, body); ok {
		t.Error("81-character descriptor should exceed the sparse matrix budget")
	}
	if i, field, actual, limit, exceeded := OptionMatrixDetailBudgetIssue(body); !exceeded || i != 0 || field != "detail" || actual != 81 || limit != 80 {
		t.Errorf("detail budget issue = (%d, %q, %d, %d, %v)", i, field, actual, limit, exceeded)
	}
}

// An author names the recommended option; they do not count rows.
func TestOptionMatrixResolvesHighlightsByName(t *testing.T) {
	values, ok := compiledMatrix(t, harveyMatrix(map[string]any{
		"recommended":        "consolidate", // case-insensitive
		"decisive_criterion": "Payback",
		"highlight_label":    "Recommended",
	}))
	if !ok {
		t.Fatal("matrix did not reach table-highlight")
	}
	if values.HighlightRow == nil || *values.HighlightRow != 1 {
		t.Errorf("highlight_row = %v, want 1 (Consolidate)", values.HighlightRow)
	}
	if values.HighlightCol == nil || *values.HighlightCol != 1 {
		t.Errorf("highlight_col = %v, want 1 (Payback)", values.HighlightCol)
	}
	if values.HighlightLabel != "Recommended" {
		t.Errorf("highlight_label = %q", values.HighlightLabel)
	}

	// An explicit index works too, and an out-of-range one is ignored rather
	// than emitting a highlight the pattern would refuse.
	values, _ = compiledMatrix(t, harveyMatrix(map[string]any{"recommended": float64(2)}))
	if values.HighlightRow == nil || *values.HighlightRow != 2 {
		t.Errorf("highlight_row = %v, want 2", values.HighlightRow)
	}
	values, _ = compiledMatrix(t, harveyMatrix(map[string]any{"recommended": float64(9)}))
	if values.HighlightRow != nil {
		t.Errorf("highlight_row = %v for an out-of-range index, want none", *values.HighlightRow)
	}
}

func TestOptionMatrixAcceptsFieldAliases(t *testing.T) {
	values, ok := compiledMatrix(t, map[string]any{
		"columns": []any{map[string]any{"label": "Cost"}, "Speed"},
		"rows": []any{
			map[string]any{"option": "A", "description": "first", "values": []any{"green", "amber"}},
			map[string]any{"title": "B", "values": []any{"red", "green"}},
		},
		"scale": "rag",
	})
	if !ok {
		t.Fatal("aliased matrix did not reach table-highlight")
	}
	if values.Criteria[0].Label != "Cost" || values.Criteria[1].Label != "Speed" {
		t.Errorf("criteria = %+v", values.Criteria)
	}
	if values.Options[0].Name != "A" || values.Options[0].Detail != "first" {
		t.Errorf("options[0] = %+v", values.Options[0])
	}
	if values.Scale != "rag" {
		t.Errorf("scale = %q, want rag", values.Scale)
	}
}

// A per-column scale lets one matrix mix Harvey balls with a text column.
func TestOptionMatrixPerColumnScale(t *testing.T) {
	values, ok := compiledMatrix(t, map[string]any{
		"criteria": []any{"Fit", map[string]any{"label": "Owner", "scale": "text"}},
		"options": []any{
			map[string]any{"name": "A", "scores": []any{4, "Ops"}},
			map[string]any{"name": "B", "scores": []any{2, "Finance"}},
		},
	})
	if !ok {
		t.Fatal("mixed-scale matrix did not reach table-highlight")
	}
	if values.Criteria[1].Scale != "text" {
		t.Errorf("criteria[1].scale = %q, want text", values.Criteria[1].Scale)
	}
}

func TestOptionMatrixDegradesOutsideThePatternBounds(t *testing.T) {
	tests := []struct {
		name  string
		body  map[string]any
		want  []string
		table bool // a native table holds it (go-slide-creator-et3e3); else scored bullets
	}{
		{
			name:  "one criterion is a ranking, not a matrix",
			table: true,
			body: map[string]any{
				"criteria": []any{"Cost"},
				"options": []any{
					map[string]any{"name": "A", "scores": []any{1}},
					map[string]any{"name": "B", "scores": []any{2}},
				},
			},
			want: []string{"A", "1", "B", "2"},
		},
		{
			name: "a row with the wrong number of scores",
			body: map[string]any{
				"criteria": []any{"Cost", "Speed"},
				"options": []any{
					map[string]any{"name": "A", "scores": []any{1, 2}},
					map[string]any{"name": "B", "scores": []any{3}},
				},
			},
			want: []string{"A (Cost: 1; Speed: 2)", "B (Cost: 3)"},
		},
		{
			name:  "a score the scale cannot read",
			table: true,
			body: map[string]any{
				"criteria": []any{"Cost", "Speed"},
				"options": []any{
					map[string]any{"name": "A", "scores": []any{"yes", "no"}},
					map[string]any{"name": "B", "scores": []any{1, 2}},
				},
				"scale": "harvey",
			},
			want: []string{"A", "yes", "no", "B"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			slide, _, err := CompileOptionMatrix(Input{Title: "Options", Body: tt.body})
			if err != nil {
				t.Fatalf("CompileOptionMatrix: %v", err)
			}
			if slide.Pattern != nil {
				t.Fatalf("expected the scored-bullet fallback, got pattern %q", slide.Pattern.Name)
			}
			if tt.table {
				cells := slide.ShapeGrid.Rows[0].Cells
				if len(cells) != 1 || cells[0].Table == nil {
					t.Fatalf("expected the native-table fallback: %+v", slide)
				}
				var all []string
				for _, row := range cells[0].Table.Rows {
					for _, c := range row {
						all = append(all, c.Content)
					}
				}
				joined := strings.Join(all, "|")
				for _, w := range tt.want {
					if !strings.Contains(joined, w) {
						t.Errorf("table %q lacks %q", joined, w)
					}
				}
				return
			}
			if len(slide.Content) < 2 || slide.Content[1].BulletsValue == nil {
				t.Fatalf("no bullets block: %+v", slide.Content)
			}
			got := *slide.Content[1].BulletsValue
			if len(got) != len(tt.want) {
				t.Fatalf("bullets = %v, want %v", got, tt.want)
			}
			for i := range tt.want {
				if !strings.Contains(got[i], tt.want[i]) {
					t.Errorf("bullets[%d] = %q, want it to contain %q", i, got[i], tt.want[i])
				}
			}
		})
	}
}

// A badge over the pattern's budget costs the badge, not the whole matrix: the
// row it marks is highlighted either way, and losing the table over a label
// would be the wrong trade.
func TestOptionMatrixKeepsBadgeWithinBudget(t *testing.T) {
	values, ok := compiledMatrix(t, harveyMatrix(map[string]any{
		"recommended":     "Consolidate",
		"highlight_label": "Recommended",
	}))
	if !ok || values.HighlightLabel != "Recommended" {
		t.Fatalf("a badge within budget must render: %+v", values)
	}

	long := strings.Repeat("x", 40)
	values, ok = compiledMatrix(t, harveyMatrix(map[string]any{
		"recommended":     "Consolidate",
		"highlight_label": long,
	}))
	if !ok {
		t.Fatal("an over-long badge must not cost the whole matrix")
	}
	if values.HighlightLabel != "" {
		t.Errorf("highlight_label = %q, want it dropped", values.HighlightLabel)
	}
	if values.HighlightRow == nil {
		t.Error("the row is still highlighted without its badge")
	}
	if OptionMatrixLabelFits(long) {
		t.Error("OptionMatrixLabelFits must report the over-long badge so validation can warn")
	}
}

// OptionMatrixPatternFeasible is what explain and validate consult, so it has to
// agree with the compiler on every input.
func TestOptionMatrixPatternFeasibleMatchesCompile(t *testing.T) {
	bodies := []map[string]any{
		harveyMatrix(nil),
		harveyMatrix(map[string]any{"scale": "rag"}),
		{"criteria": []any{"a"}, "options": []any{map[string]any{"name": "A", "scores": []any{1}}}},
		{"criteria": []any{"a", "b"}, "options": []any{map[string]any{"name": "A", "scores": []any{1, 2}}}},
		{"criteria": []any{"a", "b"}, "options": []any{
			map[string]any{"name": "A", "scores": []any{1, 2}},
			map[string]any{"name": "B", "scores": []any{9, 9}},
		}},
		{},
	}
	for _, body := range bodies {
		slide, _, err := CompileOptionMatrix(Input{Title: "T", Body: body})
		if err != nil {
			t.Fatalf("compile %v: %v", body, err)
		}
		compiled := slide.Pattern != nil
		if got := OptionMatrixPatternFeasible(body); got != compiled {
			t.Errorf("OptionMatrixPatternFeasible(%v) = %v, compile emitted pattern = %v", body, got, compiled)
		}
	}
}

// Rows flagged by a status badge are not called recommended
// (go-slide-creator-4666k).
func TestOptionMatrixFlaggedRowsWriteNoRecommendation(t *testing.T) {
	for label, want := range map[string]string{
		"":                "Recommended: Operational and Cyber",
		"Recommended":     "Recommended: Operational and Cyber",
		"Preferred":       "Recommended: Operational and Cyber",
		"Breached":        "",
		"Red":             "",
		"Needs decision":  "",
		"Not recommended": "",
	} {
		body := map[string]any{
			"criteria": []any{"Status", "Trend"}, "scale": "rag", "highlight_label": label,
			"options": []any{
				map[string]any{"name": "Credit", "scores": []any{"green", "green"}},
				map[string]any{"name": "Operational", "scores": []any{"red", "red"}},
				map[string]any{"name": "Cyber", "scores": []any{"red", "amber"}},
			},
			"recommended": []any{"Operational", "Cyber"},
		}
		slide, _, err := CompileOptionMatrix(Input{Body: body})
		if err != nil {
			t.Fatalf("%q: %v", label, err)
		}
		if slide.Takeaway != want {
			t.Errorf("highlight_label %q: takeaway = %q, want %q", label, slide.Takeaway, want)
		}
	}
}
