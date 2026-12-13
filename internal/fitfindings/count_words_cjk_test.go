package fitfindings

import "testing"

// A text written without spaces has no whitespace tokens: a run of Han or kana
// counts one word per two characters, so a full Chinese list is not an almost
// empty slide (go-slide-creator-o8okz).
func TestCountWordsIsScriptAware(t *testing.T) {
	cases := map[string]int{
		"":                  0,
		"three plain words": 3,
		"与各区域负责人和财务部门确认试点范围": 9,
		"Q4 计划": 2,
		"与各区域负责人和财务部门确认试点范围 and more": 11,
	}
	for in, want := range cases {
		if got := countWords(in); got != want {
			t.Errorf("countWords(%q) = %d, want %d", in, got, want)
		}
	}
}
