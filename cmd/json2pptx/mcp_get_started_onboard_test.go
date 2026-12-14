package main

import (
	"strings"
	"testing"
)

// get_started(onboard-template) names the onboarding commands as steps, in the
// order a designer file goes through them, in every profile
// (go-slide-creator-q0agj).
func TestGetStartedOnboardTemplateNamesTheOnboardingCommands(t *testing.T) {
	want := []string{
		"validate-template",
		"examine_template",
		"onboard-template <template.pptx> --out onboarding",
		"--apply",
		"--check",
		"render_deck_thumbnails",
	}
	for _, profile := range []string{toolProfileDeckSpec, toolProfileAll} {
		withToolProfile(t, profile)
		resp := buildGetStartedResponseOpts("onboard-template", testRenderReady(), true)
		var haystack []string
		for _, s := range resp.Sequence {
			haystack = append(haystack, s.Tool+" "+s.CLI)
		}
		next := 0
		for _, line := range haystack {
			if next < len(want) && strings.Contains(line, want[next]) {
				next++
			}
		}
		if next != len(want) {
			t.Errorf("profile %s: onboarding steps missing or out of order after %q; steps: %q", profile, want[next], haystack)
		}
		for _, s := range resp.Sequence {
			if s.cliOnly() && !strings.HasPrefix(s.WhenToCall, "CLI only") {
				t.Errorf("profile %s: CLI-only step %q is not marked as such: %s", profile, s.CLI, s.WhenToCall)
			}
		}
		for _, n := range resp.Notes {
			if strings.Contains(n, "MANY LAYOUTS") {
				t.Errorf("profile %s: the onboarding commands belong in the steps, not a trailing note", profile)
			}
		}
	}
}

// The --task help lists every accepted task, from the same table the
// response uses.
func TestGetStartedTaskHelpListsEveryTask(t *testing.T) {
	help := getStartedTaskHelp()
	for _, task := range getStartedAvailableTasks() {
		if !strings.Contains(help, task) {
			t.Errorf("--task help %q omits task %q", help, task)
		}
	}
}
