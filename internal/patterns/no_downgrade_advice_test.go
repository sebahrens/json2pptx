package patterns

import (
	"strings"
	"testing"
)

// No finding advises a plainer kind (go-slide-creator-kkjeo): the owner would
// rather have a fix inside the chosen kind (shorten, split, a variant) than a
// slide that gives up its visual. This pins the advice the catalogs carry.
var downgradeAdvice = []string{
	"plain_list",
	"plainer",
	"give up the visual",
	"accept the fallback",
	"switch to bullets",
	"use bullets",
	"fall back to bullets",
}

func TestFindingAdviceNeverDowngradesTheKind(t *testing.T) {
	check := func(where, text string) {
		low := strings.ToLower(text)
		for _, bad := range downgradeAdvice {
			if strings.Contains(low, bad) {
				t.Errorf("%s advises %q: %s", where, bad, text)
			}
		}
	}
	for kind, info := range fixKindRegistry {
		check("fix kind "+kind, info.Guidance)
	}
	for code, meta := range findingMetaRegistry {
		check("finding "+code+" summary", meta.Summary)
		check("finding "+code+" when_emitted", meta.WhenEmitted)
		for i, step := range meta.RemediationSteps {
			check("finding "+code+" remediation step "+string(rune('1'+i)), step)
		}
	}
}
