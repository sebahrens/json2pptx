package main

import "testing"

// page_numbers.skip also takes a 1-based slide number and a layout name or id
// (go-slide-creator-qoirm: an agent tried both and saw no effect).
func TestApplyChromeSkip_SlideNumberAndLayoutName(t *testing.T) {
	for _, tc := range []struct {
		name string
		skip []string
		want [4]bool
	}{
		{"slide number", []string{"4"}, [4]bool{false, false, false, true}},
		{"layout name", []string{"content"}, [4]bool{false, false, false, true}},
		{"layout id", []string{"slideLayout3"}, [4]bool{false, false, true, false}},
		{"title plus slide number", []string{"title", "2"}, [4]bool{true, true, false, false}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			specs := chromeSkipSpecs()
			applyChromeSkip(specs, &ChromeInput{PageNumbers: &PageNumbersInput{Skip: tc.skip}}, chromeSkipLayouts())
			for i := range tc.want {
				if specs[i].SkipFooter != tc.want[i] {
					t.Errorf("slide %d: SkipFooter = %v, want %v", i+1, specs[i].SkipFooter, tc.want[i])
				}
			}
		})
	}
}
