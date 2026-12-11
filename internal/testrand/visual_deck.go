// Package testrand — visual_deck.go generates systematic (non-random) JSON decks
// covering ALL visual element types for comprehensive visual stress testing.
// Unlike generator.go (random fuzz), this produces a deterministic deck with
// exactly one instance of every content type, chart type, and diagram type.
package testrand

import (
	"encoding/json"
	"fmt"
	"strings"
)

// VisualDeckGenerator produces a comprehensive, deterministic test deck
// covering every visual element type supported by json2pptx.
type VisualDeckGenerator struct {
	template string
}

// NewVisualDeckGenerator creates a generator targeting a specific template.
func NewVisualDeckGenerator(template string) *VisualDeckGenerator {
	return &VisualDeckGenerator{template: template}
}

// Generate produces the comprehensive PresentationInput.
func (v *VisualDeckGenerator) Generate() *PresentationInput {
	p := &PresentationInput{
		Template:       v.template,
		OutputFilename: fmt.Sprintf("visual_stress_%s.pptx", v.template),
		Footer: &Footer{
			Enabled:  true,
			LeftText: "Visual Stress Test — Confidential",
		},
		Slides: make([]SlideInput, 0, 80),
	}

	// 1. Title slide
	p.Slides = append(p.Slides, v.titleSlide())

	// 2. Section divider
	p.Slides = append(p.Slides, v.sectionSlide("Content Type Coverage"))

	// 3-5. Body text variations
	p.Slides = append(p.Slides, v.bodyTextSlide())
	p.Slides = append(p.Slides, v.bulletsSlide(3, "Key Priorities"))
	p.Slides = append(p.Slides, v.bulletsSlide(6, "Comprehensive Analysis"))
	p.Slides = append(p.Slides, v.bulletsSlide(8, "Detailed Findings"))

	// 6-7. Body and bullets
	p.Slides = append(p.Slides, v.bodyAndBulletsSlide())

	// 8-9. Bullet groups
	p.Slides = append(p.Slides, v.bulletGroupsSlide(2))
	p.Slides = append(p.Slides, v.bulletGroupsSlide(4))

	// 10. Section divider for tables
	p.Slides = append(p.Slides, v.sectionSlide("Table Coverage"))

	// 11-14. Tables
	p.Slides = append(p.Slides, v.tableSlide(2, 2, "Compact Summary", "accent1", "all", false))
	p.Slides = append(p.Slides, v.tableSlide(4, 6, "Financial Overview", "accent2", "horizontal", true))
	p.Slides = append(p.Slides, v.tableSlide(3, 4, "Regional Analysis", "accent3", "outer", false))
	p.Slides = append(p.Slides, v.tableSlide(5, 3, "Metric Dashboard", "none", "none", true))

	// 15. Section divider for charts
	p.Slides = append(p.Slides, v.sectionSlide("Chart Type Coverage"))

	// 16-30. Every chart type
	for _, ct := range chartTypes {
		p.Slides = append(p.Slides, v.chartSlide(ct))
	}

	// Section divider for diagrams
	p.Slides = append(p.Slides, v.sectionSlide("Diagram Type Coverage"))

	// Every diagram type
	for _, dt := range diagramTypes {
		p.Slides = append(p.Slides, v.diagramSlide(dt))
	}

	// Additional SVG-only diagram types not in the random generator's list
	// but registered in svggen/init.go
	extraDiagramTypes := []string{"panel_layout"}
	for _, dt := range extraDiagramTypes {
		p.Slides = append(p.Slides, v.diagramSlide(dt))
	}

	// Section divider for two-column layouts
	p.Slides = append(p.Slides, v.sectionSlide("Two-Column Layout Coverage"))

	// Two-column combinations
	p.Slides = append(p.Slides, v.twoColumnSlide("Bullets + Chart", "bullets", "chart"))
	p.Slides = append(p.Slides, v.twoColumnSlide("Chart + Bullets", "chart", "bullets"))
	p.Slides = append(p.Slides, v.twoColumnSlide("Diagram + Table", "diagram", "table"))
	p.Slides = append(p.Slides, v.twoColumnSlide("Table + Diagram", "table", "diagram"))
	p.Slides = append(p.Slides, v.twoColumnSlide("Bullets + Bullets", "bullets", "bullets"))
	p.Slides = append(p.Slides, v.twoColumnSlide("BAB + Chart", "bab", "chart"))

	// Section divider for edge cases
	p.Slides = append(p.Slides, v.sectionSlide("Edge Case Coverage"))

	// Edge cases
	p.Slides = append(p.Slides, v.edgeLongTitle())
	p.Slides = append(p.Slides, v.edgeUnicode())
	p.Slides = append(p.Slides, v.edgeSpecialChars())
	p.Slides = append(p.Slides, v.edgeManyBullets())

	return p
}

// GenerateJSON produces the JSON bytes for the visual deck.
func (v *VisualDeckGenerator) GenerateJSON() ([]byte, error) {
	return json.MarshalIndent(v.Generate(), "", "  ")
}

// --- Slide builders ---

func (v *VisualDeckGenerator) titleSlide() SlideInput {
	title := "Comprehensive Visual Stress Test"
	subtitle := fmt.Sprintf("Template: %s — All Content Types", v.template)
	return SlideInput{
		SlideType: "title",
		Content: []ContentInput{
			{PlaceholderID: "title", Type: "text", TextValue: &title},
			{PlaceholderID: "subtitle", Type: "text", TextValue: &subtitle},
		},
	}
}

func (v *VisualDeckGenerator) sectionSlide(title string) SlideInput {
	return SlideInput{
		SlideType: "section",
		Content: []ContentInput{
			{PlaceholderID: "title", Type: "text", TextValue: &title},
		},
	}
}

func (v *VisualDeckGenerator) bodyTextSlide() SlideInput {
	title := "Executive Summary"
	body := "The organization achieved **15% revenue growth** in Q4, driven by expansion in APAC and EMEA markets. Key operational metrics exceeded targets across all business units, with particular strength in digital transformation initiatives. The strategic portfolio review identified three priority areas for FY26 investment."
	return SlideInput{
		SlideType: "content",
		Content: []ContentInput{
			{PlaceholderID: "title", Type: "text", TextValue: &title},
			{PlaceholderID: "body", Type: "text", TextValue: &body},
		},
	}
}

func (v *VisualDeckGenerator) bulletsSlide(count int, title string) SlideInput {
	allBullets := []string{
		"Revenue increased by 23% year-over-year to $4.2B",
		"EBITDA margin expanded 340bps to 28.5%",
		"Customer acquisition cost reduced by 18%",
		"Net Promoter Score improved from 42 to 67",
		"Employee engagement reached all-time high of 84%",
		"Market share grew from 12% to 15.3% in core segments",
		"Digital channel revenue now represents 45% of total",
		"Operating cash flow conversion improved to 92%",
	}
	bullets := allBullets[:count]
	return SlideInput{
		SlideType: "content",
		Content: []ContentInput{
			{PlaceholderID: "title", Type: "text", TextValue: &title},
			{PlaceholderID: "body", Type: "bullets", BulletsValue: &bullets},
		},
	}
}

func (v *VisualDeckGenerator) bodyAndBulletsSlide() SlideInput {
	title := "Strategic Priorities for FY26"
	return SlideInput{
		SlideType: "content",
		Content: []ContentInput{
			{PlaceholderID: "title", Type: "text", TextValue: &title},
			{PlaceholderID: "body", Type: "body_and_bullets", BABValue: &BABInput{
				Body: "Three strategic priorities have been identified based on the portfolio review and market analysis:",
				Bullets: []string{
					"**Digital Transformation** — Accelerate cloud migration and AI adoption across all BUs",
					"**Market Expansion** — Enter Southeast Asia and Latin America with localized offerings",
					"**Operational Excellence** — Achieve 30% cost reduction through process automation",
					"**Talent Development** — Build next-gen leadership pipeline with 200 high-potential candidates",
				},
				TrailingBody: "Each priority has a dedicated executive sponsor and quarterly milestone cadence.",
			}},
		},
	}
}

func (v *VisualDeckGenerator) bulletGroupsSlide(groupCount int) SlideInput {
	title := fmt.Sprintf("Workstream Update (%d Groups)", groupCount)
	allGroups := []GroupInput{
		{
			Header:  "Revenue Growth",
			Body:    "On track to exceed annual target",
			Bullets: []string{"Q4 pipeline at $1.8B", "Win rate improved to 34%", "Average deal size up 22%"},
		},
		{
			Header:  "Cost Optimization",
			Bullets: []string{"Vendor consolidation saving $12M", "Automation reducing FTE by 15%", "Real estate footprint reduced 30%"},
		},
		{
			Header:  "Innovation Pipeline",
			Body:    "12 initiatives in development",
			Bullets: []string{"AI-powered analytics platform", "Next-gen mobile app", "Blockchain supply chain"},
		},
		{
			Header:  "Risk Management",
			Bullets: []string{"Cybersecurity posture strengthened", "Regulatory compliance at 99.2%", "Business continuity plans tested"},
		},
	}
	return SlideInput{
		SlideType: "content",
		Content: []ContentInput{
			{PlaceholderID: "title", Type: "text", TextValue: &title},
			{PlaceholderID: "body", Type: "bullet_groups", BGValue: &BGInput{
				Body:   "Status across key workstreams:",
				Groups: allGroups[:groupCount],
			}},
		},
	}
}

func (v *VisualDeckGenerator) tableSlide(cols, rows int, title, headerBG, borders string, striped bool) SlideInput {
	headers := []string{"Category", "Q1", "Q2", "Q3", "Q4", "FY Total"}[:cols]
	rowData := [][]interface{}{
		{"North America", "$42M", "$45M", "$48M", "$52M", "$187M"},
		{"EMEA", "$28M", "$31M", "$33M", "$37M", "$129M"},
		{"APAC", "$15M", "$18M", "$22M", "$25M", "$80M"},
		{"LATAM", "$8M", "$9M", "$11M", "$13M", "$41M"},
		{"Middle East", "$5M", "$6M", "$7M", "$8M", "$26M"},
		{"Africa", "$3M", "$4M", "$4M", "$5M", "$16M"},
	}

	tableRows := make([][]interface{}, 0, rows)
	for i := 0; i < rows && i < len(rowData); i++ {
		tableRows = append(tableRows, rowData[i][:cols])
	}

	aligns := []string{"left", "right", "right", "right", "right", "right"}[:cols]

	return SlideInput{
		SlideType: "content",
		Content: []ContentInput{
			{PlaceholderID: "title", Type: "text", TextValue: &title},
			{PlaceholderID: "body", Type: "table", TableValue: &TableInput{
				Headers:          headers,
				Rows:             tableRows,
				Style:            &TableStyle{HeaderBackground: headerBG, Borders: borders, Striped: &striped},
				ColumnAlignments: aligns,
			}},
		},
	}
}

func (v *VisualDeckGenerator) chartSlide(chartType string) SlideInput {
	title := fmt.Sprintf("Chart: %s", typeDisplayName(chartType))
	return SlideInput{
		SlideType: "chart",
		Content: []ContentInput{
			{PlaceholderID: "title", Type: "text", TextValue: &title},
			{PlaceholderID: "body", Type: "chart", ChartValue: v.chartData(chartType)},
		},
	}
}

func (v *VisualDeckGenerator) chartData(chartType string) *ChartInput {
	chart := &ChartInput{
		Type:  chartType,
		Title: fmt.Sprintf("%s Performance", typeDisplayName(chartType)),
	}

	switch chartType {
	case "pie", "donut":
		chart.Data = map[string]any{
			"Enterprise": 35.0, "Mid-Market": 28.0, "SMB": 22.0, "Startup": 15.0,
		}
	case "gauge":
		chart.Data = map[string]any{"Score": 73.0}
	case "waterfall":
		chart.Data = map[string]any{
			"Starting": 100.0, "Product": 45.0, "Services": 25.0,
			"Returns": -15.0, "Discounts": -10.0, "Ending": 145.0,
		}
		chart.DataOrder = []string{"Starting", "Product", "Services", "Returns", "Discounts", "Ending"}
	case "funnel":
		chart.Data = map[string]any{
			"Leads": 10000.0, "MQL": 4500.0, "SQL": 2000.0,
			"Opportunity": 800.0, "Won": 320.0,
		}
		chart.DataOrder = []string{"Leads", "MQL", "SQL", "Opportunity", "Won"}
	case "treemap":
		chart.Data = map[string]any{
			"Technology": 35.0, "Healthcare": 25.0, "Finance": 20.0,
			"Energy": 12.0, "Consumer": 8.0,
		}
	case "scatter":
		chart.Data = map[string]any{
			"Series A": []map[string]any{
				{"x": 10.0, "y": 25.0}, {"x": 30.0, "y": 45.0},
				{"x": 50.0, "y": 35.0}, {"x": 70.0, "y": 65.0},
				{"x": 90.0, "y": 80.0},
			},
		}
	case "bubble":
		chart.Data = map[string]any{
			"Markets": []map[string]any{
				{"x": 20.0, "y": 30.0, "size": 15.0},
				{"x": 45.0, "y": 55.0, "size": 30.0},
				{"x": 70.0, "y": 40.0, "size": 25.0},
				{"x": 35.0, "y": 70.0, "size": 20.0},
			},
		}
	case "stacked_bar", "grouped_bar", "stacked_area":
		chart.Data = map[string]any{
			"Q1": []any{42.0, 28.0, 15.0},
			"Q2": []any{45.0, 31.0, 18.0},
			"Q3": []any{48.0, 33.0, 22.0},
			"Q4": []any{52.0, 37.0, 25.0},
		}
		chart.DataOrder = []string{"Q1", "Q2", "Q3", "Q4"}
		chart.SeriesLabels = []string{"Americas", "EMEA", "APAC"}
	default: // bar, line, area, radar
		chart.Data = map[string]any{
			"Q1": 42.0, "Q2": 45.0, "Q3": 48.0, "Q4": 52.0,
		}
		chart.DataOrder = []string{"Q1", "Q2", "Q3", "Q4"}
	}

	return chart
}

func (v *VisualDeckGenerator) diagramSlide(diagType string) SlideInput {
	title := fmt.Sprintf("Diagram: %s", typeDisplayName(diagType))
	return SlideInput{
		SlideType: "diagram",
		Content: []ContentInput{
			{PlaceholderID: "title", Type: "text", TextValue: &title},
			{PlaceholderID: "body", Type: "diagram", DiagramValue: &DiagramInput{
				Type:  diagType,
				Title: fmt.Sprintf("%s Overview", typeDisplayName(diagType)),
				Data:  v.diagramData(diagType),
			}},
		},
	}
}

func (v *VisualDeckGenerator) diagramData(diagType string) map[string]any {
	if f, ok := diagramFixtures[diagType]; ok {
		return f.fixed()
	}
	return map[string]any{
		"items": []string{"Item 1: Strategic initiative", "Item 2: Operational goal", "Item 3: Key metric"},
	}
}

func (v *VisualDeckGenerator) twoColumnSlide(title, leftType, rightType string) SlideInput {
	s := SlideInput{
		SlideType: "two-column",
		Content: []ContentInput{
			{PlaceholderID: "title", Type: "text", TextValue: &title},
			v.slotContent("slot1", leftType),
			v.slotContent("slot2", rightType),
		},
	}
	return s
}

func (v *VisualDeckGenerator) slotContent(pid, contentType string) ContentInput {
	switch contentType {
	case "bullets":
		bullets := []string{
			"Revenue grew 15% across all segments",
			"Market share increased to 23%",
			"Customer retention at 94%",
			"Operating margin expanded 200bps",
		}
		return ContentInput{PlaceholderID: pid, Type: "bullets", BulletsValue: &bullets}
	case "chart":
		return ContentInput{
			PlaceholderID: pid,
			Type:          "chart",
			ChartValue: &ChartInput{
				Type:  "bar",
				Title: "Quarterly Revenue",
				Data:  map[string]any{"Q1": 42.0, "Q2": 45.0, "Q3": 48.0, "Q4": 52.0},
			},
		}
	case "diagram":
		return ContentInput{
			PlaceholderID: pid,
			Type:          "diagram",
			DiagramValue: &DiagramInput{
				Type:  "process_flow",
				Title: "Approval Flow",
				Data: map[string]any{
					"steps": []map[string]any{
						{"label": "Submit"},
						{"label": "Review"},
						{"label": "Approve?", "type": "decision"},
						{"label": "Complete"},
					},
				},
			},
		}
	case "table":
		return ContentInput{
			PlaceholderID: pid,
			Type:          "table",
			TableValue: &TableInput{
				Headers: []string{"Metric", "Value"},
				Rows:    [][]interface{}{{"Revenue", "$4.2B"}, {"EBITDA", "$1.2B"}, {"Margin", "28.5%"}},
				Style:   &TableStyle{HeaderBackground: "accent1", Borders: "all"},
			},
		}
	case "bab":
		return ContentInput{
			PlaceholderID: pid,
			Type:          "body_and_bullets",
			BABValue: &BABInput{
				Body:    "Key takeaways from the analysis:",
				Bullets: []string{"Strong organic growth", "Margin expansion", "Diversified revenue"},
			},
		}
	default:
		body := "Default content for slot"
		return ContentInput{PlaceholderID: pid, Type: "text", TextValue: &body}
	}
}

// typeDisplayName converts a snake_case type identifier to a Title Case display name.
// e.g. "stacked_bar" → "Stacked Bar", "process_flow" → "Process Flow".
func typeDisplayName(name string) string {
	words := strings.Split(strings.ReplaceAll(name, "-", "_"), "_")
	for i, w := range words {
		if len(w) > 0 {
			words[i] = strings.ToUpper(w[:1]) + w[1:]
		}
	}
	return strings.Join(words, " ")
}

// --- Edge case slides ---

func (v *VisualDeckGenerator) edgeLongTitle() SlideInput {
	title := "This Is an Extremely Long Title That Tests Whether the Generator Can Handle Titles That Exceed the Normal Expected Length for a Presentation Slide Header"
	body := "Testing long title wrapping and truncation behavior."
	return SlideInput{
		SlideType: "content",
		Content: []ContentInput{
			{PlaceholderID: "title", Type: "text", TextValue: &title},
			{PlaceholderID: "body", Type: "text", TextValue: &body},
		},
	}
}

func (v *VisualDeckGenerator) edgeUnicode() SlideInput {
	title := "Unicode & International Text"
	bullets := []string{
		"日本語: 四半期業績レビュー",
		"中文: 季度绩效回顾",
		"한국어: 분기별 실적 검토",
		"العربية: مراجعة الأداء الربع سنوي",
		"Ελληνικά: Τριμηνιαία ανασκόπηση",
		"Currency: € £ ¥ ₹ ₩ — Symbols: § ¶ † ‡ •",
	}
	return SlideInput{
		SlideType: "content",
		Content: []ContentInput{
			{PlaceholderID: "title", Type: "text", TextValue: &title},
			{PlaceholderID: "body", Type: "bullets", BulletsValue: &bullets},
		},
	}
}

func (v *VisualDeckGenerator) edgeSpecialChars() SlideInput {
	title := `Special Characters & Escaping`
	bullets := []string{
		`Ampersand: AT&T, M&A, R&D`,
		`Quotes: "Hello" and 'World'`,
		`Angle brackets: <script> and </div>`,
		`Percentages: 15%, 23.5%, -4.2%`,
		`Currency: $4.2B, €3.1B, ¥450B, £2.8B`,
		`Math: 2×3=6, ½, ¾, ±5%, ≥100`,
	}
	return SlideInput{
		SlideType: "content",
		Content: []ContentInput{
			{PlaceholderID: "title", Type: "text", TextValue: &title},
			{PlaceholderID: "body", Type: "bullets", BulletsValue: &bullets},
		},
	}
}

func (v *VisualDeckGenerator) edgeManyBullets() SlideInput {
	title := "Stress Test: Dense Bullet List"
	bullets := make([]string, 12)
	for i := range bullets {
		bullets[i] = fmt.Sprintf("Initiative %d: Strategic workstream delivering measurable impact across the organization with KPI tracking", i+1)
	}
	return SlideInput{
		SlideType: "content",
		Content: []ContentInput{
			{PlaceholderID: "title", Type: "text", TextValue: &title},
			{PlaceholderID: "body", Type: "bullets", BulletsValue: &bullets},
		},
	}
}
