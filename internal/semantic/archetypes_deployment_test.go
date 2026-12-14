package semantic

import "testing"

// The deployment decides the default template: the configured name outranks
// the archetype's, and an archetype name the install cannot resolve is skipped.
func TestDefaultTemplateForDeployment(t *testing.T) {
	t.Cleanup(func() { SetDeploymentTemplates(nil) })

	if got := DefaultTemplateFor(ArchetypeQBR); got != "midnight-blue" {
		t.Fatalf("no deployment: %q, want the archetype's midnight-blue", got)
	}
	if got := DefaultTemplateFor(""); got != "" {
		t.Fatalf("no deployment, no archetype: %q, want none", got)
	}

	SetDeploymentTemplates(func() DeploymentTemplates { return DeploymentTemplates{Default: "corp"} })
	for _, a := range []Archetype{ArchetypeQBR, ArchetypeSalesPitch, ""} {
		if got := DefaultTemplateFor(a); got != "corp" {
			t.Errorf("configured default, archetype %q: %q, want corp", a, got)
		}
	}
	if ConfiguredDefaultTemplate() != "corp" {
		t.Error("ConfiguredDefaultTemplate did not report the default")
	}

	only := map[string]bool{"warm-coral": true}
	SetDeploymentTemplates(func() DeploymentTemplates {
		return DeploymentTemplates{Available: func(n string) bool { return only[n] }}
	})
	if got := DefaultTemplateFor(ArchetypeQBR); got != "" {
		t.Errorf("unavailable archetype default: %q, want it skipped", got)
	}
	if got := DefaultTemplateFor(ArchetypeSalesPitch); got != "warm-coral" {
		t.Errorf("available archetype default: %q, want warm-coral", got)
	}
	if got := Normalize(&DeckSpec{Meta: DeckMeta{Archetype: ArchetypeQBR}}).ArchetypeTemplate; got != "" {
		t.Errorf("Normalize used an unavailable archetype template %q", got)
	}
}
