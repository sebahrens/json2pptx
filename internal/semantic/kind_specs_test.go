package semantic

import "testing"

// Every registered kind has a row with a compiler, and every row names a
// registered kind (go-slide-creator-mh0gg).
func TestKindSpecsCoverEveryKind(t *testing.T) {
	for _, kind := range AllSlideKinds() {
		if spec, ok := kindSpecs[kind]; !ok || spec.compile == nil {
			t.Errorf("kind %q has no compiler in kindSpecs", kind)
		}
	}
	for kind := range kindSpecs {
		if _, ok := slideKindRegistry[kind]; !ok {
			t.Errorf("kindSpecs row %q is not a registered kind", kind)
		}
	}
}
