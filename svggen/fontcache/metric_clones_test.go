package fontcache

import (
	"testing"

	"github.com/tdewolff/canvas"
)

func TestHostIndependent(t *testing.T) {
	for name, want := range map[string]bool{
		"Calibri": true, " calibri ": true, "Lora": true, "Poppins Light": true, "Arial": true, "arial": true, "Liberation Sans": true,
		"Helvetica": true, "Arimo": true,
		"Calibri Light": false, "Gill Sans": false, "Segoe UI": false, "Georgia": false, "Cambria": false, "": false,
	} {
		if got := HostIndependent(name); got != want {
			t.Errorf("HostIndependent(%q) = %v, want %v", name, got, want)
		}
	}
}

func TestMetricClone(t *testing.T) {
	for name, want := range map[string]string{
		"Calibri": "Carlito", " calibri ": "Carlito", "Cambria": "Caladea", "Times New Roman": "Liberation Serif",
		"Courier New": "Liberation Mono", "Arial": "Liberation Sans",
		"Georgia": "", "Calibri Light": "", "Gill Sans": "",
	} {
		if got := MetricClone(name); got != want {
			t.Errorf("MetricClone(%q) = %q, want %q", name, got, want)
		}
	}
}

// go-slide-creator-tl7vf: Calibri resolves to the embedded Carlito (not a
// substitution) when the real Calibri is absent — on every host, so CI jobs
// with and without LibreOffice measure Calibri templates identically.
func TestResolveCalibriToEmbeddedCarlito(t *testing.T) {
	if err := canvas.NewFontFamily("probe").LoadSystemFont("Calibri", canvas.FontRegular); err == nil {
		t.Skip("real Calibri installed; the clone is not needed")
	}
	Reset()
	defer Reset()
	ff, resolved, substituted := Resolve("Calibri", "Arial")
	if ff == nil {
		t.Fatal("Calibri did not resolve")
	}
	if resolved != "Carlito" || substituted {
		t.Errorf("Resolve(Calibri) = %q substituted=%v, want Carlito substituted=false", resolved, substituted)
	}
}

// The embedded alias faces load regular and bold; a host-only alias does not
// load from the embedded set.
func TestLoadFamilyEmbedded(t *testing.T) {
	ff := canvas.NewFontFamily("Calibri")
	if !loadFamily(ff, "Carlito") {
		t.Fatal("embedded Carlito did not load")
	}
	if ff.Face(12, canvas.Black, canvas.FontBold, canvas.FontNormal) == nil {
		t.Error("bold face missing")
	}
	if loadFamily(canvas.NewFontFamily("x"), "Surely Not A Font Family 12345") {
		t.Error("a family that is neither embedded nor installed loaded")
	}
}

// go-slide-creator-98hz8: Arial, in any case and spacing, is measured with its
// embedded twin and reported as exact; Liberation Sans too; an unknown face is not.
func TestArialIsExactInAnyCase(t *testing.T) {
	Reset()
	defer Reset()
	for _, name := range []string{"Arial", "arial", " ARIAL ", "Liberation Sans", "liberation sans"} {
		ff, resolved, substituted := Resolve(name, "")
		if ff == nil || resolved != "Liberation Sans" || substituted {
			t.Errorf("Resolve(%q) = %v, %q, substituted=%v; want Liberation Sans, substituted=false", name, ff != nil, resolved, substituted)
		}
		if !Exact(name) {
			t.Errorf("Exact(%q) = false", name)
		}
	}
	if Exact("Segoe UI") || Exact("") {
		t.Error("Segoe UI / empty must not be exact")
	}
}

// go-slide-creator-x5oj9: a family with a near-match alias resolves to the
// alias face but stays reported as substituted; a configured exact alias to an
// embedded face is exact and host independent; the template overlay wins over
// the config overlay, which wins over the built-ins.
func TestAliasLayers(t *testing.T) {
	defer func() { SetConfigAliases(nil); SetTemplateAliases(nil); Reset() }()
	Reset()

	SetConfigAliases(map[string]Alias{"Brand Sans": {Family: "Carlito", Exact: true}})
	_, resolved, substituted := Resolve("brand sans", "Arial")
	if resolved != "Carlito" || substituted {
		t.Errorf("config exact alias: %q substituted=%v, want Carlito false", resolved, substituted)
	}
	if !HostIndependent("Brand Sans") {
		t.Error("an exact alias to an embedded face is host independent")
	}

	SetTemplateAliases(map[string]Alias{"brand sans": {Family: "Liberation Sans"}}) // near match
	_, resolved, substituted = Resolve("Brand Sans", "Arial")
	if resolved != "Liberation Sans" || !substituted {
		t.Errorf("template near-match alias: %q substituted=%v, want Liberation Sans true", resolved, substituted)
	}
	if HostIndependent("Brand Sans") || Exact("Brand Sans") {
		t.Error("a near match is neither exact nor host independent")
	}

	SetTemplateAliases(nil)
	if _, resolved, _ = Resolve("Brand Sans", "Arial"); resolved != "Carlito" {
		t.Errorf("after clearing the template layer: %q, want the config alias Carlito", resolved)
	}
	// Georgia: the built-in near-match alias names a host face; either way it is a stand-in.
	if _, _, substituted = Resolve("Georgia", "Arial"); !substituted && !hostHas("Georgia") {
		t.Error("Georgia without a host face must be reported as substituted")
	}
}

func hostHas(name string) bool {
	return canvas.NewFontFamily("p").LoadSystemFont(name, canvas.FontRegular) == nil
}

// go-slide-creator-a5aoi: the reserve a stand-in keeps comes from the family's
// class and an explicit margin_pct, and is zero for an exact face.
func TestMarginPct(t *testing.T) {
	defer func() { SetConfigAliases(nil); Reset() }()
	Reset()
	if got := MarginPct("Arial"); got != 0 {
		t.Errorf("MarginPct(Arial) = %d, want 0", got)
	}
	if got := MarginPct("Segoe UI"); got != defaultMarginPct {
		t.Errorf("MarginPct(Segoe UI) = %d, want %d", got, defaultMarginPct)
	}
	SetConfigAliases(map[string]Alias{
		"Mono Brand":  {Family: "No Such Mono 123", Class: ClassMono},
		"Heavy Brand": {Family: "No Such Heavy 123", MarginPct: 18},
	})
	if got := MarginPct("Mono Brand"); got != monoMarginPct {
		t.Errorf("mono-class margin = %d, want %d", got, monoMarginPct)
	}
	if got := MarginPct("Heavy Brand"); got != 18 {
		t.Errorf("margin_pct override = %d, want 18", got)
	}
}
