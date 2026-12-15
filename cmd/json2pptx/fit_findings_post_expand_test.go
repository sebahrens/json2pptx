package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/patterns"
)

func assertBudgetFindingAcrossTemplates(t *testing.T, pattern string, values any, field, target string, overrides ...any) {
	t.Helper()
	assertPatternFindingAcrossTemplates(t, patterns.ErrCodeBodyTooLong, pattern, values, field, target, overrides...)
}

func assertPatternFindingAcrossTemplates(t *testing.T, code, pattern string, values any, field, target string, overrides ...any) {
	t.Helper()
	encoded, err := json.Marshal(values)
	if err != nil {
		t.Fatal(err)
	}
	var encodedOverrides json.RawMessage
	if len(overrides) > 0 {
		encodedOverrides, err = json.Marshal(overrides[0])
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, templateName := range schemaMaximaRunTemplateNames(t) {
		t.Run(templateName, func(t *testing.T) {
			t.Parallel() // Each template has independent read-only geometry and findings.
			layouts, width, height := schemaMaximaLayouts(t, templateName)
			deck := &PresentationInput{Template: templateName, Slides: []SlideInput{{
				SlideType: "content", LayoutID: "blank-title",
				Pattern: &PatternInput{Name: pattern, Values: encoded, Overrides: encodedOverrides},
			}}}
			findings := collectFitFindings(deck, layouts, width, height, nil)
			for _, finding := range findings {
				if finding.Code == code &&
					strings.Contains(finding.Message, field) && strings.Contains(finding.Message, target) {
					return
				}
			}
			t.Fatalf("%s %s budget %q missing from fit report: %+v", pattern, field, target, findings)
		})
	}
}

func TestBMCCellBudgetWarningReachesFitReportAcrossTemplates(t *testing.T) {
	values := bmcProbeValues()
	values.KeyActivities.Bullets = []string{strings.Repeat("long ", 30), "short", "short"}
	assertBudgetFindingAcrossTemplates(t, "bmc-canvas", values, "key_activities.bullets[0]", "about 20 characters")
}

func TestDriverTreeBudgetWarningReachesFitReportAcrossTemplates(t *testing.T) {
	values := &patterns.DriverTreeValues{Root: patterns.DriverTreeNode{Label: "Root"}}
	for _, count := range []int{4, 4, 2} {
		branch := patterns.DriverTreeBranch{Label: "Branch"}
		for i := 0; i < count; i++ {
			branch.Leaves = append(branch.Leaves, "Item")
		}
		values.Branches = append(values.Branches, branch)
	}
	values.Branches[0].Leaves[0] = strings.Repeat("long ", 20)
	assertBudgetFindingAcrossTemplates(t, "driver-tree", values, "branches[0].leaves[0]", "about 61 per leaf")
}
func TestComparisonBudgetWarningReachesFitReportAcrossTemplates(t *testing.T) {
	values := &patterns.Comparison2colValues{Headers: [2]string{"Left", "Right"}}
	for i := 0; i < 7; i++ {
		values.Rows = append(values.Rows, patterns.Comparison2colRow{Left: "Item", Right: "Other"})
	}
	values.Rows[6].Right = strings.Repeat("word ", 20)
	assertBudgetFindingAcrossTemplates(t, "comparison-2col", values, "rows[6].right", "about 65 characters")
}
func TestRoadmapPhasedBudgetWarningReachesFitReportAcrossTemplates(t *testing.T) {
	values := &patterns.RoadmapPhasedValues{}
	for i := 0; i < 8; i++ {
		values.Phases = append(values.Phases, "Q")
	}
	for i := 0; i < 6; i++ {
		ws := patterns.RoadmapWorkstream{Name: "Team"}
		for j := 0; j < 8; j++ {
			ws.Items = append(ws.Items, "Task")
		}
		values.Workstreams = append(values.Workstreams, ws)
	}
	values.Workstreams[2].Items[4] = strings.Repeat("word ", 10)
	assertBudgetFindingAcrossTemplates(t, "roadmap-phased", values, "workstreams[2].items[4]", "about 7 per activity pill")
}
func TestTeamBiosBudgetWarningReachesFitReportAcrossTemplates(t *testing.T) {
	values := &patterns.TeamBiosValues{}
	for i := 0; i < 5; i++ {
		values.Members = append(values.Members, patterns.TeamBiosMember{Name: "Jane Doe", Role: "Lead", Bio: "Short"})
	}
	values.Members[4].Bio = strings.Repeat("word ", 30)
	assertBudgetFindingAcrossTemplates(t, "team-bios", values, "members[4].bio", "about 40 bio characters")
}
func TestSwimlaneBudgetWarningReachesFitReportAcrossTemplates(t *testing.T) {
	values := &patterns.SwimlaneValues{}
	for i := 0; i < 6; i++ {
		lane := patterns.SwimlaneLane{Actor: "Team"}
		for j := 0; j < 8; j++ {
			lane.Steps = append(lane.Steps, "Task")
		}
		values.Lanes = append(values.Lanes, lane)
	}
	values.Lanes[5].Steps[7] = strings.Repeat("word ", 10)
	assertBudgetFindingAcrossTemplates(t, "swimlane", values, "lanes[5].steps[7]", "about 10 per step")
}
func TestNumberedStepBudgetWarningReachesFitReportAcrossTemplates(t *testing.T) {
	values := &patterns.NumberedStepStripValues{Style: "chevron"}
	for i := 0; i < 6; i++ {
		values.Steps = append(values.Steps, patterns.NumberedStepStripStep{Label: "Step", Body: "Detail"})
	}
	values.Steps[4].Label = strings.Repeat("word ", 10)
	assertBudgetFindingAcrossTemplates(t, "numbered-step-strip", values, "steps[4].label", "about 16 readable label characters")
}
func TestKPIInlineBudgetWarningReachesFitReportAcrossTemplates(t *testing.T) {
	values := patterns.KPINupValues{}
	for i := 0; i < 5; i++ {
		values = append(values, patterns.KPICell{Big: "42%", Small: "Revenue"})
	}
	values[3].Big = "12345678"
	values[3].Small = strings.Repeat("C", 32)
	values[3].Icon = &patterns.IconRef{Name: "rocket"}
	assertBudgetFindingAcrossTemplates(t, "kpi-inline", values, "values[3].small", "about 31 caption characters")
}

func TestHorizontalBarBudgetWarningReachesFitReportAcrossTemplates(t *testing.T) {
	values := &patterns.HorizontalBarCalloutsValues{Unit: "%"}
	for i := 0; i < 8; i++ {
		values.Bars = append(values.Bars, patterns.HorizontalBarCalloutsBar{Label: "Item", Value: 80, Callout: "Insight"})
	}
	values.Bars[3].Callout = strings.Repeat("C", 51)
	assertBudgetFindingAcrossTemplates(t, "horizontal-bar-with-callouts", values, "bars[3].callout", "about 50 characters")
}

func TestAgendaWithImagesBudgetWarningReachesFitReportAcrossTemplates(t *testing.T) {
	values := &patterns.AgendaWithImagesValues{}
	for i := 0; i < 4; i++ {
		values.Items = append(values.Items, patterns.AgendaWithImagesItem{Title: "Title", Subtitle: "Summary", ImageLabel: "Image"})
	}
	values.Items[2].Title = strings.Repeat("T", 65)
	values.Items[2].Subtitle = strings.Repeat("S", 66)
	assertBudgetFindingAcrossTemplates(t, "agenda-with-images", values, "items[2].subtitle", "about 65 subtitle characters")
}

func TestAgendaWithImagesFullAgendaWarningReachesFitReportAcrossTemplates(t *testing.T) {
	values := &patterns.AgendaWithImagesValues{}
	for i := 0; i < 6; i++ {
		values.Items = append(values.Items, patterns.AgendaWithImagesItem{Title: "Title", ImageLabel: "Image"})
	}
	values.Items[4].Title = strings.Repeat("T", 80)
	values.Items[4].Subtitle = "Summary"
	assertBudgetFindingAcrossTemplates(t, "agenda-with-images", values, "items[4].subtitle", "no readable subtitle room")
}

func TestPhaseRoadmapBudgetWarningsReachFitReportAcrossTemplates(t *testing.T) {
	values := &patterns.PhaseRoadmapValues{}
	for i := 0; i < 6; i++ {
		values.Phases = append(values.Phases, patterns.PhaseRoadmapPhase{Name: "Plan", DateLabel: "Q1", Description: "Brief", Milestone: "Gate"})
	}
	values.Phases[2].DateLabel = strings.Repeat("D", 17)
	values.Phases[2].Milestone = strings.Repeat("M", 17)
	assertBudgetFindingAcrossTemplates(t, "phase-roadmap", values, "phases[2].date_label", "about 16 readable date-label characters")
	assertBudgetFindingAcrossTemplates(t, "phase-roadmap", values, "phases[2].milestone", "about 16 readable milestone characters")
}

func TestTimelineHorizontalBudgetWarningsReachFitReportAcrossTemplates(t *testing.T) {
	values := patterns.TimelineHorizontalValues{}
	for i := 0; i < 7; i++ {
		values = append(values, patterns.TimelineStop{Label: "Launch", Date: "Q1", Body: "Brief"})
	}
	values[3].Label = strings.Repeat("L", 40)
	values[3].Body = strings.Repeat("B", 41)
	assertBudgetFindingAcrossTemplates(t, "timeline-horizontal", &values, "values[3].body", "about 40 readable body characters")
	values[3].Label = strings.Repeat("L", 60)
	values[3].Body = strings.Repeat("B", 33)
	chevron := &patterns.TimelineHorizontalOverrides{Style: "chevron"}
	assertBudgetFindingAcrossTemplates(t, "timeline-horizontal", &values, "values[3].body", "7-stop chevron holds", chevron)
}

func TestTimelineGanttDroppedBodyReachesFitReportAcrossTemplates(t *testing.T) {
	values := patterns.TimelineHorizontalValues{
		{Label: "Plan", Date: "Q1", EndDate: "Q2"},
		{Label: "Build", Date: "Q2", EndDate: "Q3", Body: "Critical handoff"},
		{Label: "Launch", Date: "Q3", EndDate: "Q4"},
	}
	assertPatternFindingAcrossTemplates(t, patterns.ErrCodeContentDropped, "timeline-horizontal", &values,
		"values[1].body", "not rendered in gantt style", &patterns.TimelineHorizontalOverrides{Style: "gantt"})
}

func TestStylishPanelsBudgetWarningReachesFitReportAcrossTemplates(t *testing.T) {
	values := patterns.StylishPanelsValues{}
	for i := 0; i < 5; i++ {
		panel := patterns.StylishPanelsItem{Title: strings.Repeat("T", 80)}
		for j := 0; j < 8; j++ {
			panel.Body = append(panel.Body, strings.Repeat("B", 27))
		}
		values = append(values, panel)
	}
	assertBudgetFindingAcrossTemplates(t, "stylish-panels", &values, "values[0].body", "about 25 characters per bullet")
}

func TestHeroDetailBudgetWarningReachesFitReportAcrossTemplates(t *testing.T) {
	values := &patterns.HeroDetailValues{Hero: patterns.HeroDetailHero{Value: "$2.4B", Label: "Market size"}}
	for i := 0; i < 4; i++ {
		values.Details = append(values.Details, patterns.HeroDetailItem{Title: "Driver", Body: "Brief"})
	}
	values.Details[2].Icon = &patterns.IconRef{Name: "rocket"}
	values.Details[2].Title = strings.Repeat("T", 25)
	values.Details[2].Body = strings.Repeat("B", 31)
	assertBudgetFindingAcrossTemplates(t, "hero-detail", values, "details[2].body", "about 30 readable body characters")
}

func TestTableHighlightPairedCopyWarningReachesFitReportAcrossTemplates(t *testing.T) {
	values := &patterns.TableHighlightValues{Scale: "harvey"}
	for i := 0; i < 6; i++ {
		values.Criteria = append(values.Criteria, patterns.TableHighlightCriterion{Label: "Quality"})
	}
	for i := 0; i < 3; i++ {
		option := patterns.TableHighlightOption{Name: strings.Repeat("N", 40), Detail: strings.Repeat("D", 60)}
		for j := 0; j < 6; j++ {
			option.Scores = append(option.Scores, "3")
		}
		values.Options = append(values.Options, option)
	}
	assertBudgetFindingAcrossTemplates(t, "table-highlight", values, "options[0].detail has 60 characters beside a 40-character name", "pairs about 30 each")
}

func TestQuoteClusterCombinedCopyWarningReachesFitReportAcrossTemplates(t *testing.T) {
	values := &patterns.QuoteClusterValues{}
	for i := 0; i < 8; i++ {
		values.Quotes = append(values.Quotes, patterns.QuoteClusterItem{
			Text: strings.Repeat("word ", 48), Name: strings.Repeat("name ", 12), Title: strings.Repeat("role ", 16),
		})
	}
	assertBudgetFindingAcrossTemplates(t, "quote-cluster", values, "quotes.text/name/title", "near 81 beside a name")
}

func TestDualOrgLadderDenseTitleWarningReachesFitReportAcrossTemplates(t *testing.T) {
	values := &patterns.DualOrgLadderValues{OrgA: "Client", OrgB: "Partner"}
	for i := 0; i < 4; i++ {
		values.Rows = append(values.Rows, patterns.DualOrgLadderRow{ANameField: "Alex Chen", ATitle: "Programme Lead", BNameField: "Bob Jones", BTitle: "Partner"})
	}
	values.Rows[2].ATitle = strings.Repeat("T", 66)
	assertBudgetFindingAcrossTemplates(t, "dual-org-ladder", values, "rows[2].a_title", "about 62 title characters", &patterns.DualOrgLadderOverrides{Style: "lines"})
	// The default bands only run short when name and title are both long.
	values.Rows[2].ANameField = strings.Repeat("N", 56)
	assertBudgetFindingAcrossTemplates(t, "dual-org-ladder", values, "rows[2].a_title", "about 60 title characters beside a name over 51")
}

func TestStateShiftHubDenseDescriptionWarningReachesFitReportAcrossTemplates(t *testing.T) {
	values := &patterns.StateShiftHubValues{HubLabel: "Today vs. target", LeftHeader: "TODAY", RightHeader: "TARGET"}
	for i := 0; i < 4; i++ {
		values.Pairs = append(values.Pairs, patterns.StateShiftPair{Title: "Stage", Before: "Manual work", After: "Automated work"})
	}
	values.Pairs[2].After = strings.Repeat("word ", 28)
	assertBudgetFindingAcrossTemplates(t, "state-shift-hub", values, "pairs[2].after", "stage row with 4 pairs")
}

func TestExecSummaryDenseSupportWarningReachesFitReportAcrossTemplates(t *testing.T) {
	values := &patterns.ExecSummaryValues{BottomLine: "Act now"}
	for i := 0; i < 5; i++ {
		// Leads at the 90-character maximum as well: the designer templates'
		// taller content areas hold five one-word leads over the 200-character
		// supports, so the payload is dense on every template only this way.
		values.Points = append(values.Points, patterns.ExecSummaryPoint{Lead: strings.TrimSpace(strings.Repeat("Conclusion ", 8)[:88]), Support: strings.Repeat("S", 200)})
	}
	// With the template's content area the warning is the measured fit, not the
	// character average (go-slide-creator-n7q73).
	assertBudgetFindingAcrossTemplates(t, "exec-summary", values, "exec-summary needs", "smallest readable type scale")
}

func TestWaterfallBridgeTenColumnLabelWarningReachesFitReportAcrossTemplates(t *testing.T) {
	values := &patterns.WaterfallBridgeValues{}
	for i := 0; i < 10; i++ {
		values.Columns = append(values.Columns, patterns.WaterfallBridgeColumn{Label: "Driver", Value: 10, Type: "delta"})
	}
	values.Columns[0].Type = "total"
	values.Columns[0].Value = 100
	values.Columns[9].Type = "subtotal"
	values.Columns[4].Label = strings.Repeat("L", 11)
	assertBudgetFindingAcrossTemplates(t, "waterfall-bridge", values, "columns[4].label", "about 10 readable label characters")
}

func TestStatHeroCombinedWideCopyWarningReachesFitReportAcrossTemplates(t *testing.T) {
	values := &patterns.StatHeroValues{Value: strings.Repeat("W", 20), Unit: strings.Repeat("W", 10), Label: strings.Repeat("W", 80), Context: strings.Repeat("W", 120), Source: strings.Repeat("W", 80)}
	assertBudgetFindingAcrossTemplates(t, "stat-hero", values, "values.value/unit/label/context/source", "holds about 120")
}

func TestSCQASummarySharedRowBudgetReachesFitReportAcrossTemplates(t *testing.T) {
	values := &patterns.SCQASummaryValues{
		Situation: patterns.SCQAText{"Current position"}, Complication: patterns.SCQAText{"New pressure"},
		Questions: []string{strings.Repeat("Q", 107), strings.Repeat("Q", 107), strings.Repeat("Q", 107)},
		Answer:    []string{"Take action"},
	}
	assertBudgetFindingAcrossTemplates(t, "scqa-summary", values, "questions", "about 105 characters per bullet")
}

func TestAgendaDenseUnbrokenTitleWarningReachesFitReportAcrossTemplates(t *testing.T) {
	values := &patterns.AgendaValues{Items: make([]string, 8)}
	for i := range values.Items {
		values.Items[i] = "Section title"
	}
	values.Items[2] = strings.Repeat("W", 60)
	assertBudgetFindingAcrossTemplates(t, "agenda", values, "items[2]", "about 59 wide characters")
}

func TestValueChainDenseUnbrokenDescriptionWarningReachesFitReportAcrossTemplates(t *testing.T) {
	values := &patterns.ValueChainValues{Steps: make([]patterns.ValueChainStep, 10)}
	for i := range values.Steps {
		values.Steps[i] = patterns.ValueChainStep{Label: "Stage", Description: "Brief description"}
	}
	values.Steps[3].Description = strings.Repeat("W", 85)
	assertBudgetFindingAcrossTemplates(t, "value-chain", values, "steps[3].description", "about 72 wide characters")
}

func TestStrategyHouseDenseSharedBulletBudgetReachesFitReportAcrossTemplates(t *testing.T) {
	values := &patterns.StrategyHouseValues{Objective: "Grow", Foundation: "Capabilities", RoofBadges: []string{"Vision"}}
	for i := 0; i < 5; i++ {
		pillar := patterns.StrategyHousePillar{Title: "Growth"}
		for j := 0; j < 5; j++ {
			pillar.Body = append(pillar.Body, strings.Repeat("B", 39))
		}
		values.Pillars = append(values.Pillars, pillar)
	}
	assertBudgetFindingAcrossTemplates(t, "strategy-house", values, "pillars.body", "about 25 characters per bullet")
}

func TestJourneyMaturityDenseUnbrokenDescriptionWarningReachesFitReportAcrossTemplates(t *testing.T) {
	values := &patterns.JourneyMaturityValues{Stages: make([]patterns.JourneyMaturityStage, 6)}
	for i := range values.Stages {
		values.Stages[i] = patterns.JourneyMaturityStage{Label: "Stage", Description: "Brief description"}
	}
	values.Stages[2].Description = strings.Repeat("W", 103)
	assertBudgetFindingAcrossTemplates(t, "journey-maturity-model", values, "stages[2].description", "about 95 wide characters")
}

func TestProcessFlowCompactPointedLabelBudgetReachesFitReportAcrossTemplates(t *testing.T) {
	values := &patterns.ProcessFlowValues{Steps: make([]patterns.ProcessFlowStep, 8)}
	for i := range values.Steps {
		values.Steps[i] = patterns.ProcessFlowStep{Label: "Stage", Type: "chevron"}
	}
	values.Steps[3].Label = strings.Repeat("word ", 7) + "w"
	assertBudgetFindingAcrossTemplates(t, "process-flow-compact", values, "steps[3].label", "about 10 word-like or 8 wide")
}

func TestPyramidDenseTopTierBudgetReachesFitReportAcrossTemplates(t *testing.T) {
	values := &patterns.PyramidValues{Tiers: []string{strings.Repeat("W", 71), "Middle", "Middle", "Base", "Base"}}
	assertBudgetFindingAcrossTemplates(t, "pyramid", values, "tiers[0]", "about 49 wide characters")
}

func TestChartInsightsSplitSourceBudgetReachesFitReportAcrossTemplates(t *testing.T) {
	pat, _ := patterns.Default().Get("chart-insights-split")
	chart := pat.(patterns.Exemplar).ExemplarValues().(*patterns.ChartInsightsSplitValues).Chart
	values := &patterns.ChartInsightsSplitValues{Chart: chart, Insights: []string{"First", "Second"}, Source: strings.Repeat("S", 81)}
	assertBudgetFindingAcrossTemplates(t, "chart-insights-split", values, "source", "about 77 readable characters")
}

// postExpandDeck builds a two-slide deck whose patterns both object to their
// own content: a chart panel with no chart, and two dense-grid bios over budget.
func postExpandDeck() *PresentationInput {
	const longBio = "Jane has spent more than ten years designing and running supply-chain strategy programmes for retailers and industrial groups across Europe and Asia, most recently at McKinsey."
	return &PresentationInput{
		Slides: []SlideInput{
			{
				SlideType: "content",
				Pattern: &PatternInput{
					Name:   "chart-insights-split",
					Values: json.RawMessage(`{"insights":["New business is the larger engine.","Expansion held flat."]}`),
				},
			},
			{
				SlideType: "content",
				Pattern: &PatternInput{
					Name: "team-bios",
					Values: json.RawMessage(`{"members":[
						{"name":"Jane Smith","role":"Project Lead","bio":"` + longBio + `"},
						{"name":"Arun Patel","role":"Lead Engineer","bio":"` + longBio + `"},
						{"name":"Lila Romero","role":"Design Lead","bio":"Short bio."},
						{"name":"Tom Becker","role":"Client Partner","bio":"Short bio."},
						{"name":"Maya Chen","role":"Analyst","bio":"Short bio."}
					]}`),
				},
			},
		},
	}
}

// codeCounts tallies findings by code.
func codeCounts(findings []patterns.FitFinding) map[string]int {
	out := map[string]int{}
	for _, f := range findings {
		out[f.Code]++
	}
	return out
}

// TestPostExpandWarningsReachTheFitReport is go-slide-creator-wn4v: a pattern's
// own warnings must reach validate and generate, not only
// preview_presentation_plan, or both call a degraded deck clean.
func TestPostExpandWarningsReachTheFitReport(t *testing.T) {
	got := codeCounts(collectFitFindings(postExpandDeck(), nil, 0, 0, nil))
	if got[patterns.ErrCodeChartPlaceholderEmpty] != 1 {
		t.Errorf("CHART_PLACEHOLDER_EMPTY count = %d, want 1 (codes: %v)", got[patterns.ErrCodeChartPlaceholderEmpty], got)
	}
	if got[patterns.ErrCodeBodyTooLong] != 2 {
		t.Errorf("BODY_TOO_LONG count = %d, want one per over-budget bio (codes: %v)", got[patterns.ErrCodeBodyTooLong], got)
	}
}

// TestPostExpandWarningsSurviveAnExpandedGrid: on the generate path the slide
// already carries the shape_grid its pattern produced. The collector must still
// read the pattern, or the surface this fixes stays silent.
func TestPostExpandWarningsSurviveAnExpandedGrid(t *testing.T) {
	deck := postExpandDeck()
	for i := range deck.Slides {
		grid := expandSlidePatternGrid(&deck.Slides[i], i, 0, 0, nil)
		if grid == nil {
			t.Fatalf("slide %d did not expand", i)
		}
		deck.Slides[i].ShapeGrid = grid
	}
	got := codeCounts(collectPatternPostExpandFindings(deck, 0, 0, nil))
	if got[patterns.ErrCodeChartPlaceholderEmpty] != 1 || got[patterns.ErrCodeBodyTooLong] != 2 {
		t.Errorf("warnings lost once the grid was expanded: %v", got)
	}
}

// TestPostExpandFindingsAreScopedAndActionable: each finding points at the
// slide's pattern — or, when it names one value, at that value
// (go-slide-creator-qu29q) — and carries the pattern name, so an agent can act
// on it.
func TestPostExpandFindingsAreScopedAndActionable(t *testing.T) {
	for _, f := range collectPatternPostExpandFindings(postExpandDeck(), 0, 0, nil) {
		switch f.Code {
		case patterns.ErrCodeChartPlaceholderEmpty:
			if f.Path != "/slides/0/pattern" {
				t.Errorf("chart finding path = %q, want /slides/0/pattern", f.Path)
			}
			if f.Pattern != "chart-insights-split" {
				t.Errorf("chart finding pattern = %q", f.Pattern)
			}
		case patterns.ErrCodeBodyTooLong:
			if f.Path != "/slides/1/pattern/values/members/0/bio" && f.Path != "/slides/1/pattern/values/members/1/bio" {
				t.Errorf("bio finding path = %q, want the member's bio under /slides/1/pattern/values", f.Path)
			}
		default:
			t.Errorf("unexpected code %q from the post-expand collector", f.Code)
		}
		if f.Action != "review" {
			t.Errorf("%s action = %q, want review", f.Code, f.Action)
		}
	}
}

// TestPostExpandCollectorQuietOnCleanPatterns: a pattern with nothing to say
// must add nothing.
func TestPostExpandCollectorQuietOnCleanPatterns(t *testing.T) {
	deck := &PresentationInput{Slides: []SlideInput{{
		SlideType: "content",
		Pattern: &PatternInput{
			Name:   "kpi-3up",
			Values: json.RawMessage(`{"cells":[{"big":"$42M","small":"ARR"},{"big":"118%","small":"NRR"},{"big":"4.2%","small":"Churn"}]}`),
		},
	}}}
	if got := collectPatternPostExpandFindings(deck, 0, 0, nil); len(got) != 0 {
		t.Errorf("a clean pattern produced %d finding(s): %+v", len(got), got)
	}
	if got := collectPatternPostExpandFindings(nil, 0, 0, nil); got != nil {
		t.Errorf("nil input should produce nothing, got %+v", got)
	}
}

// TestExpandPatternResultCarriesWarnings: expand_pattern is the tool for
// inspecting what a pattern does with your values, so it reports the pattern's
// own objection to them.
func TestExpandPatternResultCarriesWarnings(t *testing.T) {
	pi := &PatternInput{
		Name:   "chart-insights-split",
		Values: json.RawMessage(`{"insights":["New business is the larger engine.","Expansion held flat."]}`),
	}
	ctx, boundsSource, err := resolveExpandContext("", "")
	if err != nil {
		t.Fatalf("resolve expand context: %v", err)
	}
	res, err := buildPatternExpansionResult(pi, ctx, boundsSource, patterns.Default())
	if err != nil {
		t.Fatalf("expand: %v", err)
	}
	if len(res.Warnings) == 0 {
		t.Fatal("expected the pattern's post-expand warning in the response")
	}
	found := false
	for _, w := range res.Warnings {
		if len(w) > 0 && w[0] == 'C' {
			found = true
		}
	}
	if !found {
		t.Errorf("warnings = %v, want the CHART_PLACEHOLDER_EMPTY line", res.Warnings)
	}
}

func TestMatrix2x2PairedQuadrantBudgetReachesFitReportAcrossTemplates(t *testing.T) {
	values := &patterns.Matrix2x2Values{
		XAxisLabel:  "Market",
		YAxisLabel:  "Growth",
		TopLeft:     patterns.Matrix2x2Quadrant{Header: strings.Repeat("W", 80), Body: strings.Repeat("W", 63)},
		TopRight:    patterns.Matrix2x2Quadrant{Header: "Invest"},
		BottomLeft:  patterns.Matrix2x2Quadrant{Header: "Maintain"},
		BottomRight: patterns.Matrix2x2Quadrant{Header: "Exit"},
	}
	assertBudgetFindingAcrossTemplates(t, "matrix-2x2", values, "top_left.header/body", "about 40 wide characters")
}

func TestProcessFlowStepBudgetReachesFitReportAcrossTemplates(t *testing.T) {
	values := &patterns.ProcessFlowValues{Steps: make([]patterns.ProcessFlowStep, 8)}
	for i := range values.Steps {
		values.Steps[i] = patterns.ProcessFlowStep{Label: "Stage", Type: "chevron"}
	}
	values.Steps[2].Label = strings.Repeat("word ", 4)
	// One row of eight chevrons (overrides.rows 1) is the tight box; by
	// default eight steps are on two rows of four.
	assertBudgetFindingAcrossTemplates(t, "process-flow", values, "steps[2].label", "about 10 word-like or 8 wide unbroken characters", map[string]any{"rows": 1})
}

func TestCapabilityHeatmapOverfullWarningReachesFitReportAcrossTemplates(t *testing.T) {
	values := &patterns.CapabilityHeatmapValues{Tiers: []patterns.CapabilityHeatmapTier{{Label: "High"}, {Label: "Low"}}}
	for i := 0; i < 8; i++ {
		col := patterns.CapabilityHeatmapColumn{Header: "Function"}
		for j := 0; j < 6; j++ {
			col.Cells = append(col.Cells, patterns.CapabilityHeatmapCell{Text: strings.Repeat("activity ", 6), Tier: j % 2})
		}
		values.Columns = append(values.Columns, col)
	}
	assertBudgetFindingAcrossTemplates(t, "capability-heatmap", values, "columns[0].cells[0].text", "content area holds")
}

func TestCapabilityHeatmapUnbreakableHeaderReachesFitReportAcrossTemplates(t *testing.T) {
	values := &patterns.CapabilityHeatmapValues{Tiers: []patterns.CapabilityHeatmapTier{{Label: "High"}, {Label: "Low"}}}
	for i := 0; i < 8; i++ {
		values.Columns = append(values.Columns, patterns.CapabilityHeatmapColumn{Header: "Sales", Cells: []patterns.CapabilityHeatmapCell{{Text: "Lead scoring"}}})
	}
	values.Columns[3].Header = "Supercalifragilistic"
	assertPatternFindingAcrossTemplates(t, patterns.ErrCodeTextExceedsShape, "capability-heatmap", values, "Supercalifragilistic", "mid-word")
}

// go-slide-creator-ec74l: a heat-map cell too crowded for 12pt names is a
// finding at the cell's first risk on every template, never a silent shrink.
func TestRiskHeatmapCrowdedCellReachesFitReportAcrossTemplates(t *testing.T) {
	values := &patterns.RiskHeatmapValues{}
	for i := 0; i < 20; i++ {
		values.Items = append(values.Items, patterns.RiskHeatmapItem{Name: fmt.Sprintf("Operational resilience risk %d", i+1), Likelihood: "high", Impact: "high"})
	}
	assertBudgetFindingAcrossTemplates(t, "risk-heatmap", values, "items[0].name", "grid holds")
}

func TestFrameworkGridOverfullWarningReachesFitReportAcrossTemplates(t *testing.T) {
	values := &patterns.FrameworkGridValues{}
	for i := 0; i < 6; i++ {
		row := patterns.FrameworkGridRow{Label: "Dimension"}
		for j := 0; j < 4; j++ {
			row.Cards = append(row.Cards, patterns.FrameworkGridCard{Title: "Lever", Body: strings.Repeat("word ", 32)})
		}
		values.Rows = append(values.Rows, row)
	}
	assertBudgetFindingAcrossTemplates(t, "framework-grid", values, "rows[0]", "content area holds")
}

func TestContactDirectoryOverflowReachesFitReportAcrossTemplates(t *testing.T) {
	values := &patterns.ContactDirectoryValues{}
	for g := 0; g < 4; g++ {
		group := patterns.ContactDirectoryGroup{Name: "Region"}
		for i := 0; i < 6; i++ {
			group.People = append(group.People, patterns.ContactDirectoryPerson{
				Name:  "Alexandra Richardson",
				Title: "Managing Director and Partner, Global Financial Services",
			})
		}
		values.Groups = append(values.Groups, group)
	}
	assertBudgetFindingAcrossTemplates(t, "contact-directory", values, "contact-directory groups need", "the content area holds about")
}

func TestTextSidebarOverflowReachesFitReportAcrossTemplates(t *testing.T) {
	long := strings.Repeat("Word after word of dense operating detail. ", 12)[:450]
	values := &patterns.TextSidebarValues{
		Heading:    "Introduction",
		Paragraphs: []string{long, long, long, long},
		Bullets:    []string{strings.Repeat("b ", 70), strings.Repeat("b ", 70)},
		Sidebar:    "Key message",
	}
	assertBudgetFindingAcrossTemplates(t, "text-sidebar", values, "text-sidebar paragraphs and bullets", "the main column holds about")
}

func TestCycleRingDenseDescriptionWarningReachesFitReportAcrossTemplates(t *testing.T) {
	values := &patterns.CycleRingValues{}
	for i := 0; i < 8; i++ {
		values.Phases = append(values.Phases, patterns.CycleRingPhase{Label: "Phase name", Description: "One short line"})
	}
	values.Phases[5].Description = budgetProbeCopy(51) // one over the 7-8 phase budget
	assertBudgetFindingAcrossTemplates(t, "cycle-ring", values, "phases[5].description is 51 characters", "with 8 phases use about 50")
}

func TestCycleFigureEightDenseDescriptionWarningReachesFitReportAcrossTemplates(t *testing.T) {
	values := &patterns.CycleFigureEightValues{}
	for i := 0; i < 8; i++ {
		values.Phases = append(values.Phases, patterns.CycleRingPhase{Label: "Phase name", Description: "One short line"})
	}
	values.Phases[5].Description = budgetProbeCopy(41) // one over the budget of a four-phase lobe
	assertBudgetFindingAcrossTemplates(t, "cycle-figure-eight", values, "phases[5].description is 41 characters", "with 4 phases on a lobe use about 40")
}
