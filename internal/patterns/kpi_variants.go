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

// kpiExemplarCells are the six exemplar cells; every variant shows the first
// Count of them.
var kpiExemplarCells = [...]KPICell{
	{Big: "$4.2M", Small: "ARR"},
	{Big: "127%", Small: "NRR"},
	{Big: "12d", Small: "Sales cycle"},
	{Big: "98%", Small: "CSAT"},
	{Big: "42", Small: "NPS"},
	{Big: "3.2x", Small: "LTV/CAC"},
}

// kpiExemplars returns a fresh copy of the first n exemplar cells.
func kpiExemplars(n int) []KPICell {
	return append([]KPICell(nil), kpiExemplarCells[:n]...)
}

// kpiVariants defines all registered KPI variants.
var kpiVariants = []KPINupConfig{
	{Count: 2, DensityClass: "low", Exemplars: kpiExemplars(2)},
	{Count: 3, DensityClass: "low", Exemplars: kpiExemplars(3)},
	{Count: 4, DensityClass: "medium", Exemplars: kpiExemplars(4)},
	{Count: 5, DensityClass: "medium", Exemplars: kpiExemplars(5)},
	{Count: 6, DensityClass: "high", Exemplars: kpiExemplars(6)},
}
