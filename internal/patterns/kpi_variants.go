package patterns

// ---------------------------------------------------------------------------
// kpi-Nup variant registrations (2..6)
//
// Each variant is a thin config passed to the parametric kpiNup adapter.
// Adding a new variant (e.g. kpi-7up) requires ~10 lines here.
// ---------------------------------------------------------------------------

func init() {
	for _, cfg := range kpiVariants {
		Default().Register(NewKPINup(cfg))
	}
}

// kpiVariants defines all registered KPI variants.
var kpiVariants = []KPINupConfig{
	{
		Count:        2,
		DensityClass: "low",
		Exemplars: []KPICell{
			{Big: "$4.2M", Small: "ARR"},
			{Big: "127%", Small: "NRR"},
		},
	},
	{
		Count:        3,
		DensityClass: "low",
		Exemplars: []KPICell{
			{Big: "$4.2M", Small: "ARR"},
			{Big: "127%", Small: "NRR"},
			{Big: "12d", Small: "Sales cycle"},
		},
	},
	{
		Count:        4,
		DensityClass: "medium",
		Exemplars: []KPICell{
			{Big: "$4.2M", Small: "ARR"},
			{Big: "127%", Small: "NRR"},
			{Big: "12d", Small: "Sales cycle"},
			{Big: "98%", Small: "CSAT"},
		},
	},
	{
		Count:        5,
		DensityClass: "medium",
		Exemplars: []KPICell{
			{Big: "$4.2M", Small: "ARR"},
			{Big: "127%", Small: "NRR"},
			{Big: "12d", Small: "Sales cycle"},
			{Big: "98%", Small: "CSAT"},
			{Big: "42", Small: "NPS"},
		},
	},
	{
		Count:        6,
		DensityClass: "high",
		Exemplars: []KPICell{
			{Big: "$4.2M", Small: "ARR"},
			{Big: "127%", Small: "NRR"},
			{Big: "12d", Small: "Sales cycle"},
			{Big: "98%", Small: "CSAT"},
			{Big: "42", Small: "NPS"},
			{Big: "3.2x", Small: "LTV/CAC"},
		},
	},
}
