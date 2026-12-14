package testutil

import "testing"

func TestRequireToolReturnsTheFirstToolFound(t *testing.T) {
	if bin := RequireTool(t, "json2pptx-no-such-tool", "go"); bin == "" {
		t.Fatal("go is on PATH while tests run: RequireTool should have returned its path")
	}
}

func TestRequireToolSkipsWhenNothingIsInstalled(t *testing.T) {
	var sub *testing.T
	t.Run("missing", func(st *testing.T) {
		sub = st
		RequireTool(st, "json2pptx-no-such-tool")
		st.Error("RequireTool returned for a missing tool; it must skip")
	})
	if !sub.Skipped() {
		t.Error("the subtest naming a missing tool was not skipped")
	}
}
