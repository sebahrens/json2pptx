package semantic

// kindExamples holds one minimal, copy-ready slide per kind. Each validates
// with zero findings under strict (TestKindExamplesValidateClean), so an agent
// can paste it into DeckSpec.slides[] and edit the copy. list_slide_kinds
// publishes these as the per-kind `example`.
var kindExamples = map[SlideKind]map[string]any{
	KindTitle: {
		"kind": "title", "title": "FY26 Growth Plan", "subtitle": "Board update, March 2026",
	},
	KindSection: {
		"kind": "section", "title": "Where we stand", "question": "Which commitments are on track, and which are slipping?",
	},
	KindExecutiveSummary: {
		"kind":  "executive_summary",
		"title": "Growth is on plan; retention needs a fix",
		"points": []any{
			map[string]any{"lead": "Growth is ahead of plan.", "support": "Revenue grew 41% year over year to $48M, against a 30% plan."},
			map[string]any{"lead": "Enterprise is carrying the mix.", "support": "It now drives 55% of new bookings, up from 38% last year."},
			map[string]any{"lead": "SMB retention is the one real risk.", "support": "Monthly churn rose to 3.1%, concentrated in the sub-50-seat tier."},
		},
		// bottom_line is this kind's conclusion band; a takeaway beside it would
		// be a second band (go-slide-creator-zvu7c), so the example has none.
		"bottom_line": "Fund an SMB retention pod in Q3 and hold the enterprise motion as is.",
	},
	KindOptionMatrix: {
		"kind":  "option_matrix",
		"title": "Hub consolidation scores best on payback and risk",
		"scale": "harvey",
		"criteria": []any{
			"Capex", "Payback", "Execution risk", "Customer impact",
		},
		"options": []any{
			map[string]any{"name": "Parcel automation", "detail": "Automate the three largest hubs", "scores": []any{1, 1, 3, 2}},
			map[string]any{"name": "Hub consolidation", "detail": "Close two hubs, expand one", "scores": []any{2, 4, 3, 3}},
			map[string]any{"name": "Partner network", "detail": "Outsource last mile in tier-2 cities", "scores": []any{4, 4, 1, 1}},
		},
		"recommended":        "Hub consolidation",
		"decisive_criterion": "Payback",
		"highlight_label":    "Recommended",
		"takeaway":           "Consolidation pays back in four years and carries the least execution risk.",
	},
	KindTeam: {
		"kind":  "team",
		"title": "Who you will be working with",
		"members": []any{
			map[string]any{"name": "Amara Okafor", "role": "Engagement partner", "bio": "Led the 2024 settlement migration for two of the three largest clearers."},
			map[string]any{"name": "Jonas Weber", "role": "Delivery lead", "bio": "Ten years in payments platform delivery; runs the cutover rehearsals."},
			map[string]any{"name": "Priya Raman", "role": "Data lead", "bio": "Owns the reconciliation model and the migration waves."},
		},
	},
	KindRegions: {
		"kind":        "regions",
		"title":       "Growth funds the launch at 32% gross margin",
		"arrangement": "main_left",
		"regions": []any{
			map[string]any{
				"kind": "chart", "size_pct": 65, "heading": "Quarterly revenue", "unit": "€m",
				"chart": map[string]any{"type": "line", "data": map[string]any{
					"categories": []any{"Q1", "Q2", "Q3", "Q4"},
					"series":     []any{map[string]any{"name": "Revenue", "values": []any{12, 14, 17, 21}}},
				}},
			},
			// The consulting split: the exhibit takes the wide side, the figure
			// it produces sits over two short lines on the narrow side.
			map[string]any{"kind": "stat", "size_pct": 45, "value": "32%", "label": "Gross margin, Q4", "context": "Up 4 points on Q3"},
			map[string]any{"kind": "text", "size_pct": 55, "heading": "Why the launch is funded", "bullets": []any{
				"Price held through the Q3 rise",
				"Mix moved to enterprise accounts",
				"Opex held flat while revenue grew 75%",
			}},
		},
		"source":   "Finance ledger, FY26",
		"takeaway": "Revenue nearly doubled in a year; the margin pays for the rollout.",
	},
	KindStat: {
		"kind":     "stat",
		"title":    "The T+1 mandate opens a $2.4B market",
		"value":    "$2.4B",
		"unit":     "TAM",
		"label":    "Addressable clearing-services market by FY27",
		"context":  "Up from $1.6B in FY24 on the T+1 mandate.",
		"source":   "Oliver Wyman market model, 2026",
		"takeaway": "The market is large enough to fund the build twice over.",
	},
	KindTimeline: {
		"kind":  "timeline",
		"title": "Wave 1 went live 15\u00a0months after mandate",
		"milestones": []any{
			map[string]any{"label": "Mandate published", "date": "Mar 2024", "body": "The regulator sets the T+1 date."},
			map[string]any{"label": "Programme approved", "date": "Sep 2024", "body": "Board funds the first two waves."},
			map[string]any{"label": "Wave 1 live", "date": "Jun 2025", "body": "Two of the three clearers migrated."},
			map[string]any{"label": "Deadline", "date": "May 2027", "body": "All settlement on the new platform."},
		},
		"takeaway": "Three years of runway, two of them already spent.",
	},
	KindRiskHeatmap: {
		"kind":  "risk_heatmap",
		"title": "Only cyber is both likely and severe",
		"items": []any{
			map[string]any{"name": "Cyber attack", "likelihood": "high", "impact": "high"},
			map[string]any{"name": "Third-party outage", "likelihood": "medium", "impact": "high"},
			map[string]any{"name": "Conduct", "likelihood": "medium", "impact": "medium"},
			map[string]any{"name": "Payment fraud", "likelihood": "medium", "impact": "low"},
		},
		"takeaway": "Three of the four top risks are medium likelihood; only cyber is high on both.",
	},
	KindMatrix2x2: {
		"kind":   "matrix_2x2",
		"title":  "Where to spend the next two quarters",
		"x_axis": "Delivery effort",
		"y_axis": "Impact on settlement risk",
		"x_low":  "Low effort",
		"x_high": "High effort",
		"y_low":  "Low impact",
		"y_high": "High impact",
		"quadrants": []any{
			map[string]any{"header": "Do first", "body": "Reconciliation alerts and cut-off automation; both land inside the first quarter and remove the largest share of manual breaks."},
			map[string]any{"header": "Plan properly", "body": "Platform migration and waves 2 and 3; they need the full team and a fixed cut-over calendar agreed with the clearers."},
			map[string]any{"header": "Defer", "body": "Reporting refresh and vendor consolidation; useful, but neither moves settlement risk before the deadline."},
			map[string]any{"header": "Fill the gaps", "body": "Runbook tidy-up and dashboard polish; small jobs that fill gaps between releases when the team has spare hours."},
		},
		"takeaway": "Two quarters of capacity buys the top half; the bottom half waits.",
	},
	KindFramework: {
		"kind":      "framework",
		"title":     "Migration is ahead but the deadline is fixed",
		"framework": "swot",
		"sections": map[string]any{
			"strengths":     []any{"Two of three clearers already migrated, both without a settlement break", "Regulatory relationship is good and the regulator has seen the plan", "Board backing is firm and the budget is ring-fenced until go-live", "Cut-over rehearsals ran twice with no blocking defect"},
			"weaknesses":    []any{"Reconciliation is still manual for the third clearer", "One platform team and no bench if two people are out", "Runbooks lag behind the live platform by about a quarter", "Test environments are shared with the run teams"},
			"opportunities": []any{"The T+1 mandate forces the whole market to move this year", "An adjacent custody business could reuse the platform", "Clients want one provider for settlement and custody", "Lower fails cut the cost of funding"},
			"threats":       []any{"A competitor is already live and quoting lower fees", "The May 2027 deadline does not move", "Key engineers could leave before wave 3 completes", "A second mandate could land mid-programme"},
		},
	},
	KindImageCase: {
		"kind":    "image_case",
		"title":   "How Northbank made the deadline",
		"eyebrow": "Case study",
		"heading": "Two clearers migrated in one weekend",
		"body":    "Northbank ran the cutover on the rehearsed plan, with the reconciliation model checking every wave before it went live.",
		"bullets": []any{"Nine months from mandate to first wave", "No settlement breaks in the first month"},
		"metrics": []any{
			map[string]any{"value": "2", "label": "clearers migrated"},
			map[string]any{"value": "0", "label": "settlement breaks"},
		},
		"caption":  "The cutover room, March 2026",
		"takeaway": "The rehearsal is what made the weekend boring.",
		// No picture ships with this draft example. A label describes the
		// dashed box; SEMANTIC_IMAGE_MISSING blocks readiness until image is set.
		"image_label": "Photo of the cutover room",
	},
	KindAgenda: {
		"kind":    "agenda",
		"title":   "What we will cover",
		"current": 2,
		"sections": []any{
			map[string]any{"title": "Where we are", "subtitle": "Q3 against the plan, and what moved"},
			map[string]any{"title": "What we found", "subtitle": "Three findings from the operating review"},
			map[string]any{"title": "What we recommend", "subtitle": "The decision we are asking for today"},
			map[string]any{"title": "What happens next", "subtitle": "The first ninety days"},
		},
	},
	KindQuote: {
		"kind": "quote", "title": "Customers say the platform halves cycle time",
		"quote":       "The new platform cut our cycle time in half.",
		"attribution": "J. Lin", "role": "Head of Operations",
	},
	KindBridge: {
		"kind": "bridge", "title": "Revenue growth flowed through to EBITDA",
		"unit": "$m", "caption": "FY26, USD millions",
		"columns": []any{
			map[string]any{"label": "Revenue", "type": "total", "value": 120},
			map[string]any{"label": "COGS", "type": "delta", "value": -45},
			map[string]any{"label": "Gross profit", "type": "subtotal"},
			map[string]any{"label": "OpEx", "type": "delta", "value": -30},
			map[string]any{"label": "EBITDA", "type": "total", "value": 45},
		},
		"source":   "FY26 management accounts",
		"takeaway": "COGS and OpEx take $75M of $120M; EBITDA keeps $45M.",
	},
	KindPillars: {
		// Four uneven pillars over a two-level foundation: the count and the
		// levels come from the content, not from a 3 x 2 default
		// (go-slide-creator-qad87). At most two bullets a pillar: with a third
		// the house fills its region on the default templates and the roof is
		// flattened, which validate now reports as it renders
		// (go-slide-creator-3rn3s).
		"kind": "pillars", "title": "Four pillars carry the FY27 plan",
		"objective": "Become the trusted settlement platform",
		"pillars": []any{
			map[string]any{"title": "Customer trust", "body": []any{"Transparent pricing", "Operational resilience"}},
			map[string]any{"title": "Product velocity", "body": []any{"Weekly releases", "Shared platform"}},
			map[string]any{"title": "Disciplined growth", "body": []any{"Enterprise focus"}},
			map[string]any{"title": "Partner reach", "body": []any{"Bank alliances in six markets", "Open settlement API"}},
		},
		"foundation": []any{
			"One operating model across every market",
			[]any{"People", "Data", "Controls"},
		},
		"takeaway": "Customer trust comes first; the other three pillars follow from it.",
	},
	KindOrg: {
		"kind": "org", "title": "One steering group directs three leads",
		"nodes": []any{
			map[string]any{"id": "steer", "name": "Steering group", "title": "Decision owner"},
			map[string]any{"id": "platform", "name": "Platform lead", "title": "Architecture", "parent": "steer"},
			map[string]any{"id": "data", "name": "Data lead", "title": "Migration", "parent": "steer"},
			map[string]any{"id": "risk", "name": "Risk lead", "title": "Controls", "parent": "steer"},
		},
	},
	KindArchitecture: {
		"kind":  "architecture",
		"title": "Four tiers, two concerns that cut across them",
		"tiers": []any{
			map[string]any{"label": "Experience", "items": []any{"Web console", "Mobile approvals", "Partner portal"}},
			map[string]any{"label": "Services", "items": []any{"Orders", "Pricing", "Fulfilment", "Identity"}},
			map[string]any{"label": "Data", "description": "Event stream, warehouse, feature store"},
			map[string]any{"label": "Platform", "description": "Kubernetes, observability, secrets"},
		},
		"rails":    []any{"Security & compliance", "Cost governance"},
		"takeaway": "Every tier ships independently; the rails are owned centrally.",
	},
	KindTable: {
		"kind":    "table",
		"title":   "Enterprise carried the year; SMB did not",
		"headers": []any{"Segment", "FY25 revenue", "FY26 revenue", "Change"},
		"rows": []any{
			[]any{"Enterprise", "$28.4M", "$41.2M", "+45%"},
			[]any{"Mid-market", "$12.1M", "$14.8M", "+22%"},
			[]any{"Public sector", "$6.3M", "$8.1M", "+29%"},
			[]any{"Channel partners", "$4.9M", "$5.6M", "+14%"},
			[]any{"Self-serve", "$2.2M", "$2.4M", "+9%"},
			[]any{"SMB", "$9.6M", "$8.9M", "-7%"},
			[]any{"Total", "$63.5M", "$81.0M", "+28%"},
		},
		"column_alignments": []any{"left", "right", "right", "right"},
		"highlight_column":  "FY26 revenue",
		"highlight_rows":    []any{"SMB"},
		"totals_row":        true,
		"source":            "Finance segment reporting, FY25-FY26",
		// Drawn beside the table by default; takeaway_placement "band" keeps it below.
		"takeaway": "Enterprise added $12.8M; SMB gave back $0.7M.",
	},
	KindKPISnapshot: {
		"kind":  "kpi_snapshot",
		"title": "Q4 at a glance",
		"kpis": []any{
			map[string]any{"value": "$48M", "label": "Annual revenue", "delta": "+41%"},
			map[string]any{"value": "118%", "label": "Net retention"},
			map[string]any{"value": "41d", "label": "Sales cycle", "delta": "-6d"},
		},
		"source": "Q4 board pack",
	},
	KindChartInsight: {
		"kind":  "chart_insight",
		"title": "Revenue accelerated through the year",
		"chart": map[string]any{
			"type":  "bar",
			"title": "Quarterly revenue ($M)",
			"data": map[string]any{
				"categories": []any{"Q1", "Q2", "Q3", "Q4"},
				"series":     []any{map[string]any{"name": "Revenue", "values": []any{34, 40, 44, 48}}},
				// Emphasis options: the bar the slide is about, a benchmark line,
				// the authored order and value labels.
				"highlight":   []any{"Q4"},
				"sort":        "none",
				"data_labels": true,
				"annotations": []any{map[string]any{"kind": "reference_line", "value": 42, "label": "Plan: $42M"}},
			},
		},
		"insights": []any{
			"Revenue grew 41% across the year.",
			"The Q4 step-up reflects the EMEA launch.",
		},
		"source":   "Company filings, FY26",
		"takeaway": "Momentum supports the H2 targets.",
	},
	KindComparison: {
		"kind":  "comparison",
		"title": "Build versus buy",
		"columns": []any{
			map[string]any{"header": "Build", "items": []any{"Full control of roadmap", "12-month time to market"}},
			map[string]any{"header": "Buy", "items": []any{"Vendor roadmap dependency", "3-month time to market"}},
		},
		// The column the comparison argues for carries the accent; a today →
		// target shift would set connectors: true instead.
		"highlight_column": "Buy",
		"takeaway":         "Buy gets to market nine months sooner; the cost is a vendor-set roadmap.",
	},
	KindCycle: {
		"kind":  "cycle",
		"title": "Every release feeds the next plan",
		"phases": []any{
			map[string]any{"label": "Plan", "description": "Set the quarter's bets"},
			map[string]any{"label": "Build", "description": "Ship in two-week sprints"},
			map[string]any{"label": "Measure", "description": "Read adoption and cost"},
			map[string]any{"label": "Learn", "description": "Decide what to stop"},
		},
		"center":    "Product loop",
		"highlight": "Measure",
		"takeaway":  "Measurement is the phase that is skipped under deadline.",
	},
	KindProcess: {
		"kind":  "process",
		"title": "Discovery decides whether a deal closes",
		"steps": []any{
			map[string]any{"label": "Qualify", "description": "Confirm budget, owner and timing before any work starts, and drop the deals that fail two of the three."},
			map[string]any{"label": "Discover", "description": "Map the buyer's process and who signs; most deals stall here, so schedule the second call before the first ends."},
			map[string]any{"label": "Propose", "description": "Price the scope agreed in discovery and name the success measures the buyer will hold us to after go-live."},
			map[string]any{"label": "Close", "description": "Legal and procurement run in parallel with the final review, so signature waits on no one in the last week."},
		},
		"takeaway": "Most deals that stall do so before the proposal.",
	},
	KindRoadmap: {
		"kind":  "roadmap",
		"title": "The rollout goes global within three quarters",
		"phases": []any{
			map[string]any{"name": "Pilot", "date_label": "Q1", "description": "Two lighthouse customers"},
			map[string]any{"name": "Expand", "date_label": "Q2", "description": "All EMEA accounts"},
			map[string]any{"name": "Scale", "date_label": "Q3", "description": "Global availability"},
		},
		// The work that runs alongside every phase: bars under the phases,
		// not a phase of their own. (A phases[].milestone marker on top of the
		// tracks squeezes the phase row below readable on the shortest
		// content area; the example carries the tracks.)
		"parallel_tracks": []any{"Data and reporting platform", "Training for 1,200 control owners"},
	},
	KindDecision: {
		"kind":  "decision",
		"title": "Fund an SMB success pod",
		// recommendation is this kind's conclusion band; no separate takeaway
		// (go-slide-creator-zvu7c).
		"recommendation": "Stand up a dedicated SMB customer-success pod in Q3.",
		"options": []any{
			map[string]any{"label": "Hold current coverage", "detail": "No new cost, and SMB churn keeps climbing through the year."},
			map[string]any{"label": "Fund an SMB success pod", "detail": "Four people from Q3; protects net retention in the segment.", "recommended": true},
			map[string]any{"label": "Outsource SMB support", "detail": "Cheapest per seat, but the escalation path gets longer."},
		},
	},
	KindNextSteps: {
		"kind":  "next_steps",
		"title": "Three actions start the SMB pilot in October",
		"actions": []any{
			map[string]any{"action": "Confirm pilot scope and success metrics", "owner": "COO", "date": "15 Oct"},
			map[string]any{"action": "Hire the four-person SMB success pod", "owner": "VP Customer", "date": "31 Oct"},
			map[string]any{"action": "Report first retention read-out to the board", "owner": "CFO", "date": "Jan board"},
		},
		"decisions": []any{"Approve the €1.2M pod budget for FY27"},
	},
	KindPlainList: {
		"kind": "plain_list", "title": "Five documents back the SMB pod case",
		"items": []any{
			map[string]any{"lead": "FY26 management accounts", "support": "Audited revenue and margin by segment."},
			map[string]any{"lead": "Customer churn study, Q3", "support": "Interviews with 40 lapsed SMB accounts."},
			map[string]any{"lead": "Competitor pricing scan", "support": "List prices of the six nearest rivals."},
			map[string]any{"lead": "Partner capacity review", "support": "Onboarding throughput by region."},
			map[string]any{"lead": "Board risk register", "support": "Open items rated high or critical."},
		},
	},
	KindClosing: {
		"kind": "closing", "title": "Questions and discussion", "subtitle": "Approve the FY27 pod budget",
		"contact": "Maria Keller, COO", "date": "Decision at the 15 Jan board",
	},
	// The escape hatch's reason to exist is a pattern no kind compiles to, so
	// the example shows one rather than the bullets every other kind already
	// does (go-slide-creator-4fr1). See SKILL.md's "Patterns DeckSpec cannot
	// reach" table for the full list.
	KindBigStatement: {
		"kind": "big_statement", "title": "Delivery is a habit, not a hero act",
		"statement": "Great delivery is a habit, not a heroic effort: every team ships small, ships often and reviews before it plans the next one.",
		"context":   "Our operating principle since day one, applied in every team, every quarter and every release, from first commit to customer call.",
	},
	KindPhotoGrid: {
		"kind": "photo_grid", "title": "Where we work",
		"items": []any{
			map[string]any{"heading": "Zurich", "body": "Treasury and payments hub"},
			map[string]any{"heading": "Singapore", "body": "Asia-Pacific delivery centre"},
			map[string]any{"heading": "Austin", "body": "Product engineering"},
		},
	},
	KindPanelBars: {
		"kind": "panel_bars", "title": "Outperformers lead on every measure except speed, where lower is better",
		"categories": []any{"Outperformers", "Non-outperformers", "High income"},
		"panels": []any{
			map[string]any{"title": "Sales from new products", "unit": "% of sales", "suffix": "%", "values": []any{56, 51, 48}, "delta": "+8pp"},
			map[string]any{"title": "Global expansion", "unit": "% prioritising abroad", "suffix": "%", "values": []any{74, 60, 47}, "delta": "+27pp"},
			map[string]any{"title": "Average investment speed", "unit": "Number of weeks", "values": []any{13, 11, 19}, "delta": "-6wks"},
		},
		"takeaway": "Each panel has its own scale; read the pill for the gap to the high-income group.",
	},
	KindLayoutPage: {
		"kind": "layout_page", "layout": "One Content", "title": "Three depot upgrades are on schedule",
		"slots": map[string]any{
			"body": []any{
				"Eastfield maintenance hall opened in October with 400 bays, on a £38m budget that held",
				"Northgate station is step-free from platform to street, and the lifts passed their first audit",
				"Harbour Road depot roof now generates 1.2 MWh a year, enough for the washing plant",
				"Customer Wi-Fi is live at 46 of 52 stations, with the busiest 20 done first",
				"The last six stations finish in the first quarter of FY27, once the track-access slots are confirmed",
			},
		},
	},
	KindStencil: {
		"kind": "stencil", "title": "How we deliver", "stencil": "process-4-gradient",
		"values": map[string]any{"steps": []any{
			map[string]any{"heading": "Plan", "body": "Scope and staff"},
			map[string]any{"heading": "Build", "body": "Iterate in sprints"},
		}},
	},
	KindRawJSON2pptx: {
		"kind": "raw_json2pptx",
		"slide": map[string]any{
			"slide_type": "content",
			"layout_id":  "blank-title",
			"content": []any{
				map[string]any{"placeholder_id": "title", "type": "text", "text_value": "The committee will not move the go-live date"},
			},
			"pattern": map[string]any{
				"name": "pull-quote",
				"values": map[string]any{
					"quote":       "We will not move the date. Everything else is negotiable.",
					"attribution": "Amara Okafor",
					"role":        "Chair, settlement steering committee",
				},
			},
		},
	},
}

// cycleStyleExamples holds one copy-ready cycle slide per style other than the
// default ring, which is the kind's own example. recommend_visual hands the
// one that matches the candidate, and list_slide_kinds previews each.
var cycleStyleExamples = map[string]map[string]any{
	"nodes": {
		"kind": "cycle", "style": "nodes",
		"title":     "Three habits keep the forecast honest",
		"phases":    []any{"Commit", "Inspect", "Adjust"},
		"center":    "Weekly",
		"highlight": 2,
		"takeaway":  "Inspection is the habit the other two depend on.",
	},
	"intake": {
		"kind": "cycle", "style": "intake",
		"title": "Two onboarding steps feed a quarterly service loop",
		"intake": []any{
			map[string]any{"label": "Sign contract", "description": "Scope and service levels agreed"},
			map[string]any{"label": "Onboard", "description": "Data migrated, users trained"},
		},
		"phases": []any{
			map[string]any{"label": "Plan the quarter", "description": "Agree priorities with the client"},
			map[string]any{"label": "Deliver", "description": "Run the service to the agreed levels", "highlight": true},
			map[string]any{"label": "Review", "description": "Report results against the targets"},
			map[string]any{"label": "Improve", "description": "Fix root causes, adjust the scope"},
		},
		"takeaway": "Onboarding happens once; the loop is where the value compounds.",
	},
	"figure_eight": {
		"kind": "cycle", "style": "figure_eight",
		"title": "Build and run are one loop, not two teams",
		"phases": []any{
			"Plan", "Code", "Build", "Test",
			map[string]any{"label": "Release", "highlight": true}, "Deploy", "Operate", "Monitor",
		},
		"left_label": "Build", "right_label": "Run",
		"takeaway": "Release is where the two loops meet.",
	},
	"radial": {
		"kind": "cycle", "style": "radial",
		"title":  "Five teams draw on one customer record",
		"center": map[string]any{"label": "Customer record", "sublabel": "One source of truth"},
		"phases": []any{
			map[string]any{"label": "Sales", "description": "Pipeline and quotes"},
			map[string]any{"label": "Service", "description": "Cases and entitlements"},
			map[string]any{"label": "Finance", "description": "Billing and credit"},
			map[string]any{"label": "Marketing", "description": "Consent and campaigns"},
			map[string]any{"label": "Product", "description": "Usage and feedback"},
		},
		"takeaway": "Every team reads the same record; only two may write to it.",
	},
	"concentric": {
		"kind": "cycle", "style": "concentric",
		"title": "Control starts at the data and works outwards",
		"phases": []any{
			map[string]any{"label": "Data", "description": "Classified and encrypted"},
			map[string]any{"label": "Applications", "description": "Least-privilege access"},
			map[string]any{"label": "Network", "description": "Segmented by trust zone"},
			map[string]any{"label": "Perimeter", "description": "Monitored around the clock"},
		},
		"takeaway": "A breach of the perimeter still meets three more layers.",
	},
}

// CycleStyleExample returns a deep copy of the copy-ready cycle slide for a
// style ("" and "ring" are the kind's own example), or nil for an unknown one.
func CycleStyleExample(style string) map[string]any {
	if style == "" || style == "ring" {
		return KindExample(KindCycle)
	}
	ex, ok := cycleStyleExamples[style]
	if !ok {
		return nil
	}
	cp, _ := deepCopyValue(ex).(map[string]any)
	return cp
}

// KindExample returns a deep copy of the copy-ready example slide for a kind
// (including its "kind" key), or nil for an unknown kind.
func KindExample(k SlideKind) map[string]any {
	ex, ok := kindExamples[k]
	if !ok {
		return nil
	}
	cp, _ := deepCopyValue(ex).(map[string]any)
	return cp
}

func deepCopyValue(v any) any {
	switch t := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(t))
		for k, e := range t {
			out[k] = deepCopyValue(e)
		}
		return out
	case []any:
		out := make([]any, len(t))
		for i, e := range t {
			out[i] = deepCopyValue(e)
		}
		return out
	default:
		return v
	}
}
