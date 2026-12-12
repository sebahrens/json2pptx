package fitfindings

import "testing"

// A "#" column header numbers the rows; it is not a masked number
// (go-slide-creator-x3w0c). Masked figures stay exemplar copy.
func TestIsPlaceholderCopyAllowsHashHeader(t *testing.T) {
	if isPlaceholderCopy("#") {
		t.Error("a lone # header flagged as exemplar copy")
	}
	for _, masked := range []string{"XX%", "$X.XM", "##"} {
		if !isPlaceholderCopy(masked) {
			t.Errorf("%q should still be exemplar copy", masked)
		}
	}
}
