package main

import "testing"

// A deck language is written into every run's lang attribute, so a value that
// is not a BCP 47 tag is refused at /language (go-slide-creator-0ul3r).
func TestCheckDeckLanguage(t *testing.T) {
	for _, ok := range []string{"", "en-US", "de-ch", "fr_FR", "zh-Hant-TW"} {
		if errs := checkDeckLanguage(ok); len(errs) != 0 {
			t.Errorf("language %q refused: %v", ok, errs[0].Message)
		}
	}
	for _, bad := range []string{"german", `de"-CH`, "de-", "1234"} {
		errs := checkDeckLanguage(bad)
		if len(errs) != 1 || errs[0].Path != "/language" {
			t.Errorf("language %q: errors = %+v, want one at /language", bad, errs)
		}
	}
	errs := checkDeckEnumValues(&PresentationInput{Language: "klingon!"})
	if len(errs) != 1 || errs[0].Path != "/language" {
		t.Errorf("checkDeckEnumValues does not check the language: %+v", errs)
	}
}
