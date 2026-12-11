package testrand

import (
	"fmt"
)

// diagramFixture holds the three data builders for one diagram type, so a new
// type is one entry here instead of a case in each of three switches: random
// (seeded, Generator), fixed (hand-written, VisualDeckGenerator) and edge
// (special characters and extreme values, SVGStressRunner).
type diagramFixture struct {
	random func(g *Generator) map[string]any
	fixed  func() map[string]any
	edge   func(r *SVGStressRunner, typ string) map[string]any
}

// diagramFixtures maps each name in diagramTypes to its fixture.
var diagramFixtures = map[string]diagramFixture{
	"timeline": {
		random: func(g *Generator) map[string]any {
			phaseCount := 2 + g.rng.IntN(5)
			phases := make([]map[string]any, phaseCount)
			year := 2025
			month := 1
			for i := range phases {
				startMonth := month
				endMonth := startMonth + 1 + g.rng.IntN(4)
				if endMonth > 12 {
					year++
					endMonth = endMonth - 12
				}
				phases[i] = map[string]any{
					"name":  fmt.Sprintf("Phase %d: %s", i+1, g.randomWord()),
					"start": fmt.Sprintf("%d-%02d", year, startMonth),
					"end":   fmt.Sprintf("%d-%02d", year, endMonth),
				}
				// 40% chance of icon on timeline phase
				if g.rng.IntN(5) < 2 {
					if icon := g.randomIcon(); icon != "" {
						phases[i]["icon"] = icon
					}
				}
				month = endMonth + 1
				if month > 12 {
					month = 1
					year++
				}
			}
			return map[string]any{"phases": phases}
		},
		fixed: func() map[string]any {
			return map[string]any{
				"phases": []map[string]any{
					{"name": "Phase 1: Discovery", "start": "2026-01", "end": "2026-03"},
					{"name": "Phase 2: Design", "start": "2026-04", "end": "2026-06"},
					{"name": "Phase 3: Build", "start": "2026-07", "end": "2026-10"},
					{"name": "Phase 4: Launch", "start": "2026-11", "end": "2026-12"},
				},
			}
		},
		edge: func(r *SVGStressRunner, typ string) map[string]any {
			return map[string]any{"phases": toAny([]map[string]any{
				{"name": edgeLabels[0], "start": "2025-01", "end": "2025-02"},
				{"name": edgeLabels[2], "start": "2025-03", "end": "2026-12"},
			})}
		},
	},
	"process_flow": {
		random: func(g *Generator) map[string]any {
			stepCount := 3 + g.rng.IntN(5)
			steps := make([]map[string]any, stepCount)
			for i := range steps {
				steps[i] = map[string]any{
					"label": g.randomWord(),
				}
				switch g.rng.IntN(6) {
				case 0:
					steps[i]["type"] = "decision"
				case 1:
					steps[i]["type"] = "chevron"
				case 2:
					steps[i]["type"] = "arrow"
				}
				// 30% chance of icon on process_flow step
				if g.rng.IntN(10) < 3 {
					if icon := g.randomIcon(); icon != "" {
						steps[i]["icon"] = icon
					}
				}
			}
			return map[string]any{"steps": steps}
		},
		fixed: func() map[string]any {
			return map[string]any{
				"steps": []map[string]any{
					{"label": "Receive Request"},
					{"label": "Validate Input"},
					{"label": "Approved?", "type": "decision"},
					{"label": "Process Order"},
					{"label": "Deliver"},
				},
			}
		},
		edge: func(r *SVGStressRunner, typ string) map[string]any {
			steps := make([]map[string]any, 4)
			for i := range steps {
				steps[i] = map[string]any{"label": edgeLabels[i]}
			}
			return map[string]any{"steps": toAny(steps)}
		},
	},
	"matrix_2x2": {
		random: func(g *Generator) map[string]any {
			return map[string]any{
				"x_axis": g.randomWord(),
				"y_axis": g.randomWord(),
				"quadrants": []map[string]any{
					{"label": g.randomWord(), "items": []string{g.randomBullet()}},
					{"label": g.randomWord(), "items": []string{g.randomBullet()}},
					{"label": g.randomWord(), "items": []string{g.randomBullet()}},
					{"label": g.randomWord(), "items": []string{g.randomBullet()}},
				},
			}
		},
		fixed: func() map[string]any {
			return map[string]any{
				"x_axis": "Impact",
				"y_axis": "Effort",
				"quadrants": []map[string]any{
					{"label": "Quick Wins", "items": []string{"Automate reporting", "Fix login bug"}},
					{"label": "Major Projects", "items": []string{"Platform migration", "New mobile app"}},
					{"label": "Fill Ins", "items": []string{"Update docs", "Clean backlog"}},
					{"label": "Thankless Tasks", "items": []string{"Legacy maintenance", "Compliance audit"}},
				},
			}
		},
		edge: func(r *SVGStressRunner, typ string) map[string]any {
			return map[string]any{
				"x_axis": edgeLabels[0],
				"y_axis": edgeLabels[1],
				"quadrants": toAny([]map[string]any{
					{"label": edgeLabels[2], "items": el(edgeLabels[:2])},
					{"label": edgeLabels[3], "items": el(edgeLabels[:2])},
					{"label": edgeLabels[4], "items": el(edgeLabels[:2])},
					{"label": edgeLabels[5], "items": el(edgeLabels[:2])},
				}),
			}
		},
	},
	"pyramid": {
		random: func(g *Generator) map[string]any {
			levelCount := 3 + g.rng.IntN(8) // 3-10 levels
			levels := make([]map[string]any, levelCount)
			for i := range levels {
				levels[i] = map[string]any{"label": g.randomWord()}
			}
			return map[string]any{"levels": levels}
		},
		fixed: func() map[string]any {
			return map[string]any{
				"levels": []map[string]any{
					{"label": "Vision"},
					{"label": "Strategy"},
					{"label": "Goals"},
					{"label": "Initiatives"},
					{"label": "Tasks"},
				},
			}
		},
		edge: func(r *SVGStressRunner, typ string) map[string]any {
			levels := make([]map[string]any, 3)
			for i := range levels {
				levels[i] = map[string]any{"label": edgeLabels[i]}
			}
			return map[string]any{"levels": toAny(levels)}
		},
	},
	"swot": {
		random: func(g *Generator) map[string]any {
			return map[string]any{
				"strengths":     []string{g.randomBullet(), g.randomBullet()},
				"weaknesses":    []string{g.randomBullet(), g.randomBullet()},
				"opportunities": []string{g.randomBullet(), g.randomBullet()},
				"threats":       []string{g.randomBullet(), g.randomBullet()},
			}
		},
		fixed: func() map[string]any {
			return map[string]any{
				"strengths":     []string{"Strong brand recognition", "Proprietary technology", "Experienced leadership"},
				"weaknesses":    []string{"Limited global presence", "High customer acquisition cost"},
				"opportunities": []string{"Emerging markets expansion", "AI-powered products", "Strategic partnerships"},
				"threats":       []string{"Increasing competition", "Regulatory changes", "Economic uncertainty"},
			}
		},
		edge: func(r *SVGStressRunner, typ string) map[string]any {
			return map[string]any{
				"strengths":     el(edgeLabels[:3]),
				"weaknesses":    el(edgeLabels[3:6]),
				"opportunities": el(edgeLabels[:2]),
				"threats":       el(edgeLabels[5:7]),
			}
		},
	},
	"venn": {
		random: func(g *Generator) map[string]any {
			circleCount := 2 + g.rng.IntN(2)
			circles := make([]map[string]any, circleCount)
			for i := range circles {
				circles[i] = map[string]any{
					"label": g.randomWord(),
					"items": []string{g.randomBullet()},
				}
			}
			return map[string]any{"circles": circles}
		},
		fixed: func() map[string]any {
			return map[string]any{
				"circles": []map[string]any{
					{"label": "Engineering", "items": []string{"Technical excellence", "Innovation"}},
					{"label": "Product", "items": []string{"User research", "Roadmap"}},
					{"label": "Design", "items": []string{"UX patterns", "Visual identity"}},
				},
			}
		},
		edge: func(r *SVGStressRunner, typ string) map[string]any {
			return map[string]any{"circles": toAny([]map[string]any{
				{"label": edgeLabels[0], "items": el(edgeLabels[:3])},
				{"label": edgeLabels[1], "items": el(edgeLabels[3:6])},
			})}
		},
	},
	"org_chart": {
		random: func(g *Generator) map[string]any {
			return map[string]any{
				"name":  g.randomWord(),
				"title": "CEO",
				"children": []map[string]any{
					{"name": g.randomWord(), "title": "VP Engineering"},
					{"name": g.randomWord(), "title": "VP Sales"},
				},
			}
		},
		fixed: func() map[string]any {
			return map[string]any{
				"name":  "Sarah Chen",
				"title": "CEO",
				"children": []map[string]any{
					{"name": "Alex Park", "title": "CTO", "children": []map[string]any{
						{"name": "Dev Team", "title": "Engineering"},
					}},
					{"name": "Maria Lopez", "title": "CFO"},
					{"name": "James Wilson", "title": "COO"},
				},
			}
		},
		edge: func(r *SVGStressRunner, typ string) map[string]any {
			return map[string]any{"root": map[string]any{
				"name":  edgeLabels[0],
				"title": edgeLabels[2],
				"children": toAny([]map[string]any{
					{"name": edgeLabels[3], "title": edgeLabels[4]},
				}),
			}}
		},
	},
	"gantt": {
		random: func(g *Generator) map[string]any {
			taskCount := 3 + g.rng.IntN(5)
			tasks := make([]map[string]any, taskCount)
			for i := range tasks {
				tasks[i] = map[string]any{
					"name":     fmt.Sprintf("Task %d", i+1),
					"start":    fmt.Sprintf("2026-%02d-01", 1+i),
					"end":      fmt.Sprintf("2026-%02d-28", 1+i),
					"progress": float64(g.rng.IntN(100)),
				}
			}
			return map[string]any{"tasks": tasks}
		},
		fixed: func() map[string]any {
			return map[string]any{
				"tasks": []map[string]any{
					{"name": "Requirements", "start": "2026-01-01", "end": "2026-02-28", "progress": 100.0},
					{"name": "Design", "start": "2026-02-01", "end": "2026-04-30", "progress": 80.0},
					{"name": "Development", "start": "2026-03-01", "end": "2026-08-31", "progress": 45.0},
					{"name": "Testing", "start": "2026-07-01", "end": "2026-09-30", "progress": 10.0},
					{"name": "Deployment", "start": "2026-10-01", "end": "2026-11-30", "progress": 0.0},
				},
			}
		},
		edge: func(r *SVGStressRunner, typ string) map[string]any {
			return map[string]any{"tasks": toAny([]map[string]any{
				{"name": edgeLabels[0], "start": "2026-01-01", "end": "2026-12-31", "progress": 0.0},
				{"name": edgeLabels[1], "start": "2026-06-01", "end": "2026-06-02", "progress": 100.0},
			})}
		},
	},
	"kpi_dashboard": {
		random: func(g *Generator) map[string]any {
			kpiCount := 3 + g.rng.IntN(4)
			kpis := make([]map[string]any, kpiCount)
			for i := range kpis {
				kpis[i] = map[string]any{
					"label":  g.randomWord(),
					"value":  float64(g.rng.IntN(1000)),
					"target": float64(500 + g.rng.IntN(500)),
				}
			}
			return map[string]any{"kpis": kpis}
		},
		fixed: func() map[string]any {
			return map[string]any{
				"kpis": []map[string]any{
					{"label": "Revenue", "value": 4200.0, "target": 4000.0},
					{"label": "EBITDA", "value": 1197.0, "target": 1100.0},
					{"label": "NPS", "value": 67.0, "target": 60.0},
					{"label": "Churn", "value": 3.2, "target": 5.0},
					{"label": "CAC", "value": 285.0, "target": 300.0},
				},
			}
		},
		edge: func(r *SVGStressRunner, typ string) map[string]any {
			return map[string]any{"metrics": toAny([]map[string]any{
				{"label": edgeLabels[0], "value": "-999"},
				{"label": edgeLabels[2], "value": "0"},
				{"label": edgeLabels[5], "value": "999999"},
			})}
		},
	},
	"heatmap": {
		random: func(g *Generator) map[string]any {
			rows := 3 + g.rng.IntN(3)
			cols := 3 + g.rng.IntN(3)
			rowLabels := make([]string, rows)
			colLabels := make([]string, cols)
			values := make([][]float64, rows)
			for i := range rowLabels {
				rowLabels[i] = g.randomWord()
				values[i] = make([]float64, cols)
				for j := range values[i] {
					values[i][j] = float64(g.rng.IntN(100))
				}
			}
			for i := range colLabels {
				colLabels[i] = g.randomWord()
			}
			return map[string]any{
				"row_labels": rowLabels,
				"col_labels": colLabels,
				"values":     values,
			}
		},
		fixed: func() map[string]any {
			return map[string]any{
				"row_labels": []string{"Product", "Sales", "Marketing", "Engineering"},
				"col_labels": []string{"Q1", "Q2", "Q3", "Q4"},
				"values": [][]float64{
					{85, 72, 90, 95},
					{60, 78, 82, 88},
					{70, 65, 75, 80},
					{92, 88, 95, 97},
				},
			}
		},
		edge: func(r *SVGStressRunner, typ string) map[string]any {
			return map[string]any{
				"row_labels": el(edgeLabels[:3]),
				"col_labels": el(edgeLabels[3:6]),
				"values":     []any{[]any{-100.0, 0.0, 999999.0}, []any{0.0, 0.001, -0.5}, []any{100.0, 50.0, 0.0}},
			}
		},
	},
	"fishbone": {
		random: func(g *Generator) map[string]any {
			categoryCount := 4 + g.rng.IntN(3)
			categories := make([]map[string]any, categoryCount)
			for i := range categories {
				causeCount := 2 + g.rng.IntN(3)
				causes := make([]string, causeCount)
				for j := range causes {
					causes[j] = g.randomBullet()
				}
				categories[i] = map[string]any{
					"name":   g.randomWord(),
					"causes": causes,
				}
			}
			return map[string]any{
				"effect":     g.randomWord(),
				"categories": categories,
			}
		},
		fixed: func() map[string]any {
			return map[string]any{
				"effect": "Declining Customer Satisfaction",
				"categories": []map[string]any{
					{"name": "People", "causes": []string{"Training gaps", "High turnover"}},
					{"name": "Process", "causes": []string{"Slow response time", "Complex escalation"}},
					{"name": "Technology", "causes": []string{"Outdated CRM", "System downtime"}},
					{"name": "Policy", "causes": []string{"Rigid refund rules", "Limited support hours"}},
				},
			}
		},
		edge: func(r *SVGStressRunner, typ string) map[string]any {
			return map[string]any{
				"effect": edgeLabels[0],
				"categories": toAny([]map[string]any{
					{"name": edgeLabels[1], "causes": el(edgeLabels[:3])},
					{"name": edgeLabels[2], "causes": el(edgeLabels[3:6])},
				}),
			}
		},
	},
	"pestel": {
		random: func(g *Generator) map[string]any {
			return map[string]any{
				"political":     []string{g.randomBullet(), g.randomBullet()},
				"economic":      []string{g.randomBullet(), g.randomBullet()},
				"social":        []string{g.randomBullet(), g.randomBullet()},
				"technological": []string{g.randomBullet(), g.randomBullet()},
				"environmental": []string{g.randomBullet(), g.randomBullet()},
				"legal":         []string{g.randomBullet(), g.randomBullet()},
			}
		},
		fixed: func() map[string]any {
			return map[string]any{
				"political":     []string{"Trade policy shifts", "Regulatory changes"},
				"economic":      []string{"Interest rate increases", "Currency fluctuations"},
				"social":        []string{"Remote work trends", "Demographic shifts"},
				"technological": []string{"AI adoption", "Cloud migration"},
				"environmental": []string{"Carbon neutrality goals", "Supply chain sustainability"},
				"legal":         []string{"Data privacy regulations", "Antitrust scrutiny"},
			}
		},
		edge: func(r *SVGStressRunner, typ string) map[string]any {
			return map[string]any{
				"political":     el(edgeLabels[:2]),
				"economic":      el(edgeLabels[2:4]),
				"social":        el(edgeLabels[4:6]),
				"technological": el(edgeLabels[:2]),
				"environmental": el(edgeLabels[2:4]),
				"legal":         el(edgeLabels[4:6]),
			}
		},
	},
	"business_model_canvas": {
		random: func(g *Generator) map[string]any {
			return map[string]any{
				"key_partners":           []string{g.randomBullet()},
				"key_activities":         []string{g.randomBullet()},
				"key_resources":          []string{g.randomBullet()},
				"value_propositions":     []string{g.randomBullet()},
				"customer_relationships": []string{g.randomBullet()},
				"channels":               []string{g.randomBullet()},
				"customer_segments":      []string{g.randomBullet()},
				"cost_structure":         []string{g.randomBullet()},
				"revenue_streams":        []string{g.randomBullet()},
			}
		},
		fixed: func() map[string]any {
			return map[string]any{
				"key_partners":           []string{"Cloud providers", "System integrators"},
				"key_activities":         []string{"Platform development", "Customer success"},
				"key_resources":          []string{"Engineering team", "IP portfolio"},
				"value_propositions":     []string{"AI-powered automation", "Enterprise security"},
				"customer_relationships": []string{"Dedicated CSM", "Self-service portal"},
				"channels":               []string{"Direct sales", "Partner network"},
				"customer_segments":      []string{"Enterprise", "Mid-market"},
				"cost_structure":         []string{"Engineering 45%", "Sales 25%", "G&A 15%"},
				"revenue_streams":        []string{"SaaS subscriptions", "Professional services"},
			}
		},
		edge: func(r *SVGStressRunner, typ string) map[string]any {
			return map[string]any{
				"key_partners":           el(edgeLabels[:2]),
				"key_activities":         el(edgeLabels[2:4]),
				"value_propositions":     el(edgeLabels[4:6]),
				"customer_segments":      el(edgeLabels[:2]),
				"channels":               el(edgeLabels[2:4]),
				"revenue_streams":        el(edgeLabels[4:6]),
				"key_resources":          el(edgeLabels[:2]),
				"cost_structure":         el(edgeLabels[2:4]),
				"customer_relationships": el(edgeLabels[:2]),
			}
		},
	},
	"value_chain": {
		random: func(g *Generator) map[string]any {
			return map[string]any{
				"primary": []map[string]any{
					{"name": "Inbound Logistics", "items": []string{g.randomBullet()}},
					{"name": "Operations", "items": []string{g.randomBullet()}},
					{"name": "Outbound Logistics", "items": []string{g.randomBullet()}},
					{"name": "Marketing", "items": []string{g.randomBullet()}},
					{"name": "Service", "items": []string{g.randomBullet()}},
				},
				"support": []map[string]any{
					{"name": "Infrastructure", "items": []string{g.randomBullet()}},
					{"name": "HR", "items": []string{g.randomBullet()}},
				},
			}
		},
		fixed: func() map[string]any {
			return map[string]any{
				"primary": []map[string]any{
					{"name": "Inbound Logistics", "items": []string{"Supplier management", "Inventory optimization"}},
					{"name": "Operations", "items": []string{"Manufacturing", "Quality control"}},
					{"name": "Outbound Logistics", "items": []string{"Distribution", "Order fulfillment"}},
					{"name": "Marketing & Sales", "items": []string{"Brand management", "Digital campaigns"}},
					{"name": "Service", "items": []string{"Customer support", "Warranty programs"}},
				},
				"support": []map[string]any{
					{"name": "Infrastructure", "items": []string{"Finance", "Legal", "IT"}},
					{"name": "HR", "items": []string{"Recruiting", "Training"}},
				},
			}
		},
		edge: func(r *SVGStressRunner, typ string) map[string]any {
			return map[string]any{
				"primary": toAny([]map[string]any{
					{"name": edgeLabels[0], "items": el(edgeLabels[:3])},
					{"name": edgeLabels[1], "items": el(edgeLabels[3:6])},
				}),
				"support": toAny([]map[string]any{
					{"name": edgeLabels[2], "items": el(edgeLabels[:2])},
				}),
			}
		},
	},
	"nine_box_talent": {
		random: func(g *Generator) map[string]any {
			count := 4 + g.rng.IntN(6)
			people := make([]map[string]any, count)
			for i := range people {
				people[i] = map[string]any{
					"name":        g.randomWord(),
					"performance": float64(1 + g.rng.IntN(3)),
					"potential":   float64(1 + g.rng.IntN(3)),
				}
			}
			return map[string]any{"people": people}
		},
		fixed: func() map[string]any {
			return map[string]any{
				"people": []map[string]any{
					{"name": "Alice", "performance": 3.0, "potential": 3.0},
					{"name": "Bob", "performance": 2.0, "potential": 3.0},
					{"name": "Carol", "performance": 3.0, "potential": 2.0},
					{"name": "Dave", "performance": 1.0, "potential": 2.0},
					{"name": "Eve", "performance": 2.0, "potential": 1.0},
					{"name": "Frank", "performance": 1.0, "potential": 1.0},
				},
			}
		},
		edge: func(r *SVGStressRunner, typ string) map[string]any {
			return map[string]any{"people": toAny([]map[string]any{
				{"name": edgeLabels[0], "performance": 1.0, "potential": 1.0},
				{"name": edgeLabels[2], "performance": 3.0, "potential": 3.0},
				{"name": edgeLabels[5], "performance": 2.0, "potential": 2.0},
			})}
		},
	},
	"porters_five_forces": {
		random: func(g *Generator) map[string]any {
			return map[string]any{
				"rivalry":        []string{g.randomBullet()},
				"new_entrants":   []string{g.randomBullet()},
				"substitutes":    []string{g.randomBullet()},
				"buyer_power":    []string{g.randomBullet()},
				"supplier_power": []string{g.randomBullet()},
			}
		},
		fixed: func() map[string]any {
			return map[string]any{
				"rivalry":        []string{"Intense competition from 5+ major players", "Price wars in commodity segments"},
				"new_entrants":   []string{"Low barrier in SaaS", "High capital requirements in hardware"},
				"substitutes":    []string{"Open-source alternatives", "In-house development"},
				"buyer_power":    []string{"Large enterprise buyers with leverage", "Switching costs moderate"},
				"supplier_power": []string{"Cloud provider concentration", "Talent market tight"},
			}
		},
		edge: func(r *SVGStressRunner, typ string) map[string]any {
			return map[string]any{
				"rivalry":        el(edgeLabels[:3]),
				"new_entrants":   el(edgeLabels[3:6]),
				"substitutes":    el(edgeLabels[:2]),
				"buyer_power":    el(edgeLabels[2:4]),
				"supplier_power": el(edgeLabels[4:6]),
			}
		},
	},
	"house_diagram": {
		random: func(g *Generator) map[string]any {
			return map[string]any{
				"roof":       g.randomWord(),
				"pillars":    []string{g.randomWord(), g.randomWord(), g.randomWord()},
				"foundation": g.randomWord(),
			}
		},
		fixed: func() map[string]any {
			return map[string]any{
				"roof":       "Customer Value",
				"pillars":    []string{"Innovation", "Quality", "Efficiency", "Service"},
				"foundation": "Operational Excellence",
			}
		},
		edge: func(r *SVGStressRunner, typ string) map[string]any {
			return map[string]any{
				"roof":       edgeLabels[2],
				"pillars":    el(edgeLabels[:3]),
				"foundation": edgeLabels[4],
			}
		},
	},
	"funnel_chart": {
		random: func(g *Generator) map[string]any {
			stageCount := 3 + g.rng.IntN(4)
			stages := make([]map[string]any, stageCount)
			val := 1000.0
			for i := range stages {
				stages[i] = map[string]any{
					"label": g.randomWord(),
					"value": val,
				}
				val *= 0.6 + float64(g.rng.IntN(20))/100.0
			}
			return map[string]any{"values": stages}
		},
		fixed: func() map[string]any {
			return map[string]any{
				"values": []map[string]any{
					{"label": "Awareness", "value": 50000.0},
					{"label": "Interest", "value": 25000.0},
					{"label": "Consideration", "value": 10000.0},
					{"label": "Intent", "value": 4000.0},
					{"label": "Purchase", "value": 1500.0},
				},
			}
		},
		edge: func(r *SVGStressRunner, typ string) map[string]any {
			return map[string]any{"values": toAny([]map[string]any{
				{"label": edgeLabels[0], "value": 999999.0},
				{"label": edgeLabels[1], "value": 0.001},
				{"label": edgeLabels[2], "value": 0.0},
			})}
		},
	},
	"panel_layout": {
		random: func(g *Generator) map[string]any {
			return g.panelLayoutData()
		},
		fixed: func() map[string]any {
			return map[string]any{
				"panels": []map[string]any{
					{"icon": "chart-bar", "title": "Revenue", "value": "$4.2B", "subtitle": "+15% YoY"},
					{"icon": "users", "title": "Customers", "value": "12,500", "subtitle": "+22% YoY"},
					{"icon": "target", "title": "NPS", "value": "67", "subtitle": "+25 pts"},
					{"icon": "trending-up", "title": "Growth", "value": "23%", "subtitle": "vs 18% target"},
				},
			}
		},
		edge: func(r *SVGStressRunner, typ string) map[string]any {
			panels := make([]map[string]any, 3)
			for i := range panels {
				panels[i] = map[string]any{
					"title": edgeLabels[i],
					"body":  edgeLabels[i+3],
				}
			}
			return map[string]any{"panels": toAny(panels)}
		},
	},
}
