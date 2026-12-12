package patterns

import (
	"reflect"
	"testing"
)

func TestAtFrameIsIdentityWithinTolerance(t *testing.T) {
	for _, s := range [][2]int64{{12192000, 6858000}, {13439775, 7559675}} {
		ctx := ExpandContext{SlideWidth: s[0], SlideHeight: s[1], LayoutBounds: LayoutBounds{X: 1, Y: 2, Width: 3, Height: 4}}
		out, k := ctx.AtFrame()
		if k != 1 || !reflect.DeepEqual(out, ctx) {
			t.Errorf("%v: k=%v, context changed", s, k)
		}
	}
}

func TestAtFrameMapsToReference(t *testing.T) {
	ctx := ExpandContext{SlideWidth: 18288000, SlideHeight: 10287000, LayoutBounds: LayoutBounds{X: 900000, Y: 1800000, Width: 16000000, Height: 7000000}}
	out, k := ctx.AtFrame()
	if k < 1.49 || k > 1.51 {
		t.Fatalf("k=%v", k)
	}
	if out.SlideHeight < 6800000 || out.SlideHeight > 6900000 {
		t.Errorf("reference slide height %d", out.SlideHeight)
	}
	if again, k2 := out.AtFrame(); k2 != 1 || !reflect.DeepEqual(again, out) {
		t.Errorf("a framed context must not be mapped twice (k=%v)", k2)
	}
}
